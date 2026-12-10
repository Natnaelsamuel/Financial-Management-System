package accounting_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const batchesPath = "/api/v1/journal-batches"
const companySettingsPath = "/api/v1/company"

type batchResponse struct {
	ID           uuid.UUID  `json:"id"`
	CompanyID    uuid.UUID  `json:"company_id"`
	BatchNumber  string     `json:"batch_number"`
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	Status       string     `json:"status"`
	ControlTotal *string    `json:"control_total"`
	Version      int        `json:"version"`
	CreatedBy    uuid.UUID  `json:"created_by"`
	PostedBy     *uuid.UUID `json:"posted_by"`
	EntryCount   int        `json:"entry_count"`
	TotalDebit   string     `json:"total_debit"`
	TotalCredit  string     `json:"total_credit"`
	Entries      []struct {
		journalResponse
		ValidationIssues []struct {
			Code string `json:"code"`
		} `json:"validation_issues"`
	} `json:"entries"`
}

func TestJournalPostingModes(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "modes-admin@example.test")
	account := admin.create(t, accountPayload("CASH", "asset", nil, true))
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2034-01-01", "2034-01-31"), 201)
	settings := decode[map[string]any](t, admin.request(t, "GET", companySettingsPath, nil, 200))
	require.Equal(t, "realtime", settings["posting_mode"])
	require.Equal(t, false, settings["batch_requires_second_poster"])
	input := journalPayload("2034-01-01", "Real-time entry", journalLinePayload(account.ID, "1.05", "0", ""), journalLinePayload(account.ID, "0", "1.05", ""))
	delete(input, "save_as_draft")
	posted := decode[journalResponse](t, admin.request(t, "POST", journalPath, input, 201))
	require.Equal(t, "posted", posted.Status)
	require.NotNil(t, posted.EntryNumber)
	require.Equal(t, "JE-000001", *posted.EntryNumber)
	input["entry_date"] = "2034-02-01"
	admin.failure(t, "POST", journalPath, input, 400, "validation_failed")
	input["entry_date"] = "2034-01-01"
	kept := createBalancedDraft(t, admin, "2034-01-01", account.ID, account.ID)
	require.Equal(t, "draft", kept.Status)
	change := admin.request(t, "PATCH", companySettingsPath, map[string]any{"posting_mode": "batch", "batch_requires_second_poster": false}, 200)
	assertBatchSettingAudit(t, f, companyID, change)
	admin.failure(t, "POST", journalPostPath(kept.ID), nil, 409, "batch_mode_requires_batch")
	created := decode[journalResponse](t, admin.request(t, "POST", journalPath, input, 201))
	require.Equal(t, "draft", created.Status)
	require.Nil(t, created.BatchID)
	for i, source := range []string{"opening_balance", "reversal"} {
		draft := createBalancedDraft(t, admin, "2034-01-01", account.ID, account.ID)
		require.NoError(t, f.asJournalOwner(t, companyID, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `UPDATE accounting.journal_entries SET source_type = $1 WHERE id = $2`, source, draft.ID)
			return err
		}))
		result := decode[journalResponse](t, admin.request(t, "POST", journalPostPath(draft.ID), nil, 200))
		require.EqualValues(t, 2+i, *result.NumberSeq)
		require.Equal(t, source, result.SourceType)
	}
}

