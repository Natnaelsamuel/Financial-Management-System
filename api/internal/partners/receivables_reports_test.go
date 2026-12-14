package partners_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const (
	agingReportPath          = "/api/v1/reports/receivables-aging"
	reconciliationReportPath = "/api/v1/reports/receivables-reconciliation"
)

type agingAmountsResponse struct {
	NotYetDue        string `json:"not_yet_due"`
	Days1To30        string `json:"days_1_to_30"`
	Days31To60       string `json:"days_31_to_60"`
	Days61To90       string `json:"days_61_to_90"`
	DaysOver90       string `json:"days_over_90"`
	BalanceDue       string `json:"balance_due"`
	UnappliedCredits string `json:"unapplied_credits"`
	NetBalance       string `json:"net_balance"`
}

type agingCustomerRowResponse struct {
	CustomerID   uuid.UUID `json:"customer_id"`
	CustomerCode string    `json:"customer_code"`
	CustomerName string    `json:"customer_name"`
	agingAmountsResponse
}

type agingReportResponse struct {
	AsOf   string                     `json:"as_of"`
	Basis  string                     `json:"basis"`
	Items  []agingCustomerRowResponse `json:"items"`
	Totals agingAmountsResponse       `json:"totals"`
}

type statementLineResponse struct {
	Type           string    `json:"type"`
	DocumentID     uuid.UUID `json:"document_id"`
	DocumentNumber string    `json:"document_number"`
	Date           string    `json:"date"`
	DueDate        *string   `json:"due_date,omitempty"`
	ExternalNumber *string   `json:"external_number,omitempty"`
	Reference      string    `json:"reference"`
	Debit          string    `json:"debit"`
	Credit         string    `json:"credit"`
	RunningBalance string    `json:"running_balance"`
}

type statementResponse struct {
	CustomerID     uuid.UUID               `json:"customer_id"`
	CustomerCode   string                  `json:"customer_code"`
	CustomerName   string                  `json:"customer_name"`
	From           string                  `json:"from"`
	To             string                  `json:"to"`
	OpeningBalance string                  `json:"opening_balance"`
	Lines          []statementLineResponse `json:"lines"`
	ClosingBalance string                  `json:"closing_balance"`
}

type reconciliationCustomerRowResponse struct {
	CustomerID      uuid.UUID `json:"customer_id"`
	CustomerCode    string    `json:"customer_code"`
	CustomerName    string    `json:"customer_name"`
	CustomerBalance string    `json:"customer_balance"`
	LedgerBalance   string    `json:"ledger_balance"`
	Difference      string    `json:"difference"`
}

type reconciliationReportResponse struct {
	AsOf                  string                              `json:"as_of"`
	HasARMapping          bool                                `json:"has_ar_mapping"`
	LedgerARBalance       string                              `json:"ledger_ar_balance"`
	CustomerBalancesTotal string                              `json:"customer_balances_total"`
	Difference            string                              `json:"difference"`
	Reconciled            bool                                `json:"reconciled"`
	UnattributedLedgerAR  string                              `json:"unattributed_ledger_ar"`
	Items                 []reconciliationCustomerRowResponse `json:"items"`
}

