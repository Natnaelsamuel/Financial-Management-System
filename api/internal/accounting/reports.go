package accounting

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

type reportWarnings struct {
	UnpostedDraftCount int64 `json:"unposted_draft_count"`
	OpenBatchCount     int64 `json:"open_batch_count"`
}

type accountLedgerReport struct {
	Page[ledgerLine]
	reportWarnings
	OpeningBalance string `json:"opening_balance"`
	ClosingBalance string `json:"closing_balance"`
}

type ledgerLine struct {
	EntryID        uuid.UUID `json:"entry_id"`
	EntryNumber    string    `json:"entry_number"`
	EntryDate      string    `json:"entry_date"`
	LineNumber     int32     `json:"line_number"`
	Description    string    `json:"description"`
	Memo           string    `json:"memo"`
	Debit          string    `json:"debit"`
	Credit         string    `json:"credit"`
	RunningBalance string    `json:"running_balance"`
}

type trialBalanceReport struct {
	reportWarnings
	Items    []trialBalanceRow   `json:"items"`
	Totals   trialBalanceAmounts `json:"totals"`
	Balanced bool                `json:"balanced"`
}

type trialBalanceRow struct {
	AccountID  uuid.UUID  `json:"account_id"`
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	ParentID   *uuid.UUID `json:"parent_id"`
	IsPostable bool       `json:"is_postable"`
	trialBalanceAmounts
}

type trialBalanceAmounts struct {
	OpeningDebit  string `json:"opening_debit"`
	OpeningCredit string `json:"opening_credit"`
	PeriodDebit   string `json:"period_debit"`
	PeriodCredit  string `json:"period_credit"`
	ClosingDebit  string `json:"closing_debit"`
	ClosingCredit string `json:"closing_credit"`
}

func (s *Service) accountLedger(ctx context.Context, identity auth.Identity, id uuid.UUID, dates dateRange, page, size int32) (accountLedgerReport, error) {
	result := accountLedgerReport{Page: Page[ledgerLine]{Page: page, PageSize: size}}
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		account, err := getAccount(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		direction := int32(1)
		if account.NormalBalance == "credit" {
			direction = -1
		}
		balances, err := q.GetAccountLedgerBalances(ctx, accountingsql.GetAccountLedgerBalancesParams{
			CompanyID: identity.CompanyID, AccountID: id, FromDate: dates.from, ToDate: dates.to, Direction: direction,
		})
		if err != nil {
			return err
		}
		result.OpeningBalance = balances.OpeningBalance
		result.ClosingBalance = balances.ClosingBalance
		lines, err := q.ListAccountLedgerLines(ctx, accountingsql.ListAccountLedgerLinesParams{
			CompanyID: identity.CompanyID, AccountID: id, FromDate: dates.from, ToDate: dates.to,
			Direction: direction, OpeningBalance: balances.OpeningBalance, PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		result.Items = make([]ledgerLine, 0, len(lines))
		for _, line := range lines {
			result.Items = append(result.Items, ledgerLine{
				EntryID: line.EntryID, EntryNumber: line.EntryNumber, EntryDate: line.EntryDate.Time.Format(time.DateOnly),
				LineNumber: line.LineNumber, Description: line.Description, Memo: line.Memo,
				Debit: line.Debit, Credit: line.Credit, RunningBalance: line.RunningBalance,
			})
		}
		result.reportWarnings, err = readReportWarnings(ctx, q, identity.CompanyID)
		return err
	})
	return result, err
}

func (s *Service) trialBalance(ctx context.Context, identity auth.Identity, dates dateRange, includeZero, rollup bool) (trialBalanceReport, error) {
	var result trialBalanceReport
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		row, err := q.GetTrialBalance(ctx, accountingsql.GetTrialBalanceParams{
			CompanyID: identity.CompanyID, FromDate: dates.from, ToDate: dates.to, IncludeZero: includeZero, Rollup: rollup,
		})
		if err != nil {
			return err
		}
		if err := json.Unmarshal(row.Items, &result.Items); err != nil {
			return err
		}
		result.Totals = trialBalanceAmounts{
			OpeningDebit: row.OpeningDebit, OpeningCredit: row.OpeningCredit,
			PeriodDebit: row.PeriodDebit, PeriodCredit: row.PeriodCredit,
			ClosingDebit: row.ClosingDebit, ClosingCredit: row.ClosingCredit,
		}
		result.Balanced = row.OpeningDebit == row.OpeningCredit && row.PeriodDebit == row.PeriodCredit && row.ClosingDebit == row.ClosingCredit
		result.reportWarnings, err = readReportWarnings(ctx, q, identity.CompanyID)
		return err
	})
	return result, err
}

func readReportWarnings(ctx context.Context, q *accountingsql.Queries, companyID uuid.UUID) (reportWarnings, error) {
	row, err := q.GetReportWarnings(ctx, companyID)
	return reportWarnings{UnpostedDraftCount: row.UnpostedDraftCount, OpenBatchCount: row.OpenBatchCount}, err
}
