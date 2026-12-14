package partners_test

import (
	"fmt"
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

const (
	receiptsPath    = "/api/v1/receipts"
	allocationsPath = "/api/v1/allocations"
)

type allocationResponse struct {
	ID           uuid.UUID  `json:"id"`
	CustomerID   uuid.UUID  `json:"customer_id"`
	InvoiceID    uuid.UUID  `json:"invoice_id"`
	ReceiptID    *uuid.UUID `json:"receipt_id"`
	CreditNoteID *uuid.UUID `json:"credit_note_id"`
	Amount       string     `json:"amount"`
	Status       string     `json:"status"`
	AppliedOn    string     `json:"applied_on"`
	ReversedOn   *string    `json:"reversed_on"`
}

type receiptResponse struct {
	ID                uuid.UUID            `json:"id"`
	CompanyID         uuid.UUID            `json:"company_id"`
	CustomerID        uuid.UUID            `json:"customer_id"`
	ReceiptNumber     *string              `json:"receipt_number"`
	NumberSeq         *int64               `json:"number_seq"`
	ReceiptDate       string               `json:"receipt_date"`
	AccountID         uuid.UUID            `json:"account_id"`
	PaymentMethod     string               `json:"payment_method"`
	Reference         string               `json:"reference"`
	AmountReceived    string               `json:"amount_received"`
	WithholdingAmount string               `json:"withholding_amount"`
	TotalSettled      string               `json:"total_settled"`
	ForceWithholding  bool                 `json:"force_withholding"`
	Status            string               `json:"status"`
	JournalEntryID    *uuid.UUID           `json:"journal_entry_id"`
	VoidEntryID       *uuid.UUID           `json:"void_entry_id"`
	Version           int32                `json:"version"`
	AmountAllocated   string               `json:"amount_allocated"`
	UnappliedAmount   string               `json:"unapplied_amount"`
	Allocations       []allocationResponse `json:"allocations"`
}

type receiptPage struct {
	Items    []receiptResponse `json:"items"`
	Page     int32             `json:"page"`
	PageSize int32             `json:"page_size"`
}

func TestReceiptsAndAllocations(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "rct-admin@example.test")
	other, _ := f.admin(t, "rct-other@example.test")

	finance, financeID := f.user(t, "rct-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "rct-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	whtRec := createTestAccount(t, admin, "1300", "Withholding Receivable", "asset", true)
	rev := createTestAccount(t, admin, "4100", "Sales Revenue", "revenue", true)

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)
	admin.request(t, "PUT", "/api/v1/account-mappings/withholding_receivable", map[string]any{"account_id": whtRec.ID}, 200)

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2044", "start_date": "2044-01-01", "end_date": "2044-12-31", "mode": "monthly",
	}, 201)

	cust := decode[customerResponse](t, finance.request(t, "POST", customersPath, map[string]any{
		"name": "Regular Customer", "is_withholding_agent": false,
	}, 201))
	whtCust := decode[customerResponse](t, finance.request(t, "POST", customersPath, map[string]any{
		"name": "WHT Agent Customer", "is_withholding_agent": true,
	}, 201))
	inactiveCust := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{
		"name": "Inactive Customer",
	}, 201))
	admin.request(t, "POST", customersPath+"/"+inactiveCust.ID.String()+"/deactivate", nil, 200)

	postInv := func(custID uuid.UUID, amount string) invoiceResponse {
		d := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": custID, "invoice_date": "2044-01-10",
			"lines": []map[string]any{{"description": "Sale", "quantity": "1", "unit_price": amount, "account_id": rev.ID}},
		}, 201))
		return decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath+"/"+d.ID.String()+"/post", nil, 200))
	}

	inv1 := postInv(cust.ID, "100.00")
	inv2 := postInv(cust.ID, "200.00")
	whtInv := postInv(whtCust.ID, "500.00")

	t.Run("full, partial, overpayment, and post-posting allocation", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", receiptsPath, nil, 401)
		platform.failure(t, "GET", receiptsPath, nil, 403, "forbidden")

		// Partial allocation + overpayment leaving unapplied credit: receipt 150.00, allocate 60.00 to inv1
		createRes := finance.request(t, "POST", receiptsPath, map[string]any{
			"customer_id":     cust.ID,
			"receipt_date":    "2044-01-15",
			"account_id":      cash.ID,
			"payment_method":  "bank_transfer",
			"reference":       "FT-001",
			"amount_received": "150.00",
			"allocations": []map[string]any{
				{"invoice_id": inv1.ID, "amount": "60.00"},
			},
		}, 201)
		draft := decode[receiptResponse](t, createRes)
		require.Equal(t, "draft", draft.Status)
		require.Len(t, draft.Allocations, 1)
		require.Equal(t, "pending", draft.Allocations[0].Status)
		assertReceiptAudit(t, f, companyID, createRes, "receipt_created", draft.ID)

		// Post receipt -> RCT-000001
		postRes := finance.request(t, "POST", receiptsPath+"/"+draft.ID.String()+"/post", nil, 200)
		posted := decode[receiptResponse](t, postRes)
		require.Equal(t, "posted", posted.Status)
		require.Equal(t, "RCT-000001", *posted.ReceiptNumber)
		require.Equal(t, "60.00", posted.AmountAllocated)
		require.Equal(t, "90.00", posted.UnappliedAmount)
		require.Equal(t, "active", posted.Allocations[0].Status)
		assertReceiptAudit(t, f, companyID, postRes, "receipt_posted", draft.ID)

		// Verify inv1 is partially_paid with balance_due 40.00
		inv1After := decode[invoiceResponse](t, finance.request(t, "GET", invoicesPath+"/"+inv1.ID.String(), nil, 200))
		require.Equal(t, "60.00", inv1After.AmountAllocated)
		require.Equal(t, "40.00", inv1After.BalanceDue)
		require.Equal(t, "partially_paid", inv1After.PaymentStatus)

		// Customer balance: invoices_outstanding = 40 + 200 = 240, unapplied_credits = 90, net = 150
		bal := decode[customerBalanceResponse](t, finance.request(t, "GET", customersPath+"/"+cust.ID.String()+"/balance", nil, 200))
		require.Equal(t, "240.00", bal.InvoicesOutstanding)
		require.Equal(t, "90.00", bal.UnappliedCredits)
		require.Equal(t, "150.00", bal.NetBalance)

		// Voiding inv1 is refused while it has active allocations
		admin.failure(t, "POST", invoicesPath+"/"+inv1.ID.String()+"/void", map[string]any{
			"reason": "Blocked by allocation", "void_date": "2044-01-16",
		}, 409, "conflict")

		// Allocating more than inv1 balance_due (40.00) or receipt unapplied (90.00) is rejected
		finance.failure(t, "POST", receiptsPath+"/"+posted.ID.String()+"/allocations", map[string]any{
			"invoice_id": inv1.ID, "amount": "40.01",
		}, 409, "conflict")
		finance.failure(t, "POST", receiptsPath+"/"+posted.ID.String()+"/allocations", map[string]any{
			"invoice_id": inv2.ID, "amount": "90.01",
		}, 409, "conflict")

		// Allocate remaining 40.00 to inv1 -> inv1 becomes paid; 50.00 to inv2
		alloc1 := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath+"/"+posted.ID.String()+"/allocations", map[string]any{
			"invoice_id": inv1.ID, "amount": "40.00",
		}, 200))
		require.Equal(t, "100.00", alloc1.AmountAllocated)
		require.Equal(t, "50.00", alloc1.UnappliedAmount)

		inv1Paid := decode[invoiceResponse](t, finance.request(t, "GET", invoicesPath+"/"+inv1.ID.String(), nil, 200))
		require.Equal(t, "paid", inv1Paid.PaymentStatus)
		require.Equal(t, "0.00", inv1Paid.BalanceDue)

		// Reverse a single allocation
		allocID := alloc1.Allocations[1].ID
		revAllocRes := finance.request(t, "DELETE", allocationsPath+"/"+allocID.String(), nil, 200)
		revAlloc := decode[allocationResponse](t, revAllocRes)
		require.Equal(t, "reversed", revAlloc.Status)
		require.NotNil(t, revAlloc.ReversedOn)
		assertAllocationAudit(t, f, companyID, revAllocRes, "allocation_reversed", allocID)

		inv1Reopened := decode[invoiceResponse](t, finance.request(t, "GET", invoicesPath+"/"+inv1.ID.String(), nil, 200))
		require.Equal(t, "40.00", inv1Reopened.BalanceDue)
		require.Equal(t, "partially_paid", inv1Reopened.PaymentStatus)

		// Void receipt (Admin only) -> reverses journal entry and all active allocations
		finance.failure(t, "POST", receiptsPath+"/"+posted.ID.String()+"/void", map[string]any{
			"reason": "No perm", "void_date": "2044-01-20",
		}, 403, "forbidden")
		voidRes := admin.request(t, "POST", receiptsPath+"/"+posted.ID.String()+"/void", map[string]any{
			"reason": "Bounced transfer", "void_date": "2044-01-20",
		}, 200)
		voided := decode[receiptResponse](t, voidRes)
		require.Equal(t, "void", voided.Status)
		require.NotNil(t, voided.VoidEntryID)
		assertReceiptAudit(t, f, companyID, voidRes, "receipt_voided", posted.ID)

		// inv1 is back to 100.00 unpaid
		inv1AfterVoid := decode[invoiceResponse](t, finance.request(t, "GET", invoicesPath+"/"+inv1.ID.String(), nil, 200))
		require.Equal(t, "0.00", inv1AfterVoid.AmountAllocated)
		require.Equal(t, "100.00", inv1AfterVoid.BalanceDue)
		require.Equal(t, "unpaid", inv1AfterVoid.PaymentStatus)
	})

	t.Run("withholding, inactive customer role check, and journal entry verification", func(t *testing.T) {
		// Regular customer cannot use withholding without Admin force_withholding
		finance.failure(t, "POST", receiptsPath, map[string]any{
			"customer_id": cust.ID, "receipt_date": "2044-01-18", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "98.00", "withholding_amount": "2.00",
		}, 403, "forbidden")
		finance.failure(t, "POST", receiptsPath, map[string]any{
			"customer_id": cust.ID, "receipt_date": "2044-01-18", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "98.00", "withholding_amount": "2.00", "force_withholding": true,
		}, 403, "forbidden")

		// Inactive customer receipt: Finance gets 403, Admin succeeds
		finance.failure(t, "POST", receiptsPath, map[string]any{
			"customer_id": inactiveCust.ID, "receipt_date": "2044-01-18", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "10.00",
		}, 403, "forbidden")
		inactiveRct := decode[receiptResponse](t, admin.request(t, "POST", receiptsPath, map[string]any{
			"customer_id": inactiveCust.ID, "receipt_date": "2044-01-18", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "10.00",
		}, 201))
		admin.request(t, "DELETE", receiptsPath+"/"+inactiveRct.ID.String(), nil, 204)

		// WHT agent customer receipt: 490.00 cash + 10.00 WHT = 500.00 total_settled
		whtDraft := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
			"customer_id": whtCust.ID, "receipt_date": "2044-01-18", "account_id": cash.ID,
			"payment_method": "cheque", "amount_received": "490.00", "withholding_amount": "10.00",
			"allocations": []map[string]any{{"invoice_id": whtInv.ID, "amount": "500.00"}},
		}, 201))
		require.Equal(t, "500.00", whtDraft.TotalSettled)
		whtPosted := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath+"/"+whtDraft.ID.String()+"/post", nil, 200))
		require.Equal(t, "RCT-000002", *whtPosted.ReceiptNumber)

		je := decode[accounting.JournalEntryDetail](t, finance.request(t, "GET", "/api/v1/journal-entries/"+whtPosted.JournalEntryID.String(), nil, 200))
		require.Equal(t, "receipt", je.SourceType)
		require.Equal(t, "500.00", je.TotalDebit)
		require.Equal(t, "500.00", je.TotalCredit)
		require.Len(t, je.Lines, 3)
		require.Equal(t, cash.ID, je.Lines[0].AccountID)
		require.Equal(t, "490.00", je.Lines[0].Debit)
		require.Equal(t, whtRec.ID, je.Lines[1].AccountID)
		require.Equal(t, "10.00", je.Lines[1].Debit)
		require.Equal(t, ar.ID, je.Lines[2].AccountID)
		require.Equal(t, "500.00", je.Lines[2].Credit)
		require.Equal(t, &whtCust.ID, je.Lines[2].PartnerID)

		// Cross-tenant isolation
		other.failure(t, "GET", receiptsPath+"/"+whtPosted.ID.String(), nil, 404, "not_found")
		otherList := decode[receiptPage](t, other.request(t, "GET", receiptsPath+"?company_id="+companyID.String(), nil, 200))
		require.Empty(t, otherList.Items)
	})

	t.Run("raw SQL trigger backstop rejects over-allocation", func(t *testing.T) {
		rct := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
			"customer_id": cust.ID, "receipt_date": "2044-01-19", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "50.00",
		}, 201))
		posted := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath+"/"+rct.ID.String()+"/post", nil, 200))

		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `
				INSERT INTO partners.allocations (company_id, customer_id, invoice_id, receipt_id, amount, status, applied_on, created_by)
				VALUES ($1, $2, $3, $4, 50.01, 'active', '2044-01-19', $5)
			`, companyID, cust.ID, inv1.ID, posted.ID, financeID)
			return err
		})
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "23514", pgErr.Code)

		// Clean up by voiding rct
		admin.request(t, "POST", receiptsPath+"/"+posted.ID.String()+"/void", map[string]any{
			"reason": "Cleanup", "void_date": "2044-01-20",
		}, 200)
	})

	t.Run("concurrency: two receipts allocating to the same invoice cannot over-allocate", func(t *testing.T) {
		targetInv := postInv(cust.ID, "100.00")
		var rctIDs [2]uuid.UUID
		for i := range 2 {
			d := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
				"customer_id": cust.ID, "receipt_date": "2044-01-25", "account_id": cash.ID,
				"payment_method": "cash", "amount_received": "80.00",
				"allocations": []map[string]any{{"invoice_id": targetInv.ID, "amount": "80.00"}},
			}, 201))
			rctIDs[i] = d.ID
		}

		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i := range 2 {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				res := finance.send(t.Context(), "POST", receiptsPath+"/"+rctIDs[idx].String()+"/post", nil)
				codes[idx] = res.Code
			}(i)
		}
		wg.Wait()

		require.ElementsMatch(t, []int{200, 409}, codes)

		// Concurrency: 10 concurrent receipt posts produce gap-free unique numbers
		const n = 10
		drafts := make([]uuid.UUID, n)
		for i := range n {
			d := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
				"customer_id": cust.ID, "receipt_date": "2044-01-25", "account_id": cash.ID,
				"payment_method": "cash", "amount_received": fmt.Sprintf("%d.00", i+1),
			}, 201))
			drafts[i] = d.ID
		}
		seqs := make([]int64, n)
		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				res := finance.send(t.Context(), "POST", receiptsPath+"/"+drafts[idx].String()+"/post", nil)
				require.Equal(t, 200, res.Code, res.Body.String())
				p := decode[receiptResponse](t, res)
				seqs[idx] = *p.NumberSeq
			}(i)
		}
		wg.Wait()
		seen := make(map[int64]bool, n)
		var minSeq, maxSeq int64 = 1<<62 - 1, 0
		for _, s := range seqs {
			require.False(t, seen[s])
			seen[s] = true
			if s < minSeq {
				minSeq = s
			}
			if s > maxSeq {
				maxSeq = s
			}
		}
		require.Equal(t, int64(n-1), maxSeq-minSeq)
	})
}

func assertReceiptAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
	t.Helper()
	var count int
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FROM audit.audit_logs
			WHERE company_id = $1 AND request_id = $2 AND action = $3 AND entity_type = 'receipt' AND entity_id = $4
		`, companyID, response.Header().Get("X-Request-ID"), action, entityID).Scan(&count)
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

func assertAllocationAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
	t.Helper()
	var count int
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FROM audit.audit_logs
			WHERE company_id = $1 AND request_id = $2 AND action = $3 AND entity_type = 'allocation' AND entity_id = $4
		`, companyID, response.Header().Get("X-Request-ID"), action, entityID).Scan(&count)
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
