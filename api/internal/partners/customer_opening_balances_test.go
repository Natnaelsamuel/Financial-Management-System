package partners_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const (
	custOpeningImportPath = "/api/v1/customers/opening-balances/import"
	custOpeningCheckPath  = "/api/v1/customers/opening-balances/check"
)

type custOpeningPreviewRow struct {
	Line           int      `json:"line"`
	CustomerCode   string   `json:"customer_code"`
	ExternalNumber string   `json:"external_number"`
	InvoiceDate    string   `json:"invoice_date"`
	DueDate        string   `json:"due_date"`
	Amount         string   `json:"amount"`
	Errors         []string `json:"errors"`
}

type custOpeningPreviewResponse struct {
	OpeningDate string                  `json:"opening_date"`
	Total       string                  `json:"total"`
	CanImport   bool                    `json:"can_import"`
	Rows        []custOpeningPreviewRow `json:"rows"`
}

type custOpeningImportResponse struct {
	OpeningDate string            `json:"opening_date"`
	Count       int               `json:"count"`
	Total       string            `json:"total"`
	Invoices    []invoiceResponse `json:"invoices"`
}

type custOpeningCheckResponse struct {
	OpeningInvoicesTotal  string   `json:"opening_invoices_total"`
	OpeningBalanceAR      string   `json:"opening_balance_ar"`
	Difference            string   `json:"difference"`
	Matches               bool     `json:"matches"`
	HasPostedOpeningEntry bool     `json:"has_posted_opening_entry"`
	Warnings              []string `json:"warnings"`
}

