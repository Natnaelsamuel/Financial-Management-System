package partners_test

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

const (
	vendorPaymentsPath     = "/api/v1/vendor-payments"
	payableAllocationsPath = "/api/v1/payable-allocations"
)

type payableAllocationResponse struct {
	ID          uuid.UUID  `json:"id"`
	CompanyID   uuid.UUID  `json:"company_id"`
	VendorID    uuid.UUID  `json:"vendor_id"`
	BillID      uuid.UUID  `json:"bill_id"`
	PaymentID   *uuid.UUID `json:"payment_id"`
	DebitNoteID *uuid.UUID `json:"debit_note_id"`
	Amount      string     `json:"amount"`
	Status      string     `json:"status"`
	AppliedOn   string     `json:"applied_on"`
	ReversedOn  *string    `json:"reversed_on"`
}

type vendorPaymentResponse struct {
	ID                uuid.UUID                   `json:"id"`
	CompanyID         uuid.UUID                   `json:"company_id"`
	VendorID          uuid.UUID                   `json:"vendor_id"`
	PaymentNumber     *string                     `json:"payment_number"`
	NumberSeq         *int64                      `json:"number_seq"`
	PaymentDate       string                      `json:"payment_date"`
	AccountID         uuid.UUID                   `json:"account_id"`
	PaymentMethod     string                      `json:"payment_method"`
	Reference         string                      `json:"reference"`
	AmountPaid        string                      `json:"amount_paid"`
	WithholdingAmount string                      `json:"withholding_amount"`
	TotalSettled      string                      `json:"total_settled"`
	Status            string                      `json:"status"`
	JournalEntryID    *uuid.UUID                  `json:"journal_entry_id"`
	Notes             string                      `json:"notes"`
	VoidEntryID       *uuid.UUID                  `json:"void_entry_id"`
	VoidReason        *string                     `json:"void_reason"`
	Version           int32                       `json:"version"`
	AmountAllocated   string                      `json:"amount_allocated"`
	UnappliedAmount   string                      `json:"unapplied_amount"`
	Allocations       []payableAllocationResponse `json:"allocations"`
}

type vendorPaymentPage struct {
	Items    []vendorPaymentResponse `json:"items"`
	Page     int32                   `json:"page"`
	PageSize int32                   `json:"page_size"`
}

