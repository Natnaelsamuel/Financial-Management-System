package accounting_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

func TestJournalReversalAndCopy(t *testing.T) {
	f := newFixture(t)
	admin, adminID := f.user(t, "reversal-admin@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	finance, financeID := f.user(t, "reversal-finance@example.test")
	scope := db.TxOptions{CompanyID: companyID.String(), UserID: adminID.String()}
	require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)
	other, _ := f.admin(t, "reversal-other@example.test")
	platform, platformID := f.user(t, "reversal-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	cash := admin.create(t, accountPayload("CASH", "asset", nil, true))
	revenue := admin.create(t, accountPayload("REV", "revenue", nil, true))
	year := decode[fiscalYearResponse](t, admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2035-01-01", "2035-02-28"), 201))
	require.Len(t, year.Periods, 2)
	originalDraft := createBalancedDraft(t, admin, "2035-01-31", cash.ID, revenue.ID)
	original := decode[accounting.JournalEntryDetail](t, admin.request(t, "POST", journalPostPath(originalDraft.ID), nil, 200))
	originalPath := journalPath + "/" + original.ID.String()
	input := map[string]string{"reason": "Duplicate receipt", "reversal_date": "2035-02-01"}
	closeReversalTestPeriod(t, f, companyID, year.Periods[0].ID, adminID)
	admin.request(t, "PATCH", companySettingsPath, map[string]string{"posting_mode": "batch"}, 200)

	t.Run("roles, tenant scope, and input checks", func(t *testing.T) {
		guest := newClient(t, f.router)
		for _, suffix := range []string{"/reverse", "/copy"} {
			path := originalPath + suffix
			guest.request(t, "POST", path, input, 401)
			platform.failure(t, "POST", path, input, 403, "forbidden")
			other.failure(t, "POST", path, input, 404, "not_found")
			admin.failure(t, "POST", journalPath+"/bad-id"+suffix, input, 400, "validation_failed")
			require.Equal(t, 403, admin.send(t.Context(), "POST", path, nil, false).Code)
		}
		finance.failure(t, "POST", originalPath+"/reverse", input, 403, "forbidden")
		for _, invalid := range []map[string]string{
			{"reversal_date": "2035-02-01"},
			{"reason": "   ", "reversal_date": "2035-02-01"},
			{"reason": "Invalid\x00text"},
			{"reason": "Bad date", "reversal_date": "2035-02-30"},
			{"reason": "Missing period", "reversal_date": "2035-03-01"},
		} {
			admin.failure(t, "POST", originalPath+"/reverse", invalid, 400, "validation_failed")
		}
		admin.failure(t, "POST", originalPath+"/reverse", map[string]string{"reason": "Closed period", "reversal_date": "2035-01-31"}, 409, "period_closed")
		draft := createBalancedDraft(t, admin, "2035-02-01", cash.ID, revenue.ID)
		admin.failure(t, "POST", journalPath+"/"+draft.ID.String()+"/reverse", input, 409, "conflict")
	})

	reversalResponse := admin.request(t, "POST", originalPath+"/reverse", input, 201)
	reversal := decode[accounting.JournalEntryDetail](t, reversalResponse)
	require.Equal(t, "posted", reversal.Status)
	require.Equal(t, "reversal", reversal.SourceType)
	require.Equal(t, &original.ID, reversal.ReversesEntryID)
	require.Nil(t, reversal.ReversedByEntryID)
	require.Nil(t, reversal.BatchID)
	require.Equal(t, &year.Periods[1].ID, reversal.FiscalPeriodID)
	require.Equal(t, &adminID, reversal.PostedBy)
	require.Equal(t, "2035-02-01", reversal.EntryDate)
	require.NotNil(t, reversal.EntryNumber)
	require.Equal(t, "JE-000002", *reversal.EntryNumber)
	require.Contains(t, reversal.Description, *original.EntryNumber)
	require.Contains(t, reversal.Description, input["reason"])
	require.Len(t, reversal.Lines, len(original.Lines))
	for i, line := range original.Lines {
		counter := reversal.Lines[i]
		require.NotEqual(t, line.ID, counter.ID)
		require.Equal(t, line.AccountID, counter.AccountID)
		require.Equal(t, line.Debit, counter.Credit)
		require.Equal(t, line.Credit, counter.Debit)
		require.Equal(t, line.Memo, counter.Memo)
	}
	linked := decode[accounting.JournalEntryDetail](t, admin.request(t, "GET", originalPath, nil, 200))
	original.ReversedByEntryID = &reversal.ID
	require.Equal(t, original, linked)

	require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		var accounts, nonzero int
		err := tx.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE net <> 0) FROM (
			SELECT l.account_id, sum(l.debit - l.credit) AS net FROM accounting.journal_lines l
			JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
			WHERE e.status = 'posted' GROUP BY l.account_id
		) balances`).Scan(&accounts, &nonzero)
		require.Equal(t, 2, accounts)
		require.Zero(t, nonzero)
		return err
	}))
	assertJournalReversalAudit(t, f, scope, reversalResponse, original.ID, reversal.ID, input["reason"])
	admin.failure(t, "POST", originalPath+"/reverse", input, 409, "conflict")
	admin.failure(t, "POST", journalPath+"/"+reversal.ID.String()+"/reverse", input, 409, "conflict")

	t.Run("copy creates an independent draft from any entry status", func(t *testing.T) {
		batch := decode[batchResponse](t, admin.request(t, "POST", batchesPath, map[string]string{"name": "Drafts to copy"}, 201))
		batchPath := batchesPath + "/" + batch.ID.String()
		draftInput := journalPayload("2035-02-01", "Partial draft", journalLinePayload(cash.ID, "12.34", "0", "Memo to copy"))
		draftInput["batch_id"] = batch.ID
		draft := decode[accounting.JournalEntryDetail](t, admin.request(t, "POST", journalPath, draftInput, 201))
		for _, source := range []accounting.JournalEntryDetail{linked, reversal, draft} {
			beforeCopy := time.Now().UTC().Format(time.DateOnly)
			created := finance.request(t, "POST", journalPath+"/"+source.ID.String()+"/copy", nil, 201)
			copied := decode[accounting.JournalEntryDetail](t, created)
			require.NotEqual(t, source.ID, copied.ID)
			require.Equal(t, "draft", copied.Status)
			require.EqualValues(t, 1, copied.Version)
			require.Equal(t, financeID, copied.CreatedBy)
			require.Contains(t, []string{beforeCopy, time.Now().UTC().Format(time.DateOnly)}, copied.EntryDate)
			require.Equal(t, source.Description, copied.Description)
			require.Equal(t, "manual", copied.SourceType)
			require.Nil(t, copied.SourceID)
			require.Nil(t, copied.BatchID)
			require.Nil(t, copied.EntryNumber)
			require.Nil(t, copied.NumberSeq)
			require.Nil(t, copied.FiscalPeriodID)
			require.Nil(t, copied.PostedBy)
			require.Nil(t, copied.ReversesEntryID)
			require.Nil(t, copied.ReversedByEntryID)
			require.Equal(t, source.IsBalanced, copied.IsBalanced)
			require.Equal(t, source.TotalDebit, copied.TotalDebit)
			require.Equal(t, source.TotalCredit, copied.TotalCredit)
			require.Len(t, copied.Lines, len(source.Lines))
			for i, line := range source.Lines {
				newLine := copied.Lines[i]
				require.NotEqual(t, line.ID, newLine.ID)
				require.Equal(t, copied.ID, newLine.EntryID)
				require.Equal(t, line.AccountID, newLine.AccountID)
				require.Equal(t, line.Debit, newLine.Debit)
				require.Equal(t, line.Credit, newLine.Credit)
				require.Equal(t, line.Memo, newLine.Memo)
			}
			audit := f.journalAudit(t, companyID, created, financeID, "finance")
			require.Equal(t, "journal_entry_created", audit.Action)
			require.Equal(t, copied.ID, audit.EntityID)
			require.Nil(t, audit.Before)
			require.Equal(t, decode[map[string]any](t, created), audit.After)
		}
		require.Equal(t, 1, decode[batchResponse](t, admin.request(t, "GET", batchPath, nil, 200)).EntryCount)
		admin.request(t, "DELETE", batchPath+"/entries/"+draft.ID.String(), nil, 204)
		admin.request(t, "DELETE", batchPath, nil, 204)
	})

	admin.request(t, "PATCH", companySettingsPath, map[string]string{"posting_mode": "realtime"}, 200)
	secondDraft := createBalancedDraft(t, admin, "2035-02-01", cash.ID, revenue.ID)
	second := decode[accounting.JournalEntryDetail](t, admin.request(t, "POST", journalPostPath(secondDraft.ID), nil, 200))
	secondPath := journalPath + "/" + second.ID.String()
	require.Equal(t, "JE-000003", *second.EntryNumber)

	t.Run("audit failure rolls back the reversal, link, and number", func(t *testing.T) {
		_, err := f.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs ADD CONSTRAINT reject_reversal_audit
			CHECK (action <> 'journal_entry_reversed') NOT VALID`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := f.owner.Exec(context.WithoutCancel(t.Context()), `ALTER TABLE audit.audit_logs DROP CONSTRAINT reject_reversal_audit`)
			require.NoError(t, err)
		})
		admin.failure(t, "POST", secondPath+"/reverse", input, 500, "internal_error")
		require.Equal(t, second, decode[accounting.JournalEntryDetail](t, admin.request(t, "GET", secondPath, nil, 200)))
		require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
			var count int
			err := tx.QueryRow(t.Context(), `SELECT count(*) FROM accounting.journal_entries WHERE reverses_entry_id = $1`, second.ID).Scan(&count)
			require.Zero(t, count)
			return err
		}))
	})

	t.Run("concurrent reversals succeed exactly once", func(t *testing.T) {
		start := make(chan struct{})
		results := make(chan *httptest.ResponseRecorder, 2)
		body, err := json.Marshal(input)
		require.NoError(t, err)
		for range 2 {
			go func() {
				<-start
				results <- admin.send(t.Context(), "POST", secondPath+"/reverse", body, true)
			}()
		}
		close(start)
		a, b := <-results, <-results
		require.ElementsMatch(t, []int{201, 409}, []int{a.Code, b.Code}, "%s %s", a.Body.String(), b.Body.String())
		if a.Code != 201 {
			a = b
		}
		posted := decode[accounting.JournalEntryDetail](t, a)
		require.Equal(t, "JE-000004", *posted.EntryNumber)
	})
}

