package banking

import (
	"context"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

type BankRegisterItem struct {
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
}

type BankRegisterReport struct {
	BankAccountID  uuid.UUID          `json:"bank_account_id"`
	From           *string            `json:"from"`
	To             *string            `json:"to"`
	Status         string             `json:"status"`
	OpeningBalance string             `json:"opening_balance"`
	ClosingBalance string             `json:"closing_balance"`
	Page           int32              `json:"page"`
	PageSize       int32              `json:"page_size"`
	Items          []BankRegisterItem `json:"items"`
}

type OutstandingItem struct {
	Type         string    `json:"type"`
	ID           uuid.UUID `json:"id"`
	Date         string    `json:"date"`
	Number       string    `json:"number"`
	Description  string    `json:"description"`
	Source       string    `json:"source"`
	SignedAmount string    `json:"signed_amount"`
}

type OutstandingItemsReport struct {
	BankAccountID uuid.UUID         `json:"bank_account_id"`
	AsOf          string            `json:"as_of"`
	Deposits      []OutstandingItem `json:"deposits"`
	Payments      []OutstandingItem `json:"payments"`
	DepositsCount int               `json:"deposits_count"`
	DepositsTotal string            `json:"deposits_total"`
	PaymentsCount int               `json:"payments_count"`
	PaymentsTotal string            `json:"payments_total"`
	TotalCount    int               `json:"total_count"`
	NetTotal      string            `json:"net_total"`
}

type ReconciliationReport struct {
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
	OutstandingDeposits      []OutstandingItem `json:"outstanding_deposits"`
	OutstandingPayments      []OutstandingItem `json:"outstanding_payments"`
	OutstandingDepositsCount int               `json:"outstanding_deposits_count"`
	OutstandingDepositsTotal string            `json:"outstanding_deposits_total"`
	OutstandingPaymentsCount int               `json:"outstanding_payments_count"`
	OutstandingPaymentsTotal string            `json:"outstanding_payments_total"`
	OutstandingTotal         string            `json:"outstanding_total"`
	AdjustedLedgerBalance    string            `json:"adjusted_ledger_balance"`
	LedgerBalance            string            `json:"ledger_balance"`
	ProofDifference          string            `json:"proof_difference"`
}

type CashPositionAccount struct {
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
}

type CashPositionReport struct {
	AsOf                   string                `json:"as_of"`
	Accounts               []CashPositionAccount `json:"accounts"`
	TotalBankBalance       string                `json:"total_bank_balance"`
	TotalCashBalance       string                `json:"total_cash_balance"`
	TotalLedgerBalance     string                `json:"total_ledger_balance"`
	TotalOutstandingCount  int                   `json:"total_outstanding_count"`
	TotalOutstandingAmount string                `json:"total_outstanding_amount"`
}

func (s *Service) GetBankRegister(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, fromDate, toDate *time.Time, status string, page, size int32) (BankRegisterReport, error) {
	var result BankRegisterReport
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		var err error
		result, _, err = s.buildBankRegisterInTx(ctx, tx, identity.CompanyID, bankAccountID, fromDate, toDate, status, page, size, true)
		return err
	})
	return result, err
}

