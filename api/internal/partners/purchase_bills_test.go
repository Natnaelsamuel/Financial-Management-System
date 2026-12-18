package partners_test

import (
	"context"
	"fmt"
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

const purchaseBillsPath = "/api/v1/purchase-bills"

type purchaseBillLineResponse struct {
	ID          uuid.UUID  `json:"id"`
	LineNumber  int32      `json:"line_number"`
	Description string     `json:"description"`
	Quantity    string     `json:"quantity"`
	UnitPrice   string     `json:"unit_price"`
	LineNet     string     `json:"line_net"`
	AccountID   uuid.UUID  `json:"account_id"`
	TaxRateID   *uuid.UUID `json:"tax_rate_id"`
	VATAmount   string     `json:"vat_amount"`
	LineTotal   string     `json:"line_total"`
}

type purchaseBillResponse struct {
	ID                  uuid.UUID                  `json:"id"`
	CompanyID           uuid.UUID                  `json:"company_id"`
	VendorID            uuid.UUID                  `json:"vendor_id"`
	BillNumber          *string                    `json:"bill_number"`
	NumberSeq           *int64                     `json:"number_seq"`
	VendorInvoiceNumber string                     `json:"vendor_invoice_number"`
	BillDate            string                     `json:"bill_date"`
	DueDate             string                     `json:"due_date"`
	Status              string                     `json:"status"`
	Notes               string                     `json:"notes"`
	Subtotal            string                     `json:"subtotal"`
	VATTotal            string                     `json:"vat_total"`
	Total               string                     `json:"total"`
	JournalEntryID      *uuid.UUID                 `json:"journal_entry_id"`
	IsOpening           bool                       `json:"is_opening"`
	VoidEntryID         *uuid.UUID                 `json:"void_entry_id"`
	VoidReason          *string                    `json:"void_reason"`
	Version             int32                      `json:"version"`
	AmountAllocated     string                     `json:"amount_allocated"`
	BalanceDue          string                     `json:"balance_due"`
	PaymentStatus       string                     `json:"payment_status"`
	Lines               []purchaseBillLineResponse `json:"lines"`
}

type purchaseBillPage struct {
	Items    []purchaseBillResponse `json:"items"`
	Page     int32                  `json:"page"`
	PageSize int32                  `json:"page_size"`
}

func TestPurchaseBills(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "bill-admin@example.test")
	other, _ := f.admin(t, "bill-other@example.test")

	finance, financeID := f.user(t, "bill-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "bill-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	// Accounts
	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	ap := createTestAccount(t, admin, "2000", "Accounts Payable", "liability", true)
	vatIn := createTestAccount(t, admin, "1350", "Input VAT", "asset", true)
	equipment := createTestAccount(t, admin, "1500", "Office Equipment", "asset", true)
	expRent := createTestAccount(t, admin, "5100", "Rent Expense", "expense", true)
	expUtil := createTestAccount(t, admin, "5200", "Utilities Expense", "expense", true)
	expHeader := createTestAccount(t, admin, "5000", "Expense Header", "expense", false)
	revSales := createTestAccount(t, admin, "4100", "Product Sales", "revenue", true)
	otherExp := createTestAccount(t, other, "5100", "Foreign Expense", "expense", true)

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)

	// Fiscal year (2044-01 open, 2044-02 closed)
	yearRes := admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2044", "start_date": "2044-01-01", "end_date": "2044-02-28", "mode": "monthly",
	}, 201)
	var fy struct {
		Periods []struct {
			ID        uuid.UUID `json:"id"`
			StartDate string    `json:"start_date"`
		} `json:"periods"`
	}
	fy = decode[struct {
		Periods []struct {
			ID        uuid.UUID `json:"id"`
			StartDate string    `json:"start_date"`
		} `json:"periods"`
	}](t, yearRes)
	admin.request(t, "POST", "/api/v1/fiscal-periods/"+fy.Periods[1].ID.String()+"/close", nil, 200)

	// Tax rates
	vatPurchase15 := decode[idResult](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15% Purchases", "rate": "15", "kind": "vat", "applies_to": "purchases", "input_account_id": vatIn.ID,
	}, 201)).ID
	vatNoInputAcct := decode[idResult](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15% No Input", "rate": "15", "kind": "vat", "applies_to": "both",
	}, 201)).ID
	vatSalesOnly := decode[idResult](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15% Sales Only", "rate": "15", "kind": "vat", "applies_to": "sales",
	}, 201)).ID

	// Vendors
	vendor1 := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{
		"name": "Abyssinia Supplies PLC", "payment_terms_days": 15,
	}, 201))
	inactiveVendor := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{
		"name": "Closed Supplier",
	}, 201))
	admin.request(t, "POST", vendorsPath+"/"+inactiveVendor.ID.String()+"/deactivate", nil, 200)
	otherVendor := decode[vendorResponse](t, other.request(t, "POST", vendorsPath, map[string]any{
		"name": "Other Co Vendor",
	}, 201))

	t.Run("create, rounding, edit, delete, duplicate check, and post rejections", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", purchaseBillsPath, nil, 401)
		platform.failure(t, "GET", purchaseBillsPath, nil, 403, "forbidden")

		// Validation checks
		admin.failure(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "   ", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "Rent", "quantity": "1", "unit_price": "100", "account_id": expRent.ID}},
		}, 400, "validation_failed")
		admin.failure(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-001", "bill_date": "2044-01-10", "due_date": "2044-01-09",
			"lines": []map[string]any{{"description": "Rent", "quantity": "1", "unit_price": "100", "account_id": expRent.ID}},
		}, 400, "validation_failed")
		admin.failure(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-001", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "Header", "quantity": "1", "unit_price": "100", "account_id": expHeader.ID}},
		}, 400, "validation_failed")
		admin.failure(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-001", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "Rev", "quantity": "1", "unit_price": "100", "account_id": revSales.ID}},
		}, 400, "validation_failed")
		admin.failure(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-001", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "AR Control", "quantity": "1", "unit_price": "100", "account_id": ar.ID}},
		}, 400, "validation_failed")
		admin.failure(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-001", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "Foreign", "quantity": "1", "unit_price": "100", "account_id": otherExp.ID}},
		}, 400, "validation_failed")
		admin.failure(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-001", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "Sales VAT", "quantity": "1", "unit_price": "100", "account_id": expRent.ID, "tax_rate_id": vatSalesOnly}},
		}, 400, "validation_failed")

		// Saving draft with positive purchase VAT rate that has no input_account_id is allowed on save, rejected at post.
		noInputDraft := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-NOINPUT", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "Test", "quantity": "1", "unit_price": "100", "account_id": expRent.ID, "tax_rate_id": vatNoInputAcct}},
		}, 201))
		// Missing accounts_payable mapping also fails post without consuming a number.
		finance.failure(t, "POST", purchaseBillsPath+"/"+noInputDraft.ID.String()+"/post", nil, 400, "validation_failed")
		// Delete draft
		delRes := finance.request(t, "DELETE", purchaseBillsPath+"/"+noInputDraft.ID.String(), nil, 204)
		assertBillAudit(t, f, companyID, delRes, "purchase_bill_deleted", noInputDraft.ID)

		// Half-up rounding fixture: 1.005 * 10.00 = 10.05 (exact), VAT 15% of 10.05 = 1.5075 -> 1.51;
		// line 2: 1 * 0.0333 -> 0.03, no VAT; line 3: asset account 1 * 100.00 + 15% = 115.00
		createRes := finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id":             vendor1.ID,
			"vendor_invoice_number": "SUP-1001",
			"bill_date":             "2044-01-10",
			"notes":                 "Monthly supplies",
			"lines": []map[string]any{
				{"description": "Item A", "quantity": "1.005", "unit_price": "10.00", "account_id": expRent.ID, "tax_rate_id": vatPurchase15},
				{"description": "Item B", "quantity": "1", "unit_price": "0.0333", "account_id": expRent.ID},
				{"description": "Printer", "quantity": "1", "unit_price": "100.00", "account_id": equipment.ID, "tax_rate_id": vatPurchase15},
			},
		}, 201)
		draft := decode[purchaseBillResponse](t, createRes)
		require.Equal(t, "draft", draft.Status)
		require.Nil(t, draft.BillNumber)
		require.Equal(t, "2044-01-25", draft.DueDate) // 10 + 15 days
		require.Equal(t, "110.08", draft.Subtotal)
		require.Equal(t, "16.51", draft.VATTotal)
		require.Equal(t, "126.59", draft.Total)
		require.Equal(t, "0.00", draft.AmountAllocated)
		require.Equal(t, "126.59", draft.BalanceDue)
		require.Equal(t, "unpaid", draft.PaymentStatus)
		assertBillAudit(t, f, companyID, createRes, "purchase_bill_created", draft.ID)

		// Duplicate vendor_invoice_number (case-insensitive) for same vendor is refused on save.
		finance.failure(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "sup-1001", "bill_date": "2044-01-11",
			"lines": []map[string]any{{"description": "Dup", "quantity": "1", "unit_price": "50", "account_id": expRent.ID}},
		}, 409, "duplicate_vendor_invoice")

		// Version conflict & update draft
		finance.failure(t, "PUT", purchaseBillsPath+"/"+draft.ID.String(), map[string]any{
			"version": 99, "vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-1001", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": expRent.ID}},
		}, 409, "version_conflict")

		updRes := finance.request(t, "PUT", purchaseBillsPath+"/"+draft.ID.String(), map[string]any{
			"version": draft.Version, "vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-1001", "bill_date": "2044-01-10",
			"lines": []map[string]any{
				{"description": "Rent 1", "quantity": "1", "unit_price": "100.00", "account_id": expRent.ID, "tax_rate_id": vatPurchase15},
				{"description": "Rent 2", "quantity": "2", "unit_price": "50.00", "account_id": expRent.ID, "tax_rate_id": vatPurchase15},
				{"description": "Printer", "quantity": "1", "unit_price": "300.00", "account_id": equipment.ID, "tax_rate_id": vatPurchase15},
			},
		}, 200)
		updated := decode[purchaseBillResponse](t, updRes)
		require.Equal(t, int32(2), updated.Version)
		require.Equal(t, "500.00", updated.Subtotal)
		require.Equal(t, "75.00", updated.VATTotal)
		require.Equal(t, "575.00", updated.Total)
		assertBillAudit(t, f, companyID, updRes, "purchase_bill_updated", draft.ID)

		// Post fails when accounts_payable mapping is missing; configure it after verifying failure consumes no number.
		finance.failure(t, "POST", purchaseBillsPath+"/"+draft.ID.String()+"/post", nil, 400, "validation_failed")
		admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)

		// Inactive vendor and closed period fail post without consuming a number.
		inactiveDraft := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": inactiveVendor.ID, "vendor_invoice_number": "INACT-1", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": expUtil.ID}},
		}, 201))
		finance.failure(t, "POST", purchaseBillsPath+"/"+inactiveDraft.ID.String()+"/post", nil, 409, "conflict")

		closedDraft := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "CLOSED-1", "bill_date": "2044-02-05",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": expUtil.ID}},
		}, 201))
		finance.failure(t, "POST", purchaseBillsPath+"/"+closedDraft.ID.String()+"/post", nil, 409, "period_closed")

		// Missing input_account_id fails at post, not save.
		noInputPost := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "NOINP-POST", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": expUtil.ID, "tax_rate_id": vatNoInputAcct}},
		}, 201))
		finance.failure(t, "POST", purchaseBillsPath+"/"+noInputPost.ID.String()+"/post", nil, 400, "validation_failed")

		// Post succeeds as BILL-000001 (no gaps consumed by failed posts) and creates balanced journal entry.
		postRes := finance.request(t, "POST", purchaseBillsPath+"/"+draft.ID.String()+"/post", nil, 200)
		posted := decode[purchaseBillResponse](t, postRes)
		require.Equal(t, "posted", posted.Status)
		require.NotNil(t, posted.BillNumber)
		require.Equal(t, "BILL-000001", *posted.BillNumber)
		require.NotNil(t, posted.JournalEntryID)
		assertBillAudit(t, f, companyID, postRes, "purchase_bill_posted", draft.ID)

		// Posted bill cannot be edited or deleted; journal entry cannot be reversed/copied directly.
		finance.failure(t, "PUT", purchaseBillsPath+"/"+draft.ID.String(), map[string]any{
			"version": posted.Version, "vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-1001", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "Edit", "quantity": "1", "unit_price": "10", "account_id": expRent.ID}},
		}, 409, "conflict")
		finance.failure(t, "DELETE", purchaseBillsPath+"/"+draft.ID.String(), nil, 409, "conflict")
		admin.failure(t, "POST", "/api/v1/journal-entries/"+posted.JournalEntryID.String()+"/reverse", map[string]string{
			"reversal_date": "2044-01-12", "reason": "Direct reverse",
		}, 409, "managed_by_document")

		// Verify posted journal entry lines:
		// Debit expRent 200.00 (aggregated), Debit equipment 300.00, Debit vatIn 75.00, Credit ap 575.00 with partner_id = vendor1.ID
		je := decode[accounting.JournalEntryDetail](t, finance.request(t, "GET", "/api/v1/journal-entries/"+posted.JournalEntryID.String(), nil, 200))
		require.Equal(t, "posted", je.Status)
		require.Equal(t, "purchase_bill", je.SourceType)
		require.Contains(t, je.Description, "BILL-000001")
		require.Contains(t, je.Description, "Abyssinia Supplies PLC")
		require.Len(t, je.Lines, 4)
		require.Equal(t, expRent.ID, je.Lines[0].AccountID)
		require.Equal(t, "200.00", je.Lines[0].Debit)
		require.Equal(t, equipment.ID, je.Lines[1].AccountID)
		require.Equal(t, "300.00", je.Lines[1].Debit)
		require.Equal(t, vatIn.ID, je.Lines[2].AccountID)
		require.Equal(t, "75.00", je.Lines[2].Debit)
		require.Equal(t, ap.ID, je.Lines[3].AccountID)
		require.Equal(t, "575.00", je.Lines[3].Credit)
		require.NotNil(t, je.Lines[3].PartnerID)
		require.Equal(t, vendor1.ID, *je.Lines[3].PartnerID)

		// Filters on GET /purchase-bills
		filtered := decode[purchaseBillPage](t, finance.request(t, "GET", purchaseBillsPath+"?status=posted&vendor_id="+vendor1.ID.String()+"&from=2044-01-01&to=2044-01-31&due_from=2044-01-01&due_to=2044-01-31&overdue=false&q=SUP-1001", nil, 200))
		require.Len(t, filtered.Items, 1)
		require.Equal(t, draft.ID, filtered.Items[0].ID)

		// Finance cannot void; Admin can void and number is kept; voided vendor_invoice_number can be reused.
		finance.failure(t, "POST", purchaseBillsPath+"/"+draft.ID.String()+"/void", map[string]any{"reason": "Wrong"}, 403, "forbidden")
		voidRes := admin.request(t, "POST", purchaseBillsPath+"/"+draft.ID.String()+"/void", map[string]any{
			"reason": "Cancelled order", "void_date": "2044-01-15",
		}, 200)
		voided := decode[purchaseBillResponse](t, voidRes)
		require.Equal(t, "void", voided.Status)
		require.Equal(t, "BILL-000001", *voided.BillNumber)
		require.NotNil(t, voided.VoidEntryID)
		assertBillAudit(t, f, companyID, voidRes, "purchase_bill_voided", draft.ID)

		// Reusing SUP-1001 after void is allowed.
		reused := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "SUP-1001", "bill_date": "2044-01-16",
			"lines": []map[string]any{{"description": "Rebill", "quantity": "1", "unit_price": "100", "account_id": expRent.ID}},
		}, 201))
		require.Equal(t, "draft", reused.Status)

		// Cross-tenant isolation (API + RLS)
		other.failure(t, "GET", purchaseBillsPath+"/"+draft.ID.String(), nil, 404, "not_found")
		other.failure(t, "POST", purchaseBillsPath+"/"+reused.ID.String()+"/post", nil, 404, "not_found")
		other.failure(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "STEAL-1", "bill_date": "2044-01-10",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": otherExp.ID}},
		}, 400, "validation_failed")
		_ = otherVendor

		var rlsBills, rlsLines int
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: uuid.New().String()}, func(tx pgx.Tx) error {
			if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM partners.purchase_bills`).Scan(&rlsBills); err != nil {
				return err
			}
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM partners.purchase_bill_lines`).Scan(&rlsLines)
		}))
		require.Equal(t, 0, rlsBills)
		require.Equal(t, 0, rlsLines)
	})

	t.Run("void refused when bill has active allocations", func(t *testing.T) {
		bill := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendor1.ID, "vendor_invoice_number": "ALLOC-1", "bill_date": "2044-01-16",
			"lines": []map[string]any{{"description": "Allocated", "quantity": "1", "unit_price": "100", "account_id": expRent.ID}},
		}, 201))
		finance.request(t, "POST", purchaseBillsPath+"/"+bill.ID.String()+"/post", nil, 200)

		logger := slog.New(slog.DiscardHandler)
		companies := company.NewService(f.pool, false)
		users := auth.NewService(f.pool, []byte("chart-test-signing-key-for-test-users"), true, f.mail, companies, "https://example.test")
		acctSvc := accounting.NewService(f.pool, companies)
		partSvc := partners.NewService(f.pool, companies, acctSvc, partners.WithBillAllocationChecker(func(_ context.Context, _ pgx.Tx, cid, bid uuid.UUID) (bool, error) {
			return cid == companyID && bid == bill.ID, nil
		}))
		router := httpapi.New(logger, f.pool.Ping)
		sessions := auth.NewHandler(users, logger)
		sessions.Register(router)
		companyHandler := company.NewHandler(companies, sessions, users, f.mail, logger)
		companyHandler.Register(router)
		partners.NewHandler(partSvc, logger).Register(router, sessions.Authenticate, companyHandler)

		allocAdmin := newClient(t, router)
		allocAdmin.request(t, "POST", "/api/v1/auth/login", map[string]string{
			"email": "bill-admin@example.test", "password": "Test account password 123",
		}, 200)
		allocAdmin.selectCompany(t, companyID)
		allocAdmin.failure(t, "POST", purchaseBillsPath+"/"+bill.ID.String()+"/void", map[string]any{"reason": "Has alloc"}, 409, "conflict")
	})

	t.Run("20 concurrent posts produce gap-free sequential bill numbers", func(t *testing.T) {
		const n = 20
		draftIDs := make([]uuid.UUID, n)
		for i := range n {
			d := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
				"vendor_id": vendor1.ID, "vendor_invoice_number": fmt.Sprintf("CONC-%02d", i+1), "bill_date": "2044-01-17",
				"lines": []map[string]any{{"description": "Conc", "quantity": "1", "unit_price": "10", "account_id": expRent.ID}},
			}, 201))
			draftIDs[i] = d.ID
		}

		var wg sync.WaitGroup
		results := make([]int64, n)
		errs := make([]error, n)
		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				res := finance.request(t, "POST", purchaseBillsPath+"/"+draftIDs[idx].String()+"/post", nil, 200)
				posted := decode[purchaseBillResponse](t, res)
				if posted.NumberSeq != nil {
					results[idx] = *posted.NumberSeq
				} else {
					errs[idx] = fmt.Errorf("missing number_seq")
				}
			}(i)
		}
		wg.Wait()

		seen := make(map[int64]bool, n)
		var minSeq, maxSeq int64
		for i := range n {
			require.NoError(t, errs[i])
			seq := results[i]
			require.False(t, seen[seq], "duplicate seq %d", seq)
			seen[seq] = true
			if i == 0 || seq < minSeq {
				minSeq = seq
			}
			if seq > maxSeq {
				maxSeq = seq
			}
		}
		require.Equal(t, int64(n-1), maxSeq-minSeq)
	})

	t.Run("db immutability trigger protects posted bills", func(t *testing.T) {
		var postedID uuid.UUID
		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT id FROM partners.purchase_bills WHERE company_id = $1 AND status = 'posted' LIMIT 1`, companyID).Scan(&postedID)
		})
		require.NoError(t, err)

		err = f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			_, e := tx.Exec(t.Context(), `UPDATE partners.purchase_bills SET notes = 'tampered' WHERE company_id = $1 AND id = $2`, companyID, postedID)
			return e
		})
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
	})
}

func assertBillAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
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
