package accounting_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const (
	openingBalancesPath = "/api/v1/opening-balances"
	openingImportPath   = openingBalancesPath + "/import"
	openingPreviewPath  = openingImportPath + "?dry_run=true"
	openingCSVHeader    = "account_code,debit,credit\n"
	balancedOpeningCSV  = openingCSVHeader + "CASH,100.50,\nEQUITY,,100.50\n"
)

type openingPreviewResponse struct {
	OpeningDate string `json:"opening_date"`
	Rows        []struct {
		Line        int                `json:"line"`
		AccountCode string             `json:"account_code"`
		Errors      []accounting.Error `json:"errors"`
	} `json:"rows"`
	TotalDebit  string   `json:"total_debit"`
	TotalCredit string   `json:"total_credit"`
	Difference  string   `json:"difference"`
	IsBalanced  bool     `json:"is_balanced"`
	CanImport   bool     `json:"can_import"`
	Warnings    []string `json:"warnings"`
}

type openingErrorDetail struct {
	Field       string             `json:"field"`
	Line        int                `json:"line"`
	AccountCode string             `json:"account_code"`
	Errors      []accounting.Error `json:"errors"`
}

func TestOpeningBalanceLifecycle(t *testing.T) {
	f := newFixture(t)
	admin, adminID := f.user(t, "opening-admin@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	const date = "2040-01-01"
	cash := admin.create(t, accountPayload("CASH", "asset", nil, true))
	equity := admin.create(t, accountPayload("EQUITY", "equity", nil, true))
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", date, "2040-02-29"), 201)
	admin.failure(t, "GET", openingBalancesPath, nil, 404, "not_found")

	// A preview accepts UTF-8 BOM, named columns in a different order, and blank or zero amounts.
	previewCSV := "\ufeff credit ,Account_Code,Debit\r\n,CASH,100.5\r\n100.50,EQUITY,0\r\n"
	previewResponse := uploadOpeningBalances(t, admin, openingPreviewPath, date, previewCSV, 200)
	preview := decode[openingPreviewResponse](t, previewResponse)
	require.Equal(t, date, preview.OpeningDate)
	require.True(t, preview.CanImport)
	require.True(t, preview.IsBalanced)
	require.Equal(t, "100.50", preview.TotalDebit)
	require.Equal(t, "100.50", preview.TotalCredit)
	require.Equal(t, "0.00", preview.Difference)
	require.Equal(t, []string{}, preview.Warnings)
	require.Len(t, preview.Rows, 2)
	require.Equal(t, "CASH", preview.Rows[0].AccountCode)
	require.Empty(t, preview.Rows[0].Errors)
	admin.failure(t, "GET", openingBalancesPath, nil, 404, "not_found")
	require.Empty(t, decode[accounting.Page[journalResponse]](t, admin.request(t, "GET", journalPath, nil, 200)).Items)
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		var count int
		err := tx.QueryRow(t.Context(), `SELECT count(*) FROM audit.audit_logs WHERE request_id = $1`, previewResponse.Header().Get("X-Request-ID")).Scan(&count)
		require.Zero(t, count)
		return err
	}))

	firstResponse := uploadOpeningBalances(t, admin, openingImportPath, date, balancedOpeningCSV, 201)
	first := decode[accounting.JournalEntryDetail](t, firstResponse)
	require.Equal(t, companyID, first.CompanyID)
	require.Equal(t, "opening_balance", first.SourceType)
	require.Equal(t, "draft", first.Status)
	require.Equal(t, date, first.EntryDate)
	require.Nil(t, first.EntryNumber)
	require.Nil(t, first.BatchID)
	require.Nil(t, first.FiscalPeriodID)
	require.True(t, first.IsBalanced)
	require.Len(t, first.Lines, 2)
	require.Equal(t, cash.ID, first.Lines[0].AccountID)
	require.Equal(t, "100.50", first.Lines[0].Debit)
	require.Equal(t, equity.ID, first.Lines[1].AccountID)
	require.Equal(t, "100.50", first.Lines[1].Credit)
	require.Equal(t, first, decode[accounting.JournalEntryDetail](t, admin.request(t, "GET", openingBalancesPath, nil, 200)))
	createdAudit := f.journalAudit(t, companyID, firstResponse, adminID, "admin")
	require.Equal(t, "journal_entry_created", createdAudit.Action)
	require.Equal(t, first.ID, createdAudit.EntityID)
	require.Nil(t, createdAudit.Before)
	require.Equal(t, "opening_balance", createdAudit.After["source_type"])
	require.Equal(t, "100.50", createdAudit.After["total_debit"])
	require.Len(t, createdAudit.After["lines"], 2)

	requireOpeningError(t, uploadOpeningBalances(t, admin, openingImportPath, date, balancedOpeningCSV, 409), "conflict")
	uploadOpeningBalances(t, admin, openingPreviewPath, date, balancedOpeningCSV, 200)
	deleted := admin.request(t, "DELETE", journalPath+"/"+first.ID.String(), nil, 204)
	deletedAudit := f.journalAudit(t, companyID, deleted, adminID, "admin")
	require.Equal(t, "journal_entry_deleted", deletedAudit.Action)
	require.Equal(t, createdAudit.After, deletedAudit.Before)
	admin.failure(t, "GET", openingBalancesPath, nil, 404, "not_found")

	unbalancedCSV := openingCSVHeader + "CASH,100.50,\nEQUITY,,99.25\n"
	unbalancedPreview := decode[openingPreviewResponse](t, uploadOpeningBalances(t, admin, openingPreviewPath, date, unbalancedCSV, 200))
	require.True(t, unbalancedPreview.CanImport)
	require.False(t, unbalancedPreview.IsBalanced)
	require.Equal(t, "1.25", unbalancedPreview.Difference)
	require.NotEmpty(t, unbalancedPreview.Warnings)
	unbalanced := decode[accounting.JournalEntryDetail](t, uploadOpeningBalances(t, admin, openingImportPath, date, unbalancedCSV, 201))
	require.Equal(t, "draft", unbalanced.Status)
	require.False(t, unbalanced.IsBalanced)
	require.Equal(t, "99.25", unbalanced.TotalCredit)
	admin.failure(t, "POST", journalPostPath(unbalanced.ID), nil, 400, "validation_failed")
	require.Equal(t, unbalanced, decode[accounting.JournalEntryDetail](t, admin.request(t, "GET", openingBalancesPath, nil, 200)))

	corrected := journalPayload(date, "Corrected opening balances",
		journalLinePayload(cash.ID, "100.50", "0", ""), journalLinePayload(equity.ID, "0", "100.50", ""))
	admin.request(t, "PUT", journalPath+"/"+unbalanced.ID.String(), journalVersion(corrected, int(unbalanced.Version)), 200)
	posted := decode[accounting.JournalEntryDetail](t, admin.request(t, "POST", journalPostPath(unbalanced.ID), nil, 200))
	require.Equal(t, "opening_balance", posted.SourceType)
	require.Equal(t, "posted", posted.Status)
	require.Equal(t, "JE-000001", *posted.EntryNumber)
	require.Equal(t, posted, decode[accounting.JournalEntryDetail](t, admin.request(t, "GET", openingBalancesPath, nil, 200)))
	requireOpeningError(t, uploadOpeningBalances(t, admin, openingImportPath, date, balancedOpeningCSV, 409), "conflict")

	admin.request(t, "PATCH", companySettingsPath, map[string]any{"posting_mode": "batch", "batch_requires_second_poster": true}, 200)
	const replacementDate = "2040-02-01"
	reversal := decode[accounting.JournalEntryDetail](t, admin.request(t, "POST", journalPath+"/"+posted.ID.String()+"/reverse", map[string]string{
		"reversal_date": replacementDate, "reason": "Replace opening balances",
	}, 201))
	require.Equal(t, &posted.ID, reversal.ReversesEntryID)
	admin.failure(t, "GET", openingBalancesPath, nil, 404, "not_found")
	replacement := decode[accounting.JournalEntryDetail](t, uploadOpeningBalances(t, admin, openingImportPath, replacementDate, balancedOpeningCSV, 201))
	require.Nil(t, replacement.BatchID)
	require.Equal(t, "draft", replacement.Status)
	final := decode[accounting.JournalEntryDetail](t, admin.request(t, "POST", journalPostPath(replacement.ID), nil, 200))
	require.Equal(t, "JE-000003", *final.EntryNumber)
	require.Equal(t, final, decode[accounting.JournalEntryDetail](t, admin.request(t, "GET", openingBalancesPath, nil, 200)))
	ledger := decode[ledgerResponse](t, admin.request(t, "GET", ledgerPath(cash.ID), nil, 200))
	require.Len(t, ledger.Items, 3)
	require.Equal(t, "100.50", ledger.ClosingBalance)
}