func (s *Service) buildBankRegisterInTx(ctx context.Context, tx pgx.Tx, companyID, bankAccountID uuid.UUID, fromDate, toDate *time.Time, status string, page, size int32, paginate bool) (BankRegisterReport, BankAccount, error) {
	if status == "" {
		status = "all"
	}
	var fromStr, toStr *string
	if fromDate != nil {
		f := fromDate.Format(time.DateOnly)
		fromStr = &f
	}
	if toDate != nil {
		t := toDate.Format(time.DateOnly)
		toStr = &t
	}
	asOfStr := time.Now().UTC().Format(time.DateOnly)
	if toStr != nil {
		asOfStr = *toStr
	}

	result := BankRegisterReport{
		BankAccountID:  bankAccountID,
		From:           fromStr,
		To:             toStr,
		Status:         status,
		OpeningBalance: "0.00",
		ClosingBalance: "0.00",
		Page:           page,
		PageSize:       size,
		Items:          []BankRegisterItem{},
	}

	acct, err := getBankAccount(ctx, tx, companyID, bankAccountID)
	if err != nil {
		return BankRegisterReport{}, BankAccount{}, err
	}

	// Compute opening balance strictly before fromDate.
	if fromDate != nil {
		dayBefore := fromDate.AddDate(0, 0, -1)
		bal, err := s.accounting.GetAccountBalanceInTx(ctx, tx, companyID, acct.AccountID, &dayBefore)
		if err != nil {
			return BankRegisterReport{}, BankAccount{}, err
		}
		result.OpeningBalance = bal
	}
	// Compute closing balance through toDate (or all-time when omitted).
	closing, err := s.accounting.GetAccountBalanceInTx(ctx, tx, companyID, acct.AccountID, toDate)
	if err != nil {
		return BankRegisterReport{}, BankAccount{}, err
	}
	result.ClosingBalance = closing

	var startDatePg pgtype.Date
	if acct.ReconcileActivatedAt != nil && acct.ReconcileStartDate != nil {
		if parsed, err := time.Parse(time.DateOnly, *acct.ReconcileStartDate); err == nil {
			startDatePg = pgtype.Date{Time: parsed, Valid: true}
		}
	}
	asOfTime, _ := time.Parse(time.DateOnly, asOfStr)
	var fromPg, toPg pgtype.Date
	if fromDate != nil {
		fromPg = pgtype.Date{Time: *fromDate, Valid: true}
	}
	if toDate != nil {
		toPg = pgtype.Date{Time: *toDate, Valid: true}
	}

	// Fetch all lines in the requested date range in ledger order, computing true running balance
	// before applying the status filter and pagination.
	rows, err := tx.Query(ctx, `
		SELECT jl.id, jl.entry_id, je.entry_date::text, COALESCE(je.entry_number, ''),
			CASE WHEN jl.memo <> '' THEN jl.memo ELSE je.description END,
			je.source_type, (jl.debit - jl.credit)::text,
			(
				($4::date IS NOT NULL AND je.entry_date <= $4::date)
				OR rec.id IS NOT NULL
			) AS cleared,
			rec.id, rec.reconciliation_number
		FROM accounting.journal_lines jl
		JOIN accounting.journal_entries je ON je.company_id = jl.company_id AND je.id = jl.entry_id
		LEFT JOIN LATERAL (
			SELECT r.id, r.reconciliation_number
			FROM banking.reconciliation_items ri
			JOIN banking.reconciliations r
			  ON r.company_id = ri.company_id AND r.id = ri.reconciliation_id
			WHERE ri.company_id = jl.company_id
			  AND ri.journal_line_id = jl.id
			  AND r.status IN ('completed', 'undone')
			  AND (r.completed_at AT TIME ZONE 'UTC')::date <= $5::date
			  AND (r.undone_at IS NULL OR (r.undone_at AT TIME ZONE 'UTC')::date > $5::date)
			ORDER BY r.completed_at DESC, r.number_seq DESC
			LIMIT 1
		) rec ON true
		WHERE jl.company_id = $1
		  AND jl.account_id = $2
		  AND je.status = 'posted'
		  AND ($3::date IS NULL OR je.entry_date >= $3::date)
		  AND ($6::date IS NULL OR je.entry_date <= $6::date)
		ORDER BY je.entry_date, je.number_seq, jl.line_number`,
		companyID, acct.AccountID, fromPg, startDatePg, pgtype.Date{Time: asOfTime, Valid: true}, toPg,
	)
	if err != nil {
		return BankRegisterReport{}, BankAccount{}, err
	}
	defer rows.Close()

	running, ok := new(big.Rat).SetString(result.OpeningBalance)
	if !ok {
		return BankRegisterReport{}, BankAccount{}, problem("internal_error", "Invalid opening balance")
	}
	filtered := []BankRegisterItem{}
	for rows.Next() {
		var item BankRegisterItem
		if err := rows.Scan(
			&item.JournalLineID, &item.EntryID, &item.Date, &item.Number,
			&item.Description, &item.Source, &item.SignedAmount,
			&item.Cleared, &item.ReconciliationID, &item.ReconciliationNumber,
		); err != nil {
			return BankRegisterReport{}, BankAccount{}, err
		}
		amtRat, ok := new(big.Rat).SetString(item.SignedAmount)
		if !ok {
			return BankRegisterReport{}, BankAccount{}, problem("internal_error", "Invalid line amount")
		}
		running.Add(running, amtRat)
		item.RunningBalance = running.FloatString(2)

		if status == "cleared" && !item.Cleared {
			continue
		}
		if status == "uncleared" && item.Cleared {
			continue
		}
		filtered = append(filtered, item)
	}
	if err := rows.Err(); err != nil {
		return BankRegisterReport{}, BankAccount{}, err
	}

	if paginate {
		offset := int(page-1) * int(size)
		if offset < len(filtered) {
			end := min(offset+int(size), len(filtered))
			result.Items = filtered[offset:end]
		}
	} else {
		result.Items = filtered
	}
	return result, acct, nil
}

