package accounting_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const journalPath = "/api/v1/journal-entries"

type journalResponse struct {
	ID             uuid.UUID             `json:"id"`
	CompanyID      uuid.UUID             `json:"company_id"`
	EntryDate      string                `json:"entry_date"`
	Description    string                `json:"description"`
	Status         string                `json:"status"`
	SourceType     string                `json:"source_type"`
	Version        int                   `json:"version"`
	EntryNumber    *string               `json:"entry_number"`
	NumberSeq      *int64                `json:"number_seq"`
	FiscalPeriodID *uuid.UUID            `json:"fiscal_period_id"`
	CreatedBy      uuid.UUID             `json:"created_by"`
	UpdatedBy      uuid.UUID             `json:"updated_by"`
	TotalDebit     string                `json:"total_debit"`
	TotalCredit    string                `json:"total_credit"`
	IsBalanced     bool                  `json:"is_balanced"`
	Lines          []journalLineResponse `json:"lines"`
}

type journalLineResponse struct {
	ID         uuid.UUID `json:"id"`
	LineNumber int       `json:"line_number"`
	AccountID  uuid.UUID `json:"account_id"`
	Debit      string    `json:"debit"`
	Credit     string    `json:"credit"`
	Memo       string    `json:"memo"`
}

func TestJournalDrafts(t *testing.T) {
	f := newFixture(t)
	admin, adminID := f.user(t, "journal-admin@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	finance, financeID := f.user(t, "journal-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)
	other, otherCompanyID := f.admin(t, "journal-other@example.test")
	platform, platformID := f.user(t, "journal-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	cash := admin.create(t, accountPayload("CASH", "asset", nil, true))
	income := admin.create(t, accountPayload("REV", "revenue", nil, true))
	header := admin.create(t, accountPayload("HEAD", "asset", nil, false))
	inactive := admin.create(t, accountPayload("INACT", "asset", nil, true))
	admin.request(t, "POST", accountsPath+"/"+inactive.ID.String()+"/deactivate", nil, 200)
	otherAccount := other.create(t, accountPayload("CASH", "asset", nil, true))

	emptyPage := decode[accounting.Page[journalResponse]](t, finance.request(t, "GET", journalPath, nil, 200))
	require.NotNil(t, emptyPage.Items)
	require.Empty(t, emptyPage.Items)
	require.EqualValues(t, 1, emptyPage.Page)
	require.EqualValues(t, 25, emptyPage.PageSize)

	initial := journalPayload("2030-02-01", "Original draft",
		journalLinePayload(cash.ID, "9999999999999999.99", "0", "Large debit"),
		journalLinePayload(cash.ID, "0.02", "0", "Exact cents"))
	created := admin.request(t, "POST", journalPath, initial, 201)
	draft := decode[journalResponse](t, created)
	path := journalPath + "/" + draft.ID.String()
	require.NotEqual(t, uuid.Nil, draft.ID)
	require.Equal(t, companyID, draft.CompanyID)
	require.Equal(t, "2030-02-01", draft.EntryDate)
	require.Equal(t, "draft", draft.Status)
	require.Equal(t, "manual", draft.SourceType)
	require.Equal(t, 1, draft.Version)
	require.Nil(t, draft.EntryNumber)
	require.Nil(t, draft.NumberSeq)
	require.Nil(t, draft.FiscalPeriodID)
	require.Equal(t, adminID, draft.CreatedBy)
	require.Equal(t, adminID, draft.UpdatedBy)
	require.Equal(t, "10000000000000000.01", draft.TotalDebit)
	require.Equal(t, "0.00", draft.TotalCredit)
	require.False(t, draft.IsBalanced)
	require.Len(t, draft.Lines, 2)
	event := f.journalAudit(t, companyID, created, adminID, "admin")
	require.Equal(t, "journal_entry_created", event.Action)
	require.Equal(t, draft.ID, event.EntityID)
	require.Nil(t, event.Before)
	require.Equal(t, decode[map[string]any](t, created), event.After)
	foreign := decode[journalResponse](t, other.request(t, "POST", journalPath,
		journalPayload("2030-02-02", "Foreign draft", journalLinePayload(otherAccount.ID, "8.00", "0", "Tenant-only")), 201))

	t.Run("roles, CSRF, and tenant selection", func(t *testing.T) {
		guest := newClient(t, f.router)
		for _, endpoint := range []struct{ method, path string }{
			{"GET", journalPath}, {"POST", journalPath}, {"GET", path}, {"PUT", path}, {"DELETE", path},
		} {
			guest.request(t, endpoint.method, endpoint.path, nil, 401)
			platform.failure(t, endpoint.method, endpoint.path, nil, 403, "forbidden")
		}
		for _, method := range []string{"GET", "PUT", "DELETE"} {
			foreignPath := journalPath + "/" + foreign.ID.String()
			admin.failure(t, method, foreignPath, journalVersion(initial, 1), 404, "not_found")
			admin.failure(t, method, journalPath+"/bad-id", nil, 400, "validation_failed")
		}
		for _, endpoint := range []struct{ method, path string }{{"POST", journalPath}, {"PUT", path}, {"DELETE", path}} {
			require.Equal(t, 403, finance.send(t.Context(), endpoint.method, endpoint.path, nil, false).Code)
		}
		res := finance.request(t, "GET", journalPath+"?company_id="+otherCompanyID.String(), nil, 200)
		require.Contains(t, res.Body.String(), draft.ID.String())
		require.NotContains(t, res.Body.String(), foreign.ID.String())
	})

	t.Run("invalid drafts and filters", func(t *testing.T) {
		for _, accountID := range []uuid.UUID{header.ID, inactive.ID, otherAccount.ID, uuid.New(), uuid.Nil} {
			bad := journalPayload(draft.EntryDate, "Account selection", journalLinePayload(accountID, "1.00", "0", ""))
			finance.failure(t, "POST", journalPath, bad, 400, "validation_failed")
			finance.failure(t, "PUT", path, journalVersion(bad, 1), 400, "validation_failed")
		}
		for _, pair := range [][2]string{
			{"0", "0"}, {"1", "1"}, {"-1", "0"}, {"0", "-1"}, {"0.001", "0"}, {"1e2", "0"},
			{"10000000000000000.00", "0"}, {"NaN", "0"}, {"", "0"},
		} {
			bad := journalPayload(draft.EntryDate, "Invalid amount", journalLinePayload(cash.ID, pair[0], pair[1], ""))
			finance.failure(t, "POST", journalPath, bad, 400, "validation_failed")
		}
		badAmount := journalLinePayload(cash.ID, "1", "0", "")
		badAmount["debit"] = 1
		finance.failure(t, "POST", journalPath, journalPayload(draft.EntryDate, "JSON number", badAmount), 400, "validation_failed")
		finance.failure(t, "POST", journalPath, journalPayload("2030-02-30", "Invalid date"), 400, "validation_failed")
		finance.failure(t, "POST", journalPath, journalPayload(draft.EntryDate, "Long memo",
			journalLinePayload(cash.ID, "1.00", "0", strings.Repeat("é", 501))), 400, "validation_failed")
		lines := make([]map[string]any, 201)
		for i := range lines {
			lines[i] = journalLinePayload(cash.ID, "1.00", "0", "")
		}
		finance.failure(t, "POST", journalPath, journalPayload(draft.EntryDate, "Too many lines", lines...), 400, "validation_failed")
		spoofed := journalPayload(draft.EntryDate, "Spoofed company")
		spoofed["company_id"] = otherCompanyID
		finance.failure(t, "POST", journalPath, spoofed, 400, "validation_failed")
		finance.failure(t, "PUT", path, initial, 400, "validation_failed")
		finance.failure(t, "PUT", path, journalVersion(initial, 0), 400, "validation_failed")
		for _, query := range []string{"?status=open", "?account_id=bad-id", "?from=2030-02-30", "?from=2030-03-02&to=2030-03-01", "?page=0", "?page_size=101"} {
			finance.failure(t, "GET", journalPath+query, nil, 400, "validation_failed")
		}
		require.Equal(t, draft, decode[journalResponse](t, finance.request(t, "GET", path, nil, 200)))
	})

	edit := journalVersion(journalPayload("2030-02-02", "Delivery % fee",
		journalLinePayload(cash.ID, "12.3", "0", "Customer remittance"),
		journalLinePayload(income.ID, "0", "12.30", "Income")), 1)
	updated := finance.request(t, "PUT", path, edit, 200)
	saved := decode[journalResponse](t, updated)
	require.Equal(t, draft.ID, saved.ID)
	require.Equal(t, "2030-02-02", saved.EntryDate)
	require.Equal(t, "Delivery % fee", saved.Description)
	require.Equal(t, adminID, saved.CreatedBy)
	require.Equal(t, financeID, saved.UpdatedBy)
	require.Equal(t, 2, saved.Version)
	require.True(t, saved.IsBalanced)
	require.Equal(t, "12.30", saved.TotalDebit)
	require.Equal(t, "12.30", saved.TotalCredit)
	require.Len(t, saved.Lines, 2)
	require.Equal(t, []int{1, 2}, []int{saved.Lines[0].LineNumber, saved.Lines[1].LineNumber})
	require.Equal(t, "0.00", saved.Lines[1].Debit)
	require.Equal(t, "12.30", saved.Lines[1].Credit)
	event = f.journalAudit(t, companyID, updated, financeID, "finance")
	require.Equal(t, "journal_entry_updated", event.Action)
	require.Equal(t, decode[map[string]any](t, created), event.Before)
	require.Equal(t, decode[map[string]any](t, updated), event.After)
	admin.failure(t, "PUT", path, edit, 409, "version_conflict")

	t.Run("list filters and exact totals", func(t *testing.T) {
		later := decode[journalResponse](t, finance.request(t, "POST", journalPath, journalPayload("2030-02-03", "Empty draft"), 201))
		require.Empty(t, later.Lines)
		require.NotNil(t, later.Lines)
		require.Equal(t, "0.00", later.TotalDebit)
		require.Equal(t, "0.00", later.TotalCredit)
		require.False(t, later.IsBalanced)
		for _, query := range []string{
			"?status=draft&from=2030-02-02&to=2030-02-02&account_id=" + income.ID.String(),
			"?q=REMITTANCE", "?q=%25", "?page=2&page_size=1",
		} {
			page := decode[accounting.Page[journalResponse]](t, finance.request(t, "GET", journalPath+query, nil, 200))
			require.Len(t, page.Items, 1)
			require.Equal(t, saved.ID, page.Items[0].ID)
			require.Equal(t, "12.30", page.Items[0].TotalDebit)
			require.Equal(t, "12.30", page.Items[0].TotalCredit)
			require.True(t, page.Items[0].IsBalanced)
		}
		for _, query := range []string{"?status=posted", "?account_id=" + otherAccount.ID.String()} {
			page := decode[accounting.Page[journalResponse]](t, finance.request(t, "GET", journalPath+query, nil, 200))
			require.Empty(t, page.Items)
		}
		finance.request(t, "DELETE", journalPath+"/"+later.ID.String(), nil, 204)
	})

	t.Run("failed audit rolls back replacement", func(t *testing.T) {
		_, err := f.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs ADD CONSTRAINT reject_journal_update
			CHECK (action <> 'journal_entry_updated') NOT VALID`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := f.owner.Exec(context.WithoutCancel(t.Context()), `ALTER TABLE audit.audit_logs DROP CONSTRAINT reject_journal_update`)
			require.NoError(t, err)
		})
		finance.failure(t, "PUT", path, journalVersion(initial, 2), 500, "internal_error")
		require.Equal(t, saved, decode[journalResponse](t, finance.request(t, "GET", path, nil, 200)))
	})

	t.Run("concurrent saves and audited deletion", func(t *testing.T) {
		body, err := json.Marshal(journalVersion(initial, 2))
		require.NoError(t, err)
		start := make(chan struct{})
		statuses := make(chan int, 2)
		for _, writer := range []*client{admin, finance} {
			go func() {
				<-start
				statuses <- writer.send(t.Context(), "PUT", path, body, true).Code
			}()
		}
		close(start)
		require.ElementsMatch(t, []int{200, 409}, []int{<-statuses, <-statuses})
		beforeDelete := admin.request(t, "GET", path, nil, 200)
		require.Equal(t, 3, decode[journalResponse](t, beforeDelete).Version)
		deleted := finance.request(t, "DELETE", path, nil, 204)
		event := f.journalAudit(t, companyID, deleted, financeID, "finance")
		require.Equal(t, "journal_entry_deleted", event.Action)
		require.Equal(t, decode[map[string]any](t, beforeDelete), event.Before)
		require.Nil(t, event.After)
		finance.failure(t, "GET", path, nil, 404, "not_found")
		finance.failure(t, "DELETE", path, nil, 404, "not_found")
	})
}

func TestJournalConstraintsAndAccountUsage(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "journal-rules@example.test")
	other, otherCompanyID := f.admin(t, "journal-rules-other@example.test")
	account := admin.create(t, accountPayload("DRAFT", "asset", nil, true))
	postedAccount := admin.create(t, accountPayload("POSTED", "asset", nil, true))
	otherAccount := other.create(t, accountPayload("OTHER", "asset", nil, true))
	entry := decode[journalResponse](t, admin.request(t, "POST", journalPath,
		journalPayload("2030-02-02", "Draft", journalLinePayload(account.ID, "1", "0", "")), 201))
	otherEntry := decode[journalResponse](t, other.request(t, "POST", journalPath,
		journalPayload("2030-02-02", "Foreign draft", journalLinePayload(otherAccount.ID, "1", "0", "")), 201))
	scope := db.TxOptions{CompanyID: companyID.String()}

	t.Run("forced RLS and composite foreign keys", func(t *testing.T) {
		var tables int
		require.NoError(t, f.owner.QueryRow(t.Context(), `SELECT count(*) FROM pg_class
			WHERE oid IN ('accounting.journal_entries'::regclass, 'accounting.journal_lines'::regclass)
			AND relrowsecurity AND relforcerowsecurity`).Scan(&tables))
		require.Equal(t, 2, tables)
		for _, noAccess := range []db.TxOptions{{}, {CompanyID: otherCompanyID.String()}} {
			require.NoError(t, f.pool.WithTx(t.Context(), noAccess, func(tx pgx.Tx) error {
				var entries, lines int
				err := tx.QueryRow(t.Context(), `SELECT
					(SELECT count(*) FROM accounting.journal_entries WHERE id = $1),
					(SELECT count(*) FROM accounting.journal_lines WHERE entry_id = $1)`, entry.ID).Scan(&entries, &lines)
				require.Zero(t, entries)
				require.Zero(t, lines)
				return err
			}))
		}
		f.journalSQLFails(t, scope, "42501", `INSERT INTO accounting.journal_entries (company_id, entry_date, created_by, updated_by)
			VALUES ($1, '2030-02-02', $2, $2)`, otherCompanyID, entry.CreatedBy)
		const insertLine = `INSERT INTO accounting.journal_lines (company_id, entry_id, account_id, line_number, debit)
			VALUES ($1, $2, $3, 2, 1)`
		f.journalSQLFails(t, scope, "42501", insertLine, otherCompanyID, otherEntry.ID, otherAccount.ID)
		f.journalSQLFails(t, scope, "23503", insertLine, companyID, entry.ID, otherAccount.ID)
		f.journalSQLFails(t, scope, "23503", insertLine, companyID, otherEntry.ID, account.ID)
	})

	t.Run("raw SQL line checks", func(t *testing.T) {
		const insertLine = `INSERT INTO accounting.journal_lines (company_id, entry_id, account_id, line_number, debit, credit, memo)
			VALUES ($1, $2, $3, $4, $5::text::numeric, $6::text::numeric, $7)`
		for _, amounts := range [][2]string{{"-1", "0"}, {"0", "-1"}, {"1", "1"}, {"0", "0"}, {"NaN", "0"}} {
			f.journalSQLFails(t, scope, "23514", insertLine, companyID, entry.ID, account.ID, 2, amounts[0], amounts[1], "")
		}
		f.journalSQLFails(t, scope, "23514", insertLine, companyID, entry.ID, account.ID, 201, "1", "0", "")
		f.journalSQLFails(t, scope, "23514", insertLine, companyID, entry.ID, account.ID, 2, "1", "0", strings.Repeat("x", 501))
		f.journalSQLFails(t, scope, "23505", insertLine, companyID, entry.ID, account.ID, 1, "1", "0", "")
	})

	t.Run("accounts used by drafts and posted entries", func(t *testing.T) {
		accountPath := accountsPath + "/" + account.ID.String()
		admin.request(t, "PATCH", accountPath, map[string]any{"code": "DRAFT2", "type": "expense", "is_postable": false}, 200)
		admin.request(t, "DELETE", accountPath, nil, 204)
		require.False(t, decode[accounting.Account](t, admin.request(t, "GET", accountPath, nil, 200)).IsActive)
		admin.request(t, "DELETE", journalPath+"/"+entry.ID.String(), nil, 204)
		admin.request(t, "DELETE", accountPath, nil, 204)
		admin.failure(t, "GET", accountPath, nil, 404, "not_found")

		posted := f.seedPostedJournal(t, admin, companyID, postedAccount.ID)
		postedPath := journalPath + "/" + posted.String()
		require.Equal(t, "posted", decode[journalResponse](t, admin.request(t, "GET", postedPath, nil, 200)).Status)
		page := decode[accounting.Page[journalResponse]](t, admin.request(t, "GET", journalPath+"?status=posted", nil, 200))
		require.Len(t, page.Items, 1)
		require.Equal(t, posted, page.Items[0].ID)
		admin.failure(t, "PUT", postedPath, journalVersion(journalPayload("2031-01-01", "Attempt"), 1), 409, "conflict")
		admin.failure(t, "DELETE", postedPath, nil, 409, "conflict")
		postedAccountPath := accountsPath + "/" + postedAccount.ID.String()
		for _, changes := range []map[string]any{{"code": "NEWCODE"}, {"type": "expense"}, {"is_postable": false}} {
			admin.failure(t, "PATCH", postedAccountPath, changes, 409, "conflict")
		}
		admin.request(t, "PATCH", postedAccountPath, map[string]string{"name": "Allowed name change"}, 200)
		admin.request(t, "DELETE", postedAccountPath, nil, 204)
		require.False(t, decode[accounting.Account](t, admin.request(t, "GET", postedAccountPath, nil, 200)).IsActive)
	})
}

func (f fixture) journalAudit(t *testing.T, companyID uuid.UUID, response *httptest.ResponseRecorder, actorID uuid.UUID, role string) recordedAudit {
	t.Helper()
	var entry recordedAudit
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT action, entity_id, before, after FROM audit.audit_logs
			WHERE entity_type = 'journal_entry' AND request_id = $1 AND actor_user_id = $2 AND actor_role = $3 AND NOT actor_is_platform`,
			response.Header().Get("X-Request-ID"), actorID, role).Scan(&entry.Action, &entry.EntityID, &entry.Before, &entry.After)
	}))
	return entry
}

