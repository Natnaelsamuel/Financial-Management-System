package partners_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const (
	payablesAgingPath          = "/api/v1/reports/payables-aging"
	payablesReconciliationPath = "/api/v1/reports/payables-reconciliation"
)

type payablesAgingAmounts struct {
	NotYetDue        string `json:"not_yet_due"`
	Days1To30        string `json:"days_1_to_30"`
	Days31To60       string `json:"days_31_to_60"`
	Days61To90       string `json:"days_61_to_90"`
	DaysOver90       string `json:"days_over_90"`
	BalanceDue       string `json:"balance_due"`
	UnappliedCredits string `json:"unapplied_credits"`
	NetBalance       string `json:"net_balance"`
}

type payablesAgingRow struct {
	VendorID   uuid.UUID `json:"vendor_id"`
	VendorCode string    `json:"vendor_code"`
	VendorName string    `json:"vendor_name"`
	payablesAgingAmounts
}

type payablesAgingResponse struct {
	AsOf   string               `json:"as_of"`
	Basis  string               `json:"basis"`
	Items  []payablesAgingRow   `json:"items"`
	Totals payablesAgingAmounts `json:"totals"`
}

type vendorStatementLine struct {
	Type           string    `json:"type"`
	DocumentID     uuid.UUID `json:"document_id"`
	DocumentNumber string    `json:"document_number"`
	Date           string    `json:"date"`
	DueDate        *string   `json:"due_date"`
	ExternalNumber *string   `json:"external_number"`
	Reference      string    `json:"reference"`
	Debit          string    `json:"debit"`
	Credit         string    `json:"credit"`
	RunningBalance string    `json:"running_balance"`
}

type vendorStatementResponse struct {
	VendorID       uuid.UUID             `json:"vendor_id"`
	VendorCode     string                `json:"vendor_code"`
	VendorName     string                `json:"vendor_name"`
	From           string                `json:"from"`
	To             string                `json:"to"`
	OpeningBalance string                `json:"opening_balance"`
	Lines          []vendorStatementLine `json:"lines"`
	ClosingBalance string                `json:"closing_balance"`
}

type payablesReconciliationRow struct {
	VendorID      uuid.UUID `json:"vendor_id"`
	VendorCode    string    `json:"vendor_code"`
	VendorName    string    `json:"vendor_name"`
	VendorBalance string    `json:"vendor_balance"`
	LedgerBalance string    `json:"ledger_balance"`
	Difference    string    `json:"difference"`
}

type payablesReconciliationResponse struct {
	AsOf                 string                      `json:"as_of"`
	HasAPMapping         bool                        `json:"has_ap_mapping"`
	LedgerAPBalance      string                      `json:"ledger_ap_balance"`
	VendorBalancesTotal  string                      `json:"vendor_balances_total"`
	Difference           string                      `json:"difference"`
	Reconciled           bool                        `json:"reconciled"`
	UnattributedLedgerAP string                      `json:"unattributed_ledger_ap"`
	Items                []payablesReconciliationRow `json:"items"`
}