func (s *Service) GetOutstandingItemsReport(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, asOf time.Time) (OutstandingItemsReport, error) {
	asOfStr := asOf.Format(time.DateOnly)
	var result OutstandingItemsReport
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		acct, err := getBankAccount(ctx, tx, identity.CompanyID, bankAccountID)
		if err != nil {
			return err
		}
		if acct.Kind != "bank" {
			return problem("validation_failed", "Outstanding items report applies to bank accounts only")
		}
		result, err = buildOutstandingItemsAsOf(ctx, tx, identity.CompanyID, acct, asOfStr)
		return err
	})
	return result, err
}

func (s *Service) GetReconciliationReport(ctx context.Context, identity auth.Identity, reconciliationID uuid.UUID) (ReconciliationReport, error) {
	var result ReconciliationReport
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		var err error
		result, err = s.buildReconciliationReportInTx(ctx, tx, identity.CompanyID, reconciliationID)
		return err
	})
	return result, err
}

func (s *Service) buildReconciliationReportInTx(ctx context.Context, tx pgx.Tx, companyID, reconciliationID uuid.UUID) (ReconciliationReport, error) {
	rec, err := getReconciliation(ctx, tx, companyID, reconciliationID)
	if err != nil {
		return ReconciliationReport{}, err
	}
	acct, err := getBankAccount(ctx, tx, companyID, rec.BankAccountID)
	if err != nil {
		return ReconciliationReport{}, err
	}

	// Cleared items in this reconciliation.
	rows, err := tx.Query(ctx, `
		SELECT
			CASE WHEN ri.journal_line_id IS NOT NULL THEN 'journal_line' ELSE 'opening_item' END,
			COALESCE(ri.journal_line_id, ri.opening_item_id),
			COALESCE(je.entry_date, oi.item_date)::text,
			COALESCE(je.entry_number, oi.reference, ''),
			CASE
				WHEN ri.journal_line_id IS NOT NULL THEN CASE WHEN jl.memo <> '' THEN jl.memo ELSE je.description END
				ELSE oi.description
			END,
			COALESCE(je.source_type, oi.kind, ''),
			ri.signed_amount::text
		FROM banking.reconciliation_items ri
		LEFT JOIN accounting.journal_lines jl ON jl.company_id = ri.company_id AND jl.id = ri.journal_line_id
		LEFT JOIN accounting.journal_entries je ON je.company_id = jl.company_id AND je.id = jl.entry_id
		LEFT JOIN banking.opening_items oi ON oi.company_id = ri.company_id AND oi.id = ri.opening_item_id
		WHERE ri.company_id = $1 AND ri.reconciliation_id = $2
		ORDER BY COALESCE(je.entry_date, oi.item_date), COALESCE(je.number_seq, 0), ri.id`,
		companyID, rec.ID,
	)
	if err != nil {
		return ReconciliationReport{}, err
	}
	clearedDepsCount, clearedPaysCount := 0, 0
	clearedDepsTotal, clearedPaysTotal := new(big.Rat), new(big.Rat)
	for rows.Next() {
		var it OutstandingItem
		if err := rows.Scan(&it.Type, &it.ID, &it.Date, &it.Number, &it.Description, &it.Source, &it.SignedAmount); err != nil {
			rows.Close()
			return ReconciliationReport{}, err
		}
		r, ok := new(big.Rat).SetString(it.SignedAmount)
		if !ok {
			rows.Close()
			return ReconciliationReport{}, problem("internal_error", "Invalid reconciliation item amount")
		}
		if r.Sign() >= 0 {
			clearedDepsCount++
			clearedDepsTotal.Add(clearedDepsTotal, r)
		} else {
			clearedPaysCount++
			clearedPaysTotal.Add(clearedPaysTotal, r)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ReconciliationReport{}, err
	}
	clearedTotal := new(big.Rat).Add(clearedDepsTotal, clearedPaysTotal)
	begRat, _ := new(big.Rat).SetString(rec.BeginningBalance)
	endRat, _ := new(big.Rat).SetString(rec.StatementEndingBalance)
	clearedBalance := new(big.Rat).Add(begRat, clearedTotal)

	// Outstanding items as of rec.StatementDate: exclude items cleared in this reconciliation
	// or in any prior completed reconciliation for the same bank account.
	var startDatePg pgtype.Date
	if acct.ReconcileStartDate != nil {
		if parsed, err := time.Parse(time.DateOnly, *acct.ReconcileStartDate); err == nil {
			startDatePg = pgtype.Date{Time: parsed, Valid: true}
		}
	}
	stmtDateTime, _ := time.Parse(time.DateOnly, rec.StatementDate)
	outDeps, outPays, outDepsTotal, outPaysTotal, err := queryOutstandingForReconciliation(
		ctx, tx, companyID, acct, rec.ID, rec.StatementDate, startDatePg,
	)
	if err != nil {
		return ReconciliationReport{}, err
	}
	outTotal := new(big.Rat).Add(outDepsTotal, outPaysTotal)
	adjustedLedger := new(big.Rat).Add(endRat, outTotal)

	ledgerBalStr, err := s.accounting.GetAccountBalanceInTx(ctx, tx, companyID, acct.AccountID, &stmtDateTime)
	if err != nil {
		return ReconciliationReport{}, err
	}
	ledgerRat, _ := new(big.Rat).SetString(ledgerBalStr)
	proofDiff := new(big.Rat).Sub(adjustedLedger, ledgerRat)

	return ReconciliationReport{
		ReconciliationID:         rec.ID,
		ReconciliationNumber:     rec.ReconciliationNumber,
		Status:                   rec.Status,
		BankAccountID:            acct.ID,
		BankAccountName:          acct.Name,
		StatementDate:            rec.StatementDate,
		BeginningBalance:         rec.BeginningBalance,
		StatementEndingBalance:   rec.StatementEndingBalance,
		ClearedDepositsCount:     clearedDepsCount,
		ClearedDepositsTotal:     clearedDepsTotal.FloatString(2),
		ClearedPaymentsCount:     clearedPaysCount,
		ClearedPaymentsTotal:     clearedPaysTotal.FloatString(2),
		ClearedTotal:             clearedTotal.FloatString(2),
		ClearedBalance:           clearedBalance.FloatString(2),
		OutstandingDeposits:      outDeps,
		OutstandingPayments:      outPays,
		OutstandingDepositsCount: len(outDeps),
		OutstandingDepositsTotal: outDepsTotal.FloatString(2),
		OutstandingPaymentsCount: len(outPays),
		OutstandingPaymentsTotal: outPaysTotal.FloatString(2),
		OutstandingTotal:         outTotal.FloatString(2),
		AdjustedLedgerBalance:    adjustedLedger.FloatString(2),
		LedgerBalance:            ledgerBalStr,
		ProofDifference:          proofDiff.FloatString(2),
	}, nil
}

func (s *Service) GetCashPositionReport(ctx context.Context, identity auth.Identity, asOf time.Time) (CashPositionReport, error) {
	asOfStr := asOf.Format(time.DateOnly)
	result := CashPositionReport{
		AsOf:                   asOfStr,
		Accounts:               []CashPositionAccount{},
		TotalBankBalance:       "0.00",
		TotalCashBalance:       "0.00",
		TotalLedgerBalance:     "0.00",
		TotalOutstandingAmount: "0.00",
	}

	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT `+bankAccountColumns+`
			FROM banking.bank_accounts
			WHERE company_id = $1
			ORDER BY name, id`, identity.CompanyID)
		if err != nil {
			return err
		}
		var accts []BankAccount
		for rows.Next() {
			a, err := scanBankAccount(rows)
			if err != nil {
				rows.Close()
				return err
			}
			accts = append(accts, a)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		totalBank := new(big.Rat)
		totalCash := new(big.Rat)
		totalOut := new(big.Rat)
		totalOutCount := 0

		for _, acct := range accts {
			ledgerBalStr, err := s.accounting.GetAccountBalanceInTx(ctx, tx, identity.CompanyID, acct.AccountID, &asOf)
			if err != nil {
				return err
			}
			ledgerRat, _ := new(big.Rat).SetString(ledgerBalStr)
			if acct.Kind == "bank" {
				totalBank.Add(totalBank, ledgerRat)
			} else {
				totalCash.Add(totalCash, ledgerRat)
			}

			row := CashPositionAccount{
				BankAccountID:    acct.ID,
				Name:             acct.Name,
				Kind:             acct.Kind,
				AccountID:        acct.AccountID,
				IsActive:         acct.IsActive,
				LedgerBalance:    ledgerBalStr,
				OutstandingTotal: "0.00",
			}

			if acct.Kind == "bank" {
				var lastDate, lastEnd *string
				err := tx.QueryRow(ctx, `
					SELECT statement_date::text, statement_ending_balance::text
					FROM banking.reconciliations
					WHERE company_id = $1
					  AND bank_account_id = $2
					  AND status IN ('completed', 'undone')
					  AND (completed_at AT TIME ZONE 'UTC')::date <= $3::date
					  AND (undone_at IS NULL OR (undone_at AT TIME ZONE 'UTC')::date > $3::date)
					ORDER BY statement_date DESC, number_seq DESC, id DESC
					LIMIT 1`,
					identity.CompanyID, acct.ID, asOfStr,
				).Scan(&lastDate, &lastEnd)
				if err == nil {
					row.LastReconciledDate = lastDate
					row.LastStatementBalance = lastEnd
				} else if err != pgx.ErrNoRows {
					return err
				}

				if acct.ReconcileActivatedAt != nil && acct.ReconcileStartDate != nil {
					out, err := buildOutstandingItemsAsOf(ctx, tx, identity.CompanyID, acct, asOfStr)
					if err != nil {
						return err
					}
					row.OutstandingCount = out.TotalCount
					row.OutstandingTotal = out.NetTotal
					outRat, _ := new(big.Rat).SetString(out.NetTotal)
					totalOut.Add(totalOut, outRat)
					totalOutCount += out.TotalCount
				}
			}

			result.Accounts = append(result.Accounts, row)
		}

		totalLedger := new(big.Rat).Add(totalBank, totalCash)
		result.TotalBankBalance = totalBank.FloatString(2)
		result.TotalCashBalance = totalCash.FloatString(2)
		result.TotalLedgerBalance = totalLedger.FloatString(2)
		result.TotalOutstandingCount = totalOutCount
		result.TotalOutstandingAmount = totalOut.FloatString(2)
		return nil
	})
	return result, err
}

func buildOutstandingItemsAsOf(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, acct BankAccount, asOfStr string) (OutstandingItemsReport, error) {
	deposits := []OutstandingItem{}
	payments := []OutstandingItem{}
	depsTotal := new(big.Rat)
	paysTotal := new(big.Rat)

	var startDatePg pgtype.Date
	if acct.ReconcileActivatedAt != nil && acct.ReconcileStartDate != nil {
		if parsed, err := time.Parse(time.DateOnly, *acct.ReconcileStartDate); err == nil {
			startDatePg = pgtype.Date{Time: parsed, Valid: true}
		}
	}

	jRows, err := tx.Query(ctx, `
		SELECT jl.id, je.entry_date::text, COALESCE(je.entry_number, ''),
			CASE WHEN jl.memo <> '' THEN jl.memo ELSE je.description END,
			je.source_type, (jl.debit - jl.credit)::text
		FROM accounting.journal_lines jl
		JOIN accounting.journal_entries je ON je.company_id = jl.company_id AND je.id = jl.entry_id
		WHERE jl.company_id = $1
		  AND jl.account_id = $2
		  AND je.status = 'posted'
		  AND je.entry_date <= $3::date
		  AND ($4::date IS NULL OR je.entry_date > $4::date)
		  AND NOT EXISTS (
			SELECT 1 FROM banking.reconciliation_items ri
			JOIN banking.reconciliations r
			  ON r.company_id = ri.company_id AND r.id = ri.reconciliation_id
			WHERE ri.company_id = jl.company_id
			  AND ri.journal_line_id = jl.id
			  AND r.status IN ('completed', 'undone')
			  AND (r.completed_at AT TIME ZONE 'UTC')::date <= $3::date
			  AND (r.undone_at IS NULL OR (r.undone_at AT TIME ZONE 'UTC')::date > $3::date)
		  )
		ORDER BY je.entry_date, je.number_seq, jl.line_number`,
		companyID, acct.AccountID, asOfStr, startDatePg,
	)
	if err != nil {
		return OutstandingItemsReport{}, err
	}
	for jRows.Next() {
		var it OutstandingItem
		it.Type = "journal_line"
		if err := jRows.Scan(&it.ID, &it.Date, &it.Number, &it.Description, &it.Source, &it.SignedAmount); err != nil {
			jRows.Close()
			return OutstandingItemsReport{}, err
		}
		r, _ := new(big.Rat).SetString(it.SignedAmount)
		if r.Sign() >= 0 {
			deposits = append(deposits, it)
			depsTotal.Add(depsTotal, r)
		} else {
			payments = append(payments, it)
			paysTotal.Add(paysTotal, r)
		}
	}
	jRows.Close()
	if err := jRows.Err(); err != nil {
		return OutstandingItemsReport{}, err
	}

	oRows, err := tx.Query(ctx, `
		SELECT oi.id, oi.item_date::text, oi.reference, oi.description, oi.kind,
			CASE WHEN oi.kind = 'deposit_in_transit' THEN oi.amount::text ELSE (-oi.amount)::text END
		FROM banking.opening_items oi
		WHERE oi.company_id = $1
		  AND oi.bank_account_id = $2
		  AND oi.item_date <= $3::date
		  AND NOT EXISTS (
			SELECT 1 FROM banking.reconciliation_items ri
			JOIN banking.reconciliations r
			  ON r.company_id = ri.company_id AND r.id = ri.reconciliation_id
			WHERE ri.company_id = oi.company_id
			  AND ri.opening_item_id = oi.id
			  AND r.status IN ('completed', 'undone')
			  AND (r.completed_at AT TIME ZONE 'UTC')::date <= $3::date
			  AND (r.undone_at IS NULL OR (r.undone_at AT TIME ZONE 'UTC')::date > $3::date)
		  )
		ORDER BY oi.item_date, oi.id`,
		companyID, acct.ID, asOfStr,
	)
	if err != nil {
		return OutstandingItemsReport{}, err
	}
	for oRows.Next() {
		var it OutstandingItem
		it.Type = "opening_item"
		if err := oRows.Scan(&it.ID, &it.Date, &it.Number, &it.Description, &it.Source, &it.SignedAmount); err != nil {
			oRows.Close()
			return OutstandingItemsReport{}, err
		}
		r, _ := new(big.Rat).SetString(it.SignedAmount)
		if r.Sign() >= 0 {
			deposits = append(deposits, it)
			depsTotal.Add(depsTotal, r)
		} else {
			payments = append(payments, it)
			paysTotal.Add(paysTotal, r)
		}
	}
	oRows.Close()
	if err := oRows.Err(); err != nil {
		return OutstandingItemsReport{}, err
	}

	net := new(big.Rat).Add(depsTotal, paysTotal)
	return OutstandingItemsReport{
		BankAccountID: acct.ID,
		AsOf:          asOfStr,
		Deposits:      deposits,
		Payments:      payments,
		DepositsCount: len(deposits),
		DepositsTotal: depsTotal.FloatString(2),
		PaymentsCount: len(payments),
		PaymentsTotal: paysTotal.FloatString(2),
		TotalCount:    len(deposits) + len(payments),
		NetTotal:      net.FloatString(2),
	}, nil
}

func queryOutstandingForReconciliation(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, acct BankAccount, recID uuid.UUID, stmtDateStr string, startDatePg pgtype.Date) ([]OutstandingItem, []OutstandingItem, *big.Rat, *big.Rat, error) {
	deposits := []OutstandingItem{}
	payments := []OutstandingItem{}
	depsTotal := new(big.Rat)
	paysTotal := new(big.Rat)

	jRows, err := tx.Query(ctx, `
		SELECT jl.id, je.entry_date::text, COALESCE(je.entry_number, ''),
			CASE WHEN jl.memo <> '' THEN jl.memo ELSE je.description END,
			je.source_type, (jl.debit - jl.credit)::text
		FROM accounting.journal_lines jl
		JOIN accounting.journal_entries je ON je.company_id = jl.company_id AND je.id = jl.entry_id
		WHERE jl.company_id = $1
		  AND jl.account_id = $2
		  AND je.status = 'posted'
		  AND je.entry_date <= $3::date
		  AND ($4::date IS NULL OR je.entry_date > $4::date)
		  AND NOT EXISTS (
			SELECT 1 FROM banking.reconciliation_items ri
			JOIN banking.reconciliations r
			  ON r.company_id = ri.company_id AND r.id = ri.reconciliation_id
			WHERE ri.company_id = jl.company_id
			  AND ri.journal_line_id = jl.id
			  AND (
				r.id = $5
				OR (r.status = 'completed' AND r.statement_date <= $3::date)
			  )
		  )
		ORDER BY je.entry_date, je.number_seq, jl.line_number`,
		companyID, acct.AccountID, stmtDateStr, startDatePg, recID,
	)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for jRows.Next() {
		var it OutstandingItem
		it.Type = "journal_line"
		if err := jRows.Scan(&it.ID, &it.Date, &it.Number, &it.Description, &it.Source, &it.SignedAmount); err != nil {
			jRows.Close()
			return nil, nil, nil, nil, err
		}
		r, _ := new(big.Rat).SetString(it.SignedAmount)
		if r.Sign() >= 0 {
			deposits = append(deposits, it)
			depsTotal.Add(depsTotal, r)
		} else {
			payments = append(payments, it)
			paysTotal.Add(paysTotal, r)
		}
	}
	jRows.Close()
	if err := jRows.Err(); err != nil {
		return nil, nil, nil, nil, err
	}

	oRows, err := tx.Query(ctx, `
		SELECT oi.id, oi.item_date::text, oi.reference, oi.description, oi.kind,
			CASE WHEN oi.kind = 'deposit_in_transit' THEN oi.amount::text ELSE (-oi.amount)::text END
		FROM banking.opening_items oi
		WHERE oi.company_id = $1
		  AND oi.bank_account_id = $2
		  AND oi.item_date <= $3::date
		  AND NOT EXISTS (
			SELECT 1 FROM banking.reconciliation_items ri
			JOIN banking.reconciliations r
			  ON r.company_id = ri.company_id AND r.id = ri.reconciliation_id
			WHERE ri.company_id = oi.company_id
			  AND ri.opening_item_id = oi.id
			  AND (
				r.id = $4
				OR (r.status = 'completed' AND r.statement_date <= $3::date)
			  )
		  )
		ORDER BY oi.item_date, oi.id`,
		companyID, acct.ID, stmtDateStr, recID,
	)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for oRows.Next() {
		var it OutstandingItem
		it.Type = "opening_item"
		if err := oRows.Scan(&it.ID, &it.Date, &it.Number, &it.Description, &it.Source, &it.SignedAmount); err != nil {
			oRows.Close()
			return nil, nil, nil, nil, err
		}
		r, _ := new(big.Rat).SetString(it.SignedAmount)
		if r.Sign() >= 0 {
			deposits = append(deposits, it)
			depsTotal.Add(depsTotal, r)
		} else {
			payments = append(payments, it)
			paysTotal.Add(paysTotal, r)
		}
	}
	oRows.Close()
	if err := oRows.Err(); err != nil {
		return nil, nil, nil, nil, err
	}

	return deposits, payments, depsTotal, paysTotal, nil
}
