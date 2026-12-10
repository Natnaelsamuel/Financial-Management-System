package accounting_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

func TestFiscalCloseAndReopen(t *testing.T) {
	f := newFixture(t)
	admin, adminID := f.user(t, "closing-admin@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	scope := db.TxOptions{CompanyID: companyID.String(), UserID: adminID.String()}
	finance, financeID := f.user(t, "closing-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)
	other, _ := f.admin(t, "closing-other@example.test")
	platform, platformID := f.user(t, "closing-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	input := fiscalYearPayload("monthly", "2036-03-01", "2036-04-30")
	year := decode[fiscalYearResponse](t, admin.request(t, "POST", fiscalYearsPath, input, 201))
	require.Len(t, year.Periods, 2)
	yearPath := fiscalYearsPath + "/" + year.ID.String()
	marchPath := fiscalPeriodsPath + "/" + year.Periods[0].ID.String()
	aprilPath := fiscalPeriodsPath + "/" + year.Periods[1].ID.String()
	other.request(t, "POST", fiscalYearsPath, input, 201)
	other.request(t, "POST", journalPath, journalPayload("2036-04-30", "Other company draft"), 201)
	reason := map[string]string{"reason": "  Record a late adjustment  "}

	t.Run("roles, tenant scope, and input checks", func(t *testing.T) {
		guest := newClient(t, f.router)
		for _, resource := range []struct{ base, path string }{{fiscalYearsPath, yearPath}, {fiscalPeriodsPath, aprilPath}} {
			for _, action := range []string{"/close", "/reopen"} {
				var body any
				if action == "/reopen" {
					body = reason
				}
				path := resource.path + action
				guest.request(t, "POST", path, body, 401)
				finance.failure(t, "POST", path, body, 403, "forbidden")
				platform.failure(t, "POST", path, body, 403, "forbidden")
				other.failure(t, "POST", path, body, 404, "not_found")
				admin.failure(t, "POST", resource.base+"/invalid"+action, body, 400, "validation_failed")
				require.Equal(t, 403, admin.send(t.Context(), "POST", path, nil, false).Code)
			}
			for _, body := range []any{nil, map[string]string{}, map[string]string{"reason": " \t "},
				map[string]string{"reason": "Invalid\x00text"}, map[string]any{"reason": 12},
				map[string]any{"reason": "Valid text", "company_id": companyID}} {
				admin.failure(t, "POST", resource.path+"/reopen", body, 400, "validation_failed")
			}
		}
	})

	t.Run("audit failure rolls back closing", func(t *testing.T) {
		_, err := f.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs ADD CONSTRAINT reject_fiscal_close_audit
			CHECK (action <> 'fiscal_period_closed') NOT VALID`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := f.owner.Exec(context.WithoutCancel(t.Context()), `ALTER TABLE audit.audit_logs DROP CONSTRAINT reject_fiscal_close_audit`)
			require.NoError(t, err)
		})
		admin.failure(t, "POST", aprilPath+"/close", nil, 500, "internal_error")
		current := decode[fiscalYearResponse](t, admin.request(t, "GET", yearPath, nil, 200))
		require.Equal(t, year, current)
	})

	t.Run("draft blockers and fiscal status transitions", func(t *testing.T) {
		account := admin.create(t, accountPayload("CASH", "asset", nil, true))
		unassigned := createBalancedDraft(t, finance, "2036-03-01", account.ID, account.ID)
		assertFiscalDraftBlockers(t, admin, marchPath, []uuid.UUID{unassigned.ID}, nil)
		batch := decode[batchResponse](t, finance.request(t, "POST", batchesPath, map[string]string{"name": "March transactions"}, 201))
		secondBatch := decode[batchResponse](t, finance.request(t, "POST", batchesPath, map[string]string{"name": "March corrections"}, 201))
		firstDraft := createBalancedDraft(t, finance, "2036-03-31", account.ID, account.ID)
		secondDraft := createBalancedDraft(t, finance, "2036-03-15", account.ID, account.ID)
		thirdDraft := createBalancedDraft(t, finance, "2036-03-20", account.ID, account.ID)
		finance.request(t, "POST", batchesPath+"/"+batch.ID.String()+"/entries", batchEntries(firstDraft.ID, secondDraft.ID), 204)
		finance.request(t, "POST", batchesPath+"/"+secondBatch.ID.String()+"/entries", batchEntries(thirdDraft.ID), 204)
		assertFiscalDraftBlockers(t, admin, marchPath,
			[]uuid.UUID{unassigned.ID, firstDraft.ID, secondDraft.ID, thirdDraft.ID}, []uuid.UUID{batch.ID, secondBatch.ID})

		closedResponse := admin.request(t, "POST", aprilPath+"/close", nil, 200)
		april := decode[fiscalPeriodResponse](t, closedResponse)
		require.Equal(t, year.Periods[1].ID, april.ID)
		require.Equal(t, "closed", april.Status)
		require.Equal(t, &adminID, april.ClosedBy)
		require.NotNil(t, april.ClosedAt)
		assertFiscalTransitionAudit(t, f, scope, closedResponse, "fiscal_period", "open", "")
		admin.failure(t, "POST", aprilPath+"/close", nil, 409, "conflict")
		admin.failure(t, "POST", yearPath+"/close", nil, 409, "conflict")

		finance.request(t, "POST", journalPostPath(unassigned.ID), nil, 200)
		assertFiscalDraftBlockers(t, admin, marchPath,
			[]uuid.UUID{firstDraft.ID, secondDraft.ID, thirdDraft.ID}, []uuid.UUID{batch.ID, secondBatch.ID})
		for _, id := range []uuid.UUID{firstDraft.ID, secondDraft.ID, thirdDraft.ID} {
			finance.request(t, "DELETE", journalPath+"/"+id.String(), nil, 204)
		}
		march := decode[fiscalPeriodResponse](t, admin.request(t, "POST", marchPath+"/close", nil, 200))
		closedResponse = admin.request(t, "POST", yearPath+"/close", nil, 200)
		closedYear := decode[fiscalYearResponse](t, closedResponse)
		require.Equal(t, year.ID, closedYear.ID)
		require.Equal(t, "closed", closedYear.Status)
		require.Equal(t, &adminID, closedYear.ClosedBy)
		require.NotNil(t, closedYear.ClosedAt)
		require.Equal(t, []fiscalPeriodResponse{march, april}, closedYear.Periods)
		assertFiscalTransitionAudit(t, f, scope, closedResponse, "fiscal_year", "open", "")
		admin.failure(t, "POST", yearPath+"/close", nil, 409, "conflict")
		admin.failure(t, "POST", aprilPath+"/reopen", reason, 409, "conflict")

		reopenedResponse := admin.request(t, "POST", yearPath+"/reopen", reason, 200)
		reopenedYear := decode[fiscalYearResponse](t, reopenedResponse)
		require.Equal(t, year.ID, reopenedYear.ID)
		require.Equal(t, "open", reopenedYear.Status)
		require.Nil(t, reopenedYear.ClosedBy)
		require.Nil(t, reopenedYear.ClosedAt)
		require.Equal(t, closedYear.Periods, reopenedYear.Periods)
		assertFiscalTransitionAudit(t, f, scope, reopenedResponse, "fiscal_year", "closed", "Record a late adjustment")
		admin.failure(t, "POST", yearPath+"/reopen", reason, 409, "conflict")

		late := createBalancedDraft(t, finance, "2036-04-30", account.ID, account.ID)
		finance.failure(t, "POST", journalPostPath(late.ID), nil, 409, "period_closed")
		reopenedResponse = admin.request(t, "POST", aprilPath+"/reopen", reason, 200)
		reopenedApril := decode[fiscalPeriodResponse](t, reopenedResponse)
		require.Equal(t, year.Periods[1], reopenedApril)
		assertFiscalTransitionAudit(t, f, scope, reopenedResponse, "fiscal_period", "closed", "Record a late adjustment")
		admin.failure(t, "POST", aprilPath+"/reopen", reason, 409, "conflict")
		posted := decode[journalResponse](t, finance.request(t, "POST", journalPostPath(late.ID), nil, 200))
		require.Equal(t, "posted", posted.Status)
		require.Equal(t, &april.ID, posted.FiscalPeriodID)
		require.NotNil(t, posted.EntryNumber)
		require.Equal(t, "JE-000002", *posted.EntryNumber)
		reopenedYear.Periods[1] = reopenedApril
		require.Equal(t, reopenedYear, decode[fiscalYearResponse](t, finance.request(t, "GET", yearPath, nil, 200)))
	})

	t.Run("a year close and period reopen cannot both succeed", func(t *testing.T) {
		input := fiscalYearPayload("monthly", "2036-05-01", "2036-05-31")
		nextYear := decode[fiscalYearResponse](t, admin.request(t, "POST", fiscalYearsPath, input, 201))
		require.Len(t, nextYear.Periods, 1)
		nextYearPath := fiscalYearsPath + "/" + nextYear.ID.String()
		mayPath := fiscalPeriodsPath + "/" + nextYear.Periods[0].ID.String()
		admin.request(t, "POST", mayPath+"/close", nil, 200)
		start := make(chan struct{})
		yearResult, periodResult := make(chan int, 1), make(chan int, 1)
		go func() {
			<-start
			yearResult <- admin.send(t.Context(), "POST", nextYearPath+"/close", nil, true).Code
		}()
		go func() {
			<-start
			periodResult <- admin.send(t.Context(), "POST", mayPath+"/reopen", []byte(`{"reason":"Concurrent adjustment"}`), true).Code
		}()
		close(start)
		yearCode, periodCode := <-yearResult, <-periodResult
		require.ElementsMatch(t, []int{200, 409}, []int{yearCode, periodCode})
		status := "closed"
		if yearCode == 409 {
			status = "open"
		}
		current := decode[fiscalYearResponse](t, admin.request(t, "GET", nextYearPath, nil, 200))
		require.Equal(t, status, current.Status)
		require.Equal(t, status, current.Periods[0].Status)
	})
}

func assertFiscalDraftBlockers(t *testing.T, admin *client, periodPath string, drafts, batches []uuid.UUID) {
	t.Helper()
	blocked := decode[struct {
		Error struct {
			Code    string `json:"code"`
			Details []struct {
				DraftIDs []uuid.UUID `json:"draft_ids"`
				BatchIDs []uuid.UUID `json:"batch_ids"`
			} `json:"details"`
		} `json:"error"`
	}](t, admin.request(t, "POST", periodPath+"/close", nil, 409)).Error
	require.Equal(t, "conflict", blocked.Code)
	require.Len(t, blocked.Details, 1)
	require.ElementsMatch(t, drafts, blocked.Details[0].DraftIDs)
	require.ElementsMatch(t, batches, blocked.Details[0].BatchIDs)
}

func assertFiscalTransitionAudit(t *testing.T, f fixture, scope db.TxOptions, response *httptest.ResponseRecorder, entity, beforeStatus, reason string) {
	t.Helper()
	var event recordedAudit
	require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT action, entity_id, before, after FROM audit.audit_logs
			WHERE request_id = $1 AND entity_type = $2 AND actor_user_id = $3 AND actor_role = 'admin' AND NOT actor_is_platform`,
			response.Header().Get("X-Request-ID"), entity, uuid.MustParse(scope.UserID)).Scan(&event.Action, &event.EntityID, &event.Before, &event.After)
	}))
	after := decode[map[string]any](t, response)
	delete(after, "periods")
	require.Equal(t, after["id"], event.EntityID.String())
	require.Equal(t, beforeStatus, event.Before["status"])
	if reason == "" {
		require.Equal(t, entity+"_closed", event.Action)
		require.Nil(t, event.Before["closed_by"])
		require.Nil(t, event.Before["closed_at"])
	} else {
		require.Equal(t, entity+"_reopened", event.Action)
		require.Equal(t, scope.UserID, event.Before["closed_by"])
		require.NotNil(t, event.Before["closed_at"])
		after["reopen_reason"] = reason
	}
	require.Equal(t, after, event.After)
}
