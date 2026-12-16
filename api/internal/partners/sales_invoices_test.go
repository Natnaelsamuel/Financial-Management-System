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

const invoicesPath = "/api/v1/sales-invoices"

type invoiceLineResponse struct {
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

type invoiceResponse struct {
	ID              uuid.UUID             `json:"id"`
	CompanyID       uuid.UUID             `json:"company_id"`
	CustomerID      uuid.UUID             `json:"customer_id"`
	InvoiceNumber   *string               `json:"invoice_number"`
	NumberSeq       *int64                `json:"number_seq"`
	InvoiceDate     string                `json:"invoice_date"`
	DueDate         string                `json:"due_date"`
	Status          string                `json:"status"`
	Reference       string                `json:"reference"`
	Notes           string                `json:"notes"`
	Subtotal        string                `json:"subtotal"`
	VATTotal        string                `json:"vat_total"`
	Total           string                `json:"total"`
	JournalEntryID  *uuid.UUID            `json:"journal_entry_id"`
	IsOpening       bool                  `json:"is_opening"`
	ExternalNumber  *string               `json:"external_number"`
	VoidEntryID     *uuid.UUID            `json:"void_entry_id"`
	VoidReason      *string               `json:"void_reason"`
	Version         int32                 `json:"version"`
	AmountAllocated string                `json:"amount_allocated"`
	BalanceDue      string                `json:"balance_due"`
	PaymentStatus   string                `json:"payment_status"`
	Warnings        []string              `json:"warnings"`
	Lines           []invoiceLineResponse `json:"lines"`
}

type invoicePage struct {
	Items    []invoiceResponse `json:"items"`
	Page     int32             `json:"page"`
	PageSize int32             `json:"page_size"`
}

func TestSalesInvoices(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "inv-admin@example.test")
	other, _ := f.admin(t, "inv-other@example.test")

	finance, financeID := f.user(t, "inv-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "inv-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	// Accounts
	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	vatOut := createTestAccount(t, admin, "2100", "VAT Output", "liability", true)
	revSales := createTestAccount(t, admin, "4100", "Product Sales", "revenue", true)
	revConsult := createTestAccount(t, admin, "4200", "Consulting Revenue", "revenue", true)
	revHeader := createTestAccount(t, admin, "4000", "Revenue Header", "revenue", false)
	otherRev := createTestAccount(t, other, "4100", "Foreign Revenue", "revenue", true)

	// Fiscal year (2043-01 open, 2043-02 closed)
	yearRes := admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2043", "start_date": "2043-01-01", "end_date": "2043-02-28", "mode": "monthly",
	}, 201)
	fy := decode[struct {
		Periods []struct {
			ID uuid.UUID `json:"id"`
		} `json:"periods"`
	}](t, yearRes)
	admin.request(t, "POST", "/api/v1/fiscal-periods/"+fy.Periods[1].ID.String()+"/close", nil, 200)

	// Tax rates: VAT 15% + Zero-rated 0% + inactive 5%
	vat15 := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15%", "rate": "15", "kind": "vat", "applies_to": "sales", "account_id": vatOut.ID,
	}, 201))
	vatZero := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "Zero-rated 0%", "rate": "0", "kind": "vat", "applies_to": "sales",
	}, 201))
	vatNoAcct := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 10% No Acct", "rate": "10", "kind": "vat", "applies_to": "sales",
	}, 201))

	// Customers
	cust := decode[customerResponse](t, finance.request(t, "POST", customersPath, map[string]any{
		"name": "Acme Buyer", "payment_terms_days": 15, "credit_limit": "500.00",
	}, 201))
	inactiveCust := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{
		"name": "Inactive Buyer",
	}, 201))
	admin.request(t, "POST", customersPath+"/"+inactiveCust.ID.String()+"/deactivate", nil, 200)

	t.Run("missing AR mapping blocks posting and consumes no number", func(t *testing.T) {
		draft := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
			"customer_id":  cust.ID,
			"invoice_date": "2043-01-10",
			"lines": []map[string]any{
				{"description": "Item", "quantity": "1", "unit_price": "100.00", "account_id": revSales.ID, "tax_rate_id": vat15.ID},
			},
		}, 201))
		require.Equal(t, "draft", draft.Status)
		require.Equal(t, "2043-01-25", draft.DueDate) // 15 days default

		finance.failure(t, "POST", invoicesPath+"/"+draft.ID.String()+"/post", nil, 400, "validation_failed")
		admin.request(t, "DELETE", invoicesPath+"/"+draft.ID.String(), nil, 204)
	})

	// Configure AR mapping
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)

	t.Run("draft CRUD, half-up rounding, and posting to balanced journal entry", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", invoicesPath, nil, 401)
		platform.failure(t, "GET", invoicesPath, nil, 403, "forbidden")

		// Create draft with hand-calculated half-up rounding:
		// Line 1: 3 * 10.005 = 30.015 -> 30.02; VAT 15% of 30.02 = 4.503 -> 4.50; total = 34.52
		// Line 2: 2 * 100.00 = 200.00; VAT 15% of 200.00 = 30.00; total = 230.00
		// Line 3: 1 * 50.00 = 50.00; Zero-rated -> 0.00; total = 50.00
		// Subtotal = 280.02, VAT = 34.50, Total = 314.52
		createRes := finance.request(t, "POST", invoicesPath, map[string]any{
			"customer_id":  cust.ID,
			"invoice_date": "2043-01-10",
			"reference":    "PO-100",
			"lines": []map[string]any{
				{"description": "Rounded item", "quantity": "3", "unit_price": "10.005", "account_id": revSales.ID, "tax_rate_id": vat15.ID},
				{"description": "Consulting", "quantity": "2", "unit_price": "100", "account_id": revConsult.ID, "tax_rate_id": vat15.ID},
				{"description": "Exempt service", "quantity": "1", "unit_price": "50", "account_id": revSales.ID, "tax_rate_id": vatZero.ID},
			},
		}, 201)
		draft := decode[invoiceResponse](t, createRes)
		require.Equal(t, "280.02", draft.Subtotal)
		require.Equal(t, "34.50", draft.VATTotal)
		require.Equal(t, "314.52", draft.Total)
		require.Equal(t, "30.02", draft.Lines[0].LineNet)
		require.Equal(t, "4.50", draft.Lines[0].VATAmount)
		require.Equal(t, "34.52", draft.Lines[0].LineTotal)
		assertInvoiceAudit(t, f, companyID, createRes, "sales_invoice_created", draft.ID)

		// Version conflict on PUT
		finance.failure(t, "PUT", invoicesPath+"/"+draft.ID.String(), map[string]any{
			"customer_id": cust.ID, "invoice_date": "2043-01-10", "version": 99,
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": revSales.ID}},
		}, 409, "version_conflict")

		// Edit draft (version 1 -> 2) with larger total (> credit limit 500.00) to also test credit_limit_exceeded warning
		putRes := finance.request(t, "PUT", invoicesPath+"/"+draft.ID.String(), map[string]any{
			"customer_id":  cust.ID,
			"invoice_date": "2043-01-10",
			"reference":    "PO-101",
			"version":      1,
			"lines": []map[string]any{
				{"description": "Rounded item", "quantity": "3", "unit_price": "10.005", "account_id": revSales.ID, "tax_rate_id": vat15.ID},
				{"description": "Consulting", "quantity": "5", "unit_price": "100", "account_id": revConsult.ID, "tax_rate_id": vat15.ID},
				{"description": "Exempt service", "quantity": "1", "unit_price": "50", "account_id": revSales.ID, "tax_rate_id": vatZero.ID},
			},
		}, 200)
		edited := decode[invoiceResponse](t, putRes)
		require.Equal(t, int32(2), edited.Version)
		require.Equal(t, "580.02", edited.Subtotal)
		require.Equal(t, "79.50", edited.VATTotal)
		require.Equal(t, "659.52", edited.Total)
		assertInvoiceAudit(t, f, companyID, putRes, "sales_invoice_updated", draft.ID)

		// Post invoice
		postRes := finance.request(t, "POST", invoicesPath+"/"+draft.ID.String()+"/post", nil, 200)
		posted := decode[invoiceResponse](t, postRes)
		require.Equal(t, "posted", posted.Status)
		require.NotNil(t, posted.InvoiceNumber)
		require.Equal(t, "INV-000001", *posted.InvoiceNumber)
		require.NotNil(t, posted.JournalEntryID)
		require.Equal(t, "0.00", posted.AmountAllocated)
		require.Equal(t, "659.52", posted.BalanceDue)
		require.Contains(t, posted.Warnings, "credit_limit_exceeded")
		assertInvoiceAudit(t, f, companyID, postRes, "sales_invoice_posted", draft.ID)

		fetchedPosted := decode[invoiceResponse](t, finance.request(t, "GET", invoicesPath+"/"+posted.ID.String(), nil, 200))
		require.Contains(t, fetchedPosted.Warnings, "credit_limit_exceeded")

		// Verify posted journal entry: AR debit 659.52 (with partner_id), revSales credit 80.02, revConsult credit 500.00, vatOut credit 79.50
		je := decode[accounting.JournalEntryDetail](t, finance.request(t, "GET", "/api/v1/journal-entries/"+posted.JournalEntryID.String(), nil, 200))
		require.Equal(t, "sales_invoice", je.SourceType)
		require.Equal(t, &posted.ID, je.SourceID)
		require.Equal(t, "659.52", je.TotalDebit)
		require.Equal(t, "659.52", je.TotalCredit)
		require.True(t, je.IsBalanced)
		require.Len(t, je.Lines, 4)
		require.Equal(t, ar.ID, je.Lines[0].AccountID)
		require.Equal(t, "659.52", je.Lines[0].Debit)
		require.Equal(t, &cust.ID, je.Lines[0].PartnerID)

		// Customer balance reflects posted invoice
		bal := decode[customerBalanceResponse](t, finance.request(t, "GET", customersPath+"/"+cust.ID.String()+"/balance", nil, 200))
		require.Equal(t, "659.52", bal.InvoicesOutstanding)
		require.Equal(t, "659.52", bal.NetBalance)

		// Posted invoice cannot be edited, deleted, or posted again
		finance.failure(t, "PUT", invoicesPath+"/"+posted.ID.String(), map[string]any{
			"customer_id": cust.ID, "invoice_date": "2043-01-10", "version": 2,
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": revSales.ID}},
		}, 409, "conflict")
		finance.failure(t, "DELETE", invoicesPath+"/"+posted.ID.String(), nil, 409, "conflict")
		finance.failure(t, "POST", invoicesPath+"/"+posted.ID.String()+"/post", nil, 409, "conflict")

		// Raw SQL immutability check as fin_app
		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `UPDATE partners.sales_invoices SET notes = 'hacked' WHERE id = $1`, posted.ID)
			return err
		})
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "55000", pgErr.Code)

		// Cross-tenant isolation
		other.failure(t, "GET", invoicesPath+"/"+posted.ID.String(), nil, 404, "not_found")
		otherList := decode[invoicePage](t, other.request(t, "GET", invoicesPath+"?company_id="+companyID.String(), nil, 200))
		require.Empty(t, otherList.Items)

		// List & filters
		filtered := decode[invoicePage](t, finance.request(t, "GET", invoicesPath+"?status=posted&q=INV-000001", nil, 200))
		require.Len(t, filtered.Items, 1)

		// Void: Finance gets 403, Admin voids and creates reversal
		finance.failure(t, "POST", invoicesPath+"/"+posted.ID.String()+"/void", map[string]any{"reason": "No perm"}, 403, "forbidden")
		voidRes := admin.request(t, "POST", invoicesPath+"/"+posted.ID.String()+"/void", map[string]any{
			"reason": "Cancelled order", "void_date": "2043-01-20",
		}, 200)
		voided := decode[invoiceResponse](t, voidRes)
		require.Equal(t, "void", voided.Status)
		require.Equal(t, "INV-000001", *voided.InvoiceNumber)
		require.NotNil(t, voided.VoidEntryID)
		assertInvoiceAudit(t, f, companyID, voidRes, "sales_invoice_voided", posted.ID)

		// Double void rejected
		admin.failure(t, "POST", invoicesPath+"/"+posted.ID.String()+"/void", map[string]any{
			"reason": "Again", "void_date": "2043-01-20",
		}, 409, "conflict")

		// Customer balance returns to 0.00 after void
		balAfter := decode[customerBalanceResponse](t, finance.request(t, "GET", customersPath+"/"+cust.ID.String()+"/balance", nil, 200))
		require.Equal(t, "0.00", balAfter.InvoicesOutstanding)
	})

	t.Run("validation failures and failed posts consume no invoice or journal number", func(t *testing.T) {
		// Inactive customer rejected
		badCustDraft := decode[invoiceResponse](t, admin.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": inactiveCust.ID, "invoice_date": "2043-01-10",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": revSales.ID}},
		}, 201))
		admin.failure(t, "POST", invoicesPath+"/"+badCustDraft.ID.String()+"/post", nil, 409, "conflict")

		// Closed period rejected
		closedDraft := decode[invoiceResponse](t, admin.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": cust.ID, "invoice_date": "2043-02-10",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": revSales.ID}},
		}, 201))
		admin.failure(t, "POST", invoicesPath+"/"+closedDraft.ID.String()+"/post", nil, 409, "period_closed")

		// Bad accounts (non-revenue, header, foreign) rejected on draft creation
		for _, badAcct := range []uuid.UUID{cash.ID, revHeader.ID, otherRev.ID} {
			admin.failure(t, "POST", invoicesPath, map[string]any{
				"customer_id": cust.ID, "invoice_date": "2043-01-10",
				"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": badAcct}},
			}, 400, "validation_failed")
		}

		// Deactivating a revenue account after draft creation blocks posting
		revTemp := createTestAccount(t, admin, "4300", "Temp Revenue", "revenue", true)
		deactDraft := decode[invoiceResponse](t, admin.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": cust.ID, "invoice_date": "2043-01-10",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": revTemp.ID}},
		}, 201))
		admin.request(t, "POST", "/api/v1/accounts/"+revTemp.ID.String()+"/deactivate", nil, 200)
		admin.failure(t, "POST", invoicesPath+"/"+deactDraft.ID.String()+"/post", nil, 400, "validation_failed")

		// Positive VAT rate without account rejected on draft creation
		admin.failure(t, "POST", invoicesPath, map[string]any{
			"customer_id": cust.ID, "invoice_date": "2043-01-10",
			"lines": []map[string]any{{"description": "X", "quantity": "1", "unit_price": "10", "account_id": revSales.ID, "tax_rate_id": vatNoAcct.ID}},
		}, 400, "validation_failed")

		// Next valid post must get INV-000002 (no gap from any of the failed posts above)
		okDraft := decode[invoiceResponse](t, admin.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": cust.ID, "invoice_date": "2043-01-10",
			"lines": []map[string]any{{"description": "Good", "quantity": "1", "unit_price": "100", "account_id": revSales.ID}},
		}, 201))
		okPosted := decode[invoiceResponse](t, admin.request(t, "POST", invoicesPath+"/"+okDraft.ID.String()+"/post", nil, 200))
		require.Equal(t, "INV-000002", *okPosted.InvoiceNumber)
	})

	t.Run("void refused when invoice has active allocations", func(t *testing.T) {
		logger := slog.New(slog.DiscardHandler)
		companies := company.NewService(f.pool, false)
		users := auth.NewService(f.pool, []byte("partners-test-signing-key-for-test-users"), true, f.mail, companies, "https://example.test")
		router := httpapi.New(logger, f.pool.Ping)
		sessions := auth.NewHandler(users, logger)
		sessions.Register(router)
		companyHandler := company.NewHandler(companies, sessions, users, f.mail, logger)
		companyHandler.Register(router)
		acctSvc := accounting.NewService(f.pool, companies)
		partnerSvc := partners.NewService(f.pool, companies, acctSvc, partners.WithAllocationChecker(func(_ context.Context, _ pgx.Tx, _, _ uuid.UUID) (bool, error) {
			return true, nil
		}))
		partners.NewHandler(partnerSvc, logger).Register(router, sessions.Authenticate, companyHandler)

		list := decode[invoicePage](t, admin.request(t, "GET", invoicesPath+"?status=posted", nil, 200))
		require.NotEmpty(t, list.Items)

		c := newClient(t, router)
		c.request(t, "POST", "/api/v1/auth/login", map[string]string{
			"email": "inv-admin@example.test", "password": "Test account password 123",
		}, 200)
		c.selectCompany(t, companyID)
		c.failure(t, "POST", invoicesPath+"/"+list.Items[0].ID.String()+"/void", map[string]any{
			"reason": "Has allocations", "void_date": "2043-01-20",
		}, 409, "conflict")
	})

	t.Run("20 concurrent posts produce gap-free unique invoice numbers", func(t *testing.T) {
		const n = 20
		draftIDs := make([]uuid.UUID, n)
		for i := range n {
			d := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
				"customer_id": cust.ID, "invoice_date": "2043-01-15",
				"lines": []map[string]any{{"description": fmt.Sprintf("Concurrent %d", i), "quantity": "1", "unit_price": "10.00", "account_id": revSales.ID}},
			}, 201))
			draftIDs[i] = d.ID
		}

		var wg sync.WaitGroup
		seqs := make([]int64, n)
		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				res := finance.send(t.Context(), "POST", invoicesPath+"/"+draftIDs[idx].String()+"/post", nil)
				require.Equal(t, 200, res.Code, res.Body.String())
				posted := decode[invoiceResponse](t, res)
				require.NotNil(t, posted.NumberSeq)
				seqs[idx] = *posted.NumberSeq
			}(i)
		}
		wg.Wait()

		seen := make(map[int64]bool, n)
		var minSeq, maxSeq int64 = 1<<62 - 1, 0
		for _, s := range seqs {
			require.False(t, seen[s], "duplicate seq %d", s)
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

func createTestAccount(t *testing.T, c *client, code, name, acctType string, postable bool) struct {
	ID uuid.UUID `json:"id"`
} {
	t.Helper()
	res := c.request(t, "POST", "/api/v1/accounts", map[string]any{
		"code": code, "name": name, "type": acctType, "is_postable": postable,
	}, 201)
	return decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, res)
}

func assertInvoiceAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
	t.Helper()
	var count int
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FROM audit.audit_logs
			WHERE company_id = $1 AND request_id = $2 AND action = $3 AND entity_type = 'sales_invoice' AND entity_id = $4
		`, companyID, response.Header().Get("X-Request-ID"), action, entityID).Scan(&count)
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