func TestJournalReversalDefaultDate(t *testing.T) {
	f := newFixture(t)
	admin, adminID := f.user(t, "default-reversal@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	account := admin.create(t, accountPayload("CASH", "asset", nil, true))
	today := time.Now().UTC()
	start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	year := decode[fiscalYearResponse](t, admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly",
		start.AddDate(0, -1, 0).Format(time.DateOnly), start.AddDate(0, 2, -1).Format(time.DateOnly)), 201))
	draft := createBalancedDraft(t, admin, year.Periods[0].StartDate, account.ID, account.ID)
	admin.request(t, "POST", journalPostPath(draft.ID), nil, 200)
	before := time.Now().UTC().Format(time.DateOnly)
	input := map[string]string{"reason": "Use today's date"}
	reversed := decode[accounting.JournalEntryDetail](t, admin.request(t, "POST", journalPath+"/"+draft.ID.String()+"/reverse", input, 201))
	require.Contains(t, []string{before, time.Now().UTC().Format(time.DateOnly)}, reversed.EntryDate)

	second := createBalancedDraft(t, admin, year.Periods[0].StartDate, account.ID, account.ID)
	admin.request(t, "POST", journalPostPath(second.ID), nil, 200)
	for _, period := range year.Periods[1:] {
		closeReversalTestPeriod(t, f, companyID, period.ID, adminID)
	}
	admin.failure(t, "POST", journalPath+"/"+second.ID.String()+"/reverse", input, 409, "period_closed")
}

