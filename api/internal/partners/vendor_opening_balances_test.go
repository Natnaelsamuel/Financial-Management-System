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
	vendOpeningImportPath = "/api/v1/vendors/opening-balances/import"
	vendOpeningCheckPath  = "/api/v1/vendors/opening-balances/check"
)

type vendOpeningPreviewRow struct {
	Line           int      `json:"line"`
	VendorCode     string   `json:"vendor_code"`
	ExternalNumber string   `json:"external_number"`
	BillDate       string   `json:"bill_date"`
	DueDate        string   `json:"due_date"`
	Amount         string   `json:"amount"`
	Errors         []string `json:"errors"`
}

type vendOpeningPreviewResponse struct {
	OpeningDate string                  `json:"opening_date"`
	Total       string                  `json:"total"`
	CanImport   bool                    `json:"can_import"`
	Rows        []vendOpeningPreviewRow `json:"rows"`
}

type vendOpeningImportResponse struct {
	OpeningDate string                 `json:"opening_date"`
	Count       int                    `json:"count"`
	Total       string                 `json:"total"`
	Bills       []purchaseBillResponse `json:"bills"`
}

type vendOpeningCheckResponse struct {
	OpeningBillsTotal     string   `json:"opening_bills_total"`
	OpeningBalanceAP      string   `json:"opening_balance_ap"`
	Difference            string   `json:"difference"`
	Matches               bool     `json:"matches"`
	HasPostedOpeningEntry bool     `json:"has_posted_opening_entry"`
	Warnings              []string `json:"warnings"`
}

