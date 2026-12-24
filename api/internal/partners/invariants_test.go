package partners_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

func (c *client) sendAny(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	contentType := ""
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
		contentType = "application/json"
	}
	var res *httptest.ResponseRecorder
	if reader != nil {
		res = c.sendBody(t.Context(), method, path, reader, contentType)
	} else {
		res = c.sendBody(t.Context(), method, path, nil, contentType)
	}
	require.Less(t, res.Code, http.StatusInternalServerError, "%s %s returned %d: %s", method, path, res.Code, res.Body.String())
	return res
}

func TestPartnersAndAccountingInvariants(t *testing.T) {
	seed := time.Now().UnixNano()
	if raw := os.Getenv("INVARIANT_SEED"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		require.NoError(t, err, "invalid INVARIANT_SEED")
		seed = parsed
	}
	t.Logf("invariant test seed: %d", seed)
	rng := rand.New(rand.NewSource(seed))

	f := newFixture(t)
	admin, companyID := f.admin(t, "inv-admin@example.test")

	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	ap := createTestAccount(t, admin, "2000", "Accounts Payable", "liability", true)
	whtRec := createTestAccount(t, admin, "1300", "Withholding Receivable", "asset", true)
	whtPay := createTestAccount(t, admin, "2150", "Withholding Payable", "liability", true)
	inputVAT := createTestAccount(t, admin, "1350", "Input VAT", "asset", true)
	outputVAT := createTestAccount(t, admin, "2200", "Output VAT", "liability", true)
	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	sales := createTestAccount(t, admin, "4000", "Sales Revenue", "revenue", true)
	exp := createTestAccount(t, admin, "5000", "Office Expense", "expense", true)

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)
	admin.request(t, "PUT", "/api/v1/account-mappings/withholding_receivable", map[string]any{"account_id": whtRec.ID}, 200)
	admin.request(t, "PUT", "/api/v1/account-mappings/withholding_payable", map[string]any{"account_id": whtPay.ID}, 200)

	vatRate := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15%", "rate": "15.00", "kind": "vat", "applies_to": "both",
		"account_id": outputVAT.ID, "input_account_id": inputVAT.ID,
	}, 201))

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2048", "start_date": "2048-01-01", "end_date": "2048-12-31", "mode": "monthly",
	}, 201)

	customers := []uuid.UUID{
		decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{
			"name": "Inv Customer A", "is_withholding_agent": true,
		}, 201)).ID,
		decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{
			"name": "Inv Customer B", "is_withholding_agent": true,
		}, 201)).ID,
	}
	vendors := []uuid.UUID{
		decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{"name": "Inv Vendor A"}, 201)).ID,
		decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{"name": "Inv Vendor B"}, 201)).ID,
	}

	type docTrack struct {
		id        uuid.UUID
		partnerID uuid.UUID
		kind      string
	}
	var (
		invoices   []docTrack
		bills      []docTrack
		receipts   []docTrack
		payments   []docTrack
		cns        []docTrack
		dns        []docTrack
		refunds    []docTrack
		arAllocs   []uuid.UUID
		apAllocs   []uuid.UUID
		billSeqNum int
	)

	pickDate := func(step int) string {
		day := 1 + (step % 28)
		month := 1 + ((step / 4) % 6)
		return fmt.Sprintf("2048-%02d-%02d", month, day)
	}
	money := func(cents int64) string {
		return fmt.Sprintf("%d.%02d", cents/100, cents%100)
	}

	assertAllInvariants := func(step int, op string) {
		t.Helper()
		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			// 1. AR ledger balance == sum of customer balances (debit-normal).
			var ledgerAR, arInv, arRct, arCN, arRF, arOpenInv, arUnapplied string
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT COALESCE(SUM(l.debit - l.credit), 0)::numeric(18,2)::text
				FROM accounting.journal_lines l
				JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
				WHERE l.company_id = $1 AND e.status = 'posted' AND l.account_id = $2
			`, companyID, ar.ID).Scan(&ledgerAR))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT
					COALESCE((SELECT SUM(total) FROM partners.sales_invoices WHERE company_id = $1 AND status = 'posted'), 0)::numeric(18,2)::text,
					COALESCE((SELECT SUM(total_settled) FROM partners.receipts WHERE company_id = $1 AND status = 'posted'), 0)::numeric(18,2)::text,
					COALESCE((SELECT SUM(total) FROM partners.credit_notes WHERE company_id = $1 AND status = 'posted'), 0)::numeric(18,2)::text,
					COALESCE((SELECT SUM(amount) FROM partners.refunds WHERE company_id = $1 AND status = 'posted' AND direction = 'customer'), 0)::numeric(18,2)::text
			`, companyID).Scan(&arInv, &arRct, &arCN, &arRF))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT
					COALESCE((
						SELECT SUM(i.total - COALESCE((
							SELECT SUM(a.amount) FROM partners.allocations a
							WHERE a.company_id = $1 AND a.invoice_id = i.id AND a.status = 'active'
						), 0))
						FROM partners.sales_invoices i
						WHERE i.company_id = $1 AND i.status = 'posted'
					), 0)::numeric(18,2)::text,
					(COALESCE((
						SELECT SUM(r.total_settled
							- COALESCE((SELECT SUM(a.amount) FROM partners.allocations a WHERE a.company_id = $1 AND a.receipt_id = r.id AND a.status = 'active'), 0)
							- COALESCE((SELECT SUM(rf.amount) FROM partners.refunds rf WHERE rf.company_id = $1 AND rf.source_receipt_id = r.id AND rf.status = 'posted'), 0))
						FROM partners.receipts r
						WHERE r.company_id = $1 AND r.status = 'posted'
					), 0) + COALESCE((
						SELECT SUM(cn.total
							- COALESCE((SELECT SUM(a.amount) FROM partners.allocations a WHERE a.company_id = $1 AND a.credit_note_id = cn.id AND a.status = 'active'), 0)
							- COALESCE((SELECT SUM(rf.amount) FROM partners.refunds rf WHERE rf.company_id = $1 AND rf.source_credit_note_id = cn.id AND rf.status = 'posted'), 0))
						FROM partners.credit_notes cn
						WHERE cn.company_id = $1 AND cn.status = 'posted'
					), 0))::numeric(18,2)::text
			`, companyID).Scan(&arOpenInv, &arUnapplied))

			var arSubledger, arNetFromDocs string
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT ($1::numeric(18,2) - $2::numeric(18,2) - $3::numeric(18,2) + $4::numeric(18,2))::numeric(18,2)::text,
				       ($5::numeric(18,2) - $6::numeric(18,2))::numeric(18,2)::text
			`, arInv, arRct, arCN, arRF, arOpenInv, arUnapplied).Scan(&arSubledger, &arNetFromDocs))
			require.Equal(t, ledgerAR, arSubledger, "step %d (%s): AR ledger != subledger docs (inv=%s rct=%s cn=%s rf=%s)", step, op, arInv, arRct, arCN, arRF)
			require.Equal(t, ledgerAR, arNetFromDocs, "step %d (%s): AR ledger != open invoices minus unapplied credits (open=%s unapplied=%s)", step, op, arOpenInv, arUnapplied)

			// 2. AP ledger balance == sum of vendor balances (credit-normal).
			var ledgerAP, apBill, apPay, apDN, apRF, apOpenBill, apUnapplied string
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT COALESCE(SUM(l.credit - l.debit), 0)::numeric(18,2)::text
				FROM accounting.journal_lines l
				JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
				WHERE l.company_id = $1 AND e.status = 'posted' AND l.account_id = $2
			`, companyID, ap.ID).Scan(&ledgerAP))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT
					COALESCE((SELECT SUM(total) FROM partners.purchase_bills WHERE company_id = $1 AND status = 'posted'), 0)::numeric(18,2)::text,
					COALESCE((SELECT SUM(total_settled) FROM partners.vendor_payments WHERE company_id = $1 AND status = 'posted'), 0)::numeric(18,2)::text,
					COALESCE((SELECT SUM(total) FROM partners.debit_notes WHERE company_id = $1 AND status = 'posted'), 0)::numeric(18,2)::text,
					COALESCE((SELECT SUM(amount) FROM partners.refunds WHERE company_id = $1 AND status = 'posted' AND direction = 'vendor'), 0)::numeric(18,2)::text
			`, companyID).Scan(&apBill, &apPay, &apDN, &apRF))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT
					COALESCE((
						SELECT SUM(b.total - COALESCE((
							SELECT SUM(a.amount) FROM partners.payable_allocations a
							WHERE a.company_id = $1 AND a.bill_id = b.id AND a.status = 'active'
						), 0))
						FROM partners.purchase_bills b
						WHERE b.company_id = $1 AND b.status = 'posted'
					), 0)::numeric(18,2)::text,
					(COALESCE((
						SELECT SUM(p.total_settled
							- COALESCE((SELECT SUM(a.amount) FROM partners.payable_allocations a WHERE a.company_id = $1 AND a.payment_id = p.id AND a.status = 'active'), 0)
							- COALESCE((SELECT SUM(rf.amount) FROM partners.refunds rf WHERE rf.company_id = $1 AND rf.source_payment_id = p.id AND rf.status = 'posted'), 0))
						FROM partners.vendor_payments p
						WHERE p.company_id = $1 AND p.status = 'posted'
					), 0) + COALESCE((
						SELECT SUM(dn.total
							- COALESCE((SELECT SUM(a.amount) FROM partners.payable_allocations a WHERE a.company_id = $1 AND a.debit_note_id = dn.id AND a.status = 'active'), 0)
							- COALESCE((SELECT SUM(rf.amount) FROM partners.refunds rf WHERE rf.company_id = $1 AND rf.source_debit_note_id = dn.id AND rf.status = 'posted'), 0))
						FROM partners.debit_notes dn
						WHERE dn.company_id = $1 AND dn.status = 'posted'
					), 0))::numeric(18,2)::text
			`, companyID).Scan(&apOpenBill, &apUnapplied))

			var apSubledger, apNetFromDocs string
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT ($1::numeric(18,2) - $2::numeric(18,2) - $3::numeric(18,2) + $4::numeric(18,2))::numeric(18,2)::text,
				       ($5::numeric(18,2) - $6::numeric(18,2))::numeric(18,2)::text
			`, apBill, apPay, apDN, apRF, apOpenBill, apUnapplied).Scan(&apSubledger, &apNetFromDocs))
			require.Equal(t, ledgerAP, apSubledger, "step %d (%s): AP ledger != subledger docs (bill=%s pay=%s dn=%s rf=%s)", step, op, apBill, apPay, apDN, apRF)
			require.Equal(t, ledgerAP, apNetFromDocs, "step %d (%s): AP ledger != open bills minus unapplied credits (open=%s unapplied=%s)", step, op, apOpenBill, apUnapplied)

			// 3. Credits posted to withholding_payable by vendor_payment entries net of voids == sum of withholding_amount on posted non-void payments.
			var ledgerWHT, docWHT string
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT COALESCE(SUM(l.credit - l.debit), 0)::numeric(18,2)::text
				FROM accounting.journal_lines l
				JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
				WHERE l.company_id = $1
				  AND e.status = 'posted'
				  AND l.account_id = $2
				  AND (
				    e.source_type = 'vendor_payment'
				    OR (e.source_type = 'reversal' AND e.reverses_entry_id IN (
				        SELECT id FROM accounting.journal_entries
				        WHERE company_id = $1 AND source_type = 'vendor_payment'
				    ))
				  )
			`, companyID, whtPay.ID).Scan(&ledgerWHT))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT COALESCE(SUM(withholding_amount), 0)::numeric(18,2)::text
				FROM partners.vendor_payments
				WHERE company_id = $1 AND status = 'posted'
			`, companyID).Scan(&docWHT))
			require.Equal(t, docWHT, ledgerWHT, "step %d (%s): withholding_payable vendor_payment credits != posted payments withholding", step, op)

			// 4. No negative invoice/bill balance due; active allocations + posted refunds <= source total.
			var badInv, badBill, badRct, badCN, badPay, badDN int
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT count(*) FROM partners.sales_invoices i
				WHERE i.company_id = $1 AND i.status = 'posted'
				  AND i.total - COALESCE((SELECT SUM(a.amount) FROM partners.allocations a WHERE a.company_id = $1 AND a.invoice_id = i.id AND a.status = 'active'), 0) < 0
			`, companyID).Scan(&badInv))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT count(*) FROM partners.purchase_bills b
				WHERE b.company_id = $1 AND b.status = 'posted'
				  AND b.total - COALESCE((SELECT SUM(a.amount) FROM partners.payable_allocations a WHERE a.company_id = $1 AND a.bill_id = b.id AND a.status = 'active'), 0) < 0
			`, companyID).Scan(&badBill))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT count(*) FROM partners.receipts r
				WHERE r.company_id = $1 AND r.status = 'posted'
				  AND COALESCE((SELECT SUM(a.amount) FROM partners.allocations a WHERE a.company_id = $1 AND a.receipt_id = r.id AND a.status = 'active'), 0)
				    + COALESCE((SELECT SUM(rf.amount) FROM partners.refunds rf WHERE rf.company_id = $1 AND rf.source_receipt_id = r.id AND rf.status = 'posted'), 0) > r.total_settled
			`, companyID).Scan(&badRct))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT count(*) FROM partners.credit_notes cn
				WHERE cn.company_id = $1 AND cn.status = 'posted'
				  AND COALESCE((SELECT SUM(a.amount) FROM partners.allocations a WHERE a.company_id = $1 AND a.credit_note_id = cn.id AND a.status = 'active'), 0)
				    + COALESCE((SELECT SUM(rf.amount) FROM partners.refunds rf WHERE rf.company_id = $1 AND rf.source_credit_note_id = cn.id AND rf.status = 'posted'), 0) > cn.total
			`, companyID).Scan(&badCN))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT count(*) FROM partners.vendor_payments p
				WHERE p.company_id = $1 AND p.status = 'posted'
				  AND COALESCE((SELECT SUM(a.amount) FROM partners.payable_allocations a WHERE a.company_id = $1 AND a.payment_id = p.id AND a.status = 'active'), 0)
				    + COALESCE((SELECT SUM(rf.amount) FROM partners.refunds rf WHERE rf.company_id = $1 AND rf.source_payment_id = p.id AND rf.status = 'posted'), 0) > p.total_settled
			`, companyID).Scan(&badPay))
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT count(*) FROM partners.debit_notes dn
				WHERE dn.company_id = $1 AND dn.status = 'posted'
				  AND COALESCE((SELECT SUM(a.amount) FROM partners.payable_allocations a WHERE a.company_id = $1 AND a.debit_note_id = dn.id AND a.status = 'active'), 0)
				    + COALESCE((SELECT SUM(rf.amount) FROM partners.refunds rf WHERE rf.company_id = $1 AND rf.source_debit_note_id = dn.id AND rf.status = 'posted'), 0) > dn.total
			`, companyID).Scan(&badDN))
			require.Zero(t, badInv, "step %d (%s): negative invoice balance due", step, op)
			require.Zero(t, badBill, "step %d (%s): negative bill balance due", step, op)
			require.Zero(t, badRct, "step %d (%s): receipt over-consumed", step, op)
			require.Zero(t, badCN, "step %d (%s): credit note over-consumed", step, op)
			require.Zero(t, badPay, "step %d (%s): vendor payment over-consumed", step, op)
			require.Zero(t, badDN, "step %d (%s): debit note over-consumed", step, op)

			// 5. Trial balance is balanced.
			var tbDebit, tbCredit string
			require.NoError(t, tx.QueryRow(t.Context(), `
				SELECT COALESCE(SUM(l.debit), 0)::numeric(18,2)::text,
				       COALESCE(SUM(l.credit), 0)::numeric(18,2)::text
				FROM accounting.journal_lines l
				JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
				WHERE l.company_id = $1 AND e.status = 'posted'
			`, companyID).Scan(&tbDebit, &tbCredit))
			require.Equal(t, tbDebit, tbCredit, "step %d (%s): trial balance unbalanced", step, op)

			// 6. All 8 number series are consecutive with no gaps (1..count).
			for _, series := range []struct {
				name  string
				table string
			}{
				{"JE", "accounting.journal_entries"},
				{"INV", "partners.sales_invoices"},
				{"BILL", "partners.purchase_bills"},
				{"RCT", "partners.receipts"},
				{"PAY", "partners.vendor_payments"},
				{"CN", "partners.credit_notes"},
				{"DN", "partners.debit_notes"},
				{"RF", "partners.refunds"},
			} {
				var count, minSeq, maxSeq, distinct int64
				require.NoError(t, tx.QueryRow(t.Context(), `
					SELECT COUNT(*), COALESCE(MIN(number_seq), 0), COALESCE(MAX(number_seq), 0), COUNT(DISTINCT number_seq)
					FROM `+series.table+`
					WHERE company_id = $1 AND number_seq IS NOT NULL
				`, companyID).Scan(&count, &minSeq, &maxSeq, &distinct))
				if count > 0 {
					require.Equal(t, int64(1), minSeq, "step %d (%s): %s min seq != 1", step, op, series.name)
					require.Equal(t, count, maxSeq, "step %d (%s): %s has gap (count=%d max=%d)", step, op, series.name, count, maxSeq)
					require.Equal(t, count, distinct, "step %d (%s): %s has duplicate seq", step, op, series.name)
				}
			}
			return nil
		})
		require.NoError(t, err)
	}

	// Seed a few initial documents so later random allocations/refunds/voids hit rich states quickly.
	ops := []string{
		"sales_invoice", "purchase_bill", "sales_invoice", "purchase_bill",
		"receipt", "vendor_payment", "credit_note", "debit_note",
	}
	for i := 0; i < 32; i++ {
		switch rng.Intn(12) {
		case 0:
			ops = append(ops, "sales_invoice")
		case 1:
			ops = append(ops, "purchase_bill")
		case 2:
			ops = append(ops, "receipt")
		case 3:
			ops = append(ops, "vendor_payment")
		case 4:
			ops = append(ops, "credit_note")
		case 5:
			ops = append(ops, "debit_note")
		case 6:
			ops = append(ops, "allocate_ar")
		case 7:
			ops = append(ops, "allocate_ap")
		case 8:
			ops = append(ops, "reverse_alloc")
		case 9:
			ops = append(ops, "refund_customer")
		case 10:
			ops = append(ops, "refund_vendor")
		case 11:
			ops = append(ops, "void")
		}
	}

	// Also insert one manual settlement entry on withholding_payable mid-sequence to confirm invariant 3 ignores it.
	for step, op := range ops {
		date := pickDate(step)
		switch op {
		case "sales_invoice":
			custID := customers[rng.Intn(len(customers))]
			price := money(int64(5000 + rng.Intn(40000)))
			line := map[string]any{"description": "Item", "quantity": "1", "unit_price": price, "account_id": sales.ID}
			if rng.Intn(2) == 0 {
				line["tax_rate_id"] = vatRate.ID
			}
			res := admin.sendAny(t, "POST", invoicesPath, map[string]any{
				"customer_id": custID, "invoice_date": date, "due_date": date, "lines": []map[string]any{line},
			})
			if res.Code == 201 {
				inv := decode[invoiceResponse](t, res)
				pRes := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/post", invoicesPath, inv.ID), nil)
				if pRes.Code == 200 {
					invoices = append(invoices, docTrack{id: inv.ID, partnerID: custID, kind: "sales_invoice"})
				}
			}

		case "purchase_bill":
			vendID := vendors[rng.Intn(len(vendors))]
			billSeqNum++
			price := money(int64(5000 + rng.Intn(40000)))
			line := map[string]any{"description": "Supply", "quantity": "1", "unit_price": price, "account_id": exp.ID}
			if rng.Intn(2) == 0 {
				line["tax_rate_id"] = vatRate.ID
			}
			res := admin.sendAny(t, "POST", purchaseBillsPath, map[string]any{
				"vendor_id": vendID, "vendor_invoice_number": fmt.Sprintf("INV-SUP-%d", billSeqNum),
				"bill_date": date, "due_date": date, "lines": []map[string]any{line},
			})
			if res.Code == 201 {
				bill := decode[purchaseBillResponse](t, res)
				pRes := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/post", purchaseBillsPath, bill.ID), nil)
				if pRes.Code == 200 {
					bills = append(bills, docTrack{id: bill.ID, partnerID: vendID, kind: "purchase_bill"})
				}
			}

		case "receipt":
			custID := customers[rng.Intn(len(customers))]
			amtReceived := int64(2000 + rng.Intn(30000)) // includes potential overpayments
			wht := int64(0)
			if rng.Intn(2) == 0 {
				wht = int64(100 + rng.Intn(1000))
			}
			payload := map[string]any{
				"customer_id": custID, "receipt_date": date, "account_id": cash.ID,
				"payment_method": "cash", "amount_received": money(amtReceived),
				"withholding_amount": money(wht),
			}
			// Optionally attach a partial allocation to a matching customer invoice.
			var allocs []map[string]any
			if rng.Intn(2) == 0 {
				for _, inv := range invoices {
					if inv.partnerID == custID {
						part := (amtReceived + wht) / 2
						if part > 0 {
							allocs = append(allocs, map[string]any{"invoice_id": inv.id, "amount": money(part)})
						}
						break
					}
				}
			}
			if len(allocs) > 0 {
				payload["allocations"] = allocs
			}
			res := admin.sendAny(t, "POST", receiptsPath, payload)
			if res.Code == 201 {
				rct := decode[receiptResponse](t, res)
				pRes := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/post", receiptsPath, rct.ID), nil)
				if pRes.Code == 200 {
					posted := decode[receiptResponse](t, pRes)
					receipts = append(receipts, docTrack{id: posted.ID, partnerID: custID, kind: "receipt"})
					for _, a := range posted.Allocations {
						arAllocs = append(arAllocs, a.ID)
					}
				} else {
					_ = admin.sendAny(t, "DELETE", fmt.Sprintf("%s/%s", receiptsPath, rct.ID), nil)
				}
			}

		case "vendor_payment":
			vendID := vendors[rng.Intn(len(vendors))]
			amtPaid := int64(2000 + rng.Intn(30000)) // includes potential prepayments/overpayments
			wht := int64(0)
			if rng.Intn(2) == 0 {
				wht = int64(100 + rng.Intn(1000))
			}
			payload := map[string]any{
				"vendor_id": vendID, "payment_date": date, "account_id": cash.ID,
				"payment_method": "bank_transfer", "amount_paid": money(amtPaid),
				"withholding_amount": money(wht),
			}
			var allocs []map[string]any
			if rng.Intn(2) == 0 {
				for _, b := range bills {
					if b.partnerID == vendID {
						part := (amtPaid + wht) / 2
						if part > 0 {
							allocs = append(allocs, map[string]any{"bill_id": b.id, "amount": money(part)})
						}
						break
					}
				}
			}
			if len(allocs) > 0 {
				payload["allocations"] = allocs
			}
			res := admin.sendAny(t, "POST", vendorPaymentsPath, payload)
			if res.Code == 201 {
				pay := decode[vendorPaymentResponse](t, res)
				pRes := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/post", vendorPaymentsPath, pay.ID), nil)
				if pRes.Code == 200 {
					posted := decode[vendorPaymentResponse](t, pRes)
					payments = append(payments, docTrack{id: posted.ID, partnerID: vendID, kind: "vendor_payment"})
					for _, a := range posted.Allocations {
						apAllocs = append(apAllocs, a.ID)
					}
				} else {
					_ = admin.sendAny(t, "DELETE", fmt.Sprintf("%s/%s", vendorPaymentsPath, pay.ID), nil)
				}
			}

		case "credit_note":
			custID := customers[rng.Intn(len(customers))]
			price := money(int64(1000 + rng.Intn(8000)))
			payload := map[string]any{
				"customer_id": custID, "credit_note_date": date, "reason": "Adjustment",
				"lines": []map[string]any{{"description": "Adj", "quantity": "1", "unit_price": price, "account_id": sales.ID}},
			}
			res := admin.sendAny(t, "POST", creditNotesPath, payload)
			if res.Code == 201 {
				cn := decode[creditNoteResponse](t, res)
				pRes := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/post", creditNotesPath, cn.ID), nil)
				if pRes.Code == 200 {
					cns = append(cns, docTrack{id: cn.ID, partnerID: custID, kind: "credit_note"})
				}
			}

		case "debit_note":
			vendID := vendors[rng.Intn(len(vendors))]
			price := money(int64(1000 + rng.Intn(8000)))
			payload := map[string]any{
				"vendor_id": vendID, "debit_note_date": date, "reason": "Return",
				"lines": []map[string]any{{"description": "Ret", "quantity": "1", "unit_price": price, "account_id": exp.ID}},
			}
			res := admin.sendAny(t, "POST", debitNotesPath, payload)
			if res.Code == 201 {
				dn := decode[debitNoteResponse](t, res)
				pRes := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/post", debitNotesPath, dn.ID), nil)
				if pRes.Code == 200 {
					dns = append(dns, docTrack{id: dn.ID, partnerID: vendID, kind: "debit_note"})
				}
			}

		case "allocate_ar":
			if len(invoices) > 0 && (len(receipts) > 0 || len(cns) > 0) {
				inv := invoices[rng.Intn(len(invoices))]
				amt := money(int64(500 + rng.Intn(8000)))
				useRct := len(cns) == 0 || (len(receipts) > 0 && rng.Intn(2) == 0)
				if useRct {
					src := receipts[rng.Intn(len(receipts))]
					res := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/allocations", receiptsPath, src.id), map[string]any{
						"invoice_id": inv.id, "amount": amt,
					})
					if res.Code == 200 {
						got := decode[receiptResponse](t, res)
						for _, a := range got.Allocations {
							arAllocs = append(arAllocs, a.ID)
						}
					}
				} else {
					src := cns[rng.Intn(len(cns))]
					res := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/allocations", creditNotesPath, src.id), map[string]any{
						"invoice_id": inv.id, "amount": amt,
					})
					if res.Code == 200 {
						got := decode[creditNoteResponse](t, res)
						for _, a := range got.Allocations {
							arAllocs = append(arAllocs, a.ID)
						}
					}
				}
			}

		case "allocate_ap":
			if len(bills) > 0 && (len(payments) > 0 || len(dns) > 0) {
				bill := bills[rng.Intn(len(bills))]
				amt := money(int64(500 + rng.Intn(8000)))
				usePay := len(dns) == 0 || (len(payments) > 0 && rng.Intn(2) == 0)
				if usePay {
					src := payments[rng.Intn(len(payments))]
					res := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/allocations", vendorPaymentsPath, src.id), map[string]any{
						"bill_id": bill.id, "amount": amt,
					})
					if res.Code == 200 {
						got := decode[vendorPaymentResponse](t, res)
						for _, a := range got.Allocations {
							apAllocs = append(apAllocs, a.ID)
						}
					}
				} else {
					src := dns[rng.Intn(len(dns))]
					res := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/allocations", debitNotesPath, src.id), map[string]any{
						"bill_id": bill.id, "amount": amt,
					})
					if res.Code == 200 {
						got := decode[debitNoteResponse](t, res)
						for _, a := range got.Allocations {
							apAllocs = append(apAllocs, a.ID)
						}
					}
				}
			}

		case "reverse_alloc":
			if len(arAllocs) > 0 && (len(apAllocs) == 0 || rng.Intn(2) == 0) {
				aid := arAllocs[rng.Intn(len(arAllocs))]
				_ = admin.sendAny(t, "DELETE", fmt.Sprintf("/api/v1/allocations/%s", aid), nil)
			} else if len(apAllocs) > 0 {
				aid := apAllocs[rng.Intn(len(apAllocs))]
				_ = admin.sendAny(t, "DELETE", fmt.Sprintf("/api/v1/payable-allocations/%s", aid), nil)
			}

		case "refund_customer":
			if len(receipts) > 0 || len(cns) > 0 {
				amt := money(int64(500 + rng.Intn(5000)))
				useRct := len(cns) == 0 || (len(receipts) > 0 && rng.Intn(2) == 0)
				payload := map[string]any{
					"direction": "customer", "refund_date": date, "account_id": cash.ID,
					"payment_method": "cash", "amount": amt,
				}
				var partnerID uuid.UUID
				if useRct {
					src := receipts[rng.Intn(len(receipts))]
					partnerID = src.partnerID
					payload["customer_id"] = partnerID
					payload["source_receipt_id"] = src.id
				} else {
					src := cns[rng.Intn(len(cns))]
					partnerID = src.partnerID
					payload["customer_id"] = partnerID
					payload["source_credit_note_id"] = src.id
				}
				res := admin.sendAny(t, "POST", refundsPath, payload)
				if res.Code == 201 {
					rf := decode[refundResponse](t, res)
					pRes := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/post", refundsPath, rf.ID), nil)
					if pRes.Code == 200 {
						refunds = append(refunds, docTrack{id: rf.ID, partnerID: partnerID, kind: "refund"})
					} else {
						_ = admin.sendAny(t, "DELETE", fmt.Sprintf("%s/%s", refundsPath, rf.ID), nil)
					}
				}
			}

		case "refund_vendor":
			if len(payments) > 0 || len(dns) > 0 {
				amt := money(int64(500 + rng.Intn(5000)))
				usePay := len(dns) == 0 || (len(payments) > 0 && rng.Intn(2) == 0)
				payload := map[string]any{
					"direction": "vendor", "refund_date": date, "account_id": cash.ID,
					"payment_method": "bank_transfer", "amount": amt,
				}
				var partnerID uuid.UUID
				if usePay {
					src := payments[rng.Intn(len(payments))]
					partnerID = src.partnerID
					payload["vendor_id"] = partnerID
					payload["source_payment_id"] = src.id
				} else {
					src := dns[rng.Intn(len(dns))]
					partnerID = src.partnerID
					payload["vendor_id"] = partnerID
					payload["source_debit_note_id"] = src.id
				}
				res := admin.sendAny(t, "POST", refundsPath, payload)
				if res.Code == 201 {
					rf := decode[refundResponse](t, res)
					pRes := admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/post", refundsPath, rf.ID), nil)
					if pRes.Code == 200 {
						refunds = append(refunds, docTrack{id: rf.ID, partnerID: partnerID, kind: "refund"})
					} else {
						_ = admin.sendAny(t, "DELETE", fmt.Sprintf("%s/%s", refundsPath, rf.ID), nil)
					}
				}
			}

		case "void":
			var pool []struct {
				path string
				id   uuid.UUID
			}
			for _, d := range invoices {
				pool = append(pool, struct {
					path string
					id   uuid.UUID
				}{invoicesPath, d.id})
			}
			for _, d := range bills {
				pool = append(pool, struct {
					path string
					id   uuid.UUID
				}{purchaseBillsPath, d.id})
			}
			for _, d := range receipts {
				pool = append(pool, struct {
					path string
					id   uuid.UUID
				}{receiptsPath, d.id})
			}
			for _, d := range payments {
				pool = append(pool, struct {
					path string
					id   uuid.UUID
				}{vendorPaymentsPath, d.id})
			}
			for _, d := range cns {
				pool = append(pool, struct {
					path string
					id   uuid.UUID
				}{creditNotesPath, d.id})
			}
			for _, d := range dns {
				pool = append(pool, struct {
					path string
					id   uuid.UUID
				}{debitNotesPath, d.id})
			}
			for _, d := range refunds {
				pool = append(pool, struct {
					path string
					id   uuid.UUID
				}{refundsPath, d.id})
			}
			if len(pool) > 0 {
				pick := pool[rng.Intn(len(pool))]
				_ = admin.sendAny(t, "POST", fmt.Sprintf("%s/%s/void", pick.path, pick.id), map[string]any{
					"reason": "Random void", "void_date": date,
				})
			}
		}

		// Also post one manual settlement debiting withholding_payable at step 20 to confirm invariant 3 ignores it.
		if step == 20 {
			jeRes := admin.sendAny(t, "POST", "/api/v1/journal-entries", map[string]any{
				"entry_date": date, "description": "WHT remittance",
				"lines": []map[string]any{
					{"account_id": whtPay.ID, "debit": "5.00", "credit": "0.00"},
					{"account_id": cash.ID, "debit": "0.00", "credit": "5.00"},
				},
			})
			if jeRes.Code == 201 {
				je := decode[struct {
					ID     uuid.UUID `json:"id"`
					Status string    `json:"status"`
				}](t, jeRes)
				if je.Status == "draft" {
					admin.request(t, "POST", fmt.Sprintf("/api/v1/journal-entries/%s/post", je.ID), nil, 200)
				}
			}
		}

		assertAllInvariants(step+1, op)
	}
}