func TestJournalBatches(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "batch-admin@example.test")
	finance, financeID := f.user(t, "batch-finance@example.test")
	scope := db.TxOptions{CompanyID: companyID.String()}
	require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)
	other, otherCompanyID := f.admin(t, "batch-other@example.test")
	platform, platformID := f.user(t, "batch-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	admin.failure(t, "PATCH", companySettingsPath, map[string]string{"posting_mode": "unknown"}, 400, "validation_failed")
	finance.failure(t, "PATCH", companySettingsPath, map[string]string{"posting_mode": "batch"}, 403, "forbidden")
	admin.request(t, "PATCH", companySettingsPath, map[string]any{"posting_mode": "batch", "batch_requires_second_poster": true}, 200)
	other.request(t, "PATCH", companySettingsPath, map[string]string{"posting_mode": "batch"}, 200)
	account := admin.create(t, accountPayload("CASH", "asset", nil, true))
	otherAccount := other.create(t, accountPayload("CASH", "asset", nil, true))
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2034-01-01", "2034-01-31"), 201)
	created := admin.request(t, "POST", batchesPath, map[string]string{"name": "January receipts", "control_total": "10.10"}, 201)
	batch := decode[batchResponse](t, created)
	path := batchesPath + "/" + batch.ID.String()
	require.Equal(t, companyID, batch.CompanyID)
	require.Equal(t, "B-000001", batch.BatchNumber)
	require.Equal(t, "open", batch.Status)
	require.Equal(t, 1, batch.Version)
	foreign := decode[batchResponse](t, other.request(t, "POST", batchesPath, map[string]string{"name": "Foreign batch"}, 201))
	foreignDraft := createBalancedDraft(t, other, "2034-01-01", otherAccount.ID, otherAccount.ID)

	t.Run("roles and tenant isolation for every route", func(t *testing.T) {
		guest := newClient(t, f.router)
		for _, route := range []struct{ method, path string }{
			{"GET", batchesPath}, {"POST", batchesPath}, {"GET", path}, {"PATCH", path}, {"DELETE", path},
			{"POST", path + "/entries"}, {"DELETE", path + "/entries/" + foreignDraft.ID.String()}, {"POST", path + "/post"},
		} {
			guest.request(t, route.method, route.path, nil, 401)
			platform.failure(t, route.method, route.path, nil, 403, "forbidden")
			if route.method != "GET" {
				require.Equal(t, 403, finance.send(t.Context(), route.method, route.path, nil, false).Code)
			}
		}
		other.failure(t, "GET", path, nil, 404, "not_found")
		other.failure(t, "PATCH", path, map[string]any{"version": 1, "name": "No"}, 404, "not_found")
		other.failure(t, "DELETE", path, nil, 404, "not_found")
		other.failure(t, "POST", path+"/entries", batchEntries(foreignDraft.ID), 404, "not_found")
		other.failure(t, "DELETE", path+"/entries/"+foreignDraft.ID.String(), nil, 404, "not_found")
		other.failure(t, "POST", path+"/post", nil, 404, "not_found")
		admin.failure(t, "POST", path+"/entries", batchEntries(foreignDraft.ID), 404, "not_found")
		foreignInput := journalPayload("2034-01-01", "Wrong batch")
		foreignInput["batch_id"] = foreign.ID
		admin.failure(t, "POST", journalPath, foreignInput, 404, "not_found")

		var forced bool
		require.NoError(t, f.owner.QueryRow(t.Context(), `SELECT relrowsecurity AND relforcerowsecurity FROM pg_class
			WHERE oid = 'accounting.journal_batches'::regclass`).Scan(&forced))
		require.True(t, forced)
		for _, visibility := range []db.TxOptions{{}, {CompanyID: otherCompanyID.String()}} {
			require.NoError(t, f.pool.WithTx(t.Context(), visibility, func(tx pgx.Tx) error {
				var count int
				err := tx.QueryRow(t.Context(), `SELECT count(*) FROM accounting.journal_batches WHERE id = $1`, batch.ID).Scan(&count)
				require.Zero(t, count)
				return err
			}))
		}
		f.journalSQLFails(t, scope, "42501", `INSERT INTO accounting.journal_batches (company_id, name, batch_number, created_by)
			VALUES ($1, 'Wrong company', 'B-000099', $2)`, otherCompanyID, batch.CreatedBy)
		f.journalSQLFails(t, scope, "23503", `INSERT INTO accounting.journal_entries (company_id, entry_date, batch_id, created_by, updated_by)
			VALUES ($1, '2034-01-01', $2, $3, $3)`, companyID, foreign.ID, batch.CreatedBy)
	})

	t.Run("list, edit and validate input", func(t *testing.T) {
		page := decode[accounting.Page[batchResponse]](t, finance.request(t, "GET", batchesPath+"?status=open&q=RECEIPTS&page_size=1", nil, 200))
		require.Len(t, page.Items, 1)
		require.Equal(t, batch.ID, page.Items[0].ID)
		for _, query := range []string{"?status=draft", "?page=0", "?page_size=101"} {
			finance.failure(t, "GET", batchesPath+query, nil, 400, "validation_failed")
		}
		for _, body := range []map[string]any{{"name": " "}, {"name": "Invalid", "control_total": "-1.00"}, {"name": "Invalid", "control_total": 1}} {
			finance.failure(t, "POST", batchesPath, body, 400, "validation_failed")
		}
		finance.failure(t, "PATCH", path, map[string]string{"name": "No version"}, 400, "validation_failed")
		updated := decode[batchResponse](t, finance.request(t, "PATCH", path, map[string]any{"version": 1, "description": "Checked by finance"}, 200))
		require.Equal(t, 2, updated.Version)
		require.Equal(t, "Checked by finance", updated.Description)
		finance.failure(t, "PATCH", path, map[string]any{"version": 1, "name": "Old version"}, 409, "version_conflict")
		finance.failure(t, "POST", path+"/entries", batchEntries(), 400, "validation_failed")
		finance.failure(t, "POST", path+"/post", nil, 409, "conflict")
		admin.failure(t, "PATCH", companySettingsPath, map[string]string{"posting_mode": "realtime"}, 409, "open_batches_exist")
	})

	input := journalPayload("2034-01-01", "Assigned on create", journalLinePayload(account.ID, "10.10", "0", ""), journalLinePayload(account.ID, "0", "10.10", ""))
	delete(input, "save_as_draft")
	input["batch_id"] = batch.ID
	first := decode[journalResponse](t, finance.request(t, "POST", journalPath, input, 201))
	require.Equal(t, &batch.ID, first.BatchID)
	require.Equal(t, "draft", first.Status)
	edit := journalVersion(input, first.Version)
	edit["description"] = "Edited while assigned"
	first = decode[journalResponse](t, finance.request(t, "PUT", journalPath+"/"+first.ID.String(), edit, 200))
	require.Equal(t, &batch.ID, first.BatchID)
	require.Equal(t, 2, first.Version)
	require.Equal(t, "Edited while assigned", first.Description)
	second := createBalancedDraft(t, finance, "2034-01-01", account.ID, account.ID)
	assignment := finance.request(t, "POST", path+"/entries", batchEntries(second.ID), 204)
	event := f.journalAudit(t, companyID, assignment, financeID, "finance")
	require.Equal(t, "journal_entry_batch_changed", event.Action)
	require.Nil(t, event.Before["batch_id"])
	require.Equal(t, batch.ID.String(), event.After["batch_id"])
	finance.request(t, "POST", path+"/entries", batchEntries(second.ID), 204)
	finance.failure(t, "POST", journalPostPath(first.ID), nil, 409, "batch_mode_requires_batch")
	finance.failure(t, "DELETE", path, nil, 409, "conflict")
	otherOpen := decode[batchResponse](t, finance.request(t, "POST", batchesPath, map[string]string{"name": "Empty and removable", "control_total": "1.23"}, 201))
	otherPath := batchesPath + "/" + otherOpen.ID.String()
	cleared := decode[batchResponse](t, finance.request(t, "PATCH", otherPath, map[string]any{"version": otherOpen.Version, "control_total": nil}, 200))
	require.Nil(t, cleared.ControlTotal)
	finance.failure(t, "POST", otherPath+"/entries", batchEntries(first.ID), 409, "conflict")
	removed := createBalancedDraft(t, finance, "2034-01-01", account.ID, account.ID)
	finance.request(t, "POST", otherPath+"/entries", batchEntries(removed.ID), 204)
	finance.request(t, "DELETE", otherPath+"/entries/"+removed.ID.String(), nil, 204)
	finance.failure(t, "DELETE", otherPath+"/entries/"+removed.ID.String(), nil, 404, "not_found")
	finance.request(t, "POST", otherPath+"/entries", batchEntries(removed.ID), 204)
	finance.request(t, "DELETE", journalPath+"/"+removed.ID.String(), nil, 204)
	empty := decode[batchResponse](t, finance.request(t, "GET", otherPath, nil, 200))
	require.Zero(t, empty.EntryCount)
	require.Empty(t, empty.Entries)
	finance.request(t, "DELETE", otherPath, nil, 204)

	badBalance := decode[journalResponse](t, finance.request(t, "POST", journalPath, journalPayload("2034-01-01", "Unbalanced"), 201))
	badPeriod := createBalancedDraft(t, finance, "2034-02-01", account.ID, account.ID)
	finance.request(t, "POST", path+"/entries", batchEntries(badBalance.ID, badPeriod.ID), 204)
	preview := decode[batchResponse](t, finance.request(t, "GET", path, nil, 200))
	require.Equal(t, 4, preview.EntryCount)
	require.Equal(t, "30.30", preview.TotalDebit)
	require.Equal(t, "30.30", preview.TotalCredit)
	require.Equal(t, first.ID, preview.Entries[0].ID)
	require.Empty(t, preview.Entries[0].ValidationIssues)
	require.NotEmpty(t, preview.Entries[2].ValidationIssues)
	require.NotEmpty(t, preview.Entries[3].ValidationIssues)
	admin.failure(t, "POST", path+"/post", nil, 403, "same_user_cannot_post")
	invalid := finance.request(t, "POST", path+"/post", nil, 422).Body.String()
	require.Contains(t, invalid, `"code":"batch_validation_failed"`)
	require.Contains(t, invalid, badBalance.ID.String())
	require.Contains(t, invalid, badPeriod.ID.String())
	require.Equal(t, "draft", decode[journalResponse](t, finance.request(t, "GET", journalPath+"/"+first.ID.String(), nil, 200)).Status)
	for _, id := range []uuid.UUID{badBalance.ID, badPeriod.ID} {
		finance.request(t, "DELETE", path+"/entries/"+id.String(), nil, 204)
	}
	mismatch := finance.request(t, "POST", path+"/post", nil, 422).Body.String()
	for _, field := range []string{`"code":"control_total_mismatch"`, `"expected":"10.10"`, `"actual":"20.20"`, `"difference":"10.10"`} {
		require.Contains(t, mismatch, field)
	}
	finance.request(t, "PATCH", path, map[string]any{"version": 2, "control_total": "20.20"}, 200)

	t.Run("an audit failure rolls back all entries and numbers", func(t *testing.T) {
		_, err := f.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs ADD CONSTRAINT reject_batch_post CHECK (action <> 'journal_batch_posted') NOT VALID`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := f.owner.Exec(context.WithoutCancel(t.Context()), `ALTER TABLE audit.audit_logs DROP CONSTRAINT reject_batch_post`)
			require.NoError(t, err)
		})
		finance.failure(t, "POST", path+"/post", nil, 500, "internal_error")
		state := decode[batchResponse](t, finance.request(t, "GET", path, nil, 200))
		require.Equal(t, "open", state.Status)
		for _, entry := range state.Entries {
			require.Equal(t, "draft", entry.Status)
			require.Nil(t, entry.NumberSeq)
		}
	})

	postedResponse := finance.request(t, "POST", path+"/post", nil, 200)
	posted := decode[batchResponse](t, postedResponse)
	require.Equal(t, "posted", posted.Status)
	require.Equal(t, &financeID, posted.PostedBy)
	require.Equal(t, 2, posted.EntryCount)
	require.Equal(t, "JE-000001", *posted.Entries[0].EntryNumber)
	require.Equal(t, "JE-000002", *posted.Entries[1].EntryNumber)
	assertBatchAudit(t, f, scope, postedResponse, batch.ID)
	finance.failure(t, "POST", path+"/post", nil, 409, "conflict")
	finance.failure(t, "PATCH", path, map[string]any{"version": 3, "name": "Posted"}, 409, "conflict")
	finance.failure(t, "DELETE", path, nil, 409, "conflict")
	finance.failure(t, "POST", path+"/entries", batchEntries(badBalance.ID), 409, "conflict")
	finance.failure(t, "DELETE", path+"/entries/"+first.ID.String(), nil, 409, "conflict")
	finance.failure(t, "POST", journalPath, input, 409, "conflict")
	f.journalSQLFails(t, scope, "55000", `UPDATE accounting.journal_batches SET name = 'Changed' WHERE id = $1`, batch.ID)
	f.journalSQLFails(t, scope, "55000", `DELETE FROM accounting.journal_batches WHERE id = $1`, batch.ID)
	admin.request(t, "PATCH", companySettingsPath, map[string]string{"posting_mode": "realtime"}, 200)
}

func TestJournalBatchConcurrency(t *testing.T) {
	f := newFixture(t)
	admin, _ := f.admin(t, "batch-race@example.test")
	account := admin.create(t, accountPayload("CASH", "asset", nil, true))
	admin.request(t, "PATCH", companySettingsPath, map[string]string{"posting_mode": "batch"}, 200)
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2034-01-01", "2034-01-31"), 201)
	paths := make([]string, 0, 2)
	for range 2 {
		batch := decode[batchResponse](t, admin.request(t, "POST", batchesPath, map[string]string{"name": "Concurrent batch"}, 201))
		path := batchesPath + "/" + batch.ID.String()
		draft := createBalancedDraft(t, admin, "2034-01-01", account.ID, account.ID)
		admin.request(t, "POST", path+"/entries", batchEntries(draft.ID), 204)
		paths = append(paths, path+"/post")
	}
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 3)
	for _, path := range []string{paths[0], paths[0], paths[1]} {
		go func() {
			<-start
			results <- admin.send(t.Context(), "POST", path, nil, true)
		}()
	}
	close(start)
	var statuses []int
	var numbers []string
	for range 3 {
		response := <-results
		statuses = append(statuses, response.Code)
		if response.Code == 200 {
			posted := decode[batchResponse](t, response)
			numbers = append(numbers, *posted.Entries[0].EntryNumber)
		}
	}
	require.ElementsMatch(t, []int{200, 200, 409}, statuses)
	require.ElementsMatch(t, []string{"JE-000001", "JE-000002"}, numbers)
}

func batchEntries(ids ...uuid.UUID) map[string][]uuid.UUID {
	return map[string][]uuid.UUID{"entry_ids": ids}
}

func assertBatchSettingAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder) {
	t.Helper()
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		var before, after string
		err := tx.QueryRow(t.Context(), `SELECT before->>'posting_mode', after->>'posting_mode' FROM audit.audit_logs
			WHERE action = 'company_updated' AND request_id = $1`, response.Header().Get("X-Request-ID")).Scan(&before, &after)
		require.Equal(t, "realtime", before)
		require.Equal(t, "batch", after)
		return err
	}))
}

func assertBatchAudit(t *testing.T, f fixture, scope db.TxOptions, response *httptest.ResponseRecorder, id uuid.UUID) {
	t.Helper()
	require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		var audit map[string]any
		err := tx.QueryRow(t.Context(), `SELECT after FROM audit.audit_logs WHERE action = 'journal_batch_posted'
			AND request_id = $1 AND entity_id = $2`, response.Header().Get("X-Request-ID"), id).Scan(&audit)
		require.NoError(t, err)
		require.Equal(t, "20.20", audit["total_debit"])
		require.Equal(t, []any{"JE-000001", "JE-000002"}, audit["entry_numbers"])
		var count int
		err = tx.QueryRow(t.Context(), `SELECT count(*) FROM audit.audit_logs WHERE action = 'journal_entry_posted' AND request_id = $1`, response.Header().Get("X-Request-ID")).Scan(&count)
		require.Equal(t, 2, count)
		return err
	}))
}
