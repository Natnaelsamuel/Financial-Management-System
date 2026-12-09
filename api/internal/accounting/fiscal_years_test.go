package accounting_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const fiscalYearsPath = "/api/v1/fiscal-years"
const fiscalPeriodsPath = "/api/v1/fiscal-periods"

type fiscalYearResponse struct {
	ID        uuid.UUID              `json:"id"`
	CompanyID uuid.UUID              `json:"company_id"`
	Name      string                 `json:"name"`
	StartDate string                 `json:"start_date"`
	EndDate   string                 `json:"end_date"`
	Status    string                 `json:"status"`
	ClosedBy  *uuid.UUID             `json:"closed_by"`
	ClosedAt  *time.Time             `json:"closed_at"`
	Periods   []fiscalPeriodResponse `json:"periods"`
}

type fiscalPeriodResponse struct {
	ID           uuid.UUID  `json:"id"`
	CompanyID    uuid.UUID  `json:"company_id"`
	FiscalYearID uuid.UUID  `json:"fiscal_year_id"`
	Number       int        `json:"number"`
	Name         string     `json:"name"`
	StartDate    string     `json:"start_date"`
	EndDate      string     `json:"end_date"`
	Status       string     `json:"status"`
	ClosedBy     *uuid.UUID `json:"closed_by"`
	ClosedAt     *time.Time `json:"closed_at"`
}