func TestCustomerOpeningBalances(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "ob-cust-admin@example.test")
	other, _ := f.admin(t, "ob-cust-other@example.test")

	finance, financeID := f.user(t, "ob-cust-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "ob-cust-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	equity := createTestAccount(t, admin, "3100", "Opening Equity", "equity", true)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2046", "start_date": "2046-01-01", "end_date": "2046-12-31", "mode": "monthly",
	}, 201)

	c1 := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{
		"name": "Opening Buyer 1", "payment_terms_days": 30,
	}, 201))
	c2 := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{
		"name": "Opening Buyer 2",
	}, 201))

	t.Run("roles, dry run errors, import, check mismatch/match, and receipt allocation", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", custOpeningCheckPath, nil, 401)
		platform.failure(t, "GET", custOpeningCheckPath, nil, 403, "forbidden")
		finance.failure(t, "GET", custOpeningCheckPath, nil, 403, "forbidden")
		uploadCustomerOpening(t, finance, custOpeningImportPath+"?dry_run=true", "2046-01-01", "customer_code,external_number,invoice_date,due_date,amount\nC-000001,EXT-1,2045-12-15,2046-01-14,100.00\n", 403)

		// Dry run with row errors: unknown customer, date after opening_date, negative amount, duplicate external_number
		badCSV := "customer_code,external_number,invoice_date,due_date,amount\n" +
			"C-999999,EXT-1,2045-12-15,2046-01-14,100.00\n" +
			c1.Code + ",EXT-2,2046-01-05,2046-01-20,50.00\n" +
			c1.Code + ",EXT-3,2045-12-20,2046-01-10,-10.00\n" +
			c1.Code + ",EXT-4,2045-12-20,2046-01-10,100.00\n" +
			c1.Code + ",EXT-4,2045-12-21,2046-01-11,200.00\n"

		dryRes := uploadCustomerOpening(t, admin, custOpeningImportPath+"?dry_run=true", "2046-01-01", badCSV, 200)
		preview := decode[custOpeningPreviewResponse](t, dryRes)
		require.False(t, preview.CanImport)
		require.Len(t, preview.Rows, 5)
		require.NotEmpty(t, preview.Rows[0].Errors)
		require.NotEmpty(t, preview.Rows[1].Errors)
		require.NotEmpty(t, preview.Rows[2].Errors)
		require.Empty(t, preview.Rows[3].Errors)
		require.NotEmpty(t, preview.Rows[4].Errors)

		// Confirm with errors fails 400 and saves nothing
		uploadCustomerOpening(t, admin, custOpeningImportPath, "2046-01-01", badCSV, 400)
		listBefore := decode[invoicePage](t, admin.request(t, "GET", invoicesPath, nil, 200))
		require.Empty(t, listBefore.Items)

		// Valid dry run + import
		goodCSV := "\ufeffamount,due_date,invoice_date,external_number,customer_code\n" +
			"300.00,2046-01-14,2045-12-15,EXT-100," + c1.Code + "\n" +
			"200.00,,2045-12-20,EXT-200," + c2.Code + "\n"
		goodPreview := decode[custOpeningPreviewResponse](t, uploadCustomerOpening(t, admin, custOpeningImportPath+"?dry_run=true", "2046-01-01", goodCSV, 200))
		require.True(t, goodPreview.CanImport)
		require.Equal(t, "500.00", goodPreview.Total)

		impRes := uploadCustomerOpening(t, admin, custOpeningImportPath, "2046-01-01", goodCSV, 201)
		imported := decode[custOpeningImportResponse](t, impRes)
		require.Equal(t, 2, imported.Count)
		require.Equal(t, "500.00", imported.Total)
		require.True(t, imported.Invoices[0].IsOpening)
		require.Nil(t, imported.Invoices[0].JournalEntryID)
		require.Equal(t, "posted", imported.Invoices[0].Status)
		require.NotNil(t, imported.Invoices[0].ExternalNumber)
		require.Equal(t, "EXT-100", *imported.Invoices[0].ExternalNumber)
		assertOpeningImportAudit(t, f, companyID, impRes, imported.Invoices[0].ID)

		// Duplicate external_number against existing opening invoice is rejected
		uploadCustomerOpening(t, admin, custOpeningImportPath, "2046-01-01",
			"customer_code,external_number,invoice_date,due_date,amount\n"+c1.Code+",EXT-100,2045-12-15,,10.00\n", 400)

		// Opening invoices cannot be voided
		admin.failure(t, "POST", invoicesPath+"/"+imported.Invoices[0].ID.String()+"/void", map[string]any{
			"reason": "Cannot void opening", "void_date": "2046-01-05",
		}, 409, "conflict")

		// Check before GL opening balance entry -> mismatch warning (500.00 vs 0.00)
		chk1 := decode[custOpeningCheckResponse](t, admin.request(t, "GET", custOpeningCheckPath, nil, 200))
		require.False(t, chk1.Matches)
		require.False(t, chk1.HasPostedOpeningEntry)
		require.Equal(t, "500.00", chk1.OpeningInvoicesTotal)
		require.Equal(t, "0.00", chk1.OpeningBalanceAR)
		require.Equal(t, "500.00", chk1.Difference)
		require.NotEmpty(t, chk1.Warnings)

		// Import & post GL opening balance entry with AR = 500.00 -> check matches!
		glCSV := "account_code,debit,credit\n1200,500.00,0\n3100,0,500.00\n"
		obJE := decode[struct {
			ID uuid.UUID `json:"id"`
		}](t, uploadCustomerOpening(t, admin, "/api/v1/opening-balances/import", "2046-01-01", glCSV, 201))
		admin.request(t, "POST", "/api/v1/journal-entries/"+obJE.ID.String()+"/post", nil, 200)
		_ = equity

		chk2 := decode[custOpeningCheckResponse](t, admin.request(t, "GET", custOpeningCheckPath, nil, 200))
		require.True(t, chk2.Matches)
		require.True(t, chk2.HasPostedOpeningEntry)
		require.Equal(t, "0.00", chk2.Difference)
		require.Empty(t, chk2.Warnings)

		// Receipt can be allocated to an opening invoice
		rctDraft := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
			"customer_id": c1.ID, "receipt_date": "2046-01-10", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "300.00",
			"allocations": []map[string]any{{"invoice_id": imported.Invoices[0].ID, "amount": "300.00"}},
		}, 201))
		finance.request(t, "POST", receiptsPath+"/"+rctDraft.ID.String()+"/post", nil, 200)

		invAfter := decode[invoiceResponse](t, finance.request(t, "GET", invoicesPath+"/"+imported.Invoices[0].ID.String(), nil, 200))
		require.Equal(t, "paid", invAfter.PaymentStatus)
		require.Equal(t, "0.00", invAfter.BalanceDue)

		// Cross-tenant isolation: other company check sees 0.00
		otherCheck := decode[custOpeningCheckResponse](t, other.request(t, "GET", custOpeningCheckPath+"?company_id="+companyID.String(), nil, 200))
		require.Equal(t, "0.00", otherCheck.OpeningInvoicesTotal)
	})
}

func uploadCustomerOpening(t *testing.T, c *client, path, openingDate, csvContent string, want int) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("opening_date", openingDate))
	part, err := writer.CreateFormFile("file", "customer-opening.csv")
	require.NoError(t, err)
	_, err = io.WriteString(part, csvContent)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	res := c.sendBody(t.Context(), "POST", path, &body, writer.FormDataContentType())
	require.Equal(t, want, res.Code, res.Body.String())
	return res
}

func assertOpeningImportAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, entityID uuid.UUID) {
	t.Helper()
	var count int
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FROM audit.audit_logs
			WHERE company_id = $1 AND request_id = $2 AND action = 'customer_opening_invoice_imported' AND entity_type = 'sales_invoice' AND entity_id = $3
		`, companyID, response.Header().Get("X-Request-ID"), entityID).Scan(&count)
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