func TestVendorPaymentsAndAllocations(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "pay-admin@example.test")
	other, _ := f.admin(t, "pay-other@example.test")

	finance, financeID := f.user(t, "pay-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "pay-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	// Accounts & mappings
	bank := createTestAccount(t, admin, "1020", "Bank", "asset", true)
	ap := createTestAccount(t, admin, "2000", "Accounts Payable", "liability", true)
	whtPay := createTestAccount(t, admin, "2200", "Withholding Payable", "liability", true)
	exp := createTestAccount(t, admin, "5100", "Supplies Expense", "expense", true)
	otherBank := createTestAccount(t, other, "1020", "Other Bank", "asset", true)

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)
	// Deliberately delay withholding_payable mapping until after verifying missing-mapping rejection.

	// Fiscal year 2045-01 open
	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2045", "start_date": "2045-01-01", "end_date": "2045-01-31", "mode": "monthly",
	}, 201)

	// Vendors
	vendor := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{
		"name": "Addis Hardware PLC", "payment_terms_days": 30,
	}, 201))
	inactiveVendor := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{
		"name": "Inactive Supplier",
	}, 201))
	admin.request(t, "POST", vendorsPath+"/"+inactiveVendor.ID.String()+"/deactivate", nil, 200)

	// Two posted bills: B1 = 200.00, B2 = 150.00
	createAndPostBill := func(vin, amount string) purchaseBillResponse {
		d := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor.ID, "vendor_invoice_number": vin, "bill_date": "2045-01-05",
			"lines": []map[string]any{{"description": "Goods", "quantity": "1", "unit_price": amount, "account_id": exp.ID}},
		}, 201))
		return decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath+"/"+d.ID.String()+"/post", nil, 200))
	}
	bill1 := createAndPostBill("V-INV-1", "200.00")
	bill2 := createAndPostBill("V-INV-2", "150.00")

	t.Run("full, partial, unapplied prepayment, post-posting allocation, reversal, and void", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", vendorPaymentsPath, nil, 401)
		platform.failure(t, "GET", vendorPaymentsPath, nil, 403, "forbidden")

		// Validation checks
		finance.failure(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-10", "account_id": exp.ID,
			"payment_method": "bank_transfer", "amount_paid": "100.00",
		}, 400, "validation_failed")
		finance.failure(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-10", "account_id": otherBank.ID,
			"payment_method": "bank_transfer", "amount_paid": "100.00",
		}, 400, "validation_failed")
		finance.failure(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-10", "account_id": bank.ID,
			"payment_method": "bank_transfer", "amount_paid": "0.00",
		}, 400, "validation_failed")

		// Over-allocation on draft save is rejected
		finance.failure(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-10", "account_id": bank.ID,
			"payment_method": "bank_transfer", "amount_paid": "100.00",
			"allocations": []map[string]any{{"bill_id": bill1.ID, "amount": "120.00"}},
		}, 409, "conflict")

		// 1) Partial payment on bill1 (100.00 of 200.00)
		p1DraftRes := finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-10", "account_id": bank.ID,
			"payment_method": "bank_transfer", "reference": "TXN-01", "amount_paid": "100.00",
			"allocations": []map[string]any{{"bill_id": bill1.ID, "amount": "100.00"}},
		}, 201)
		p1Draft := decode[vendorPaymentResponse](t, p1DraftRes)
		require.Equal(t, "draft", p1Draft.Status)
		require.Equal(t, "100.00", p1Draft.TotalSettled)
		require.Len(t, p1Draft.Allocations, 1)
		require.Equal(t, "pending", p1Draft.Allocations[0].Status)
		assertPayAudit(t, f, companyID, p1DraftRes, "vendor_payment_created", p1Draft.ID)

		// Edit draft & delete draft test
		tempDraft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-10", "account_id": bank.ID,
			"payment_method": "cash", "amount_paid": "50.00",
		}, 201))
		updDraft := decode[vendorPaymentResponse](t, finance.request(t, "PUT", vendorPaymentsPath+"/"+tempDraft.ID.String(), map[string]any{
			"version": tempDraft.Version, "vendor_id": vendor.ID, "payment_date": "2045-01-10",
			"account_id": bank.ID, "payment_method": "cash", "amount_paid": "60.00",
		}, 200))
		require.Equal(t, "60.00", updDraft.AmountPaid)
		delRes := finance.request(t, "DELETE", vendorPaymentsPath+"/"+tempDraft.ID.String(), nil, 204)
		assertPayAudit(t, f, companyID, delRes, "vendor_payment_deleted", tempDraft.ID)

		// Post p1 -> PAY-000001
		p1PostRes := finance.request(t, "POST", vendorPaymentsPath+"/"+p1Draft.ID.String()+"/post", nil, 200)
		p1 := decode[vendorPaymentResponse](t, p1PostRes)
		require.Equal(t, "posted", p1.Status)
		require.Equal(t, "PAY-000001", *p1.PaymentNumber)
		require.Equal(t, "100.00", p1.AmountAllocated)
		require.Equal(t, "0.00", p1.UnappliedAmount)
		require.Equal(t, "active", p1.Allocations[0].Status)
		assertPayAudit(t, f, companyID, p1PostRes, "vendor_payment_posted", p1.ID)

		// Bill1 is now partially_paid (balance_due = 100.00) and cannot be voided while active allocations exist
		b1Check := decode[purchaseBillResponse](t, finance.request(t, "GET", purchaseBillsPath+"/"+bill1.ID.String(), nil, 200))
		require.Equal(t, "100.00", b1Check.AmountAllocated)
		require.Equal(t, "100.00", b1Check.BalanceDue)
		require.Equal(t, "partially_paid", b1Check.PaymentStatus)
		admin.failure(t, "POST", purchaseBillsPath+"/"+bill1.ID.String()+"/void", map[string]any{"reason": "Alloc exists"}, 409, "conflict")

		// 2) Prepayment with no initial allocations (250.00), then post-posting allocate 100.00 to bill1 (full) and 50.00 to bill2 (partial)
		p2Draft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-12", "account_id": bank.ID,
			"payment_method": "cheque", "amount_paid": "250.00",
		}, 201))
		p2 := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+p2Draft.ID.String()+"/post", nil, 200))
		require.Equal(t, "PAY-000002", *p2.PaymentNumber)
		require.Equal(t, "0.00", p2.AmountAllocated)
		require.Equal(t, "250.00", p2.UnappliedAmount)

		balMid := decode[vendorBalanceResponse](t, finance.request(t, "GET", vendorsPath+"/"+vendor.ID.String()+"/balance", nil, 200))
		require.Equal(t, "250.00", balMid.BillsOutstanding) // bill1 100 + bill2 150
		require.Equal(t, "250.00", balMid.UnappliedCredits)
		require.Equal(t, "0.00", balMid.NetBalance)

		// Exceeding bill1 balance_due (100.00) is rejected
		finance.failure(t, "POST", vendorPaymentsPath+"/"+p2.ID.String()+"/allocations", map[string]any{
			"bill_id": bill1.ID, "amount": "100.01",
		}, 409, "conflict")

		// Allocate 100.00 to bill1 (now paid) and 50.00 to bill2 (now partially_paid, 100.00 left)
		p2 = decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+p2.ID.String()+"/allocations", map[string]any{
			"bill_id": bill1.ID, "amount": "100.00",
		}, 200))
		p2 = decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+p2.ID.String()+"/allocations", map[string]any{
			"bill_id": bill2.ID, "amount": "50.00",
		}, 200))
		require.Equal(t, "150.00", p2.AmountAllocated)
		require.Equal(t, "100.00", p2.UnappliedAmount)

		b1Paid := decode[purchaseBillResponse](t, finance.request(t, "GET", purchaseBillsPath+"/"+bill1.ID.String(), nil, 200))
		require.Equal(t, "paid", b1Paid.PaymentStatus)
		require.Equal(t, "0.00", b1Paid.BalanceDue)

		// Reverse a single allocation (the 50.00 on bill2)
		allocToRev := p2.Allocations[1].ID
		revAllocRes := finance.request(t, "DELETE", payableAllocationsPath+"/"+allocToRev.String(), nil, 200)
		revAlloc := decode[payableAllocationResponse](t, revAllocRes)
		require.Equal(t, "reversed", revAlloc.Status)
		require.NotNil(t, revAlloc.ReversedOn)
		assertPayAudit(t, f, companyID, revAllocRes, "payable_allocation_reversed", allocToRev)

		b2AfterRev := decode[purchaseBillResponse](t, finance.request(t, "GET", purchaseBillsPath+"/"+bill2.ID.String(), nil, 200))
		require.Equal(t, "150.00", b2AfterRev.BalanceDue)

		// Void p2 (Admin only): reverses its journal entry and remaining active allocations, reopening bill1
		finance.failure(t, "POST", vendorPaymentsPath+"/"+p2.ID.String()+"/void", map[string]any{"reason": "No"}, 403, "forbidden")
		voidRes := admin.request(t, "POST", vendorPaymentsPath+"/"+p2.ID.String()+"/void", map[string]any{
			"reason": "Bounced cheque", "void_date": "2045-01-13",
		}, 200)
		voidedP2 := decode[vendorPaymentResponse](t, voidRes)
		require.Equal(t, "void", voidedP2.Status)
		require.Equal(t, "0.00", voidedP2.UnappliedAmount)
		require.NotNil(t, voidedP2.VoidEntryID)
		assertPayAudit(t, f, companyID, voidRes, "vendor_payment_voided", p2.ID)

		b1Reopened := decode[purchaseBillResponse](t, finance.request(t, "GET", purchaseBillsPath+"/"+bill1.ID.String(), nil, 200))
		require.Equal(t, "100.00", b1Reopened.BalanceDue)
		require.Equal(t, "partially_paid", b1Reopened.PaymentStatus)
	})

	t.Run("withholding, inactive vendor admin-only rule, and journal verification", func(t *testing.T) {
		// Inactive vendor: Finance cannot create, Admin can
		finance.failure(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": inactiveVendor.ID, "payment_date": "2045-01-14", "account_id": bank.ID,
			"payment_method": "cash", "amount_paid": "50.00",
		}, 403, "forbidden")
		adminInactive := decode[vendorPaymentResponse](t, admin.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": inactiveVendor.ID, "payment_date": "2045-01-14", "account_id": bank.ID,
			"payment_method": "cash", "amount_paid": "50.00",
		}, 201))
		require.Equal(t, "draft", adminInactive.Status)

		// Withholding payment fails when withholding_payable mapping is missing (consumes no number)
		whtDraft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-15", "account_id": bank.ID,
			"payment_method": "bank_transfer", "amount_paid": "98.00", "withholding_amount": "2.00",
			"allocations": []map[string]any{{"bill_id": bill1.ID, "amount": "100.00"}},
		}, 201))
		require.Equal(t, "100.00", whtDraft.TotalSettled)
		finance.failure(t, "POST", vendorPaymentsPath+"/"+whtDraft.ID.String()+"/post", nil, 400, "validation_failed")

		// Configure withholding_payable mapping and post -> PAY-000003 (no gap)
		admin.request(t, "PUT", "/api/v1/account-mappings/withholding_payable", map[string]any{"account_id": whtPay.ID}, 200)
		whtPosted := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+whtDraft.ID.String()+"/post", nil, 200))
		require.Equal(t, "PAY-000003", *whtPosted.PaymentNumber)
		require.Equal(t, "100.00", whtPosted.TotalSettled)

		je := decode[accounting.JournalEntryDetail](t, finance.request(t, "GET", "/api/v1/journal-entries/"+whtPosted.JournalEntryID.String(), nil, 200))
		require.Equal(t, "vendor_payment", je.SourceType)
		require.Len(t, je.Lines, 3)
		// Debit AP 100.00 with partner_id, Credit Bank 98.00, Credit Withholding Payable 2.00
		require.Equal(t, ap.ID, je.Lines[0].AccountID)
		require.Equal(t, "100.00", je.Lines[0].Debit)
		require.NotNil(t, je.Lines[0].PartnerID)
		require.Equal(t, vendor.ID, *je.Lines[0].PartnerID)
		require.Equal(t, bank.ID, je.Lines[1].AccountID)
		require.Equal(t, "98.00", je.Lines[1].Credit)
		require.Equal(t, whtPay.ID, je.Lines[2].AccountID)
		require.Equal(t, "2.00", je.Lines[2].Credit)

		// Verify withholding_payable ledger balance equals 2.00
		var ledger struct {
			ClosingBalance string `json:"closing_balance"`
		}
		ledger = decode[struct {
			ClosingBalance string `json:"closing_balance"`
		}](t, finance.request(t, "GET", "/api/v1/accounts/"+whtPay.ID.String()+"/ledger", nil, 200))
		require.Equal(t, "2.00", ledger.ClosingBalance)
	})

	t.Run("void refused when payment has posted refund", func(t *testing.T) {
		p := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-16", "account_id": bank.ID,
			"payment_method": "cash", "amount_paid": "25.00",
		}, 201))
		p = decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+p.ID.String()+"/post", nil, 200))

		logger := slog.New(slog.DiscardHandler)
		companies := company.NewService(f.pool, false)
		users := auth.NewService(f.pool, []byte("chart-test-signing-key-for-test-users"), true, f.mail, companies, "https://example.test")
		acctSvc := accounting.NewService(f.pool, companies)
		partSvc := partners.NewService(f.pool, companies, acctSvc, partners.WithPaymentRefundChecker(func(_ context.Context, _ pgx.Tx, cid, pid uuid.UUID) (bool, error) {
			return cid == companyID && pid == p.ID, nil
		}))
		router := httpapi.New(logger, f.pool.Ping)
		sessions := auth.NewHandler(users, logger)
		sessions.Register(router)
		companyHandler := company.NewHandler(companies, sessions, users, f.mail, logger)
		companyHandler.Register(router)
		partners.NewHandler(partSvc, logger).Register(router, sessions.Authenticate, companyHandler)

		refAdmin := newClient(t, router)
		refAdmin.request(t, "POST", "/api/v1/auth/login", map[string]string{
			"email": "pay-admin@example.test", "password": "Test account password 123",
		}, 200)
		refAdmin.selectCompany(t, companyID)
		refAdmin.failure(t, "POST", vendorPaymentsPath+"/"+p.ID.String()+"/void", map[string]any{"reason": "Refunded"}, 409, "conflict")
	})

	t.Run("raw SQL trigger backstop rejects over-allocation", func(t *testing.T) {
		p := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-17", "account_id": bank.ID,
			"payment_method": "cash", "amount_paid": "200.00",
		}, 201))
		p = decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+p.ID.String()+"/post", nil, 200))

		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			_, e := tx.Exec(t.Context(), `
				INSERT INTO partners.payable_allocations (company_id, vendor_id, bill_id, payment_id, amount, status, applied_on, created_by)
				VALUES ($1, $2, $3, $4, 160.00, 'active', '2045-01-17', $5)
			`, companyID, vendor.ID, bill2.ID, p.ID, financeID)
			return e
		})
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "23514", pgErr.Code)
	})

	t.Run("concurrency: two payments allocating to the same bill cannot over-allocate", func(t *testing.T) {
		// bill2 still has 150.00 balance due; two 100.00 payments try to allocate 100.00 each concurrently.
		pA := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-18", "account_id": bank.ID,
			"payment_method": "bank_transfer", "amount_paid": "100.00",
		}, 201))
		pA = decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+pA.ID.String()+"/post", nil, 200))

		pB := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vendor.ID, "payment_date": "2045-01-18", "account_id": bank.ID,
			"payment_method": "bank_transfer", "amount_paid": "100.00",
		}, 201))
		pB = decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+pB.ID.String()+"/post", nil, 200))

		var wg sync.WaitGroup
		statuses := make([]int, 2)
		ids := []uuid.UUID{pA.ID, pB.ID}
		for i := range 2 {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				res := finance.send(t.Context(), "POST", vendorPaymentsPath+"/"+ids[idx].String()+"/allocations", map[string]any{
					"bill_id": bill2.ID, "amount": "100.00",
				})
				statuses[idx] = res.Code
			}(i)
		}
		wg.Wait()

		okCount := 0
		conflictCount := 0
		for _, code := range statuses {
			switch code {
			case 200:
				okCount++
			case 409:
				conflictCount++
			default:
				t.Fatalf("unexpected status code %d", code)
			}
		}
		require.Equal(t, 1, okCount)
		require.Equal(t, 1, conflictCount)
	})

	t.Run("cross-tenant isolation and RLS", func(t *testing.T) {
		list := decode[vendorPaymentPage](t, finance.request(t, "GET", vendorPaymentsPath, nil, 200))
		require.NotEmpty(t, list.Items)
		pid := list.Items[0].ID

		other.failure(t, "GET", vendorPaymentsPath+"/"+pid.String(), nil, 404, "not_found")
		other.failure(t, "POST", vendorPaymentsPath+"/"+pid.String()+"/post", nil, 404, "not_found")
		otherList := decode[vendorPaymentPage](t, other.request(t, "GET", vendorPaymentsPath+"?company_id="+companyID.String(), nil, 200))
		require.Empty(t, otherList.Items)

		var rlsPays, rlsAllocs int
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: uuid.New().String()}, func(tx pgx.Tx) error {
			if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM partners.vendor_payments`).Scan(&rlsPays); err != nil {
				return err
			}
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM partners.payable_allocations`).Scan(&rlsAllocs)
		}))
		require.Equal(t, 0, rlsPays)
		require.Equal(t, 0, rlsAllocs)
	})
}

func assertPayAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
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
