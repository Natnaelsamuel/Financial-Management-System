package accounting_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const trialBalancePath = "/api/v1/reports/trial-balance"

type reportWarnings struct {
	UnpostedDraftCount int `json:"unposted_draft_count"`
	OpenBatchCount     int `json:"open_batch_count"`
}

type ledgerResponse struct {
	reportWarnings
	OpeningBalance string       `json:"opening_balance"`
	ClosingBalance string       `json:"closing_balance"`
	Items          []ledgerLine `json:"items"`
	Page           int          `json:"page"`
	PageSize       int          `json:"page_size"`
}

type ledgerLine struct {
	EntryID        uuid.UUID `json:"entry_id"`
	EntryNumber    string    `json:"entry_number"`
	EntryDate      string    `json:"entry_date"`
	LineNumber     int       `json:"line_number"`
	Description    string    `json:"description"`
	Memo           string    `json:"memo"`
	Debit          string    `json:"debit"`
	Credit         string    `json:"credit"`
	RunningBalance string    `json:"running_balance"`
}

type trialAmounts struct {
	OpeningDebit  string `json:"opening_debit"`
	OpeningCredit string `json:"opening_credit"`
	PeriodDebit   string `json:"period_debit"`
	PeriodCredit  string `json:"period_credit"`
	ClosingDebit  string `json:"closing_debit"`
	ClosingCredit string `json:"closing_credit"`
}

type trialBalanceResponse struct {
	reportWarnings
	Items []struct {
		AccountID  uuid.UUID `json:"account_id"`
		Code       string    `json:"code"`
		IsPostable bool      `json:"is_postable"`
		trialAmounts
	} `json:"items"`
	Totals   trialAmounts `json:"totals"`
	Balanced bool         `json:"balanced"`
}

func TestAccountLedger(t *testing.T) {
	f := newFixture(t)
	admin, _ := f.admin(t, "ledger-admin@example.test")
	assets := admin.create(t, accountPayload("100", "asset", nil, false))
	cash := admin.create(t, accountPayload("110", "asset", &assets.ID, true))
	equity := admin.create(t, accountPayload("300", "equity", nil, true))
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2035-12-01", "2035-12-31"), 201)
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2036-01-01", "2036-01-31"), 201)

	postReportEntry(t, admin, "2035-12-30", "Initial deposit",
		journalLinePayload(cash.ID, "100.05", "0", ""), journalLinePayload(equity.ID, "0", "100.05", ""))
	withdrawal := postReportEntry(t, admin, "2036-01-01", "Withdrawal",
		journalLinePayload(cash.ID, "0", "150.10", "Transfer out"), journalLinePayload(equity.ID, "150.10", "0", ""))
	deposit := postReportEntry(t, admin, "2035-12-31", "Deposit less fee",
		journalLinePayload(cash.ID, "20.20", "0", "Deposit"), journalLinePayload(cash.ID, "0", "5.05", "Fee"),
		journalLinePayload(equity.ID, "0", "15.15", ""))
	interest := postReportEntry(t, admin, "2035-12-31", "Interest",
		journalLinePayload(cash.ID, "1.01", "0", "Interest"), journalLinePayload(equity.ID, "0", "1.01", ""))
	postReportEntry(t, admin, "2036-01-02", "Later withdrawal",
		journalLinePayload(cash.ID, "0", "10.00", ""), journalLinePayload(equity.ID, "10.00", "0", ""))
	admin.request(t, "POST", accountsPath+"/"+cash.ID.String()+"/deactivate", nil, 200)

	path := ledgerPath(cash.ID) + "?from=2035-12-31&to=2036-01-01&page_size=2"
	first := decode[ledgerResponse](t, admin.request(t, "GET", path, nil, 200))
	require.Equal(t, []ledgerLine{
		{deposit.ID, "JE-000003", "2035-12-31", 1, "Deposit less fee", "Deposit", "20.20", "0.00", "120.25"},
		{deposit.ID, "JE-000003", "2035-12-31", 2, "Deposit less fee", "Fee", "0.00", "5.05", "115.20"},
	}, first.Items)
	second := decode[ledgerResponse](t, admin.request(t, "GET", path+"&page=2", nil, 200))
	require.Equal(t, []ledgerLine{
		{interest.ID, "JE-000004", "2035-12-31", 1, "Interest", "Interest", "1.01", "0.00", "116.21"},
		{withdrawal.ID, "JE-000002", "2036-01-01", 1, "Withdrawal", "Transfer out", "0.00", "150.10", "-33.89"},
	}, second.Items)
	third := decode[ledgerResponse](t, admin.request(t, "GET", path+"&page=3", nil, 200))
	require.Equal(t, []ledgerLine{}, third.Items)
	for i, result := range []ledgerResponse{first, second, third} {
		require.Equal(t, i+1, result.Page)
		require.Equal(t, 2, result.PageSize)
		require.Equal(t, "100.05", result.OpeningBalance)
		require.Equal(t, "-33.89", result.ClosingBalance)
	}

	creditNormal := decode[ledgerResponse](t, admin.request(t, "GET", ledgerPath(equity.ID)+"?to=2035-12-31", nil, 200))
	require.Equal(t, 25, creditNormal.PageSize)
	require.Equal(t, "0.00", creditNormal.OpeningBalance)
	require.Equal(t, "116.21", creditNormal.ClosingBalance)
	require.Len(t, creditNormal.Items, 3)
	require.Equal(t, "100.05", creditNormal.Items[0].RunningBalance)
	after := decode[ledgerResponse](t, admin.request(t, "GET", ledgerPath(cash.ID)+"?from=2036-01-03", nil, 200))
	require.Equal(t, []ledgerLine{}, after.Items)
	require.Equal(t, "-43.89", after.OpeningBalance)
	require.Equal(t, after.OpeningBalance, after.ClosingBalance)
	header := decode[ledgerResponse](t, admin.request(t, "GET", ledgerPath(assets.ID), nil, 200))
	require.Equal(t, []ledgerLine{}, header.Items)
	require.Equal(t, "0.00", header.ClosingBalance)
}

