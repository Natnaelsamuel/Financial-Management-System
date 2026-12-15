package partners_test

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ledongthuc/pdf"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

func extractPDFText(t *testing.T, data []byte) string {
	t.Helper()
	require.True(t, len(data) > 100 && bytes.HasPrefix(data, []byte("%PDF-")), "expected valid PDF bytes")
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	var out strings.Builder
	for i := 1; i <= reader.NumPage(); i++ {
		p := reader.Page(i)
		if p.V.IsNull() {
			continue
		}
		txt, err := p.GetPlainText(nil)
		require.NoError(t, err)
		out.WriteString(txt)
		out.WriteByte('\n')
	}
	return out.String()
}

func TestPartnerPDFs(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "pdf-admin@example.test")
	other, _ := f.admin(t, "pdf-other@example.test")

	finance, financeID := f.user(t, "pdf-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "pdf-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	sales := createTestAccount(t, admin, "4000", "Sales Revenue", "revenue", true)
	vat := createTestAccount(t, admin, "2200", "Output VAT", "liability", true)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)

	vatRate := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15%", "rate": "15.00", "kind": "vat", "applies_to": "sales", "account_id": vat.ID,
	}, 201))

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2048", "start_date": "2048-01-01", "end_date": "2048-12-31", "mode": "monthly",
	}, 201)

	cust := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{
		"name": "PDF Buyer PLC", "tin": "0099887766", "address": "Bole, Addis Ababa",
	}, 201))

	// Draft invoice -> DRAFT watermark
	invDraft := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
		"customer_id": cust.ID, "invoice_date": "2048-01-10", "due_date": "2048-02-09",
		"notes": "Thank you for your business",
		"lines": []map[string]any{
			{"description": "Consulting service", "quantity": "2", "unit_price": "100.00", "account_id": sales.ID, "tax_rate_id": vatRate.ID},
		},
	}, 201))

	draftPDFRes := finance.request(t, "GET", fmt.Sprintf("%s/%s/pdf", invoicesPath, invDraft.ID), nil, 200)
	require.Equal(t, "application/pdf", draftPDFRes.Header().Get("Content-Type"))
	require.Contains(t, draftPDFRes.Header().Get("Content-Disposition"), ".pdf")
	draftText := extractPDFText(t, draftPDFRes.Body.Bytes())
	require.Contains(t, draftText, "DRAFT")
	require.Contains(t, draftText, "230.00")
	require.Contains(t, draftText, "PDF Buyer PLC")

	// Post invoice -> INV-000001.pdf, no DRAFT/VOID watermark
	invPosted := decode[invoiceResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/post", invoicesPath, invDraft.ID), nil, 200))
	invPDFRes := finance.request(t, "GET", fmt.Sprintf("%s/%s/pdf", invoicesPath, invPosted.ID), nil, 200)
	require.Equal(t, "application/pdf", invPDFRes.Header().Get("Content-Type"))
	require.Equal(t, `attachment; filename="INV-000001.pdf"`, invPDFRes.Header().Get("Content-Disposition"))
	invText := extractPDFText(t, invPDFRes.Body.Bytes())
	require.Contains(t, invText, "INV-000001")
	require.Contains(t, invText, "230.00")
	require.Contains(t, invText, "VAT 15%")
	require.NotContains(t, invText, "DRAFT")
	require.NotContains(t, invText, "VOID")

	// Receipt -> RCT-000001.pdf
	rctDraft := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
		"customer_id": cust.ID, "receipt_date": "2048-01-12", "account_id": cash.ID,
		"payment_method": "cash", "amount_received": "100.00", "reference": "CASH-01",
		"allocations": []map[string]any{{"invoice_id": invPosted.ID, "amount": "100.00"}},
	}, 201))
	rctPosted := decode[receiptResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/post", receiptsPath, rctDraft.ID), nil, 200))
	rctPDFRes := admin.request(t, "GET", fmt.Sprintf("%s/%s/pdf", receiptsPath, rctPosted.ID), nil, 200)
	require.Equal(t, "application/pdf", rctPDFRes.Header().Get("Content-Type"))
	require.Equal(t, `attachment; filename="RCT-000001.pdf"`, rctPDFRes.Header().Get("Content-Disposition"))
	rctText := extractPDFText(t, rctPDFRes.Body.Bytes())
	require.Contains(t, rctText, "RCT-000001")
	require.Contains(t, rctText, "100.00")

	// Credit note -> CN-000001.pdf, then void -> VOID watermark
	cnDraft := decode[creditNoteResponse](t, finance.request(t, "POST", creditNotesPath, map[string]any{
		"customer_id": cust.ID, "original_invoice_id": invPosted.ID, "credit_note_date": "2048-01-15",
		"reason": "Partial return",
		"lines": []map[string]any{
			{"description": "Returned item", "quantity": "1", "unit_price": "50.00", "account_id": sales.ID, "tax_rate_id": vatRate.ID},
		},
	}, 201))
	cnPosted := decode[creditNoteResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/post", creditNotesPath, cnDraft.ID), nil, 200))
	cnPDFRes := finance.request(t, "GET", fmt.Sprintf("%s/%s/pdf", creditNotesPath, cnPosted.ID), nil, 200)
	require.Equal(t, `attachment; filename="CN-000001.pdf"`, cnPDFRes.Header().Get("Content-Disposition"))
	cnText := extractPDFText(t, cnPDFRes.Body.Bytes())
	require.Contains(t, cnText, "CN-000001")
	require.Contains(t, cnText, "57.50")

	admin.request(t, "POST", fmt.Sprintf("%s/%s/void", creditNotesPath, cnPosted.ID), map[string]any{
		"reason": "Voided CN", "void_date": "2048-01-16",
	}, 200)
	cnVoidPDF := extractPDFText(t, admin.request(t, "GET", fmt.Sprintf("%s/%s/pdf", creditNotesPath, cnPosted.ID), nil, 200).Body.Bytes())
	require.Contains(t, cnVoidPDF, "VOID")
	require.Contains(t, cnVoidPDF, "CN-000001")
	require.Contains(t, cnVoidPDF, "57.50")

	// Customer statement PDF
	stmtPDFRes := finance.request(t, "GET", fmt.Sprintf("/api/v1/customers/%s/statement/pdf?from=2048-01-01&to=2048-01-31", cust.ID), nil, 200)
	require.Equal(t, "application/pdf", stmtPDFRes.Header().Get("Content-Type"))
	require.Equal(t, fmt.Sprintf(`attachment; filename="statement-%s.pdf"`, cust.Code), stmtPDFRes.Header().Get("Content-Disposition"))
	stmtText := extractPDFText(t, stmtPDFRes.Body.Bytes())
	require.Contains(t, stmtText, cust.Code)
	require.Contains(t, stmtText, "INV-000001")
	require.Contains(t, stmtText, "130.00")

	// Roles, validation, and cross-tenant isolation
	guest := newClient(t, f.router)
	for _, p := range []string{
		fmt.Sprintf("%s/%s/pdf", invoicesPath, invPosted.ID),
		fmt.Sprintf("%s/%s/pdf", receiptsPath, rctPosted.ID),
		fmt.Sprintf("%s/%s/pdf", creditNotesPath, cnPosted.ID),
		fmt.Sprintf("/api/v1/customers/%s/statement/pdf", cust.ID),
	} {
		guest.request(t, "GET", p, nil, http.StatusUnauthorized)
		platform.failure(t, "GET", p, nil, http.StatusForbidden, "forbidden")
		other.failure(t, "GET", p, nil, http.StatusNotFound, "not_found")
	}
	admin.failure(t, "GET", fmt.Sprintf("/api/v1/customers/%s/statement/pdf?from=2048-02-01&to=2048-01-01", cust.ID), nil, 400, "validation_failed")
}