func TestReceivablesReports(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "reports-admin@example.test")
	other, _ := f.admin(t, "reports-other@example.test")

	finance, financeID := f.user(t, "reports-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "reports-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	sales := createTestAccount(t, admin, "4000", "Sales Revenue", "revenue", true)
	equity := createTestAccount(t, admin, "3100", "Opening Equity", "equity", true)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2045", "start_date": "2045-01-01", "end_date": "2045-12-31", "mode": "monthly",
	}, 201)
	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2046", "start_date": "2046-01-01", "end_date": "2046-12-31", "mode": "monthly",
	}, 201)

	c1 := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{"name": "Alpha Customer"}, 201))
	c2 := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{"name": "Beta Customer"}, 201))

	t.Run("roles, validation, and isolation", func(t *testing.T) {
		guest := newClient(t, f.router)
		stmtPath := fmt.Sprintf("/api/v1/customers/%s/statement", c1.ID)

		for _, path := range []string{agingReportPath, stmtPath, reconciliationReportPath} {
			guest.request(t, "GET", path, nil, http.StatusUnauthorized)
			platform.failure(t, "GET", path, nil, http.StatusForbidden, "forbidden")
			finance.request(t, "GET", path, nil, http.StatusOK)
		}

		admin.failure(t, "GET", agingReportPath+"?as_of=bad-date", nil, 400, "validation_failed")
		admin.failure(t, "GET", agingReportPath+"?customer_id=bad-uuid", nil, 400, "validation_failed")
		admin.failure(t, "GET", agingReportPath+"?basis=posted_at", nil, 400, "validation_failed")
		admin.failure(t, "GET", stmtPath+"?from=2046-03-01&to=2046-02-01", nil, 400, "validation_failed")
		admin.failure(t, "GET", reconciliationReportPath+"?as_of=not-a-date", nil, 400, "validation_failed")
		admin.failure(t, "GET", fmt.Sprintf("/api/v1/customers/%s/statement", uuid.New()), nil, 404, "not_found")
		other.failure(t, "GET", stmtPath, nil, 404, "not_found")
	})

	t.Run("aging bucket boundaries, historical as_of, voids, reversals, statement, and reconciliation", func(t *testing.T) {
		// Opening balance journal entry: 500.00 AR debit on 2046-01-01, while imported opening invoices total 100.00 initially (mismatch 400.00).
		uploadCustomerOpening(t, admin, custOpeningImportPath, "2046-01-01",
			fmt.Sprintf("customer_code,external_number,invoice_date,due_date,amount\n%s,OB-1,2045-12-01,2046-04-01,100.00\n", c1.Code), 201)

		glCSV := "account_code,debit,credit\n1200,500.00,0.00\n3100,0.00,500.00\n"
		obJE := decode[struct {
			ID uuid.UUID `json:"id"`
		}](t, uploadCustomerOpening(t, admin, "/api/v1/opening-balances/import", "2046-01-01", glCSV, 201))
		admin.request(t, "POST", "/api/v1/journal-entries/"+obJE.ID.String()+"/post", nil, 200)
		_ = equity

		mismatch := decode[reconciliationReportResponse](t, admin.request(t, "GET", reconciliationReportPath+"?as_of=2046-01-01", nil, 200))
		require.True(t, mismatch.HasARMapping)
		require.Equal(t, "500.00", mismatch.LedgerARBalance)
		require.Equal(t, "100.00", mismatch.CustomerBalancesTotal)
		require.Equal(t, "400.00", mismatch.Difference)
		require.False(t, mismatch.Reconciled)

		// Import remaining 400.00 opening invoice for c2 so opening balances match 500.00.
		uploadCustomerOpening(t, admin, custOpeningImportPath, "2046-01-01",
			fmt.Sprintf("customer_code,external_number,invoice_date,due_date,amount\n%s,OB-2,2045-12-01,2046-04-01,400.00\n", c2.Code), 201)

		// Create invoices hitting every aging bucket boundary as of 2046-04-01 (plus one draft that must be excluded).
		postInv := func(custID uuid.UUID, invDate, dueDate, price, ref string) invoiceResponse {
			draft := decode[invoiceResponse](t, admin.request(t, "POST", invoicesPath, map[string]any{
				"customer_id": custID, "invoice_date": invDate, "due_date": dueDate, "reference": ref,
				"lines": []map[string]any{{"description": ref, "quantity": "1", "unit_price": price, "account_id": sales.ID}},
			}, 201))
			return decode[invoiceResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/post", invoicesPath, draft.ID), nil, 200))
		}
		// Draft invoice (must never appear in aging, statement, or reconciliation).
		admin.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": c1.ID, "invoice_date": "2046-01-10", "due_date": "2046-01-10", "reference": "DRAFT-IGNORED",
			"lines": []map[string]any{{"description": "Draft", "quantity": "1", "unit_price": "999.00", "account_id": sales.ID}},
		}, 201)

		// Bucket boundaries for c1 as of 2046-04-01 (opening invoice OB-1 = 100.00 due 2046-04-01 is 0 days overdue -> not_yet_due):
		_ = postInv(c1.ID, "2046-03-01", "2046-03-31", "10.00", "1d")           // 1 day overdue -> 1-30
		_ = postInv(c1.ID, "2046-02-15", "2046-03-02", "20.00", "30d")          // 30 days overdue -> 1-30
		_ = postInv(c1.ID, "2046-02-10", "2046-03-01", "30.00", "31d")          // 31 days overdue -> 31-60
		_ = postInv(c1.ID, "2046-01-15", "2046-01-31", "40.00", "60d")          // 60 days overdue -> 31-60
		_ = postInv(c1.ID, "2046-01-10", "2046-01-30", "50.00", "61d")          // 61 days overdue -> 61-90
		_ = postInv(c1.ID, "2045-12-20", "2046-01-01", "60.00", "90d")          // 90 days overdue -> 61-90
		invOver90 := postInv(c1.ID, "2045-12-01", "2045-12-31", "70.00", "91d") // 91 days overdue -> >90

		// Voidable invoice on 2046-02-01, voided on 2046-02-20.
		invVoided := postInv(c2.ID, "2046-02-01", "2046-02-01", "25.00", "TO-VOID")
		admin.request(t, "POST", fmt.Sprintf("%s/%s/void", invoicesPath, invVoided.ID), map[string]any{
			"reason": "Cancelled order", "void_date": "2046-02-20",
		}, 200)

		// Receipt for c1 on 2046-03-15 for 90.00: 70.00 allocated to invOver90 (applied_on = 2046-03-15), 20.00 unapplied;
		// then allocation reversed (reversed_on = today UTC).
		rctDraft := decode[receiptResponse](t, admin.request(t, "POST", receiptsPath, map[string]any{
			"customer_id": c1.ID, "receipt_date": "2046-03-15", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "90.00",
			"reference":   "RCT-UNAPPLIED",
			"allocations": []map[string]any{{"invoice_id": invOver90.ID, "amount": "70.00"}},
		}, 201))
		rct := decode[receiptResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/post", receiptsPath, rctDraft.ID), nil, 200))
		require.Len(t, rct.Allocations, 1)

		// Credit note for c2 on 2046-03-20 for 50.00 (unapplied).
		cnDraft := decode[creditNoteResponse](t, admin.request(t, "POST", creditNotesPath, map[string]any{
			"customer_id": c2.ID, "credit_note_date": "2046-03-20", "reason": "Goodwill",
			"lines": []map[string]any{{"description": "Credit", "quantity": "1", "unit_price": "50.00", "account_id": sales.ID}},
		}, 201))
		admin.request(t, "POST", fmt.Sprintf("%s/%s/post", creditNotesPath, cnDraft.ID), nil, 200)

		// Aging as of 2046-04-01 (before today's reversal):
		// c1: not_yet_due=100.00, 1_30=30.00 (10+20), 31_60=70.00 (30+40), 61_90=110.00 (50+60), over_90=0.00 (70 paid by rct),
		//     balance_due=310.00, unapplied_credits=20.00, net_balance=290.00.
		// c2: not_yet_due=400.00, balance_due=400.00, unapplied_credits=50.00, net_balance=350.00.
		agingBeforeRev := decode[agingReportResponse](t, finance.request(t, "GET", agingReportPath+"?as_of=2046-04-01", nil, 200))
		require.Equal(t, "due_date", agingBeforeRev.Basis)
		require.Len(t, agingBeforeRev.Items, 2)
		require.Equal(t, "100.00", agingBeforeRev.Items[0].NotYetDue)
		require.Equal(t, "30.00", agingBeforeRev.Items[0].Days1To30)
		require.Equal(t, "70.00", agingBeforeRev.Items[0].Days31To60)
		require.Equal(t, "110.00", agingBeforeRev.Items[0].Days61To90)
		require.Equal(t, "0.00", agingBeforeRev.Items[0].DaysOver90)
		require.Equal(t, "310.00", agingBeforeRev.Items[0].BalanceDue)
		require.Equal(t, "20.00", agingBeforeRev.Items[0].UnappliedCredits)
		require.Equal(t, "290.00", agingBeforeRev.Items[0].NetBalance)
		require.Equal(t, "710.00", agingBeforeRev.Totals.BalanceDue)
		require.Equal(t, "70.00", agingBeforeRev.Totals.UnappliedCredits)
		require.Equal(t, "640.00", agingBeforeRev.Totals.NetBalance)

		// Filter by customer_id and basis=invoice_date:
		agingByInvDate := decode[agingReportResponse](t, admin.request(t, "GET", fmt.Sprintf("%s?as_of=2046-04-01&customer_id=%s&basis=invoice_date", agingReportPath, c1.ID), nil, 200))
		require.Len(t, agingByInvDate.Items, 1)
		// On invoice_date basis as of 2046-04-01:
		// 2046-03-01 (31d -> 10.00), 2046-02-15 (45d -> 20.00), 2046-02-10 (50d -> 30.00): 31_60 = 60.00
		// 2046-01-15 (76d -> 40.00), 2046-01-10 (81d -> 50.00): 61_90 = 90.00
		// 2045-12-20 (102d -> 60.00), 2045-12-01 (121d -> 100.00): over_90 = 160.00
		require.Equal(t, "0.00", agingByInvDate.Items[0].NotYetDue)
		require.Equal(t, "0.00", agingByInvDate.Items[0].Days1To30)
		require.Equal(t, "60.00", agingByInvDate.Items[0].Days31To60)
		require.Equal(t, "90.00", agingByInvDate.Items[0].Days61To90)
		require.Equal(t, "160.00", agingByInvDate.Items[0].DaysOver90)

		// Historical as_of = 2046-02-10 (before invVoided void on 2046-02-20, before receipt on 2046-03-15, before CN on 2046-03-20):
		recMid := decode[reconciliationReportResponse](t, admin.request(t, "GET", reconciliationReportPath+"?as_of=2046-02-10", nil, 200))
		require.True(t, recMid.Reconciled)
		require.Equal(t, "0.00", recMid.Difference)
		agingMid := decode[agingReportResponse](t, admin.request(t, "GET", fmt.Sprintf("%s?as_of=2046-02-10&customer_id=%s", agingReportPath, c2.ID), nil, 200))
		require.Equal(t, "425.00", agingMid.Items[0].BalanceDue)

		// Reverse the allocation (sets reversed_on = today UTC, which is < 2046-04-01 since test dates are in 2046):
		admin.request(t, "DELETE", fmt.Sprintf("/api/v1/allocations/%s", rct.Allocations[0].ID), nil, 200)
		// As of today (or 2046-04-01 since reversed_on is today < 2046-04-01): allocation is reversed, so invOver90 (70.00) returns to over_90 and rct unapplied becomes 90.00.
		agingAfterRev := decode[agingReportResponse](t, admin.request(t, "GET", agingReportPath+"?as_of=2046-04-01", nil, 200))
		require.Equal(t, "70.00", agingAfterRev.Items[0].DaysOver90)
		require.Equal(t, "380.00", agingAfterRev.Items[0].BalanceDue)
		require.Equal(t, "90.00", agingAfterRev.Items[0].UnappliedCredits)
		require.Equal(t, "290.00", agingAfterRev.Items[0].NetBalance)

		// Statement for c1 from 2046-01-01 to 2046-04-01:
		// Opening balance as of 2045-12-31 = OB-1 (100.00) + 90d (60.00) + 91d (70.00) = 230.00
		// Lines in [2046-01-01, 2046-04-01]: 61d (+50), 60d (+40), 31d (+30), 30d (+20), 1d (+10), RCT (-90) -> closing = 290.00
		stmt := decode[statementResponse](t, finance.request(t, "GET", fmt.Sprintf("/api/v1/customers/%s/statement?from=2046-01-01&to=2046-04-01", c1.ID), nil, 200))
		require.Equal(t, "230.00", stmt.OpeningBalance)
		require.Len(t, stmt.Lines, 6)
		require.Equal(t, "290.00", stmt.ClosingBalance)
		require.Equal(t, "290.00", stmt.Lines[len(stmt.Lines)-1].RunningBalance)

		// Statement for c2 across void date:
		stmtC2 := decode[statementResponse](t, admin.request(t, "GET", fmt.Sprintf("/api/v1/customers/%s/statement?from=2046-01-01&to=2046-04-01", c2.ID), nil, 200))
		require.Equal(t, "400.00", stmtC2.OpeningBalance)
		require.Equal(t, "350.00", stmtC2.ClosingBalance)

		// Full reconciliation as of 2046-04-01:
		recEnd := decode[reconciliationReportResponse](t, finance.request(t, "GET", reconciliationReportPath+"?as_of=2046-04-01", nil, 200))
		require.True(t, recEnd.Reconciled)
		require.Equal(t, "640.00", recEnd.LedgerARBalance)
		require.Equal(t, "640.00", recEnd.CustomerBalancesTotal)
		require.Equal(t, "0.00", recEnd.Difference)

		// Cross-tenant isolation: other company sees zero totals and no items.
		otherAging := decode[agingReportResponse](t, other.request(t, "GET", agingReportPath+"?as_of=2046-04-01", nil, 200))
		require.Empty(t, otherAging.Items)
		require.Equal(t, "0.00", otherAging.Totals.NetBalance)
		otherRec := decode[reconciliationReportResponse](t, other.request(t, "GET", reconciliationReportPath+"?as_of=2046-04-01", nil, 200))
		require.Empty(t, otherRec.Items)
		require.Equal(t, "0.00", otherRec.CustomerBalancesTotal)

		_ = time.DateOnly
	})
}
