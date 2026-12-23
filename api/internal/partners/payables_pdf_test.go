package partners_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

func TestPayablesPDFs(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "paypdf-admin@example.test")
	other, _ := f.admin(t, "paypdf-other@example.test")

	finance, financeID := f.user(t, "paypdf-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "paypdf-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	ap := createTestAccount(t, admin, "2000", "Accounts Payable", "liability", true)
	whtPayable := createTestAccount(t, admin, "2150", "Withholding Payable", "liability", true)
	inputVAT := createTestAccount(t, admin, "1350", "Input VAT", "asset", true)
	outputVAT := createTestAccount(t, admin, "2200", "Output VAT", "liability", true)
	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	exp := createTestAccount(t, admin, "5000", "Supplies Expense", "expense", true)

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)
	admin.request(t, "PUT", "/api/v1/account-mappings/withholding_payable", map[string]any{"account_id": whtPayable.ID}, 200)

	vatRate := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15%", "rate": "15.00", "kind": "vat", "applies_to": "both",
		"account_id": outputVAT.ID, "input_account_id": inputVAT.ID,
	}, 201))

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2048", "start_date": "2048-01-01", "end_date": "2048-12-31", "mode": "monthly",
	}, 201)

	vend := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{
		"name": "PDF Supplier PLC", "tin": "0011223344", "address": "Piassa, Addis Ababa",
	}, 201))

	// Post a bill (200.00 + 30.00 VAT = 230.00) to settle via payment voucher.
	billDraft := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
		"vendor_id": vend.ID, "vendor_invoice_number": "SUP-PDF-1", "bill_date": "2048-01-05", "due_date": "2048-02-04",
		"lines": []map[string]any{
			{"description": "Office supplies", "quantity": "2", "unit_price": "100.00", "account_id": exp.ID, "tax_rate_id": vatRate.ID},
		},
	}, 201))
	billPosted := decode[purchaseBillResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/post", purchaseBillsPath, billDraft.ID), nil, 200))
	require.Equal(t, "BILL-000001", *billPosted.BillNumber)

	// Draft vendor payment -> DRAFT watermark + signature lines + withholding amount.
	payDraft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
		"vendor_id": vend.ID, "payment_date": "2048-01-12", "account_id": cash.ID,
		"payment_method": "bank_transfer", "reference": "TRX-77",
		"amount_paid": "116.00", "withholding_amount": "4.00",
		"notes":       "Partial settlement",
		"allocations": []map[string]any{{"bill_id": billPosted.ID, "amount": "120.00"}},
	}, 201))

	draftPayRes := finance.request(t, "GET", fmt.Sprintf("%s/%s/pdf", vendorPaymentsPath, payDraft.ID), nil, 200)
	require.Equal(t, "application/pdf", draftPayRes.Header().Get("Content-Type"))
	require.Contains(t, draftPayRes.Header().Get("Content-Disposition"), ".pdf")
	draftPayText := extractPDFText(t, draftPayRes.Body.Bytes())
	require.Contains(t, draftPayText, "DRAFT")
	require.Contains(t, draftPayText, "PDF Supplier PLC")
	require.Contains(t, draftPayText, "116.00")
	require.Contains(t, draftPayText, "4.00")
	require.Contains(t, draftPayText, "120.00")
	require.Contains(t, draftPayText, "Prepared by")
	require.Contains(t, draftPayText, "Approved by")
	require.Contains(t, draftPayText, "Received by")

	// Post vendor payment -> PAY-000001.pdf, no DRAFT/VOID watermark, shows bill number and amounts.
	payPosted := decode[vendorPaymentResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/post", vendorPaymentsPath, payDraft.ID), nil, 200))
	payPDFRes := finance.request(t, "GET", fmt.Sprintf("%s/%s/pdf", vendorPaymentsPath, payPosted.ID), nil, 200)
	require.Equal(t, "application/pdf", payPDFRes.Header().Get("Content-Type"))
	require.Equal(t, `attachment; filename="PAY-000001.pdf"`, payPDFRes.Header().Get("Content-Disposition"))
	payText := extractPDFText(t, payPDFRes.Body.Bytes())
	require.Contains(t, payText, "PAY-000001")
	require.Contains(t, payText, "BILL-000001")
	require.Contains(t, payText, "TRX-77")
	require.Contains(t, payText, "116.00")
	require.Contains(t, payText, "4.00")
	require.Contains(t, payText, "120.00")
	require.Contains(t, payText, "Prepared by")
	require.Contains(t, payText, "Approved by")
	require.Contains(t, payText, "Received by")
	require.NotContains(t, payText, "DRAFT")
	require.NotContains(t, payText, "VOID")

	// Debit note -> DRAFT watermark, posted DN-000001.pdf, then void VOID watermark.
	dnDraft := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
		"vendor_id": vend.ID, "original_bill_id": billPosted.ID, "debit_note_date": "2048-01-15",
		"reason": "Damaged goods", "vendor_reference": "VREF-9",
		"lines": []map[string]any{
			{"description": "Returned supplies", "quantity": "1", "unit_price": "50.00", "account_id": exp.ID, "tax_rate_id": vatRate.ID},
		},
	}, 201))
	draftDNText := extractPDFText(t, finance.request(t, "GET", fmt.Sprintf("%s/%s/pdf", debitNotesPath, dnDraft.ID), nil, 200).Body.Bytes())
	require.Contains(t, draftDNText, "DRAFT")
	require.Contains(t, draftDNText, "57.50")

	dnPosted := decode[debitNoteResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/post", debitNotesPath, dnDraft.ID), nil, 200))
	dnPDFRes := finance.request(t, "GET", fmt.Sprintf("%s/%s/pdf", debitNotesPath, dnPosted.ID), nil, 200)
	require.Equal(t, `attachment; filename="DN-000001.pdf"`, dnPDFRes.Header().Get("Content-Disposition"))
	dnText := extractPDFText(t, dnPDFRes.Body.Bytes())
	require.Contains(t, dnText, "DN-000001")
	require.Contains(t, dnText, "57.50")
	require.Contains(t, dnText, "VAT 15%")
	require.Contains(t, dnText, "Damaged goods")
	require.NotContains(t, dnText, "DRAFT")
	require.NotContains(t, dnText, "VOID")

	admin.request(t, "POST", fmt.Sprintf("%s/%s/void", debitNotesPath, dnPosted.ID), map[string]any{
		"reason": "Voided DN", "void_date": "2048-01-16",
	}, 200)
	dnVoidText := extractPDFText(t, admin.request(t, "GET", fmt.Sprintf("%s/%s/pdf", debitNotesPath, dnPosted.ID), nil, 200).Body.Bytes())
	require.Contains(t, dnVoidText, "VOID")
	require.Contains(t, dnVoidText, "DN-000001")
	require.Contains(t, dnVoidText, "57.50")

	// Voided payment -> VOID watermark. (Must reverse allocation first.)
	payGot := decode[vendorPaymentResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", vendorPaymentsPath, payPosted.ID), nil, 200))
	require.Len(t, payGot.Allocations, 1)
	admin.request(t, "DELETE", fmt.Sprintf("/api/v1/payable-allocations/%s", payGot.Allocations[0].ID), nil, 200)
	admin.request(t, "POST", fmt.Sprintf("%s/%s/void", vendorPaymentsPath, payPosted.ID), map[string]any{
		"reason": "Voided payment", "void_date": "2048-01-17",
	}, 200)
	payVoidText := extractPDFText(t, admin.request(t, "GET", fmt.Sprintf("%s/%s/pdf", vendorPaymentsPath, payPosted.ID), nil, 200).Body.Bytes())
	require.Contains(t, payVoidText, "VOID")
	require.Contains(t, payVoidText, "PAY-000001")

	// Vendor statement PDF.
	stmtPDFRes := finance.request(t, "GET", fmt.Sprintf("/api/v1/vendors/%s/statement/pdf?from=2048-01-01&to=2048-01-31", vend.ID), nil, 200)
	require.Equal(t, "application/pdf", stmtPDFRes.Header().Get("Content-Type"))
	require.Equal(t, fmt.Sprintf(`attachment; filename="statement-%s.pdf"`, vend.Code), stmtPDFRes.Header().Get("Content-Disposition"))
	stmtText := extractPDFText(t, stmtPDFRes.Body.Bytes())
	require.Contains(t, stmtText, vend.Code)
	require.Contains(t, stmtText, "BILL-000001")
	require.Contains(t, stmtText, "PAY-000001")
	require.Contains(t, stmtText, "DN-000001")
	require.Contains(t, stmtText, "230.00")

	// Roles, validation, and cross-tenant isolation.
	guest := newClient(t, f.router)
	for _, p := range []string{
		fmt.Sprintf("%s/%s/pdf", vendorPaymentsPath, payPosted.ID),
		fmt.Sprintf("%s/%s/pdf", debitNotesPath, dnPosted.ID),
		fmt.Sprintf("/api/v1/vendors/%s/statement/pdf", vend.ID),
	} {
		guest.request(t, "GET", p, nil, http.StatusUnauthorized)
		platform.failure(t, "GET", p, nil, http.StatusForbidden, "forbidden")
		other.failure(t, "GET", p, nil, http.StatusNotFound, "not_found")
	}
	admin.failure(t, "GET", fmt.Sprintf("/api/v1/vendors/%s/statement/pdf?from=2048-02-01&to=2048-01-01", vend.ID), nil, 400, "validation_failed")
}