func TestFiscalYearsAndPeriods(t *testing.T) {
	f := newFixture(t)
	admin, adminID := f.user(t, "fiscal-admin@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	other, otherCompanyID := f.admin(t, "fiscal-other@example.test")
	finance, financeID := f.user(t, "fiscal-finance@example.test")
	scope := db.TxOptions{CompanyID: companyID.String()}
	require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)
	platform, platformID := f.user(t, "fiscal-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	empty := decode[accounting.Page[fiscalYearResponse]](t, finance.request(t, "GET", fiscalYearsPath, nil, 200))
	require.NotNil(t, empty.Items)
	require.Empty(t, empty.Items)
	require.EqualValues(t, 1, empty.Page)
	require.EqualValues(t, 25, empty.PageSize)

	payload := fiscalYearPayload("monthly", "2023-12-01", "2024-12-15")
	created := admin.request(t, "POST", fiscalYearsPath, payload, 201)
	year := decode[fiscalYearResponse](t, created)
	require.NotEqual(t, uuid.Nil, year.ID)
	require.Equal(t, companyID, year.CompanyID)
	require.Equal(t, "Fiscal year", year.Name)
	require.Equal(t, "2023-12-01", year.StartDate)
	require.Equal(t, "2024-12-15", year.EndDate)
	require.Equal(t, "open", year.Status)
	require.Nil(t, year.ClosedBy)
	require.Nil(t, year.ClosedAt)
	yearPath := fiscalYearsPath + "/" + year.ID.String()
	periodsPath := fiscalPeriodsPath + "?fiscal_year_id=" + year.ID.String()
	foreign := decode[fiscalYearResponse](t, other.request(t, "POST", fiscalYearsPath, payload, 201))
	require.Equal(t, otherCompanyID, foreign.CompanyID)

	t.Run("monthly periods follow Gregorian months", func(t *testing.T) {
		detail := decode[fiscalYearResponse](t, finance.request(t, "GET", yearPath, nil, 200))
		require.Len(t, detail.Periods, 13)
		require.Equal(t, year.Periods, detail.Periods)
		start := time.Date(2023, time.December, 1, 0, 0, 0, 0, time.UTC)
		for i, period := range detail.Periods {
			month := start.AddDate(0, i, 0)
			end := month.AddDate(0, 1, -1).Format(time.DateOnly)
			if i == 12 {
				end = year.EndDate
			}
			require.NotEqual(t, uuid.Nil, period.ID)
			require.Equal(t, companyID, period.CompanyID)
			require.Equal(t, year.ID, period.FiscalYearID)
			require.Equal(t, i+1, period.Number)
			require.Equal(t, month.Format("January 2006"), period.Name)
			require.Equal(t, month.Format(time.DateOnly), period.StartDate)
			require.Equal(t, end, period.EndDate)
			require.Equal(t, "open", period.Status)
			require.Nil(t, period.ClosedBy)
			require.Nil(t, period.ClosedAt)
		}
		leapPage := decode[accounting.Page[fiscalPeriodResponse]](t, finance.request(t, "GET", periodsPath+"&page=3&page_size=1", nil, 200))
		require.Equal(t, detail.Periods[2:3], leapPage.Items)
		require.EqualValues(t, 3, leapPage.Page)
		require.EqualValues(t, 1, leapPage.PageSize)
	})

	t.Run("custom periods and consecutive years", func(t *testing.T) {
		payload := fiscalYearPayload("custom", "2024-12-16", "2025-02-13",
			fiscalPeriodPayload("Period A", "2024-12-16", "2025-01-14"),
			fiscalPeriodPayload("Period B", "2025-01-15", "2025-02-13"))
		next := decode[fiscalYearResponse](t, admin.request(t, "POST", fiscalYearsPath, payload, 201))
		page := decode[accounting.Page[fiscalPeriodResponse]](t, admin.request(t, "GET", fiscalPeriodsPath+"?fiscal_year_id="+next.ID.String(), nil, 200))
		require.Len(t, page.Items, 2)
		for i, period := range page.Items {
			input := payload["periods"].([]map[string]string)[i]
			require.Equal(t, next.ID, period.FiscalYearID)
			require.Equal(t, i+1, period.Number)
			require.Equal(t, input["name"], period.Name)
			require.Equal(t, input["start_date"], period.StartDate)
			require.Equal(t, input["end_date"], period.EndDate)
		}
		secondPage := decode[accounting.Page[fiscalYearResponse]](t, admin.request(t, "GET", fiscalYearsPath+"?page=2&page_size=1", nil, 200))
		require.Len(t, secondPage.Items, 1)
		require.Equal(t, next.ID, secondPage.Items[0].ID)
		admin.failure(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2025-03-01", "2025-03-31"), 409, "conflict")
		admin.failure(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2025-02-01", "2025-02-28"), 409, "conflict")
		admin.failure(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2020-01-01", "2020-12-31"), 409, "conflict")
	})

	t.Run("validation, roles, and tenant scope", func(t *testing.T) {
		guest := newClient(t, f.router)
		for _, endpoint := range []struct{ method, path string }{
			{"GET", fiscalYearsPath}, {"GET", yearPath}, {"GET", periodsPath}, {"POST", fiscalYearsPath},
		} {
			guest.request(t, endpoint.method, endpoint.path, nil, 401)
			platform.failure(t, endpoint.method, endpoint.path, nil, 403, "forbidden")
		}
		finance.failure(t, "POST", fiscalYearsPath, payload, 403, "forbidden")
		data, err := json.Marshal(payload)
		require.NoError(t, err)
		require.Equal(t, http.StatusForbidden, admin.send(t.Context(), "POST", fiscalYearsPath, data, false).Code)
		admin.failure(t, "GET", fiscalYearsPath+"/"+foreign.ID.String(), nil, 404, "not_found")
		admin.failure(t, "GET", fiscalPeriodsPath+"?fiscal_year_id="+foreign.ID.String(), nil, 404, "not_found")
		for _, path := range []string{fiscalYearsPath + "?company_id=" + otherCompanyID.String(), periodsPath + "&company_id=" + otherCompanyID.String()} {
			response := admin.request(t, "GET", path, nil, 200)
			require.Contains(t, response.Body.String(), year.ID.String())
			require.NotContains(t, response.Body.String(), otherCompanyID.String())
		}
		for _, path := range []string{fiscalYearsPath + "?page=0", fiscalYearsPath + "/invalid", fiscalPeriodsPath, fiscalPeriodsPath + "?fiscal_year_id=invalid", periodsPath + "&page_size=101"} {
			admin.failure(t, "GET", path, nil, 400, "validation_failed")
		}
		spoofed := fiscalYearPayload("monthly", "2025-01-01", "2025-01-31")
		spoofed["company_id"] = otherCompanyID
		admin.failure(t, "POST", fiscalYearsPath, spoofed, 400, "validation_failed")
		for _, bad := range []map[string]any{
			{"name": " ", "start_date": "2025-01-01", "end_date": "2025-01-31", "mode": "monthly"},
			fiscalYearPayload("invalid", "2025-01-01", "2025-01-31"),
			fiscalYearPayload("monthly", "2025-02-30", "2025-03-31"),
			fiscalYearPayload("monthly", "2025-01-01T00:00:00Z", "2025-01-31"),
			fiscalYearPayload("monthly", "2025-01-02", "2025-01-31"),
			fiscalYearPayload("monthly", "2025-01-01", "2026-02-01"),
			fiscalYearPayload("monthly", "2025-02-01", "2025-01-31"),
			fiscalYearPayload("monthly", "2025-01-01", "2025-01-31", fiscalPeriodPayload("Unexpected", "2025-01-01", "2025-01-31")),
			fiscalYearPayload("custom", "2025-02-14", "2025-02-28"),
			fiscalYearPayload("custom", "2025-02-14", "2025-02-28", fiscalPeriodPayload("Missing start", "2025-02-15", "2025-02-28")),
			fiscalYearPayload("custom", "2025-02-14", "2025-02-28", fiscalPeriodPayload("Missing end", "2025-02-14", "2025-02-27")),
		} {
			admin.failure(t, "POST", fiscalYearsPath, bad, 400, "validation_failed")
		}
		for _, nextStart := range []string{"2025-02-20", "2025-02-22"} {
			bad := fiscalYearPayload("custom", "2025-02-14", "2025-02-28",
				fiscalPeriodPayload("First", "2025-02-14", "2025-02-20"),
				fiscalPeriodPayload("Second", nextStart, "2025-02-28"))
			admin.failure(t, "POST", fiscalYearsPath, bad, 400, "validation_failed")
		}
	})

	t.Run("database constraints and isolation", func(t *testing.T) {
		for _, scope := range []db.TxOptions{{}, {CompanyID: otherCompanyID.String()}} {
			require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
				var years, periods int
				err := tx.QueryRow(t.Context(), `SELECT
					(SELECT count(*) FROM accounting.fiscal_years WHERE id = $1),
					(SELECT count(*) FROM accounting.fiscal_periods WHERE fiscal_year_id = $1)`, year.ID).Scan(&years, &periods)
				require.Zero(t, years)
				require.Zero(t, periods)
				return err
			}))
		}
		for _, tc := range []struct {
			code, query string
			args        []any
		}{
			{"42501", `INSERT INTO accounting.fiscal_years (company_id, name, start_date, end_date) VALUES ($1, 'Wrong scope', '2027-01-01', '2027-01-31')`, []any{otherCompanyID}},
			{"42501", `INSERT INTO accounting.fiscal_periods (company_id, fiscal_year_id, number, name, start_date, end_date) VALUES ($1, $2, 99, 'Wrong scope', '2024-01-01', '2024-01-31')`, []any{otherCompanyID, foreign.ID}},
			{"23503", `INSERT INTO accounting.fiscal_periods (company_id, fiscal_year_id, number, name, start_date, end_date) VALUES ($1, $2, 99, 'Foreign year', '2027-01-01', '2027-01-31')`, []any{companyID, foreign.ID}},
			{"23P01", `INSERT INTO accounting.fiscal_years (company_id, name, start_date, end_date) VALUES ($1, 'Overlapping year', '2024-12-15', '2024-12-15')`, []any{companyID}},
			{"23P01", `INSERT INTO accounting.fiscal_periods (company_id, fiscal_year_id, number, name, start_date, end_date) VALUES ($1, $2, 99, 'Overlapping period', '2024-12-15', '2024-12-15')`, []any{companyID, year.ID}},
		} {
			err := f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
				_, err := tx.Exec(t.Context(), tc.query, tc.args...)
				return err
			})
			var pgErr *pgconn.PgError
			require.ErrorAs(t, err, &pgErr)
			require.Equal(t, tc.code, pgErr.Code, pgErr.Message)
		}
	})

	t.Run("creation audit snapshots", func(t *testing.T) {
		require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
			rows, err := tx.Query(t.Context(), `SELECT action, entity_id, before, after FROM audit.audit_logs
				WHERE company_id = $1 AND request_id = $2 AND actor_user_id = $3 AND actor_role = 'admin' AND NOT actor_is_platform
				ORDER BY action DESC, (after->>'number')::integer`, companyID, created.Header().Get("X-Request-ID"), adminID)
			if err != nil {
				return err
			}
			entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[recordedAudit])
			if err != nil {
				return err
			}
			require.Len(t, entries, 14)
			require.Equal(t, "fiscal_year_created", entries[0].Action)
			require.Equal(t, year.ID, entries[0].EntityID)
			require.Nil(t, entries[0].Before)
			require.Equal(t, year.EndDate, entries[0].After["end_date"])
			for i, entry := range entries[1:] {
				require.Equal(t, "fiscal_period_created", entry.Action)
				require.Nil(t, entry.Before)
				require.Equal(t, year.ID.String(), entry.After["fiscal_year_id"])
				require.EqualValues(t, i+1, entry.After["number"])
			}
			return nil
		}))
	})

	t.Run("audit failure rolls back year and periods", func(t *testing.T) {
		_, err := f.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs ADD CONSTRAINT reject_fiscal_audit
			CHECK (entity_type <> 'fiscal_period' OR after->>'number' <> '2') NOT VALID`)
		require.NoError(t, err)
		request := fiscalYearPayload("custom", "2025-02-14", "2025-02-28",
			fiscalPeriodPayload("First", "2025-02-14", "2025-02-20"),
			fiscalPeriodPayload("Second", "2025-02-21", "2025-02-28"))
		admin.failure(t, "POST", fiscalYearsPath, request, 500, "internal_error")
		_, err = f.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs DROP CONSTRAINT reject_fiscal_audit`)
		require.NoError(t, err)
		admin.request(t, "POST", fiscalYearsPath, request, 201)
	})

	t.Run("concurrent first years cannot leave a gap", func(t *testing.T) {
		admin.selectCompany(t, admin.registerCompany(t))
		start := make(chan struct{})
		statuses := make(chan int, 2)
		for _, payload := range []map[string]any{
			fiscalYearPayload("monthly", "2023-01-01", "2023-01-31"),
			fiscalYearPayload("monthly", "2024-01-01", "2024-01-31"),
		} {
			data, err := json.Marshal(payload)
			require.NoError(t, err)
			go func() {
				<-start
				statuses <- admin.send(t.Context(), "POST", fiscalYearsPath, data, true).Code
			}()
		}
		close(start)
		require.ElementsMatch(t, []int{201, 409}, []int{<-statuses, <-statuses})
	})

	t.Run("first custom year can start mid-month and reach the 13-month limit", func(t *testing.T) {
		admin.selectCompany(t, admin.registerCompany(t))
		tooLong := fiscalYearPayload("custom", "2024-01-31", "2025-02-28", fiscalPeriodPayload("Full year", "2024-01-31", "2025-02-28"))
		admin.failure(t, "POST", fiscalYearsPath, tooLong, 400, "validation_failed")
		atLimit := fiscalYearPayload("custom", "2024-01-31", "2025-02-27", fiscalPeriodPayload("Full year", "2024-01-31", "2025-02-27"))
		admin.request(t, "POST", fiscalYearsPath, atLimit, 201)
	})
}

func fiscalYearPayload(mode, start, end string, periods ...map[string]string) map[string]any {
	payload := map[string]any{"name": "Fiscal year", "start_date": start, "end_date": end, "mode": mode}
	if len(periods) != 0 {
		payload["periods"] = periods
	}
	return payload
}

func fiscalPeriodPayload(name, start, end string) map[string]string {
	return map[string]string{"name": name, "start_date": start, "end_date": end}
}