func TestPayablesReports(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "pr-admin@example.test")
	other, _ := f.admin(t, "pr-other@example.test")

	finance, financeID := f.user(t, "pr-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "pr-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	bank := createTestAccount(t, admin, "1020", "Bank", "asset", true)
	ap := createTestAccount(t, admin, "2000", "Accounts Payable", "liability", true)
	whtPay := createTestAccount(t, admin, "2200", "Withholding Payable", "liability", true)
	exp := createTestAccount(t, admin, "5100", "Purchases Expense", "expense", true)
	equity := createTestAccount(t, admin, "3100", "Opening Equity", "equity", true)
	_ = equity

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)
	admin.request(t, "PUT", "/api/v1/account-mappings/withholding_payable", map[string]any{"account_id": whtPay.ID}, 200)

	// Open fiscal years 2046 and 2047
	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2046", "start_date": "2046-01-01", "end_date": "2046-12-31", "mode": "monthly",
	}, 201)
	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2047", "start_date": "2047-01-01", "end_date": "2047-12-31", "mode": "monthly",
	}, 201)

	v1 := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{"name": "Aging Vendor A"}, 201))
	v2 := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{"name": "History Vendor B"}, 201))

	postBill := func(vendorID uuid.UUID, vin, billDate, dueDate, amount string) purchaseBillResponse {
		d := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vendorID, "vendor_invoice_number": vin, "bill_date": billDate, "due_date": dueDate,
			"lines": []map[string]any{{"description": vin, "quantity": "1", "unit_price": amount, "account_id": exp.ID}},
		}, 201))
		return decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath+"/"+d.ID.String()+"/post", nil, 200))
	}

	t.Run("roles, isolation, validation, and bucket boundaries", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", payablesAgingPath, nil, 401)
		guest.request(t, "GET", payablesReconciliationPath, nil, 401)
		guest.request(t, "GET", vendorsPath+"/"+v1.ID.String()+"/statement", nil, 401)
		platform.failure(t, "GET", payablesAgingPath, nil, 403, "forbidden")
		platform.failure(t, "GET", payablesReconciliationPath, nil, 403, "forbidden")
		platform.failure(t, "GET", vendorsPath+"/"+v1.ID.String()+"/statement", nil, 403, "forbidden")

		finance.failure(t, "GET", payablesAgingPath+"?basis=invalid", nil, 400, "validation_failed")
		finance.failure(t, "GET", vendorsPath+"/"+v1.ID.String()+"/statement?from=2047-02-01&to=2047-01-01", nil, 400, "validation_failed")

		// as_of = 2047-06-01
		// not_yet_due: due 2047-06-01 (0 days) -> 10.00, due 2047-06-15 -> 11.00
		// 1-30: due 2047-05-31 (1 day) -> 20.00, due 2047-05-02 (30 days) -> 21.00
		// 31-60: due 2047-05-01 (31 days) -> 30.00, due 2047-04-02 (60 days) -> 31.00
		// 61-90: due 2047-04-01 (61 days) -> 40.00, due 2047-03-03 (90 days) -> 41.00
		// >90: due 2047-03-02 (91 days) -> 50.00
		postBill(v1.ID, "B-DUE-0", "2047-05-20", "2047-06-01", "10.00")
		postBill(v1.ID, "B-FUT", "2047-05-25", "2047-06-15", "11.00")
		postBill(v1.ID, "B-1", "2047-05-15", "2047-05-31", "20.00")
		postBill(v1.ID, "B-30", "2047-04-20", "2047-05-02", "21.00")
		postBill(v1.ID, "B-31", "2047-04-15", "2047-05-01", "30.00")
		postBill(v1.ID, "B-60", "2047-03-15", "2047-04-02", "31.00")
		postBill(v1.ID, "B-61", "2047-03-10", "2047-04-01", "40.00")
		postBill(v1.ID, "B-90", "2047-02-15", "2047-03-03", "41.00")
		postBill(v1.ID, "B-91", "2047-02-10", "2047-03-02", "50.00")

		// Draft bill must be excluded from aging, statement, and reconciliation
		finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": v1.ID, "vendor_invoice_number": "DRAFT-1", "bill_date": "2047-05-01", "due_date": "2047-05-10",
			"lines": []map[string]any{{"description": "Draft", "quantity": "1", "unit_price": "999.00", "account_id": exp.ID}},
		}, 201)

		// Opening bill (2046-12-20, due 2047-01-15 -> >90 days overdue on 2047-06-01) must be included
		uploadVendorOpening(t, admin, vendOpeningImportPath, "2047-01-01",
			"vendor_code,external_number,bill_date,due_date,amount\n"+v1.Code+",OB-1,2046-12-20,2047-01-15,100.00\n", 201)

		// Unapplied payment of 25.00
		pDraft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": v1.ID, "payment_date": "2047-05-28", "account_id": bank.ID,
			"payment_method": "bank_transfer", "amount_paid": "25.00",
		}, 201))
		finance.request(t, "POST", vendorPaymentsPath+"/"+pDraft.ID.String()+"/post", nil, 200)

		agingDue := decode[payablesAgingResponse](t, finance.request(t, "GET", payablesAgingPath+"?as_of=2047-06-01&vendor_id="+v1.ID.String(), nil, 200))
		require.Equal(t, "due_date", agingDue.Basis)
		require.Len(t, agingDue.Items, 1)
		row := agingDue.Items[0]
		require.Equal(t, "21.00", row.NotYetDue)
		require.Equal(t, "41.00", row.Days1To30)
		require.Equal(t, "61.00", row.Days31To60)
		require.Equal(t, "81.00", row.Days61To90)
		require.Equal(t, "150.00", row.DaysOver90) // 50 + 100 opening bill
		require.Equal(t, "354.00", row.BalanceDue)
		require.Equal(t, "25.00", row.UnappliedCredits)
		require.Equal(t, "329.00", row.NetBalance)
		require.Equal(t, agingDue.Items[0].payablesAgingAmounts, agingDue.Totals)

		// basis=bill_date shifts buckets according to bill_date:
		// 1-30 (2047-05-02..2047-05-31): 10+11+20 = 41.00
		// 31-60 (2047-04-02..2047-05-01): 21+30 = 51.00
		// 61-90 (2047-03-03..2047-04-01): 31+40 = 71.00
		// >90 (<=2047-03-02): 41+50+100 = 191.00
		agingBill := decode[payablesAgingResponse](t, finance.request(t, "GET", payablesAgingPath+"?as_of=2047-06-01&vendor_id="+v1.ID.String()+"&basis=bill_date", nil, 200))
		require.Equal(t, "bill_date", agingBill.Basis)
		require.Equal(t, "0.00", agingBill.Totals.NotYetDue)
		require.Equal(t, "41.00", agingBill.Totals.Days1To30)
		require.Equal(t, "51.00", agingBill.Totals.Days31To60)
		require.Equal(t, "71.00", agingBill.Totals.Days61To90)
		require.Equal(t, "191.00", agingBill.Totals.DaysOver90)
		require.Equal(t, "354.00", agingBill.Totals.BalanceDue)

		// Bills list due_from / due_to filter (due week 2047-05-31..2047-06-01 -> B-1 and B-DUE-0)
		dueWeek := decode[purchaseBillPage](t, finance.request(t, "GET", purchaseBillsPath+"?vendor_id="+v1.ID.String()+"&due_from=2047-05-31&due_to=2047-06-01", nil, 200))
		require.Len(t, dueWeek.Items, 2)

		// Mismatch in reconciliation when opening bill (100.00) has no matching opening-balance AP entry
		recMismatch := decode[payablesReconciliationResponse](t, finance.request(t, "GET", payablesReconciliationPath+"?as_of=2047-06-01", nil, 200))
		require.True(t, recMismatch.HasAPMapping)
		require.False(t, recMismatch.Reconciled)
		require.Equal(t, "229.00", recMismatch.LedgerAPBalance)     // 254 posted bills - 25 payment (no OB entry)
		require.Equal(t, "329.00", recMismatch.VendorBalancesTotal) // includes 100 OB bill
		require.Equal(t, "-100.00", recMismatch.Difference)

		// Post matching opening-balance entry (credit AP 100.00) -> reconciled: true, difference: 0.00, unattributed_ledger_ap: 100.00
		obDraft := decode[idResult](t, uploadVendorOpening(t, admin, "/api/v1/opening-balances/import", "2047-01-01",
			"account_code,debit,credit\n3100,100.00,0\n2000,0,100.00\n", 201))
		admin.request(t, "POST", "/api/v1/journal-entries/"+obDraft.ID.String()+"/post", nil, 200)

		recMatched := decode[payablesReconciliationResponse](t, finance.request(t, "GET", payablesReconciliationPath+"?as_of=2047-06-01", nil, 200))
		require.True(t, recMatched.Reconciled)
		require.Equal(t, "329.00", recMatched.LedgerAPBalance)
		require.Equal(t, "329.00", recMatched.VendorBalancesTotal)
		require.Equal(t, "0.00", recMatched.Difference)
		require.Equal(t, "100.00", recMatched.UnattributedLedgerAP)

		// Cross-tenant isolation
		otherAging := decode[payablesAgingResponse](t, other.request(t, "GET", payablesAgingPath+"?as_of=2047-06-01", nil, 200))
		require.Empty(t, otherAging.Items)
		other.failure(t, "GET", vendorsPath+"/"+v1.ID.String()+"/statement", nil, 404, "not_found")
		otherRec := decode[payablesReconciliationResponse](t, other.request(t, "GET", payablesReconciliationPath+"?as_of=2047-06-01", nil, 200))
		require.Equal(t, "0.00", otherRec.VendorBalancesTotal)
		require.Equal(t, "0.00", otherRec.LedgerAPBalance)
	})

	t.Run("historical as_of rules, statement running balance, and reconciliation across lifecycle", func(t *testing.T) {
		// 2047-01-05: Bill B1 = 500.00 (due 2047-01-20)
		b1 := postBill(v2.ID, "H-B1", "2047-01-05", "2047-01-20", "500.00")
		// 2047-01-08: Bill B2 = 200.00 (due 2047-01-25), voided on 2047-01-18
		b2 := postBill(v2.ID, "H-B2", "2047-01-08", "2047-01-25", "200.00")
		admin.request(t, "POST", purchaseBillsPath+"/"+b2.ID.String()+"/void", map[string]any{
			"reason": "Duplicate order", "void_date": "2047-01-18",
		}, 200)

		// 2047-01-10: Payment P1 = 300.00 (294.00 bank + 6.00 WHT), allocated 250.00 to B1 (50.00 unapplied)
		p1Draft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": v2.ID, "payment_date": "2047-01-10", "account_id": bank.ID,
			"payment_method": "bank_transfer", "amount_paid": "294.00", "withholding_amount": "6.00",
			"allocations": []map[string]any{{"bill_id": b1.ID, "amount": "250.00"}},
		}, 201))
		p1 := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath+"/"+p1Draft.ID.String()+"/post", nil, 200))

		// 2047-01-12: Debit note DN1 = 100.00 (unapplied)
		dnDraft := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": v2.ID, "debit_note_date": "2047-01-12", "reason": "Returned batch",
			"lines": []map[string]any{{"description": "Ret", "quantity": "1", "unit_price": "100.00", "account_id": exp.ID}},
		}, 201))
		dn1 := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath+"/"+dnDraft.ID.String()+"/post", nil, 200))

		// 2047-01-14: Refund RF1 = 40.00 against DN1 (voided later on 2047-01-22)
		rfDraft := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": v2.ID, "refund_date": "2047-01-14",
			"account_id": bank.ID, "payment_method": "cash", "amount": "40.00", "source_debit_note_id": dn1.ID,
		}, 201))
		rf1 := decode[refundResponse](t, finance.request(t, "POST", refundsPath+"/"+rfDraft.ID.String()+"/post", nil, 200))
		admin.request(t, "POST", refundsPath+"/"+rf1.ID.String()+"/void", map[string]any{
			"reason": "Entered wrong date", "void_date": "2047-01-22",
		}, 200)

		agingV2 := func(asOf string) payablesAgingAmounts {
			rep := decode[payablesAgingResponse](t, finance.request(t, "GET", payablesAgingPath+"?as_of="+asOf+"&vendor_id="+v2.ID.String(), nil, 200))
			require.Len(t, rep.Items, 1)
			return rep.Items[0].payablesAgingAmounts
		}
		assertReconciled := func(asOf string) {
			rec := decode[payablesReconciliationResponse](t, finance.request(t, "GET", payablesReconciliationPath+"?as_of="+asOf, nil, 200))
			require.True(t, rec.Reconciled, "as_of=%s ledger=%s vendors=%s diff=%s", asOf, rec.LedgerAPBalance, rec.VendorBalancesTotal, rec.Difference)
			require.Equal(t, "0.00", rec.Difference)
		}

		// 2047-01-11: B1(500) + B2(200, voided later on 01-18) - alloc(250) = 450 due; unapplied=50; net=400
		a11 := agingV2("2047-01-11")
		require.Equal(t, "450.00", a11.BalanceDue)
		require.Equal(t, "50.00", a11.UnappliedCredits)
		require.Equal(t, "400.00", a11.NetBalance)
		assertReconciled("2047-01-11")

		// 2047-01-16: adds DN1(100) and RF1(40, voided later on 01-22) -> unapplied = 50 + (100 - 40) = 110; net = 340
		a16 := agingV2("2047-01-16")
		require.Equal(t, "450.00", a16.BalanceDue)
		require.Equal(t, "110.00", a16.UnappliedCredits)
		require.Equal(t, "340.00", a16.NetBalance)
		assertReconciled("2047-01-16")

		// 2047-01-18: B2 voided on 01-18 -> due = 500 - 250 = 250; unapplied = 110; net = 140
		a18 := agingV2("2047-01-18")
		require.Equal(t, "250.00", a18.BalanceDue)
		require.Equal(t, "110.00", a18.UnappliedCredits)
		require.Equal(t, "140.00", a18.NetBalance)
		assertReconciled("2047-01-18")

		// 2047-01-22: RF1 voided on 01-22 -> unapplied = 50 + 100 = 150; net = 100
		a22 := agingV2("2047-01-22")
		require.Equal(t, "250.00", a22.BalanceDue)
		require.Equal(t, "150.00", a22.UnappliedCredits)
		require.Equal(t, "100.00", a22.NetBalance)
		assertReconciled("2047-01-22")

		// Reverse P1's allocation (sets reversed_on = today UTC; we still verify live bill reopening and statement math)
		_ = p1
		allocID := p1.Allocations[0].ID
		finance.request(t, "DELETE", payableAllocationsPath+"/"+allocID.String(), nil, 200)
		assertReconciled("2047-01-31")

		// Vendor statement from 2047-01-10..2047-01-31:
		// opening (as of 2047-01-09) = B1(500) + B2(200) = 700.00
		// lines: P1(-300), DN1(-100), RF1(+40), B2_void(-200), RF1_void(-40)
		// closing = 700 - 300 - 100 + 40 - 200 - 40 = 100.00
		stmt := decode[vendorStatementResponse](t, finance.request(t, "GET", vendorsPath+"/"+v2.ID.String()+"/statement?from=2047-01-10&to=2047-01-31", nil, 200))
		require.Equal(t, "700.00", stmt.OpeningBalance)
		require.Equal(t, "100.00", stmt.ClosingBalance)
		require.Len(t, stmt.Lines, 5)
		require.Equal(t, "vendor_payment", stmt.Lines[0].Type)
		require.Equal(t, "300.00", stmt.Lines[0].Debit)
		require.Equal(t, "400.00", stmt.Lines[0].RunningBalance)
		require.Equal(t, "debit_note", stmt.Lines[1].Type)
		require.Equal(t, "100.00", stmt.Lines[1].Debit)
		require.Equal(t, "300.00", stmt.Lines[1].RunningBalance)
		require.Equal(t, "refund", stmt.Lines[2].Type)
		require.Equal(t, "40.00", stmt.Lines[2].Credit)
		require.Equal(t, "340.00", stmt.Lines[2].RunningBalance)
		require.Equal(t, "bill_void", stmt.Lines[3].Type)
		require.Equal(t, "200.00", stmt.Lines[3].Debit)
		require.Equal(t, "140.00", stmt.Lines[3].RunningBalance)
		require.Equal(t, "refund_void", stmt.Lines[4].Type)
		require.Equal(t, "40.00", stmt.Lines[4].Debit)
		require.Equal(t, "100.00", stmt.Lines[4].RunningBalance)
	})
}