func TestTrialBalance(t *testing.T) {
	f := newFixture(t)
	admin, _ := f.admin(t, "trial-admin@example.test")
	get := func(query string) trialBalanceResponse {
		result := decode[trialBalanceResponse](t, admin.request(t, "GET", trialBalancePath+query, nil, 200))
		require.True(t, result.Balanced)
		return result
	}
	const zero = "0.00"
	zeros := trialAmounts{zero, zero, zero, zero, zero, zero}
	empty := get("")
	require.NotNil(t, empty.Items)
	require.Empty(t, empty.Items)
	require.Equal(t, zeros, empty.Totals)

	assets := admin.create(t, accountPayload("1000", "asset", nil, false))
	bank := admin.create(t, accountPayload("1100", "asset", &assets.ID, false))
	admin.create(t, accountPayload("1300", "asset", &assets.ID, true))
	admin.create(t, accountPayload("1400", "asset", &assets.ID, false))
	vat := admin.create(t, accountPayload("2100", "liability", nil, true))
	cash := admin.create(t, accountPayload("1110", "asset", &bank.ID, true))
	receivable := admin.create(t, accountPayload("1200", "asset", &assets.ID, true))
	equity := admin.create(t, accountPayload("3100", "equity", nil, true))
	revenue := admin.create(t, accountPayload("4100", "revenue", nil, true))
	rent := admin.create(t, accountPayload("5100", "expense", nil, true))
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2037-12-01", "2037-12-31"), 201)
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2038-01-01", "2038-01-31"), 201)
	postReportEntry(t, admin, "2037-12-30", "Owner investment",
		journalLinePayload(cash.ID, "200000.00", "0", ""), journalLinePayload(equity.ID, "0", "200000.00", ""))
	postReportEntry(t, admin, "2037-12-31", "Rent",
		journalLinePayload(rent.ID, "30000.00", "0", ""), journalLinePayload(cash.ID, "0", "30000.00", ""))
	sale := postReportEntry(t, admin, "2038-01-01", "Sale on credit",
		journalLinePayload(receivable.ID, "115000.00", "0", ""), journalLinePayload(revenue.ID, "0", "100000.00", ""),
		journalLinePayload(vat.ID, "0", "15000.00", ""))
	postReportEntry(t, admin, "2038-01-02", "Customer payment",
		journalLinePayload(cash.ID, "115000.00", "0", ""), journalLinePayload(receivable.ID, "0", "115000.00", ""))
	admin.request(t, "POST", accountsPath+"/"+rent.ID.String()+"/deactivate", nil, 200)

	full := get("?from=2037-12-30&to=2038-01-02")
	require.Equal(t, trialAmounts{zero, zero, "460000.00", "460000.00", "315000.00", "315000.00"}, full.Totals)
	want := []struct {
		id      uuid.UUID
		code    string
		amounts trialAmounts
	}{
		{cash.ID, "1110", trialAmounts{zero, zero, "315000.00", "30000.00", "285000.00", zero}},
		{receivable.ID, "1200", trialAmounts{zero, zero, "115000.00", "115000.00", zero, zero}},
		{vat.ID, "2100", trialAmounts{zero, zero, zero, "15000.00", zero, "15000.00"}},
		{equity.ID, "3100", trialAmounts{zero, zero, zero, "200000.00", zero, "200000.00"}},
		{revenue.ID, "4100", trialAmounts{zero, zero, zero, "100000.00", zero, "100000.00"}},
		{rent.ID, "5100", trialAmounts{zero, zero, "30000.00", zero, "30000.00", zero}},
	}
	require.Len(t, full.Items, len(want))
	for i, row := range full.Items {
		require.Equal(t, want[i].id, row.AccountID)
		require.Equal(t, want[i].code, row.Code)
		require.True(t, row.IsPostable)
		require.Equal(t, want[i].amounts, row.trialAmounts, row.Code)
	}
	day := get("?from=2038-01-01&to=2038-01-01")
	require.Equal(t, trialAmounts{"200000.00", "200000.00", "115000.00", "115000.00", "315000.00", "315000.00"}, day.Totals)
	require.Equal(t, trialAmounts{"170000.00", zero, zero, zero, "170000.00", zero}, day.Items[0].trialAmounts)

	rolled := get("?rollup=true")
	require.Equal(t, full.Totals, rolled.Totals)
	require.Len(t, rolled.Items, len(want)+2)
	require.Equal(t, assets.ID, rolled.Items[0].AccountID)
	require.False(t, rolled.Items[0].IsPostable)
	require.Equal(t, trialAmounts{zero, zero, "430000.00", "145000.00", "285000.00", zero}, rolled.Items[0].trialAmounts)
	require.Equal(t, bank.ID, rolled.Items[1].AccountID)
	require.Equal(t, want[0].amounts, rolled.Items[1].trialAmounts)
	all := get("?include_zero=true")
	require.Len(t, all.Items, len(want)+1)
	require.Equal(t, "1300", all.Items[2].Code)
	require.Equal(t, zeros, all.Items[2].trialAmounts)
	allRolled := get("?include_zero=true&rollup=true")
	require.Len(t, allRolled.Items, len(want)+4)
	require.Equal(t, "1400", allRolled.Items[5].Code)
	require.Equal(t, zeros, allRolled.Items[5].trialAmounts)

	admin.request(t, "POST", journalPath+"/"+sale.ID.String()+"/reverse", map[string]string{
		"reversal_date": "2038-01-03", "reason": "Duplicate sale",
	}, 201)
	after := get("?rollup=true")
	require.Equal(t, trialAmounts{zero, zero, "575000.00", "575000.00", "315000.00", "315000.00"}, after.Totals)
	require.Equal(t, trialAmounts{zero, zero, "430000.00", "260000.00", "170000.00", zero}, after.Items[0].trialAmounts)
	require.Equal(t, trialAmounts{zero, zero, "115000.00", "230000.00", zero, "115000.00"}, after.Items[3].trialAmounts)
	require.Equal(t, trialAmounts{zero, zero, "15000.00", "15000.00", zero, zero}, after.Items[4].trialAmounts)
	opening := get("?from=2038-01-04&rollup=true")
	require.Equal(t, trialAmounts{"315000.00", "315000.00", zero, zero, "315000.00", "315000.00"}, opening.Totals)
	require.Equal(t, trialAmounts{"170000.00", zero, zero, zero, "170000.00", zero}, opening.Items[0].trialAmounts)
	vatLedger := decode[ledgerResponse](t, admin.request(t, "GET", ledgerPath(vat.ID), nil, 200))
	require.Equal(t, "0.00", vatLedger.ClosingBalance)
	require.Len(t, vatLedger.Items, 2)
	require.Equal(t, "15000.00", vatLedger.Items[0].RunningBalance)
	require.Equal(t, "0.00", vatLedger.Items[1].RunningBalance)
}

