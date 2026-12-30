package banking_test

import (
	"bytes"
	"fmt"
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

func TestBankingPDFs(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "bpdf-admin@example.test")
	other, _ := f.admin(t, "bpdf-other@example.test")

	finance, financeID := f.user(t, "bpdf-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2026", "start_date": "2026-01-01", "end_date": "2026-12-31", "mode": "monthly",
	}, 201)

	createAcct := func(code, name, acctType, subtype string) uuid.UUID {
		body := map[string]any{"code": code, "name": name, "type": acctType, "is_postable": true}
		if subtype != "" {
			body["subtype"] = subtype
		}
		return decode[idResult](t, admin.request(t, "POST", "/api/v1/accounts", body, 201)).ID
	}
	bankGL := createAcct("1020", "CBE Checking", "asset", "bank")
	equityGL := createAcct("3010", "Owner Equity", "equity", "")
	revGL := createAcct("4010", "Service Revenue", "revenue", "")

	cbe := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "CBE Main", "kind": "bank", "account_id": bankGL,
	}, 201)).ID

	// Opening funding 1000.00 on 2026-01-31
	admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
		"entry_date":  "2026-01-31",
		"description": "Opening funding",
		"lines": []map[string]any{
			{"account_id": bankGL, "debit": "1000.00"},
			{"account_id": equityGL, "credit": "1000.00"},
		},
	}, 201)
	admin.request(t, "PUT", bankAccountsPath+"/"+cbe.String()+"/reconciliation-setup", map[string]any{
		"start_date": "2026-01-31", "start_balance": "1000.00",
	}, 200)
	admin.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliation-setup/activate", nil, 200)

	// Draft bank transaction voucher (has DRAFT watermark)
	draftTxn := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
		"kind": "deposit", "bank_account_id": cbe, "counter_account_id": revGL,
		"txn_date": "2026-02-05", "amount": "250.00", "reference": "REF-VCH-1", "description": "Draft deposit",
	}, 201))
	draftRes := finance.request(t, "GET", bankTxnsPath+"/"+draftTxn.ID.String()+"/pdf", nil, 200)
	require.Equal(t, "application/pdf", draftRes.Header().Get("Content-Type"))
	require.Contains(t, draftRes.Header().Get("Content-Disposition"), ".pdf")
	draftText := extractPDFText(t, draftRes.Body.Bytes())
	require.Contains(t, draftText, "DRAFT")
	require.Contains(t, draftText, "250.00")
	require.Contains(t, draftText, "REF-VCH-1")

	// Posted bank transaction voucher (no DRAFT/VOID watermark)
	postedTxn := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+draftTxn.ID.String()+"/post", nil, 200))
	postedRes := finance.request(t, "GET", bankTxnsPath+"/"+postedTxn.ID.String()+"/pdf", nil, 200)
	require.Equal(t, "application/pdf", postedRes.Header().Get("Content-Type"))
	require.Contains(t, postedRes.Header().Get("Content-Disposition"), *postedTxn.Number+".pdf")
	postedText := extractPDFText(t, postedRes.Body.Bytes())
	require.Contains(t, postedText, *postedTxn.Number)
	require.Contains(t, postedText, "250.00")
	require.Contains(t, postedText, "Prepared by")
	require.NotContains(t, postedText, "VOID")

	// Find journal line ID for reconciliation
	var depLineID uuid.UUID
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT id FROM accounting.journal_lines
			WHERE company_id = $1 AND entry_id = $2 AND account_id = $3`,
			companyID, *postedTxn.JournalEntryID, bankGL,
		).Scan(&depLineID)
	}))

	// Reconciliation PDF (draft watermark, then completed with REC-000001 and proof 0.00)
	rec := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-02-28", "statement_ending_balance": "1250.00",
	}, 201))
	recDraftRes := finance.request(t, "GET", "/api/v1/reconciliations/"+rec.ID.String()+"/pdf", nil, 200)
	require.Equal(t, "application/pdf", recDraftRes.Header().Get("Content-Type"))
	recDraftText := extractPDFText(t, recDraftRes.Body.Bytes())
	require.Contains(t, recDraftText, "DRAFT")

	finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/items", map[string]any{
		"tick": []map[string]any{{"type": "journal_line", "id": depLineID}},
	}, 200)
	rec = decode[recDetail](t, finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/complete", nil, 200))
	recRes := finance.request(t, "GET", "/api/v1/reconciliations/"+rec.ID.String()+"/pdf", nil, 200)
	require.Equal(t, "application/pdf", recRes.Header().Get("Content-Type"))
	require.Contains(t, recRes.Header().Get("Content-Disposition"), *rec.ReconciliationNumber+".pdf")
	recText := extractPDFText(t, recRes.Body.Bytes())
	require.Contains(t, recText, *rec.ReconciliationNumber)
	require.Contains(t, recText, "1250.00")
	require.Contains(t, recText, "0.00")
	require.Contains(t, recText, "Prepared by")
	require.Contains(t, recText, "Reviewed by")

	// Bank account register PDF
	regRes := finance.request(t, "GET", bankAccountsPath+"/"+cbe.String()+"/register/pdf?from=2026-02-01&to=2026-02-28", nil, 200)
	require.Equal(t, "application/pdf", regRes.Header().Get("Content-Type"))
	require.Contains(t, regRes.Header().Get("Content-Disposition"), "register-")
	regText := extractPDFText(t, regRes.Body.Bytes())
	require.Contains(t, regText, "CBE Main")
	require.Contains(t, regText, "1000.00")
	require.Contains(t, regText, "1250.00")
	require.Contains(t, regText, "250.00")

	// Undo reconciliation -> UNDONE watermark
	admin.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/undo", map[string]any{"reason": "Test void"}, 200)
	undoneRes := finance.request(t, "GET", "/api/v1/reconciliations/"+rec.ID.String()+"/pdf", nil, 200)
	require.True(t, strings.HasPrefix(undoneRes.Header().Get("Content-Disposition"), "attachment; filename="))
	require.Contains(t, extractPDFText(t, undoneRes.Body.Bytes()), "UNDONE")

	// Voided bank transaction voucher carries VOID watermark
	admin.request(t, "POST", bankTxnsPath+"/"+postedTxn.ID.String()+"/void", map[string]any{"reason": "Void test", "void_date": "2026-02-10"}, 200)
	voidRes := finance.request(t, "GET", bankTxnsPath+"/"+postedTxn.ID.String()+"/pdf", nil, 200)
	require.True(t, strings.HasPrefix(voidRes.Header().Get("Content-Disposition"), "attachment; filename="))
	voidText := extractPDFText(t, voidRes.Body.Bytes())
	require.Contains(t, voidText, "VOID")

	// Transfer voucher shows both bank accounts
	bankGL2 := createAcct("1021", "Awash Checking", "asset", "bank")
	awash := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "Awash Reserve", "kind": "bank", "account_id": bankGL2,
	}, 201)).ID
	trf := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
		"kind": "transfer", "bank_account_id": cbe, "to_bank_account_id": awash,
		"txn_date": "2026-02-12", "amount": "50.00", "description": "Internal transfer",
	}, 201))
	trfRes := finance.request(t, "GET", bankTxnsPath+"/"+trf.ID.String()+"/pdf", nil, 200)
	trfText := extractPDFText(t, trfRes.Body.Bytes())
	require.Contains(t, trfText, "CBE Main")
	require.Contains(t, trfText, "Awash Reserve")
	require.Contains(t, trfText, "50.00")

	// Register PDF with > 100 rows must not truncate silently
	lines105 := make([]map[string]any, 0, 106)
	for i := 1; i <= 105; i++ {
		lines105 = append(lines105, map[string]any{
			"account_id": bankGL2, "debit": "1.00", "memo": fmt.Sprintf("RegLine %03d", i),
		})
	}
	lines105 = append(lines105, map[string]any{"account_id": revGL, "credit": "105.00"})
	admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
		"entry_date":  "2026-03-01",
		"description": "Register 105 lines",
		"lines":       lines105,
	}, 201)
	manyRes := finance.request(t, "GET", bankAccountsPath+"/"+awash.String()+"/register/pdf?from=2026-03-01&to=2026-03-31", nil, 200)
	require.True(t, strings.HasPrefix(manyRes.Header().Get("Content-Disposition"), "attachment; filename="))
	manyText := extractPDFText(t, manyRes.Body.Bytes())
	require.Contains(t, manyText, "RegLine 001")
	require.Contains(t, manyText, "RegLine 105")
	require.Contains(t, manyText, "105.00")

	// Cross-tenant isolation
	other.failure(t, "GET", "/api/v1/reconciliations/"+rec.ID.String()+"/pdf", nil, 404, "not_found")
	other.failure(t, "GET", bankTxnsPath+"/"+postedTxn.ID.String()+"/pdf", nil, 404, "not_found")
	other.failure(t, "GET", bankAccountsPath+"/"+cbe.String()+"/register/pdf", nil, 404, "not_found")
}
