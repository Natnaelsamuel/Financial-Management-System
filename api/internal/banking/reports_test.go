package banking_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

type registerResponse struct {
	BankAccountID  uuid.UUID `json:"bank_account_id"`
	From           *string   `json:"from"`
	To             *string   `json:"to"`
	Status         string    `json:"status"`
	OpeningBalance string    `json:"opening_balance"`
	ClosingBalance string    `json:"closing_balance"`
	Page           int32     `json:"page"`
	PageSize       int32     `json:"page_size"`
	Items          []struct {
		JournalLineID        uuid.UUID  `json:"journal_line_id"`
		EntryID              uuid.UUID  `json:"entry_id"`
		Date                 string     `json:"date"`
		Number               string     `json:"number"`
		Description          string     `json:"description"`
		Source               string     `json:"source"`
		SignedAmount         string     `json:"signed_amount"`
		RunningBalance       string     `json:"running_balance"`
		Cleared              bool       `json:"cleared"`
		ReconciliationID     *uuid.UUID `json:"reconciliation_id"`
		ReconciliationNumber *string    `json:"reconciliation_number"`
	} `json:"items"`
}

type outstandingItem struct {
	Type         string    `json:"type"`
	ID           uuid.UUID `json:"id"`
	Date         string    `json:"date"`
	Number       string    `json:"number"`
	Description  string    `json:"description"`
	Source       string    `json:"source"`
	SignedAmount string    `json:"signed_amount"`
}

type outstandingReportResponse struct {
	BankAccountID uuid.UUID         `json:"bank_account_id"`
	AsOf          string            `json:"as_of"`
	Deposits      []outstandingItem `json:"deposits"`
	Payments      []outstandingItem `json:"payments"`
	DepositsCount int               `json:"deposits_count"`
	DepositsTotal string            `json:"deposits_total"`
	PaymentsCount int               `json:"payments_count"`
	PaymentsTotal string            `json:"payments_total"`
	TotalCount    int               `json:"total_count"`
	NetTotal      string            `json:"net_total"`
}

type reconciliationReportResponse struct {
	ReconciliationID         uuid.UUID         `json:"reconciliation_id"`
	ReconciliationNumber     *string           `json:"reconciliation_number"`
	Status                   string            `json:"status"`
	BankAccountID            uuid.UUID         `json:"bank_account_id"`
	BankAccountName          string            `json:"bank_account_name"`
	StatementDate            string            `json:"statement_date"`
	BeginningBalance         string            `json:"beginning_balance"`
	StatementEndingBalance   string            `json:"statement_ending_balance"`
	ClearedDepositsCount     int               `json:"cleared_deposits_count"`
	ClearedDepositsTotal     string            `json:"cleared_deposits_total"`
	ClearedPaymentsCount     int               `json:"cleared_payments_count"`
	ClearedPaymentsTotal     string            `json:"cleared_payments_total"`
	ClearedTotal             string            `json:"cleared_total"`
	ClearedBalance           string            `json:"cleared_balance"`
	OutstandingDeposits      []outstandingItem `json:"outstanding_deposits"`
	OutstandingPayments      []outstandingItem `json:"outstanding_payments"`
	OutstandingDepositsCount int               `json:"outstanding_deposits_count"`
	OutstandingDepositsTotal string            `json:"outstanding_deposits_total"`
	OutstandingPaymentsCount int               `json:"outstanding_payments_count"`
	OutstandingPaymentsTotal string            `json:"outstanding_payments_total"`
	OutstandingTotal         string            `json:"outstanding_total"`
	AdjustedLedgerBalance    string            `json:"adjusted_ledger_balance"`
	LedgerBalance            string            `json:"ledger_balance"`
	ProofDifference          string            `json:"proof_difference"`
}

type cashPositionResponse struct {
	AsOf     string `json:"as_of"`
	Accounts []struct {
		BankAccountID        uuid.UUID `json:"bank_account_id"`
		Name                 string    `json:"name"`
		Kind                 string    `json:"kind"`
		AccountID            uuid.UUID `json:"account_id"`
		IsActive             bool      `json:"is_active"`
		LedgerBalance        string    `json:"ledger_balance"`
		LastReconciledDate   *string   `json:"last_reconciled_date"`
		LastStatementBalance *string   `json:"last_statement_balance"`
		OutstandingCount     int       `json:"outstanding_count"`
		OutstandingTotal     string    `json:"outstanding_total"`
	} `json:"accounts"`
	TotalBankBalance       string `json:"total_bank_balance"`
	TotalCashBalance       string `json:"total_cash_balance"`
	TotalLedgerBalance     string `json:"total_ledger_balance"`
	TotalOutstandingCount  int    `json:"total_outstanding_count"`
	TotalOutstandingAmount string `json:"total_outstanding_amount"`
}