func TestAccountingReportsAccessAndWarnings(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "reports-admin@example.test")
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
	other, otherCompanyID := f.admin(t, "reports-other@example.test")
	cash := admin.create(t, accountPayload("100", "asset", nil, true))
	equity := admin.create(t, accountPayload("300", "equity", nil, true))
	otherCash := other.create(t, accountPayload("100", "asset", nil, true))
	const day = "2039-01-01"
	for _, c := range []*client{admin, other} {
		c.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", day, "2039-01-31"), 201)
	}
	postReportEntry(t, other, day, "Foreign entry", journalLinePayload(otherCash.ID, "999.99", "0", ""), journalLinePayload(otherCash.ID, "0", "999.99", ""))
	createBalancedDraft(t, other, day, otherCash.ID, otherCash.ID)
	other.request(t, "POST", batchesPath, map[string]string{"name": "Foreign batch"}, 201)
	admin.request(t, "PATCH", companySettingsPath, map[string]string{"posting_mode": "batch"}, 200)
	postable := decode[batchResponse](t, admin.request(t, "POST", batchesPath, map[string]string{"name": "Posted batch"}, 201))
	open := decode[batchResponse](t, admin.request(t, "POST", batchesPath, map[string]string{"name": "Open batch"}, 201))
	for _, batch := range []batchResponse{postable, open} {
		input := journalPayload(day, batch.Name,
			journalLinePayload(cash.ID, "10.10", "0", ""), journalLinePayload(equity.ID, "0", "10.10", ""))
		input["batch_id"] = batch.ID
		admin.request(t, "POST", journalPath, input, 201)
	}
	admin.request(t, "POST", batchesPath+"/"+postable.ID.String()+"/post", nil, 200)
	createBalancedDraft(t, admin, "2039-01-31", cash.ID, equity.ID)

	path := ledgerPath(cash.ID)
	guest := newClient(t, f.router)
	for _, route := range []string{path, trialBalancePath} {
		guest.request(t, "GET", route, nil, 401)
		platform.failure(t, "GET", route, nil, 403, "forbidden")
		for _, invalid := range []string{"?from=2039-02-30", "?to=2039-01-01T00:00:00Z", "?from=2039-01-02&to=" + day} {
			admin.failure(t, "GET", route+invalid, nil, 400, "validation_failed")
		}
	}
	finance.failure(t, "GET", ledgerPath(otherCash.ID)+"?company_id="+otherCompanyID.String(), nil, 404, "not_found")
	finance.failure(t, "GET", ledgerPath(uuid.New()), nil, 404, "not_found")
	admin.failure(t, "GET", accountsPath+"/bad-id/ledger", nil, 400, "validation_failed")
	for _, invalid := range []string{"?page=0", "?page_size=101"} {
		admin.failure(t, "GET", path+invalid, nil, 400, "validation_failed")
	}
	for _, invalid := range []string{"?include_zero=yes", "?rollup=1"} {
		admin.failure(t, "GET", trialBalancePath+invalid, nil, 400, "validation_failed")
	}

	query := "?from=" + day + "&to=" + day + "&company_id=" + otherCompanyID.String()
	ledger := decode[ledgerResponse](t, finance.request(t, "GET", path+query, nil, 200))
	require.Equal(t, reportWarnings{2, 1}, ledger.reportWarnings)
	require.Equal(t, "0.00", ledger.OpeningBalance)
	require.Equal(t, "10.10", ledger.ClosingBalance)
	require.Len(t, ledger.Items, 1)
	require.Equal(t, "Posted batch", ledger.Items[0].Description)
	trial := decode[trialBalanceResponse](t, finance.request(t, "GET", trialBalancePath+query, nil, 200))
	require.Equal(t, ledger.reportWarnings, trial.reportWarnings)
	require.True(t, trial.Balanced)
	require.Equal(t, trialAmounts{"0.00", "0.00", "10.10", "10.10", "10.10", "10.10"}, trial.Totals)
	require.Len(t, trial.Items, 2)
	require.Equal(t, cash.ID, trial.Items[0].AccountID)
	require.Equal(t, equity.ID, trial.Items[1].AccountID)
}

func ledgerPath(accountID uuid.UUID) string {
	return accountsPath + "/" + accountID.String() + "/ledger"
}

func postReportEntry(t *testing.T, c *client, date, description string, lines ...map[string]any) journalResponse {
	t.Helper()
	input := journalPayload(date, description, lines...)
	input["save_as_draft"] = false
	posted := decode[journalResponse](t, c.request(t, "POST", journalPath, input, 201))
	require.Equal(t, "posted", posted.Status)
	return posted
}