func TestOpeningBalanceValidationAndAccess(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "opening-validation@example.test")
	finance, financeID := f.user(t, "opening-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)
	platform, platformID := f.user(t, "opening-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))
	other, otherID := f.admin(t, "opening-other@example.test")
	guest := newClient(t, f.router)
	const date = "2041-01-01"
	guest.request(t, "GET", openingBalancesPath, nil, 401)
	uploadOpeningBalances(t, guest, openingImportPath, date, balancedOpeningCSV, 401)
	for _, client := range []*client{finance, platform} {
		client.failure(t, "GET", openingBalancesPath, nil, 403, "forbidden")
		for _, path := range []string{openingImportPath, openingPreviewPath} {
			requireOpeningError(t, uploadOpeningBalances(t, client, path, date, balancedOpeningCSV, 403), "forbidden")
		}
	}
	body, contentType := openingMultipart(t, date, balancedOpeningCSV)
	require.Equal(t, 403, admin.sendBody(t.Context(), "POST", openingImportPath, body, contentType, false).Code)

	admin.create(t, accountPayload("CASH", "asset", nil, true))
	admin.create(t, accountPayload("EQUITY", "equity", nil, true))
	admin.create(t, accountPayload("HEADER", "asset", nil, false))
	inactive := admin.create(t, accountPayload("INACTIVE", "asset", nil, true))
	admin.request(t, "POST", accountsPath+"/"+inactive.ID.String()+"/deactivate", nil, 200)
	other.create(t, accountPayload("FOREIGN", "asset", nil, true))
	other.create(t, accountPayload("EQUITY", "liability", nil, true))
	other.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", date, "2041-02-28"), 201)
	foreign := decode[accounting.JournalEntryDetail](t, uploadOpeningBalances(t, other, openingImportPath, date,
		openingCSVHeader+"FOREIGN,50,\nEQUITY,,50\n", 201))
	admin.failure(t, "GET", openingBalancesPath+"?company_id="+otherID.String(), nil, 404, "not_found")
	missing := requireOpeningError(t, uploadOpeningBalances(t, admin, openingImportPath, date, balancedOpeningCSV, 400), "validation_failed")
	require.Equal(t, "opening_date", missing[0].Field)

	year := decode[fiscalYearResponse](t, admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", date, "2041-02-28"), 201))
	admin.request(t, "POST", fiscalPeriodsPath+"/"+year.Periods[1].ID.String()+"/close", nil, 200)
	for _, path := range []string{openingImportPath, openingPreviewPath} {
		closed := requireOpeningError(t, uploadOpeningBalances(t, admin, path, "2041-02-28", balancedOpeningCSV, 409), "period_closed")
		require.Equal(t, "opening_date", closed[0].Field)
	}
	for _, invalidDate := range []string{"", "2041-02-30", "2041-03-01"} {
		details := requireOpeningError(t, uploadOpeningBalances(t, admin, openingImportPath, invalidDate, balancedOpeningCSV, 400), "validation_failed")
		require.Equal(t, "opening_date", details[0].Field)
	}
	admin.failure(t, "POST", openingImportPath, map[string]string{"opening_date": date, "csv": balancedOpeningCSV}, 400, "validation_failed")
	for _, query := range []string{"?dry_run=yes", "?dry_run=", "?dry_run=true&dry_run=false"} {
		requireOpeningError(t, uploadOpeningBalances(t, admin, openingImportPath+query, date, balancedOpeningCSV, 400), "validation_failed")
	}
	for _, invalidCSV := range []string{
		openingCSVHeader, "code,debit,credit\nCASH,3,\n", "account_code,debit,debit\nCASH,3,\n",
		openingCSVHeader + strings.Repeat("CASH,1,\n", 201), openingCSVHeader + "CASH,1,\xff\n",
	} {
		requireOpeningError(t, uploadOpeningBalances(t, admin, openingPreviewPath, date, invalidCSV, 400), "validation_failed")
	}

	mixedCSV := openingCSVHeader + "FOREIGN,10,\nHEADER,20,\nINACTIVE,,21\nCASH,10,20\nCASH,0.001,\nCASH,,0\nCASH,2.10,\nEQUITY,,1.10\nCASH,5\n"
	preview := decode[openingPreviewResponse](t, uploadOpeningBalances(t, admin, openingPreviewPath, date, mixedCSV, 200))
	require.False(t, preview.CanImport)
	require.False(t, preview.IsBalanced)
	require.Equal(t, "2.10", preview.TotalDebit)
	require.Equal(t, "1.10", preview.TotalCredit)
	require.Equal(t, "1.00", preview.Difference)
	require.NotEmpty(t, preview.Warnings)
	require.Len(t, preview.Rows, 9)
	for i, field := range []string{"account_code", "account_code", "account_code", "debit", "debit", "debit", "", "", "file"} {
		require.Equal(t, i+2, preview.Rows[i].Line)
		if field == "" {
			require.Empty(t, preview.Rows[i].Errors)
			continue
		}
		require.Len(t, preview.Rows[i].Errors, 1)
		require.Equal(t, field, preview.Rows[i].Errors[0].Field)
	}
	for i, message := range []string{"Unknown", "header", "inactive"} {
		require.Contains(t, preview.Rows[i].Errors[0].Message, message)
	}
	invalid := requireOpeningError(t, uploadOpeningBalances(t, admin, openingImportPath, date, mixedCSV, 400), "validation_failed")
	require.Len(t, invalid, 7)
	require.Equal(t, 2, invalid[0].Line)
	require.Equal(t, "FOREIGN", invalid[0].AccountCode)
	require.Equal(t, preview.Rows[0].Errors, invalid[0].Errors)
	admin.failure(t, "GET", openingBalancesPath, nil, 404, "not_found")

	largeCSV := openingCSVHeader + strings.Repeat("CASH,9999999999999999.98,\n", 10) + strings.Repeat("EQUITY,,9999999999999999.99\n", 10)
	large := decode[openingPreviewResponse](t, uploadOpeningBalances(t, admin, openingPreviewPath, date, largeCSV, 200))
	require.True(t, large.CanImport)
	require.Equal(t, "99999999999999999.80", large.TotalDebit)
	require.Equal(t, "99999999999999999.90", large.TotalCredit)
	require.Equal(t, "-0.10", large.Difference)

	local := decode[accounting.JournalEntryDetail](t, uploadOpeningBalances(t, admin, openingImportPath+"?dry_run=false", "2041-01-31", balancedOpeningCSV, 201))
	require.Equal(t, foreign, decode[accounting.JournalEntryDetail](t, other.request(t, "GET", openingBalancesPath+"?company_id="+companyID.String(), nil, 200)))
	require.Equal(t, local, decode[accounting.JournalEntryDetail](t, admin.request(t, "GET", openingBalancesPath+"?company_id="+otherID.String(), nil, 200)))
	finance.request(t, "POST", journalPostPath(local.ID), nil, 200)
}

func TestOpeningBalanceConcurrencyAndAuditRollback(t *testing.T) {
	f := newFixture(t)
	admin, adminID := f.user(t, "opening-concurrency@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	const date = "2042-01-01"
	admin.create(t, accountPayload("CASH", "asset", nil, true))
	admin.create(t, accountPayload("EQUITY", "equity", nil, true))
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", date, "2042-01-31"), 201)

	t.Run("audit failure rolls back the draft", func(t *testing.T) {
		_, err := f.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs ADD CONSTRAINT reject_opening_balance_audit
			CHECK (action <> 'journal_entry_created' OR after->>'source_type' <> 'opening_balance')`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := f.owner.Exec(context.WithoutCancel(t.Context()), `ALTER TABLE audit.audit_logs DROP CONSTRAINT reject_opening_balance_audit`)
			require.NoError(t, err)
		})
		requireOpeningError(t, uploadOpeningBalances(t, admin, openingImportPath, date, balancedOpeningCSV, 500), "internal_error")
		admin.failure(t, "GET", openingBalancesPath, nil, 404, "not_found")
		require.Empty(t, decode[accounting.Page[journalResponse]](t, admin.request(t, "GET", journalPath, nil, 200)).Items)
	})

	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		body, contentType := openingMultipart(t, date, balancedOpeningCSV)
		go func() {
			<-start
			responses <- admin.sendBody(t.Context(), "POST", openingImportPath, body, contentType, true)
		}()
	}
	close(start)
	first, second := <-responses, <-responses
	require.ElementsMatch(t, []int{201, 409}, []int{first.Code, second.Code}, first.Body.String()+second.Body.String())
	if first.Code == 409 {
		first, second = second, first
	}
	requireOpeningError(t, second, "conflict")
	winner := decode[accounting.JournalEntryDetail](t, first)
	require.Equal(t, winner, decode[accounting.JournalEntryDetail](t, admin.request(t, "GET", openingBalancesPath, nil, 200)))
	require.Equal(t, winner.ID, f.journalAudit(t, companyID, first, adminID, "admin").EntityID)
	entries := decode[accounting.Page[journalResponse]](t, admin.request(t, "GET", journalPath, nil, 200))
	require.Len(t, entries.Items, 1)

	scope := db.TxOptions{CompanyID: companyID.String(), UserID: adminID.String()}
	f.journalSQLFails(t, scope, "23505", `INSERT INTO accounting.journal_entries
		(company_id, entry_date, source_type, created_by, updated_by) VALUES ($1, '2042-01-02', 'opening_balance', $2, $2)`, companyID, adminID)
}

func TestManualOpeningBalance(t *testing.T) {
	f := newFixture(t)
	admin, adminID := f.user(t, "opening-manual-admin@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	finance, financeID := f.user(t, "opening-manual-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)
	platform, platformID := f.user(t, "opening-manual-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	ap := admin.create(t, accountPayload("2010", "liability", nil, true))
	equity := admin.create(t, accountPayload("3200", "equity", nil, true))
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)

	const date = "2043-01-01"
	year := decode[fiscalYearResponse](t, admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", date, "2043-02-28"), 201))
	admin.request(t, "POST", fiscalPeriodsPath+"/"+year.Periods[1].ID.String()+"/close", nil, 200)

	payload := map[string]any{
		"opening_date": date,
		"description":  "Manual AP opening",
		"lines": []map[string]any{
			{"account_id": equity.ID, "debit": "500.00", "credit": "0.00", "memo": "Opening"},
			{"account_id": ap.ID, "debit": "0.00", "credit": "500.00", "memo": "AP control"},
		},
	}

	// Auth & role checks
	newClient(t, f.router).request(t, "POST", openingBalancesPath, payload, 401)
	finance.failure(t, "POST", openingBalancesPath, payload, 403, "forbidden")
	platform.failure(t, "POST", openingBalancesPath, payload, 403, "forbidden")

	// Closed period rejected
	closedPayload := map[string]any{
		"opening_date": "2043-02-15",
		"lines":        payload["lines"],
	}
	admin.failure(t, "POST", openingBalancesPath, closedPayload, 409, "period_closed")

	// Create draft with AP control account allowed
	createdRes := admin.request(t, "POST", openingBalancesPath, payload, 201)
	created := decode[accounting.JournalEntryDetail](t, createdRes)
	require.Equal(t, "opening_balance", created.SourceType)
	require.Equal(t, "draft", created.Status)
	require.Equal(t, date, created.EntryDate)
	require.Equal(t, "Manual AP opening", created.Description)
	require.Equal(t, "500.00", created.TotalDebit)
	require.Equal(t, "500.00", created.TotalCredit)
	require.Len(t, created.Lines, 2)
	require.Equal(t, created.ID, f.journalAudit(t, companyID, createdRes, adminID, "admin").EntityID)

	// Duplicate opening balance rejected with 409 conflict
	admin.failure(t, "POST", openingBalancesPath, payload, 409, "conflict")

	// Posting succeeds and assigns entry number
	posted := decode[accounting.JournalEntryDetail](t, admin.request(t, "POST", journalPostPath(created.ID), nil, 200))
	require.Equal(t, "posted", posted.Status)
	require.NotNil(t, posted.EntryNumber)
}

func openingMultipart(t *testing.T, date, csv string) (*bytes.Buffer, string) {
	t.Helper()
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	file, err := writer.CreateFormFile("file", "opening-balances.csv")
	require.NoError(t, err)
	_, err = io.WriteString(file, csv)
	require.NoError(t, err)
	if date != "" {
		require.NoError(t, writer.WriteField("opening_date", date))
	}
	require.NoError(t, writer.Close())
	return body, writer.FormDataContentType()
}

func uploadOpeningBalances(t *testing.T, c *client, path, date, csv string, status int) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := openingMultipart(t, date, csv)
	response := c.sendBody(t.Context(), "POST", path, body, contentType, true)
	require.Equal(t, status, response.Code, response.Body.String())
	require.NotEmpty(t, response.Header().Get("X-Request-ID"))
	return response
}

func requireOpeningError(t *testing.T, response *httptest.ResponseRecorder, code string) []openingErrorDetail {
	t.Helper()
	payload := decode[struct {
		Error struct {
			Code    string               `json:"code"`
			Details []openingErrorDetail `json:"details"`
		} `json:"error"`
	}](t, response)
	require.Equal(t, code, payload.Error.Code)
	return payload.Error.Details
}