func TestBankingReports(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "brpt-admin@example.test")
	other, _ := f.admin(t, "brpt-other@example.test")

	finance, financeID := f.user(t, "brpt-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2026", "start_date": "2026-01-01", "end_date": "2026-12-31", "mode": "monthly",
	}, 201)

	createAcct := func(code, name, acctType, subtype string) uuid.UUID {
		body := map[string]any{"code": code, "name": name, "type": acctType, "is_postable": true}
		if subtype != "" {
			body["subtype"] = subtype
		}
		return decode[idResult](t, admin.request(t, "POST", "/api/v1/accounts", body, 201)).ID
	}
	bankGL := createAcct("1020", "CBE Checking", "asset", "bank")
	cashGL := createAcct("1010", "Petty Cash", "asset", "cash")
	equityGL := createAcct("3010", "Owner Equity", "equity", "")
	revGL := createAcct("4010", "Service Revenue", "revenue", "")
	expGL := createAcct("5010", "Bank Fees", "expense", "")

	cbe := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "CBE Main", "kind": "bank", "account_id": bankGL,
	}, 201)).ID
	petty := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "Petty Cash", "kind": "cash", "account_id": cashGL,
	}, 201)).ID

	// Seed opening balances on 2026-01-31: bank 1000.00, cash 250.00
	admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
		"entry_date":  "2026-01-31",
		"description": "Opening balances",
		"lines": []map[string]any{
			{"account_id": bankGL, "debit": "1000.00"},
			{"account_id": cashGL, "debit": "250.00"},
			{"account_id": equityGL, "credit": "1250.00"},
		},
	}, 201)

	// Activate reconciliation setup on CBE at 2026-01-31: start_balance 1050.00, outstanding_payment 50.00 -> diff 0.00
	admin.request(t, "PUT", bankAccountsPath+"/"+cbe.String()+"/reconciliation-setup", map[string]any{
		"start_date": "2026-01-31", "start_balance": "1050.00",
	}, 200)
	openingItem := decode[openingItemResponse](t, admin.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/opening-items", map[string]any{
		"kind": "outstanding_payment", "item_date": "2026-01-29", "reference": "CHK-1", "description": "Old check", "amount": "50.00",
	}, 201))
	admin.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliation-setup/activate", nil, 200)

	postBankTxn := func(kind string, bankID, counter uuid.UUID, date, amt, desc string) (bankTxnResponse, uuid.UUID) {
		bt := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
			"kind": kind, "bank_account_id": bankID, "counter_account_id": counter,
			"txn_date": date, "amount": amt, "description": desc,
		}, 201))
		bt = decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+bt.ID.String()+"/post", nil, 200))
		glID := bankGL
		if bankID == petty {
			glID = cashGL
		}
		var lineID uuid.UUID
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `
				SELECT id FROM accounting.journal_lines
				WHERE company_id = $1 AND entry_id = $2 AND account_id = $3`,
				companyID, *bt.JournalEntryID, glID,
			).Scan(&lineID)
		}))
		return bt, lineID
	}

	// Feb transactions on CBE:
	// - Deposit +400.00 on 2026-02-05 (will be cleared in REC-000001)
	// - Withdrawal -100.00 on 2026-02-10 (will be cleared in REC-000001)
	// - Deposit +75.00 on 2026-02-20 (uncleared as of 2026-02-28)
	// - Withdrawal -25.00 on 2026-02-25 (uncleared as of 2026-02-28)
	_, depLineID := postBankTxn("deposit", cbe, revGL, "2026-02-05", "400.00", "Cleared deposit")
	_, wdlLineID := postBankTxn("withdrawal", cbe, expGL, "2026-02-10", "100.00", "Cleared withdrawal")
	_, _ = postBankTxn("deposit", cbe, revGL, "2026-02-20", "75.00", "Uncleared deposit")
	_, _ = postBankTxn("withdrawal", cbe, expGL, "2026-02-25", "25.00", "Uncleared withdrawal")

	// Cash transaction: +50.00 on 2026-02-12 -> cash ledger balance 300.00
	_, _ = postBankTxn("deposit", petty, revGL, "2026-02-12", "50.00", "Cash sale")

	// Complete REC-000001 at 2026-02-28:
	// Beginning balance = 1050.00
	// Cleared: openingItem (-50.00), dep (+400.00), wdl (-100.00) -> cleared_total = +250.00
	// Statement ending balance = 1300.00
	// Ledger balance as of 2026-02-28 = 1000 + 400 - 100 + 75 - 25 = 1350.00
	// Outstanding as of 2026-02-28: +75.00 deposit, -25.00 payment -> net +50.00
	// Adjusted ledger balance = 1300.00 + 50.00 = 1350.00 -> proof_difference = 0.00!
	rec := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-02-28", "statement_ending_balance": "1300.00",
	}, 201))
	finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/items", map[string]any{
		"tick": []map[string]any{
			{"type": "opening_item", "id": openingItem.ID},
			{"type": "journal_line", "id": depLineID},
			{"type": "journal_line", "id": wdlLineID},
		},
	}, 200)
	rec = decode[recDetail](t, finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/complete", nil, 200))
	require.Equal(t, "REC-000001", *rec.ReconciliationNumber)

	today := time.Now().UTC().Format(time.DateOnly)
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)

	// Cross-tenant isolation on all 4 endpoints
	other.failure(t, "GET", bankAccountsPath+"/"+cbe.String()+"/register", nil, 404, "not_found")
	other.failure(t, "GET", "/api/v1/reports/outstanding-items?bank_account_id="+cbe.String(), nil, 404, "not_found")
	other.failure(t, "GET", "/api/v1/reconciliations/"+rec.ID.String()+"/report", nil, 404, "not_found")
	otherCP := decode[cashPositionResponse](t, other.request(t, "GET", "/api/v1/reports/cash-position", nil, 200))
	require.Empty(t, otherCP.Accounts)

	// 1. Reconciliation report proof_difference is exactly 0.00
	recRpt := decode[reconciliationReportResponse](t, finance.request(t, "GET", "/api/v1/reconciliations/"+rec.ID.String()+"/report", nil, 200))
	require.Equal(t, "REC-000001", *recRpt.ReconciliationNumber)
	require.Equal(t, "1050.00", recRpt.BeginningBalance)
	require.Equal(t, "1300.00", recRpt.StatementEndingBalance)
	require.Equal(t, 1, recRpt.ClearedDepositsCount)
	require.Equal(t, "400.00", recRpt.ClearedDepositsTotal)
	require.Equal(t, 2, recRpt.ClearedPaymentsCount)
	require.Equal(t, "-150.00", recRpt.ClearedPaymentsTotal)
	require.Equal(t, "250.00", recRpt.ClearedTotal)
	require.Equal(t, "1300.00", recRpt.ClearedBalance)
	require.Equal(t, 1, recRpt.OutstandingDepositsCount)
	require.Equal(t, "75.00", recRpt.OutstandingDepositsTotal)
	require.Equal(t, 1, recRpt.OutstandingPaymentsCount)
	require.Equal(t, "-25.00", recRpt.OutstandingPaymentsTotal)
	require.Equal(t, "50.00", recRpt.OutstandingTotal)
	require.Equal(t, "1350.00", recRpt.AdjustedLedgerBalance)
	require.Equal(t, "1350.00", recRpt.LedgerBalance)
	require.Equal(t, "0.00", recRpt.ProofDifference)

	// 2. Register: all, cleared, uncleared, date range opening/closing balance
	regAll := decode[registerResponse](t, finance.request(t, "GET", bankAccountsPath+"/"+cbe.String()+"/register?from=2026-02-01&to="+today+"&status=all", nil, 200))
	require.Equal(t, "1000.00", regAll.OpeningBalance)
	require.Equal(t, "1350.00", regAll.ClosingBalance)
	require.Len(t, regAll.Items, 4)
	require.Equal(t, "1400.00", regAll.Items[0].RunningBalance)
	require.True(t, regAll.Items[0].Cleared)
	require.Equal(t, "REC-000001", *regAll.Items[0].ReconciliationNumber)
	require.Equal(t, "1300.00", regAll.Items[1].RunningBalance)
	require.True(t, regAll.Items[1].Cleared)
	require.Equal(t, "1375.00", regAll.Items[2].RunningBalance)
	require.False(t, regAll.Items[2].Cleared)
	require.Equal(t, "1350.00", regAll.Items[3].RunningBalance)
	require.False(t, regAll.Items[3].Cleared)

	regCleared := decode[registerResponse](t, finance.request(t, "GET", bankAccountsPath+"/"+cbe.String()+"/register?from=2026-02-01&to="+today+"&status=cleared", nil, 200))
	require.Len(t, regCleared.Items, 2)

	regUncleared := decode[registerResponse](t, finance.request(t, "GET", bankAccountsPath+"/"+cbe.String()+"/register?from=2026-02-01&to="+today+"&status=uncleared", nil, 200))
	require.Len(t, regUncleared.Items, 2)
	// Running balance still reflects full ledger even when filtered
	require.Equal(t, "1375.00", regUncleared.Items[0].RunningBalance)
	require.Equal(t, "1350.00", regUncleared.Items[1].RunningBalance)

	// Invalid status rejected
	finance.failure(t, "GET", bankAccountsPath+"/"+cbe.String()+"/register?status=bogus", nil, 400, "validation_failed")

	// 3. Outstanding items as of today (after completion) vs yesterday (before completion)
	outToday := decode[outstandingReportResponse](t, finance.request(t, "GET", "/api/v1/reports/outstanding-items?bank_account_id="+cbe.String()+"&as_of="+today, nil, 200))
	require.Equal(t, 1, outToday.DepositsCount)
	require.Equal(t, "75.00", outToday.DepositsTotal)
	require.Equal(t, 1, outToday.PaymentsCount)
	require.Equal(t, "-25.00", outToday.PaymentsTotal)
	require.Equal(t, 2, outToday.TotalCount)
	require.Equal(t, "50.00", outToday.NetTotal)

	// As of yesterday (completed_at is today, so REC-000001 was not completed yet on yesterday!)
	outYesterday := decode[outstandingReportResponse](t, finance.request(t, "GET", "/api/v1/reports/outstanding-items?bank_account_id="+cbe.String()+"&as_of="+yesterday, nil, 200))
	require.Equal(t, 2, outYesterday.DepositsCount) // +400, +75
	require.Equal(t, "475.00", outYesterday.DepositsTotal)
	require.Equal(t, 3, outYesterday.PaymentsCount) // opening -50, -100, -25
	require.Equal(t, "-175.00", outYesterday.PaymentsTotal)
	require.Equal(t, "300.00", outYesterday.NetTotal)

	// 4. Cash position as of today matches ledger balances and grand totals
	cp := decode[cashPositionResponse](t, finance.request(t, "GET", "/api/v1/reports/cash-position?as_of="+today, nil, 200))
	require.Len(t, cp.Accounts, 2)
	require.Equal(t, "1350.00", cp.TotalBankBalance)
	require.Equal(t, "300.00", cp.TotalCashBalance)
	require.Equal(t, "1650.00", cp.TotalLedgerBalance)
	require.Equal(t, 2, cp.TotalOutstandingCount)
	require.Equal(t, "50.00", cp.TotalOutstandingAmount)
	require.Equal(t, "2026-02-28", *cp.Accounts[0].LastReconciledDate)
	require.Equal(t, "1300.00", *cp.Accounts[0].LastStatementBalance)
	require.Nil(t, cp.Accounts[1].LastReconciledDate)

	// 5. Undo REC-000001 on today -> historical as_of=today now reflects undone state!
	admin.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/undo", map[string]any{"reason": "Test undo"}, 200)
	outAfterUndo := decode[outstandingReportResponse](t, finance.request(t, "GET", "/api/v1/reports/outstanding-items?bank_account_id="+cbe.String()+"&as_of="+today, nil, 200))
	require.Equal(t, 5, outAfterUndo.TotalCount)
	require.Equal(t, "300.00", outAfterUndo.NetTotal)

	cpAfterUndo := decode[cashPositionResponse](t, finance.request(t, "GET", "/api/v1/reports/cash-position?as_of="+today, nil, 200))
	require.Nil(t, cpAfterUndo.Accounts[0].LastReconciledDate)
	require.Equal(t, 5, cpAfterUndo.TotalOutstandingCount)
	require.Equal(t, "300.00", cpAfterUndo.TotalOutstandingAmount)
}