func closeReversalTestPeriod(t *testing.T, f fixture, companyID, periodID, adminID uuid.UUID) {
	t.Helper()
	require.NoError(t, f.asJournalOwner(t, companyID, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE accounting.fiscal_periods SET status = 'closed', closed_by = $1, closed_at = now() WHERE id = $2`, adminID, periodID)
		return err
	}))
}

func assertJournalReversalAudit(t *testing.T, f fixture, scope db.TxOptions, response *httptest.ResponseRecorder, originalID, reversalID uuid.UUID, reason string) {
	t.Helper()
	require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		requestID := response.Header().Get("X-Request-ID")
		var before, after map[string]any
		err := tx.QueryRow(t.Context(), `SELECT before, after FROM audit.audit_logs WHERE action = 'journal_entry_reversed'
			AND entity_id = $1 AND request_id = $2 AND actor_user_id = $3::text::uuid AND actor_role = 'admin'`, originalID, requestID, scope.UserID).Scan(&before, &after)
		require.NoError(t, err)
		require.Nil(t, before["reversed_by_entry_id"])
		require.Equal(t, reversalID.String(), after["reversed_by_entry_id"])
		require.Equal(t, reason, after["reversal_reason"])
		var actions []string
		err = tx.QueryRow(t.Context(), `SELECT array_agg(action ORDER BY action) FROM audit.audit_logs
			WHERE entity_id = $1 AND request_id = $2`, reversalID, requestID).Scan(&actions)
		require.Equal(t, []string{"journal_entry_created", "journal_entry_posted"}, actions)
		return err
	}))
}
