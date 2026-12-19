package partners_test

import (
	"context"
	"log/slog"
	"net/http/httptest"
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

const debitNotesPath = "/api/v1/debit-notes"

type debitNoteResponse struct {
	ID              uuid.UUID                   `json:"id"`
	CompanyID       uuid.UUID                   `json:"company_id"`
	VendorID        uuid.UUID                   `json:"vendor_id"`
	OriginalBillID  *uuid.UUID                  `json:"original_bill_id"`
	DebitNoteNumber *string                     `json:"debit_note_number"`
	NumberSeq       *int64                      `json:"number_seq"`
	DebitNoteDate   string                      `json:"debit_note_date"`
	Reason          string                      `json:"reason"`
	Status          string                      `json:"status"`
	VendorReference string                      `json:"vendor_reference"`
	Notes           string                      `json:"notes"`
	Subtotal        string                      `json:"subtotal"`
	VATTotal        string                      `json:"vat_total"`
	Total           string                      `json:"total"`
	JournalEntryID  *uuid.UUID                  `json:"journal_entry_id"`
	VoidEntryID     *uuid.UUID                  `json:"void_entry_id"`
	VoidReason      *string                     `json:"void_reason"`
	Version         int32                       `json:"version"`
	AmountAllocated string                      `json:"amount_allocated"`
	UnappliedAmount string                      `json:"unapplied_amount"`
	Lines           []purchaseBillLineResponse  `json:"lines"`
	Allocations     []payableAllocationResponse `json:"allocations"`
}

type debitNotePage struct {
	Items    []debitNoteResponse `json:"items"`
	Page     int32               `json:"page"`
	PageSize int32               `json:"page_size"`
}

func TestDebitNotes(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "dn-admin@example.test")
	other, _ := f.admin(t, "dn-other@example.test")

	finance, financeID := f.user(t, "dn-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "dn-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	// Accounts & mappings
	ap := createTestAccount(t, admin, "2000", "Accounts Payable", "liability", true)
	vatIn := createTestAccount(t, admin, "1350", "Input VAT", "asset", true)
	exp := createTestAccount(t, admin, "5100", "Purchases Expense", "expense", true)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)

	// Fiscal year 2046-01 open
	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2046", "start_date": "2046-01-01", "end_date": "2046-01-31", "mode": "monthly",
	}, 201)

	vat15 := decode[idResult](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15% Purchases", "rate": "15", "kind": "vat", "applies_to": "purchases", "input_account_id": vatIn.ID,
	}, 201)).ID

	vendor := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{
		"name": "Kality Metal PLC", "payment_terms_days": 30,
	}, 201))

	// Posted bill: 200 + 30 VAT = 230.00
	billDraft := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
		"vendor_id": vendor.ID, "vendor_invoice_number": "KM-001", "bill_date": "2046-01-05",
		"lines": []map[string]any{
			{"description": "Steel", "quantity": "2", "unit_price": "100.00", "account_id": exp.ID, "tax_rate_id": vat15},
		},
	}, 201))
	bill := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath+"/"+billDraft.ID.String()+"/post", nil, 200))

	t.Run("post, VAT correctness, allocate, over-credit limits, and void rules", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", debitNotesPath, nil, 401)
		platform.failure(t, "GET", debitNotesPath, nil, 403, "forbidden")

		// Reason required
		finance.failure(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vendor.ID, "debit_note_date": "2046-01-10", "reason": "  ",
			"lines": []map[string]any{{"description": "Return", "quantity": "1", "unit_price": "50.00", "account_id": exp.ID}},
		}, 400, "validation_failed")

		// Over-credit against original bill rejected (bill total 230.00, trying 250.00)
		finance.failure(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vendor.ID, "original_bill_id": bill.ID, "debit_note_date": "2046-01-10", "reason": "Too much",
			"lines": []map[string]any{{"description": "Return", "quantity": "1", "unit_price": "250.00", "account_id": exp.ID}},
		}, 409, "conflict")

		// Create draft DN1: 100.00 + 15.00 VAT = 115.00, with partial allocation of 50.00 to bill
		dn1Res := finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vendor.ID, "original_bill_id": bill.ID, "debit_note_date": "2046-01-10",
			"reason": "Damaged units returned", "vendor_reference": "VR-10",
			"lines": []map[string]any{
				{"description": "Steel return", "quantity": "1", "unit_price": "100.00", "account_id": exp.ID, "tax_rate_id": vat15},
			},
			"allocations": []map[string]any{
				{"bill_id": bill.ID, "amount": "50.00"},
			},
		}, 201)
		dn1Draft := decode[debitNoteResponse](t, dn1Res)
		require.Equal(t, "draft", dn1Draft.Status)
		require.Equal(t, "100.00", dn1Draft.Subtotal)
		require.Equal(t, "15.00", dn1Draft.VATTotal)
		require.Equal(t, "115.00", dn1Draft.Total)
		assertDNAudit(t, f, companyID, dn1Res, "debit_note_created", dn1Draft.ID)

		// Edit & delete draft test
		temp := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vendor.ID, "debit_note_date": "2046-01-10", "reason": "Temp",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10.00", "account_id": exp.ID}},
		}, 201))
		upd := decode[debitNoteResponse](t, finance.request(t, "PUT", debitNotesPath+"/"+temp.ID.String(), map[string]any{
			"version": temp.Version, "vendor_id": vendor.ID, "debit_note_date": "2046-01-10", "reason": "Updated",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "20.00", "account_id": exp.ID}},
		}, 200))
		require.Equal(t, "20.00", upd.Total)
		delRes := finance.request(t, "DELETE", debitNotesPath+"/"+temp.ID.String(), nil, 204)
		assertDNAudit(t, f, companyID, delRes, "debit_note_deleted", temp.ID)

		// Post DN1 -> DN-000001
		postRes := finance.request(t, "POST", debitNotesPath+"/"+dn1Draft.ID.String()+"/post", nil, 200)
		dn1 := decode[debitNoteResponse](t, postRes)
		require.Equal(t, "posted", dn1.Status)
		require.Equal(t, "DN-000001", *dn1.DebitNoteNumber)
		require.Equal(t, "50.00", dn1.AmountAllocated)
		require.Equal(t, "65.00", dn1.UnappliedAmount)
		assertDNAudit(t, f, companyID, postRes, "debit_note_posted", dn1.ID)

		// Verify journal entry: Debit AP 115.00 (partner_id=vendor), Credit Exp 100.00, Credit Input VAT 15.00
		je := decode[accounting.JournalEntryDetail](t, finance.request(t, "GET", "/api/v1/journal-entries/"+dn1.JournalEntryID.String(), nil, 200))
		require.Equal(t, "debit_note", je.SourceType)
		require.Len(t, je.Lines, 3)
		require.Equal(t, ap.ID, je.Lines[0].AccountID)
		require.Equal(t, "115.00", je.Lines[0].Debit)
		require.NotNil(t, je.Lines[0].PartnerID)
		require.Equal(t, vendor.ID, *je.Lines[0].PartnerID)
		require.Equal(t, exp.ID, je.Lines[1].AccountID)
		require.Equal(t, "100.00", je.Lines[1].Credit)
		require.Equal(t, vatIn.ID, je.Lines[2].AccountID)
		require.Equal(t, "15.00", je.Lines[2].Credit)

		// Vendor balance: bill outstanding = 230 - 50 = 180.00; unapplied credits = 65.00; net = 115.00
		bal := decode[vendorBalanceResponse](t, finance.request(t, "GET", vendorsPath+"/"+vendor.ID.String()+"/balance", nil, 200))
		require.Equal(t, "180.00", bal.BillsOutstanding)
		require.Equal(t, "65.00", bal.UnappliedCredits)
		require.Equal(t, "115.00", bal.NetBalance)

		// Post-posting allocation of remaining 65.00 to bill
		dn1 = decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath+"/"+dn1.ID.String()+"/allocations", map[string]any{
			"bill_id": bill.ID, "amount": "65.00",
		}, 200))
		require.Equal(t, "115.00", dn1.AmountAllocated)
		require.Equal(t, "0.00", dn1.UnappliedAmount)

		// Cumulative over-credit check: bill is 230.00, DN1 is 115.00, so 115.01 must fail
		finance.failure(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vendor.ID, "original_bill_id": bill.ID, "debit_note_date": "2046-01-11", "reason": "Over cumulative",
			"lines": []map[string]any{{"description": "Return", "quantity": "1", "unit_price": "115.01", "account_id": exp.ID}},
		}, 409, "conflict")

		// Void refused while active allocations exist
		admin.failure(t, "POST", debitNotesPath+"/"+dn1.ID.String()+"/void", map[string]any{"reason": "Cancel"}, 409, "conflict")

		// Reverse both allocations, then Admin can void DN1 (Finance cannot)
		for _, a := range dn1.Allocations {
			finance.request(t, "DELETE", payableAllocationsPath+"/"+a.ID.String(), nil, 200)
		}
		finance.failure(t, "POST", debitNotesPath+"/"+dn1.ID.String()+"/void", map[string]any{"reason": "Cancel"}, 403, "forbidden")
		voidRes := admin.request(t, "POST", debitNotesPath+"/"+dn1.ID.String()+"/void", map[string]any{
			"reason": "Entered in error", "void_date": "2046-01-12",
		}, 200)
		voided := decode[debitNoteResponse](t, voidRes)
		require.Equal(t, "void", voided.Status)
		require.Equal(t, "DN-000001", *voided.DebitNoteNumber)
		require.NotNil(t, voided.VoidEntryID)
		assertDNAudit(t, f, companyID, voidRes, "debit_note_voided", dn1.ID)

		// Standalone debit note (no original_bill_id) -> DN-000002
		dn2Draft := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vendor.ID, "debit_note_date": "2046-01-13", "reason": "Volume rebate",
			"lines": []map[string]any{{"description": "Rebate", "quantity": "1", "unit_price": "40.00", "account_id": exp.ID}},
		}, 201))
		dn2 := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath+"/"+dn2Draft.ID.String()+"/post", nil, 200))
		require.Equal(t, "DN-000002", *dn2.DebitNoteNumber)

		// Cross-tenant isolation & RLS
		other.failure(t, "GET", debitNotesPath+"/"+dn2.ID.String(), nil, 404, "not_found")
		otherList := decode[debitNotePage](t, other.request(t, "GET", debitNotesPath+"?company_id="+companyID.String(), nil, 200))
		require.Empty(t, otherList.Items)

		var rlsDNs, rlsLines int
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: uuid.New().String()}, func(tx pgx.Tx) error {
			if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM partners.debit_notes`).Scan(&rlsDNs); err != nil {
				return err
			}
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM partners.debit_note_lines`).Scan(&rlsLines)
		}))
		require.Equal(t, 0, rlsDNs)
		require.Equal(t, 0, rlsLines)
	})

	t.Run("void refused when debit note has posted refund", func(t *testing.T) {
		dnDraft := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vendor.ID, "debit_note_date": "2046-01-14", "reason": "Refunded rebate",
			"lines": []map[string]any{{"description": "Rebate", "quantity": "1", "unit_price": "30.00", "account_id": exp.ID}},
		}, 201))
		dn := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath+"/"+dnDraft.ID.String()+"/post", nil, 200))

		logger := slog.New(slog.DiscardHandler)
		companies := company.NewService(f.pool, false)
		users := auth.NewService(f.pool, []byte("chart-test-signing-key-for-test-users"), true, f.mail, companies, "https://example.test")
		acctSvc := accounting.NewService(f.pool, companies)
		partSvc := partners.NewService(f.pool, companies, acctSvc, partners.WithDebitNoteRefundChecker(func(_ context.Context, _ pgx.Tx, cid, dnid uuid.UUID) (bool, error) {
			return cid == companyID && dnid == dn.ID, nil
		}))
		router := httpapi.New(logger, f.pool.Ping)
		sessions := auth.NewHandler(users, logger)
		sessions.Register(router)
		companyHandler := company.NewHandler(companies, sessions, users, f.mail, logger)
		companyHandler.Register(router)
		partners.NewHandler(partSvc, logger).Register(router, sessions.Authenticate, companyHandler)

		refAdmin := newClient(t, router)
		refAdmin.request(t, "POST", "/api/v1/auth/login", map[string]string{
			"email": "dn-admin@example.test", "password": "Test account password 123",
		}, 200)
		refAdmin.selectCompany(t, companyID)
		refAdmin.failure(t, "POST", debitNotesPath+"/"+dn.ID.String()+"/void", map[string]any{"reason": "Has refund"}, 409, "has_refunds")
	})

	t.Run("raw SQL trigger backstop rejects debit note over-allocation", func(t *testing.T) {
		dnDraft := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vendor.ID, "debit_note_date": "2046-01-15", "reason": "Trigger check",
			"lines": []map[string]any{{"description": "Rebate", "quantity": "1", "unit_price": "20.00", "account_id": exp.ID}},
		}, 201))
		dn := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath+"/"+dnDraft.ID.String()+"/post", nil, 200))

		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			_, e := tx.Exec(t.Context(), `
				INSERT INTO partners.payable_allocations (company_id, vendor_id, bill_id, debit_note_id, amount, status, applied_on, created_by)
				VALUES ($1, $2, $3, $4, 25.00, 'active', '2046-01-15', $5)
			`, companyID, vendor.ID, bill.ID, dn.ID, financeID)
			return e
		})
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "23514", pgErr.Code)
	})
}

func assertDNAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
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