func (f fixture) journalSQLFails(t *testing.T, scope db.TxOptions, code, query string, args ...any) {
	t.Helper()
	err := f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), query, args...)
		return err
	})
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, code, pgErr.Code, pgErr.Message)
}

func (f fixture) seedPostedJournal(t *testing.T, admin *client, companyID, accountID uuid.UUID) uuid.UUID {
	t.Helper()
	year := decode[fiscalYearResponse](t, admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2031-01-01", "2031-01-31"), 201))
	var id uuid.UUID
	require.NoError(t, pgx.BeginFunc(t.Context(), f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `SELECT set_config('app.company_id', $1, true)`, companyID.String()); err != nil {
			return err
		}
		if err := tx.QueryRow(t.Context(), `INSERT INTO accounting.journal_entries
			(company_id, entry_number, number_seq, fiscal_period_id, entry_date, description, status, created_by, updated_by, posted_by, posted_at)
			SELECT $1, 'JE-1', 1, $2, '2031-01-01', 'Posted fixture', 'posted', user_id, user_id, user_id, now()
			FROM company.memberships WHERE company_id = $1 AND role = 'admin' LIMIT 1 RETURNING id`, companyID, year.Periods[0].ID).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(t.Context(), `INSERT INTO accounting.journal_lines (company_id, entry_id, account_id, line_number, debit, credit)
			VALUES ($1, $2, $3, 1, 10, 0), ($1, $2, $3, 2, 0, 10)`, companyID, id, accountID)
		return err
	}))
	return id
}

func journalPayload(date, description string, lines ...map[string]any) map[string]any {
	return map[string]any{"entry_date": date, "description": description, "lines": lines}
}

func journalLinePayload(accountID uuid.UUID, debit, credit, memo string) map[string]any {
	return map[string]any{"account_id": accountID, "debit": debit, "credit": credit, "memo": memo}
}

func journalVersion(draft map[string]any, version int) map[string]any {
	return map[string]any{"entry_date": draft["entry_date"], "description": draft["description"], "lines": draft["lines"], "version": version}
}