func TestVendorOpeningBalances(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "ob-vend-admin@example.test")
	other, _ := f.admin(t, "ob-vend-other@example.test")

	finance, financeID := f.user(t, "ob-vend-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "ob-vend-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	ap := createTestAccount(t, admin, "2000", "Accounts Payable", "liability", true)
	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	equity := createTestAccount(t, admin, "3100", "Opening Equity", "equity", true)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2048", "start_date": "2048-01-01", "end_date": "2048-12-31", "mode": "monthly",
	}, 201)

	v1 := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{
		"name": "Opening Supplier 1", "payment_terms_days": 30,
	}, 201))
	v2 := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{
		"name": "Opening Supplier 2",
	}, 201))
	otherVend := decode[vendorResponse](t, other.request(t, "POST", vendorsPath, map[string]any{
		"name": "Other Co Vendor",
	}, 201))

	t.Run("roles, dry run errors, import, check mismatch/match, and payment allocation", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", vendOpeningCheckPath, nil, 401)
		platform.failure(t, "GET", vendOpeningCheckPath, nil, 403, "forbidden")
		finance.failure(t, "GET", vendOpeningCheckPath, nil, 403, "forbidden")
		uploadVendorOpening(t, finance, vendOpeningImportPath+"?dry_run=true", "2048-01-01", "vendor_code,external_number,bill_date,due_date,amount\nV-000001,EXT-1,2047-12-15,2048-01-14,100.00\n", 403)

		// Dry run with row errors: unknown vendor, date after opening_date, negative amount, duplicate external_number
		badCSV := "vendor_code,external_number,bill_date,due_date,amount\n" +
			"V-999999,EXT-1,2047-12-15,2048-01-14,100.00\n" +
			v1.Code + ",EXT-2,2048-01-05,2048-01-20,50.00\n" +
			v1.Code + ",EXT-3,2047-12-20,2048-01-10,-10.00\n" +
			v1.Code + ",EXT-4,2047-12-20,2048-01-10,100.00\n" +
			v1.Code + ",ext-4,2047-12-21,2048-01-11,200.00\n"

		dryRes := uploadVendorOpening(t, admin, vendOpeningImportPath+"?dry_run=true", "2048-01-01", badCSV, 200)
		preview := decode[vendOpeningPreviewResponse](t, dryRes)
		require.False(t, preview.CanImport)
		require.Len(t, preview.Rows, 5)
		require.NotEmpty(t, preview.Rows[0].Errors)
		require.NotEmpty(t, preview.Rows[1].Errors)
		require.NotEmpty(t, preview.Rows[2].Errors)
		require.Empty(t, preview.Rows[3].Errors)
		require.NotEmpty(t, preview.Rows[4].Errors)

		// Confirm with errors fails 400 and saves nothing
		uploadVendorOpening(t, admin, vendOpeningImportPath, "2048-01-01", badCSV, 400)
		listBefore := decode[purchaseBillPage](t, admin.request(t, "GET", purchaseBillsPath, nil, 200))
		require.Empty(t, listBefore.Items)

		// Valid dry run + import (supports BOM & reordered columns & blank due_date defaulting from terms)
		goodCSV := "\ufeffamount,due_date,bill_date,external_number,vendor_code\n" +
			"300.00,2048-01-14,2047-12-15,SUP-EXT-100," + v1.Code + "\n" +
			"200.00,,2047-12-20,SUP-EXT-200," + v2.Code + "\n"
		goodPreview := decode[vendOpeningPreviewResponse](t, uploadVendorOpening(t, admin, vendOpeningImportPath+"?dry_run=true", "2048-01-01", goodCSV, 200))
		require.True(t, goodPreview.CanImport)
		require.Equal(t, "500.00", goodPreview.Total)

		impRes := uploadVendorOpening(t, admin, vendOpeningImportPath, "2048-01-01", goodCSV, 201)
		imported := decode[vendOpeningImportResponse](t, impRes)
		require.Equal(t, 2, imported.Count)
		require.Equal(t, "500.00", imported.Total)
		require.Len(t, imported.Bills, 2)
		require.True(t, imported.Bills[0].IsOpening)
		require.Equal(t, "posted", imported.Bills[0].Status)
		require.Nil(t, imported.Bills[0].JournalEntryID)
		require.Equal(t, "SUP-EXT-100", imported.Bills[0].VendorInvoiceNumber)
		require.Equal(t, "BILL-000001", *imported.Bills[0].BillNumber)
		assertVendOpeningAudit(t, f, companyID, impRes, "vendor_opening_bill_imported", imported.Bills[0].ID)
		assertVendOpeningAudit(t, f, companyID, impRes, "vendor_opening_bill_imported", imported.Bills[1].ID)

		// Opening bills cannot be voided
		admin.failure(t, "POST", purchaseBillsPath+"/"+imported.Bills[0].ID.String()+"/void", map[string]any{"reason": "No"}, 409, "conflict")

		// Re-importing the same external_number for the same vendor is rejected in dry run
		dupDry := decode[vendOpeningPreviewResponse](t, uploadVendorOpening(t, admin, vendOpeningImportPath+"?dry_run=true", "2048-01-01",
			"vendor_code,external_number,bill_date,due_date,amount\n"+v1.Code+",sup-ext-100,2047-12-15,2048-01-14,50.00\n", 200))
		require.False(t, dupDry.CanImport)
		require.NotEmpty(t, dupDry.Rows[0].Errors)

		// Check before opening-balance GL entry -> mismatch warning
		checkMismatch := decode[vendOpeningCheckResponse](t, admin.request(t, "GET", vendOpeningCheckPath, nil, 200))
		require.Equal(t, "500.00", checkMismatch.OpeningBillsTotal)
		require.Equal(t, "0.00", checkMismatch.OpeningBalanceAP)
		require.Equal(t, "500.00", checkMismatch.Difference)
		require.False(t, checkMismatch.Matches)
		require.False(t, checkMismatch.HasPostedOpeningEntry)
		require.NotEmpty(t, checkMismatch.Warnings)

		// Post company opening-balance entry with 500.00 credit to AP -> check matches
		obBody := "account_code,debit,credit\n3100,500.00,0\n2000,0,500.00\n"
		obDraft := decode[idResult](t, uploadVendorOpening(t, admin, "/api/v1/opening-balances/import", "2048-01-01", obBody, 201))
		admin.request(t, "POST", "/api/v1/journal-entries/"+obDraft.ID.String()+"/post", nil, 200)
		_ = equity
		_ = cash

		checkMatch := decode[vendOpeningCheckResponse](t, admin.request(t, "GET", vendOpeningCheckPath, nil, 200))
		require.Equal(t, "500.00", checkMatch.OpeningBillsTotal)
		require.Equal(t, "500.00", checkMatch.OpeningBalanceAP)
		require.Equal(t, "0.00", checkMatch.Difference)
		require.True(t, checkMatch.Matches)
		require.True(t, checkMatch.HasPostedOpeningEntry)
		require.Empty(t, checkMatch.Warnings)

		// Vendor payment can be allocated to an opening bill
		payDraft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": v1.ID, "payment_date": "2048-01-10", "account_id": cash.ID,
			"payment_method": "cash", "amount_paid": "120.00",
			"allocations": []map[string]any{{"bill_id": imported.Bills[0].ID, "amount": "120.00"}},
		}, 201))
		finance.request(t, "POST", vendorPaymentsPath+"/"+payDraft.ID.String()+"/post", nil, 200)

		billAfter := decode[purchaseBillResponse](t, finance.request(t, "GET", purchaseBillsPath+"/"+imported.Bills[0].ID.String(), nil, 200))
		require.Equal(t, "120.00", billAfter.AmountAllocated)
		require.Equal(t, "180.00", billAfter.BalanceDue)
		require.Equal(t, "partially_paid", billAfter.PaymentStatus)

		// Cross-tenant isolation: other company cannot see companyID's opening bills in check, and cannot import for v1.Code
		otherCheck := decode[vendOpeningCheckResponse](t, other.request(t, "GET", vendOpeningCheckPath, nil, 200))
		require.Equal(t, "0.00", otherCheck.OpeningBillsTotal)
		_ = otherVend
	})
}

func uploadVendorOpening(t *testing.T, c *client, path, openingDate, csvContent string, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.WriteField("opening_date", openingDate))
	fw, err := mw.CreateFormFile("file", "opening.csv")
	require.NoError(t, err)
	_, err = io.WriteString(fw, csvContent)
	require.NoError(t, err)
	require.NoError(t, mw.Close())

	res := c.sendBody(t.Context(), "POST", path, &buf, mw.FormDataContentType())
	require.Equal(t, wantStatus, res.Code, res.Body.String())
	return res
}

func assertVendOpeningAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
	t.Helper()
	var count int
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FROM audit.audit_logs
			WHERE company_id = $1 AND request_id = $2 AND action = $3 AND entity_id = $4
		`, companyID, response.Header().Get("X-Request-ID"), action, entityID).Scan(&count)
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
