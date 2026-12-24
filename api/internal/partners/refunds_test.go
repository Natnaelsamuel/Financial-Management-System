package partners_test

import (
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const refundsPath = "/api/v1/refunds"

type refundResponse struct {
	ID                 uuid.UUID  `json:"id"`
	CompanyID          uuid.UUID  `json:"company_id"`
	Direction          string     `json:"direction"`
	CustomerID         *uuid.UUID `json:"customer_id"`
	VendorID           *uuid.UUID `json:"vendor_id"`
	RefundNumber       *string    `json:"refund_number"`
	NumberSeq          *int64     `json:"number_seq"`
	RefundDate         string     `json:"refund_date"`
	AccountID          uuid.UUID  `json:"account_id"`
	PaymentMethod      string     `json:"payment_method"`
	Reference          string     `json:"reference"`
	Amount             string     `json:"amount"`
	SourceReceiptID    *uuid.UUID `json:"source_receipt_id"`
	SourceCreditNoteID *uuid.UUID `json:"source_credit_note_id"`
	SourcePaymentID    *uuid.UUID `json:"source_payment_id"`
	SourceDebitNoteID  *uuid.UUID `json:"source_debit_note_id"`
	Status             string     `json:"status"`
	JournalEntryID     *uuid.UUID `json:"journal_entry_id"`
	Notes              string     `json:"notes"`
	Version            int32      `json:"version"`
	VoidEntryID        *uuid.UUID `json:"void_entry_id"`
	VoidReason         *string    `json:"void_reason"`
}

type refundPage struct {
	Items    []refundResponse `json:"items"`
	Page     int32            `json:"page"`
	PageSize int32            `json:"page_size"`
}

func TestRefunds(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "ref-admin@example.test")
	other, _ := f.admin(t, "ref-other@example.test")

	finance, financeID := f.user(t, "ref-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "ref-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	// Accounts & mappings
	bank := createTestAccount(t, admin, "1020", "Bank", "asset", true)
	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	ap := createTestAccount(t, admin, "2000", "Accounts Payable", "liability", true)
	rev := createTestAccount(t, admin, "4100", "Sales Revenue", "revenue", true)
	exp := createTestAccount(t, admin, "5100", "Purchases Expense", "expense", true)
	otherBank := createTestAccount(t, other, "1020", "Other Bank", "asset", true)

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)

	// Fiscal year 2047-01 open, 2047-02 closed
	fy := decode[struct {
		Periods []struct {
			ID uuid.UUID `json:"id"`
		} `json:"periods"`
	}](t, admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2047", "start_date": "2047-01-01", "end_date": "2047-02-28", "mode": "monthly",
	}, 201))
	admin.request(t, "POST", "/api/v1/fiscal-periods/"+fy.Periods[1].ID.String()+"/close", nil, 200)

	// Customer + invoice + unapplied receipt + unapplied credit note
	cust := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{"name": "Refund Customer"}, 201))
	invDraft := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
		"customer_id": cust.ID, "invoice_date": "2047-01-02",
		"lines": []map[string]any{{"description": "Sale", "quantity": "1", "unit_price": "100.00", "account_id": rev.ID}},
	}, 201))
	inv := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath+"/"+invDraft.ID.String()+"/post", nil, 200))

	rctDraft := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, finance.request(t, "POST", "/api/v1/receipts", map[string]any{
		"customer_id": cust.ID, "receipt_date": "2047-01-03", "account_id": bank.ID,
		"payment_method": "bank_transfer", "amount_received": "150.00",
	}, 201))
	rct := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, finance.request(t, "POST", "/api/v1/receipts/"+rctDraft.ID.String()+"/post", nil, 200))

	cnDraft := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, finance.request(t, "POST", "/api/v1/credit-notes", map[string]any{
		"customer_id": cust.ID, "credit_note_date": "2047-01-04", "reason": "Overcharge",
		"lines": []map[string]any{{"description": "Adj", "quantity": "1", "unit_price": "80.00", "account_id": rev.ID}},
	}, 201))
	cn := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, finance.request(t, "POST", "/api/v1/credit-notes/"+cnDraft.ID.String()+"/post", nil, 200))

	// Vendor + bill + unapplied payment + unapplied debit note
	vend := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{"name": "Refund Vendor"}, 201))
	billDraft := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
		"vendor_id": vend.ID, "vendor_invoice_number": "RV-1", "bill_date": "2047-01-02",
		"lines": []map[string]any{{"description": "Buy", "quantity": "1", "unit_price": "100.00", "account_id": exp.ID}},
	}, 201))
	bill := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath+"/"+billDraft.ID.String()+"/post", nil, 200))

	payDraft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
		"vendor_id": vend.ID, "payment_date": "2047-01-03", "account_id": bank.ID,
		"payment_method": "bank_transfer", "amount_paid": "120.00",
	}, 201))
	pay := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+payDraft.ID.String()+"/post", nil, 200))

	dnDraft := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
		"vendor_id": vend.ID, "debit_note_date": "2047-01-04", "reason": "Returned goods",
		"lines": []map[string]any{{"description": "Ret", "quantity": "1", "unit_price": "60.00", "account_id": exp.ID}},
	}, 201))
	dn := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath+"/"+dnDraft.ID.String()+"/post", nil, 200))

	t.Run("customer and vendor refunds, remainder checks, source void locks, and reconciliation", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", refundsPath, nil, 401)
		platform.failure(t, "GET", refundsPath, nil, 403, "forbidden")

		// Validation checks: direction/partner/source mismatch & exceeding remainder
		finance.failure(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cust.ID, "refund_date": "2047-01-10",
			"account_id": bank.ID, "payment_method": "bank_transfer", "amount": "50.00",
			"source_payment_id": pay.ID,
		}, 400, "validation_failed")
		finance.failure(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cust.ID, "refund_date": "2047-01-10",
			"account_id": bank.ID, "payment_method": "bank_transfer", "amount": "151.00",
			"source_receipt_id": rct.ID,
		}, 409, "conflict")

		// Create, update, delete draft test
		temp := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cust.ID, "refund_date": "2047-01-10",
			"account_id": bank.ID, "payment_method": "cash", "amount": "10.00",
			"source_receipt_id": rct.ID,
		}, 201))
		upd := decode[refundResponse](t, finance.request(t, "PUT", refundsPath+"/"+temp.ID.String(), map[string]any{
			"version": temp.Version, "direction": "customer", "customer_id": cust.ID, "refund_date": "2047-01-10",
			"account_id": bank.ID, "payment_method": "cash", "amount": "15.00",
			"source_receipt_id": rct.ID,
		}, 200))
		require.Equal(t, "15.00", upd.Amount)
		delRes := finance.request(t, "DELETE", refundsPath+"/"+temp.ID.String(), nil, 204)
		assertRefundAudit(t, f, companyID, delRes, "refund_deleted", temp.ID)

		// 1) Customer refund of 60.00 against receipt (150.00 -> 90.00 remainder)
		rf1DraftRes := finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cust.ID, "refund_date": "2047-01-10",
			"account_id": bank.ID, "payment_method": "bank_transfer", "amount": "60.00",
			"source_receipt_id": rct.ID, "reference": "RF-RCT-1",
		}, 201)
		rf1Draft := decode[refundResponse](t, rf1DraftRes)
		assertRefundAudit(t, f, companyID, rf1DraftRes, "refund_created", rf1Draft.ID)

		rf1PostRes := finance.request(t, "POST", refundsPath+"/"+rf1Draft.ID.String()+"/post", nil, 200)
		rf1 := decode[refundResponse](t, rf1PostRes)
		require.Equal(t, "posted", rf1.Status)
		require.Equal(t, "RF-000001", *rf1.RefundNumber)
		assertRefundAudit(t, f, companyID, rf1PostRes, "refund_posted", rf1.ID)

		// Verify customer refund journal entry: Debit AR 60.00 (partner_id=cust), Credit Bank 60.00
		je1 := decode[accounting.JournalEntryDetail](t, finance.request(t, "GET", "/api/v1/journal-entries/"+rf1.JournalEntryID.String(), nil, 200))
		require.Equal(t, "refund", je1.SourceType)
		require.Equal(t, ar.ID, je1.Lines[0].AccountID)
		require.Equal(t, "60.00", je1.Lines[0].Debit)
		require.Equal(t, cust.ID, *je1.Lines[0].PartnerID)
		require.Equal(t, bank.ID, je1.Lines[1].AccountID)
		require.Equal(t, "60.00", je1.Lines[1].Credit)

		// Allocating 95.00 from receipt (remainder 90.00) is rejected; 50.00 succeeds (40.00 left)
		rctAfterRf1 := decode[struct {
			UnappliedAmount string `json:"unapplied_amount"`
		}](t, finance.request(t, "GET", "/api/v1/receipts/"+rct.ID.String(), nil, 200))
		require.Equal(t, "90.00", rctAfterRf1.UnappliedAmount)
		finance.failure(t, "POST", "/api/v1/receipts/"+rct.ID.String()+"/allocations", map[string]any{
			"invoice_id": inv.ID, "amount": "95.00",
		}, 409, "conflict")
		finance.request(t, "POST", "/api/v1/receipts/"+rct.ID.String()+"/allocations", map[string]any{
			"invoice_id": inv.ID, "amount": "50.00",
		}, 200)
		rctAfterAlloc := decode[struct {
			UnappliedAmount string `json:"unapplied_amount"`
		}](t, finance.request(t, "GET", "/api/v1/receipts/"+rct.ID.String(), nil, 200))
		require.Equal(t, "40.00", rctAfterAlloc.UnappliedAmount)

		// Voiding receipt with posted refund is refused with 409 has_refunds
		admin.failure(t, "POST", "/api/v1/receipts/"+rct.ID.String()+"/void", map[string]any{"reason": "Try void"}, 409, "has_refunds")

		// 2) Customer refund of 30.00 against credit note (80.00 -> 50.00 remainder)
		rf2Draft := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cust.ID, "refund_date": "2047-01-11",
			"account_id": bank.ID, "payment_method": "cash", "amount": "30.00",
			"source_credit_note_id": cn.ID,
		}, 201))
		rf2 := decode[refundResponse](t, finance.request(t, "POST", refundsPath+"/"+rf2Draft.ID.String()+"/post", nil, 200))
		require.Equal(t, "RF-000002", *rf2.RefundNumber)
		cnAfterRf2 := decode[struct {
			UnappliedAmount string `json:"unapplied_amount"`
		}](t, finance.request(t, "GET", "/api/v1/credit-notes/"+cn.ID.String(), nil, 200))
		require.Equal(t, "50.00", cnAfterRf2.UnappliedAmount)
		admin.failure(t, "POST", "/api/v1/credit-notes/"+cn.ID.String()+"/void", map[string]any{"reason": "Try void"}, 409, "has_refunds")

		// Customer balance: inv outstanding = 100 - 50 = 50.00; unapplied credits = (150-50-60) + (80-30) = 40 + 50 = 90.00; net = -40.00
		custBal := decode[customerBalanceResponse](t, finance.request(t, "GET", customersPath+"/"+cust.ID.String()+"/balance", nil, 200))
		require.Equal(t, "50.00", custBal.InvoicesOutstanding)
		require.Equal(t, "90.00", custBal.UnappliedCredits)
		require.Equal(t, "-40.00", custBal.NetBalance)

		// Receivables reconciliation must stay at 0.00 difference!
		rec := decode[struct {
			Difference string `json:"difference"`
			Reconciled bool   `json:"reconciled"`
		}](t, finance.request(t, "GET", "/api/v1/reports/receivables-reconciliation?as_of=2047-01-31", nil, 200))
		require.True(t, rec.Reconciled)
		require.Equal(t, "0.00", rec.Difference)

		// Voiding rf2 restores credit note remainder to 80.00
		finance.failure(t, "POST", refundsPath+"/"+rf2.ID.String()+"/void", map[string]any{"reason": "No"}, 403, "forbidden")
		voidRf2Res := admin.request(t, "POST", refundsPath+"/"+rf2.ID.String()+"/void", map[string]any{
			"reason": "Cancelled", "void_date": "2047-01-12",
		}, 200)
		voidedRf2 := decode[refundResponse](t, voidRf2Res)
		require.Equal(t, "void", voidedRf2.Status)
		assertRefundAudit(t, f, companyID, voidRf2Res, "refund_voided", rf2.ID)
		cnAfterVoid := decode[struct {
			UnappliedAmount string `json:"unapplied_amount"`
		}](t, finance.request(t, "GET", "/api/v1/credit-notes/"+cn.ID.String(), nil, 200))
		require.Equal(t, "80.00", cnAfterVoid.UnappliedAmount)

		// 3) Vendor refund of 40.00 against payment (120.00 -> 80.00 remainder)
		rf3Draft := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": vend.ID, "refund_date": "2047-01-13",
			"account_id": bank.ID, "payment_method": "bank_transfer", "amount": "40.00",
			"source_payment_id": pay.ID,
		}, 201))
		rf3 := decode[refundResponse](t, finance.request(t, "POST", refundsPath+"/"+rf3Draft.ID.String()+"/post", nil, 200))
		require.Equal(t, "RF-000003", *rf3.RefundNumber)
		payAfterRf3 := decode[vendorPaymentResponse](t, finance.request(t, "GET", vendorPaymentsPath+"/"+pay.ID.String(), nil, 200))
		require.Equal(t, "80.00", payAfterRf3.UnappliedAmount)

		// Verify vendor refund journal entry: Debit Bank 40.00, Credit AP 40.00 (partner_id=vend)
		je3 := decode[accounting.JournalEntryDetail](t, finance.request(t, "GET", "/api/v1/journal-entries/"+rf3.JournalEntryID.String(), nil, 200))
		require.Equal(t, "refund", je3.SourceType)
		require.Equal(t, bank.ID, je3.Lines[0].AccountID)
		require.Equal(t, "40.00", je3.Lines[0].Debit)
		require.Equal(t, ap.ID, je3.Lines[1].AccountID)
		require.Equal(t, "40.00", je3.Lines[1].Credit)
		require.Equal(t, vend.ID, *je3.Lines[1].PartnerID)

		// Allocating 85.00 from payment (remainder 80.00) is rejected; voiding payment is refused with 409 has_refunds
		finance.failure(t, "POST", vendorPaymentsPath+"/"+pay.ID.String()+"/allocations", map[string]any{
			"bill_id": bill.ID, "amount": "85.00",
		}, 409, "conflict")
		admin.failure(t, "POST", vendorPaymentsPath+"/"+pay.ID.String()+"/void", map[string]any{"reason": "Has refund"}, 409, "has_refunds")

		// 4) Vendor refund of 20.00 against debit note (60.00 -> 40.00 remainder)
		rf4Draft := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": vend.ID, "refund_date": "2047-01-14",
			"account_id": bank.ID, "payment_method": "cash", "amount": "20.00",
			"source_debit_note_id": dn.ID,
		}, 201))
		rf4 := decode[refundResponse](t, finance.request(t, "POST", refundsPath+"/"+rf4Draft.ID.String()+"/post", nil, 200))
		require.Equal(t, "RF-000004", *rf4.RefundNumber)
		dnAfterRf4 := decode[debitNoteResponse](t, finance.request(t, "GET", debitNotesPath+"/"+dn.ID.String(), nil, 200))
		require.Equal(t, "40.00", dnAfterRf4.UnappliedAmount)
		admin.failure(t, "POST", debitNotesPath+"/"+dn.ID.String()+"/void", map[string]any{"reason": "Has refund"}, 409, "has_refunds")

		// Vendor balance: bill = 100.00; unapplied credits = (120-40) + (60-20) = 80 + 40 = 120.00; net = -20.00
		vendBal := decode[vendorBalanceResponse](t, finance.request(t, "GET", vendorsPath+"/"+vend.ID.String()+"/balance", nil, 200))
		require.Equal(t, "100.00", vendBal.BillsOutstanding)
		require.Equal(t, "120.00", vendBal.UnappliedCredits)
		require.Equal(t, "-20.00", vendBal.NetBalance)

		// Cross-tenant isolation & RLS
		other.failure(t, "GET", refundsPath+"/"+rf1.ID.String(), nil, 404, "not_found")
		otherList := decode[refundPage](t, other.request(t, "GET", refundsPath+"?company_id="+companyID.String(), nil, 200))
		require.Empty(t, otherList.Items)

		var rlsCount int
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: uuid.New().String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM partners.refunds`).Scan(&rlsCount)
		}))
		require.Equal(t, 0, rlsCount)
	})

	t.Run("raw SQL trigger backstop rejects refund exceeding remainder", func(t *testing.T) {
		// dn has 40.00 remainder; inserting a posted refund of 50.00 via raw SQL must fail trigger.
		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			var jeID uuid.UUID
			if e := tx.QueryRow(t.Context(), `SELECT id FROM accounting.journal_entries WHERE company_id = $1 LIMIT 1`, companyID).Scan(&jeID); e != nil {
				return e
			}
			var rfID uuid.UUID
			if e := tx.QueryRow(t.Context(), `
				INSERT INTO partners.refunds (
					company_id, direction, vendor_id, refund_date, account_id,
					payment_method, amount, source_debit_note_id, created_by
				) VALUES ($1, 'vendor', $2, '2047-01-15', $3, 'cash', 50.00, $4, $5)
				RETURNING id
			`, companyID, vend.ID, bank.ID, dn.ID, financeID).Scan(&rfID); e != nil {
				return e
			}
			_, e := tx.Exec(t.Context(), `
				UPDATE partners.refunds
				SET status = 'posted', refund_number = 'RF-999999', number_seq = 999999,
				    journal_entry_id = $3, posted_by = $4, posted_at = now()
				WHERE company_id = $1 AND id = $2
			`, companyID, rfID, jeID, financeID)
			return e
		})
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "23514", pgErr.Code)
	})

	t.Run("concurrency: refund and allocation racing on the same source cannot exceed remainder", func(t *testing.T) {
		// rct currently has 40.00 remainder (150 - 60 refunded - 50 allocated).
		// Race a 30.00 refund against a 30.00 allocation to inv (which has 50.00 balance due).
		rfRace := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cust.ID, "refund_date": "2047-01-16",
			"account_id": bank.ID, "payment_method": "cash", "amount": "30.00",
			"source_receipt_id": rct.ID,
		}, 201))

		var wg sync.WaitGroup
		var rfCode, allocCode int
		wg.Add(2)
		go func() {
			defer wg.Done()
			res := finance.send(t.Context(), "POST", refundsPath+"/"+rfRace.ID.String()+"/post", nil)
			rfCode = res.Code
		}()
		go func() {
			defer wg.Done()
			res := finance.send(t.Context(), "POST", "/api/v1/receipts/"+rct.ID.String()+"/allocations", map[string]any{
				"invoice_id": inv.ID, "amount": "30.00",
			})
			allocCode = res.Code
		}()
		wg.Wait()

		require.ElementsMatch(t, []int{200, 409}, []int{rfCode, allocCode})
	})

	t.Run("customer statement, aging unapplied credits, and as_of rules", func(t *testing.T) {
		// Customer statement over 2047-01-01..2047-01-31 shows posted refund (rf1) and voided refund (rf2 + refund_void).
		stmt := decode[struct {
			OpeningBalance string `json:"opening_balance"`
			ClosingBalance string `json:"closing_balance"`
			Lines          []struct {
				Type           string `json:"type"`
				DocumentNumber string `json:"document_number"`
				Debit          string `json:"debit"`
				Credit         string `json:"credit"`
				RunningBalance string `json:"running_balance"`
			} `json:"lines"`
		}](t, finance.request(t, "GET", customersPath+"/"+cust.ID.String()+"/statement?from=2047-01-01&to=2047-01-31", nil, 200))
		require.Equal(t, "0.00", stmt.OpeningBalance)
		var sawRF1, sawRF2, sawRF2Void bool
		for _, l := range stmt.Lines {
			if l.Type == "refund" && l.DocumentNumber == "RF-000001" {
				sawRF1 = true
				require.Equal(t, "60.00", l.Debit)
			}
			if l.Type == "refund" && l.DocumentNumber == "RF-000002" {
				sawRF2 = true
				require.Equal(t, "30.00", l.Debit)
			}
			if l.Type == "refund_void" && l.DocumentNumber == "RF-000002" {
				sawRF2Void = true
				require.Equal(t, "30.00", l.Credit)
			}
		}
		require.True(t, sawRF1 && sawRF2 && sawRF2Void)
		require.NotEmpty(t, stmt.Lines)
		require.Equal(t, stmt.ClosingBalance, stmt.Lines[len(stmt.Lines)-1].RunningBalance)

		// Dedicated customer for deterministic as_of aging & balance checks:
		// 2047-01-03: receipt 200.00; 2047-01-10: refund A 50.00; 2047-01-12: refund B 40.00 (voided on 2047-01-15).
		cAsOf := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{"name": "AsOf Customer"}, 201))
		rAsOfDraft := decode[idResult](t, finance.request(t, "POST", "/api/v1/receipts", map[string]any{
			"customer_id": cAsOf.ID, "receipt_date": "2047-01-03", "account_id": bank.ID,
			"payment_method": "cash", "amount_received": "200.00",
		}, 201))
		rAsOf := decode[idResult](t, finance.request(t, "POST", "/api/v1/receipts/"+rAsOfDraft.ID.String()+"/post", nil, 200))

		rfADraft := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cAsOf.ID, "refund_date": "2047-01-10",
			"account_id": bank.ID, "payment_method": "cash", "amount": "50.00", "source_receipt_id": rAsOf.ID,
		}, 201))
		finance.request(t, "POST", refundsPath+"/"+rfADraft.ID.String()+"/post", nil, 200)

		rfBDraft := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cAsOf.ID, "refund_date": "2047-01-12",
			"account_id": bank.ID, "payment_method": "cash", "amount": "40.00", "source_receipt_id": rAsOf.ID,
		}, 201))
		rfB := decode[refundResponse](t, finance.request(t, "POST", refundsPath+"/"+rfBDraft.ID.String()+"/post", nil, 200))
		admin.request(t, "POST", refundsPath+"/"+rfB.ID.String()+"/void", map[string]any{
			"reason": "Voided later", "void_date": "2047-01-15",
		}, 200)

		agingUnappliedAt := func(asOf string) string {
			rep := decode[struct {
				Items []struct {
					UnappliedCredits string `json:"unapplied_credits"`
				} `json:"items"`
			}](t, finance.request(t, "GET", "/api/v1/reports/receivables-aging?as_of="+asOf+"&customer_id="+cAsOf.ID.String(), nil, 200))
			require.Len(t, rep.Items, 1)
			return rep.Items[0].UnappliedCredits
		}
		recCustomerBalAt := func(asOf string) string {
			rec := decode[struct {
				Reconciled bool `json:"reconciled"`
				Items      []struct {
					CustomerID      uuid.UUID `json:"customer_id"`
					CustomerBalance string    `json:"customer_balance"`
				} `json:"items"`
			}](t, finance.request(t, "GET", "/api/v1/reports/receivables-reconciliation?as_of="+asOf, nil, 200))
			require.True(t, rec.Reconciled)
			for _, it := range rec.Items {
				if it.CustomerID == cAsOf.ID {
					return it.CustomerBalance
				}
			}
			return "0.00"
		}

		// as_of = 2047-01-09: both refunds dated after as_of -> ignored.
		require.Equal(t, "200.00", agingUnappliedAt("2047-01-09"))
		require.Equal(t, "-200.00", recCustomerBalAt("2047-01-09"))

		// as_of = 2047-01-13: rfA (50) and rfB (40, voided on 2047-01-15 after as_of) are both counted.
		require.Equal(t, "110.00", agingUnappliedAt("2047-01-13"))
		require.Equal(t, "-110.00", recCustomerBalAt("2047-01-13"))

		// as_of = 2047-01-15: rfB was voided on 2047-01-15 -> NOT counted (only rfA=50 is counted).
		require.Equal(t, "150.00", agingUnappliedAt("2047-01-15"))
		require.Equal(t, "-150.00", recCustomerBalAt("2047-01-15"))
	})

	t.Run("concurrency: two refunds racing on the same customer or vendor source", func(t *testing.T) {
		// Customer source: cn currently has 80.00 remainder. Race two 60.00 refunds.
		cnRf1 := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cust.ID, "refund_date": "2047-01-17",
			"account_id": bank.ID, "payment_method": "cash", "amount": "60.00", "source_credit_note_id": cn.ID,
		}, 201))
		cnRf2 := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cust.ID, "refund_date": "2047-01-17",
			"account_id": bank.ID, "payment_method": "cash", "amount": "60.00", "source_credit_note_id": cn.ID,
		}, 201))

		var wg sync.WaitGroup
		cCodes := make([]int, 2)
		for i, id := range []uuid.UUID{cnRf1.ID, cnRf2.ID} {
			wg.Add(1)
			go func(idx int, rid uuid.UUID) {
				defer wg.Done()
				cCodes[idx] = finance.send(t.Context(), "POST", refundsPath+"/"+rid.String()+"/post", nil).Code
			}(i, id)
		}
		wg.Wait()
		require.ElementsMatch(t, []int{200, 409}, cCodes)

		// Vendor source: pay currently has 80.00 remainder. Race two 60.00 refunds.
		payRf1 := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": vend.ID, "refund_date": "2047-01-17",
			"account_id": bank.ID, "payment_method": "cash", "amount": "60.00", "source_payment_id": pay.ID,
		}, 201))
		payRf2 := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": vend.ID, "refund_date": "2047-01-17",
			"account_id": bank.ID, "payment_method": "cash", "amount": "60.00", "source_payment_id": pay.ID,
		}, 201))

		vCodes := make([]int, 2)
		for i, id := range []uuid.UUID{payRf1.ID, payRf2.ID} {
			wg.Add(1)
			go func(idx int, rid uuid.UUID) {
				defer wg.Done()
				vCodes[idx] = finance.send(t.Context(), "POST", refundsPath+"/"+rid.String()+"/post", nil).Code
			}(i, id)
		}
		wg.Wait()
		require.ElementsMatch(t, []int{200, 409}, vCodes)
	})

	t.Run("failed post consumes no RF number, leaves no audit row, and rejects foreign sources", func(t *testing.T) {
		// Find current max number_seq across posted/void refunds.
		var maxSeq int64
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT COALESCE(max(number_seq), 0) FROM partners.refunds WHERE company_id = $1`, companyID).Scan(&maxSeq)
		}))

		// Closed period (2047-02-05) fails post, consumes no RF number, and leaves no refund_posted audit row.
		closedDraft := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": vend.ID, "refund_date": "2047-02-05",
			"account_id": bank.ID, "payment_method": "cash", "amount": "10.00", "source_debit_note_id": dn.ID,
		}, 201))
		failRes := finance.send(t.Context(), "POST", refundsPath+"/"+closedDraft.ID.String()+"/post", nil)
		require.Equal(t, 409, failRes.Code)

		var auditCount int
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `
				SELECT count(*) FROM audit.audit_logs
				WHERE company_id = $1 AND entity_id = $2 AND action = 'refund_posted'
			`, companyID, closedDraft.ID).Scan(&auditCount)
		}))
		require.Equal(t, 0, auditCount)

		// Next successful refund gets maxSeq + 1 (no gap).
		okDraft := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": vend.ID, "refund_date": "2047-01-18",
			"account_id": bank.ID, "payment_method": "cash", "amount": "10.00", "source_debit_note_id": dn.ID,
		}, 201))
		okPosted := decode[refundResponse](t, finance.request(t, "POST", refundsPath+"/"+okDraft.ID.String()+"/post", nil, 200))
		require.NotNil(t, okPosted.NumberSeq)
		require.Equal(t, maxSeq+1, *okPosted.NumberSeq)

		// Foreign company's receipt or payment cannot be used as a source.
		otherCust := decode[customerResponse](t, other.request(t, "POST", customersPath, map[string]any{"name": "Other Cust"}, 201))
		otherVend := decode[vendorResponse](t, other.request(t, "POST", vendorsPath, map[string]any{"name": "Other Vend"}, 201))
		foreignRctRes := other.send(t.Context(), "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": otherCust.ID, "refund_date": "2047-01-18",
			"account_id": otherBank.ID, "payment_method": "cash", "amount": "10.00", "source_receipt_id": rct.ID,
		})
		require.Contains(t, []int{400, 404, 409}, foreignRctRes.Code)
		foreignPayRes := other.send(t.Context(), "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": otherVend.ID, "refund_date": "2047-01-18",
			"account_id": otherBank.ID, "payment_method": "cash", "amount": "10.00", "source_payment_id": pay.ID,
		})
		require.Contains(t, []int{400, 404, 409}, foreignPayRes.Code)
	})
}

func assertRefundAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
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
