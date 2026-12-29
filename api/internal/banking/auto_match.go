package banking

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

var (
	feeKeywords      = []string{"fee", "charge", "commission", "service charge", "sms", "maintenance", "stamp duty"}
	interestKeywords = []string{"interest", "dividend", "yield"}
)

type MatchSuggestion struct {
	Score         string                  `json:"score"`
	DateDiffDays  int                     `json:"date_diff_days"`
	StatementLine BankStatementLine       `json:"statement_line"`
	Item          ReconciliationCandidate `json:"item"`
}

type MatchSuggestionsResponse struct {
	Items []MatchSuggestion `json:"items"`
}

type AcceptSuggestionPair struct {
	StatementLineID uuid.UUID             `json:"statement_line_id"`
	Item            ReconciliationItemRef `json:"item"`
}

type AcceptSuggestionsInput struct {
	Pairs []AcceptSuggestionPair `json:"pairs"`
}

type ManualMatchInput struct {
	StatementLineID uuid.UUID               `json:"statement_line_id"`
	Items           []ReconciliationItemRef `json:"items"`
}

type CreateTransactionFromLineInput struct {
	CounterAccountID *uuid.UUID `json:"counter_account_id"`
	Description      *string    `json:"description"`
}

type CreateTransactionFromLineResult struct {
	Transaction               BankTransaction `json:"transaction"`
	SuggestedCounterAccountID *uuid.UUID      `json:"suggested_counter_account_id"`
}

type itemKey struct {
	itemType string
	id       uuid.UUID
}

func scoreRank(score string) int {
	switch score {
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func absDays(a, b string) (int, bool) {
	ta, err := time.Parse(time.DateOnly, a)
	if err != nil {
		return 0, false
	}
	tb, err := time.Parse(time.DateOnly, b)
	if err != nil {
		return 0, false
	}
	diff := int(ta.Sub(tb).Hours() / 24)
	if diff < 0 {
		diff = -diff
	}
	return diff, true
}

func referenceMatches(stmtRef string, cand ReconciliationCandidate) bool {
	needle := strings.ToLower(strings.TrimSpace(stmtRef))
	if needle == "" {
		return false
	}
	return strings.Contains(strings.ToLower(cand.Description), needle) ||
		strings.Contains(strings.ToLower(cand.Number), needle)
}

func suggestCounterAccount(acct BankAccount, description string) *uuid.UUID {
	lower := strings.ToLower(description)
	for _, kw := range feeKeywords {
		if strings.Contains(lower, kw) && acct.DefaultFeeAccountID != nil {
			return acct.DefaultFeeAccountID
		}
	}
	for _, kw := range interestKeywords {
		if strings.Contains(lower, kw) && acct.DefaultInterestAccountID != nil {
			return acct.DefaultInterestAccountID
		}
	}
	return nil
}

func (s *Service) GetMatchSuggestions(ctx context.Context, identity auth.Identity, reconciliationID uuid.UUID) (MatchSuggestionsResponse, error) {
	result := MatchSuggestionsResponse{Items: []MatchSuggestion{}}
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		rec, err := getReconciliation(ctx, tx, identity.CompanyID, reconciliationID)
		if err != nil {
			return err
		}
		if rec.Status != "draft" {
			return problem("conflict", "Suggestions are only available for draft reconciliations")
		}
		acct, err := getBankAccount(ctx, tx, identity.CompanyID, rec.BankAccountID)
		if err != nil {
			return err
		}
		detail, err := buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, rec)
		if err != nil {
			return err
		}

		// Load unmatched statement lines in the reconciliation window.
		rows, err := tx.Query(ctx, `
			SELECT `+stmtLineColumns+`
			FROM banking.bank_statement_lines bsl
			WHERE bsl.company_id = $1
			  AND bsl.bank_account_id = $2
			  AND bsl.status = 'unmatched'
			  AND bsl.txn_date > $3::date
			  AND bsl.txn_date <= $4::date
			  AND NOT EXISTS (
				SELECT 1 FROM banking.reconciliation_items ri
				WHERE ri.company_id = bsl.company_id
				  AND ri.statement_line_id = bsl.id
				  AND ri.is_active = true
			  )
			ORDER BY bsl.txn_date, bsl.id`,
			identity.CompanyID, acct.ID, *acct.ReconcileStartDate, rec.StatementDate,
		)
		if err != nil {
			return err
		}
		var stmtLines []BankStatementLine
		for rows.Next() {
			l, err := scanStatementLine(rows)
			if err != nil {
				rows.Close()
				return err
			}
			stmtLines = append(stmtLines, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		// Collect unticked candidates.
		var candidates []ReconciliationCandidate
		for _, c := range detail.Candidates {
			if !c.Ticked {
				candidates = append(candidates, c)
			}
		}

		var scored []MatchSuggestion
		for _, sl := range stmtLines {
			slRat, ok := new(big.Rat).SetString(sl.Amount)
			if !ok {
				continue
			}
			for _, cand := range candidates {
				cRat, ok := new(big.Rat).SetString(cand.SignedAmount)
				if !ok || slRat.Cmp(cRat) != 0 {
					continue
				}
				days, ok := absDays(sl.TxnDate, cand.Date)
				if !ok {
					continue
				}
				score := ""
				switch {
				case referenceMatches(sl.Reference, cand):
					score = "high"
				case days <= 3:
					score = "medium"
				case days <= 10:
					score = "low"
				default:
					continue
				}
				scored = append(scored, MatchSuggestion{
					Score:         score,
					DateDiffDays:  days,
					StatementLine: sl,
					Item:          cand,
				})
			}
		}

		sort.Slice(scored, func(i, j int) bool {
			ri, rj := scoreRank(scored[i].Score), scoreRank(scored[j].Score)
			if ri != rj {
				return ri > rj
			}
			if scored[i].DateDiffDays != scored[j].DateDiffDays {
				return scored[i].DateDiffDays < scored[j].DateDiffDays
			}
			if scored[i].StatementLine.TxnDate != scored[j].StatementLine.TxnDate {
				return scored[i].StatementLine.TxnDate < scored[j].StatementLine.TxnDate
			}
			if scored[i].StatementLine.ID != scored[j].StatementLine.ID {
				return scored[i].StatementLine.ID.String() < scored[j].StatementLine.ID.String()
			}
			if scored[i].Item.Date != scored[j].Item.Date {
				return scored[i].Item.Date < scored[j].Item.Date
			}
			return scored[i].Item.ID.String() < scored[j].Item.ID.String()
		})

		usedStmt := make(map[uuid.UUID]bool, len(scored))
		usedItem := make(map[itemKey]bool, len(scored))
		for _, pair := range scored {
			ik := itemKey{itemType: pair.Item.Type, id: pair.Item.ID}
			if usedStmt[pair.StatementLine.ID] || usedItem[ik] {
				continue
			}
			usedStmt[pair.StatementLine.ID] = true
			usedItem[ik] = true
			result.Items = append(result.Items, pair)
		}
		return nil
	})
	return result, err
}

func (s *Service) AcceptMatchSuggestions(ctx context.Context, identity auth.Identity, reconciliationID uuid.UUID, input AcceptSuggestionsInput) (ReconciliationDetail, error) {
	if len(input.Pairs) == 0 {
		return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide at least one suggestion pair to accept", "pairs")
	}
	seenStmt := map[uuid.UUID]bool{}
	seenItem := map[itemKey]bool{}
	for _, p := range input.Pairs {
		if p.StatementLineID == uuid.Nil {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide a valid statement_line_id", "pairs")
		}
		if p.Item.Type != "journal_line" && p.Item.Type != "opening_item" {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Item type must be journal_line or opening_item", "pairs")
		}
		if p.Item.ID == uuid.Nil {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide a valid item id", "pairs")
		}
		if seenStmt[p.StatementLineID] {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Duplicate statement_line_id in pairs", "pairs")
		}
		ik := itemKey{itemType: p.Item.Type, id: p.Item.ID}
		if seenItem[ik] {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Duplicate item in pairs", "pairs")
		}
		seenStmt[p.StatementLineID] = true
		seenItem[ik] = true
	}

	var result ReconciliationDetail
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		snap, err := getReconciliation(ctx, tx, identity.CompanyID, reconciliationID)
		if err != nil {
			return err
		}
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, snap.BankAccountID)
		if err != nil {
			return err
		}
		rec, err := getReconciliationForUpdate(ctx, tx, identity.CompanyID, reconciliationID)
		if err != nil {
			return err
		}
		if rec.Status != "draft" {
			return problem("conflict", "Only draft reconciliations can accept match suggestions")
		}

		for _, p := range input.Pairs {
			sl, err := getStatementLineForUpdate(ctx, tx, identity.CompanyID, acct.ID, p.StatementLineID)
			if err != nil {
				return err
			}
			if sl.Status != "unmatched" {
				return problem("conflict", fmt.Sprintf("Statement line %d is not unmatched", sl.LineNumber))
			}
			amtStr, err := resolveAndLinkItem(ctx, tx, identity.CompanyID, acct, rec, p.Item, sl.ID)
			if err != nil {
				return err
			}
			slRat, _ := new(big.Rat).SetString(sl.Amount)
			itemRat, _ := new(big.Rat).SetString(amtStr)
			if slRat == nil || itemRat == nil || slRat.Cmp(itemRat) != 0 {
				return fieldProblem("validation_failed", fmt.Sprintf("Item amount (%s) does not equal statement line amount (%s)", amtStr, sl.Amount), "pairs")
			}
			if err := setStatementLineMatched(ctx, tx, identity.CompanyID, identity.UserID, role, sl); err != nil {
				return err
			}
		}

		result, err = buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, rec)
		if err != nil {
			return err
		}
		return recordReconciliationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, rec.ID, "reconciliation_suggestions_accepted", nil, reconciliationSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) ManualMatchStatementLine(ctx context.Context, identity auth.Identity, reconciliationID uuid.UUID, input ManualMatchInput) (ReconciliationDetail, error) {
	if input.StatementLineID == uuid.Nil {
		return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide a valid statement_line_id", "statement_line_id")
	}
	if len(input.Items) == 0 {
		return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide at least one item to match", "items")
	}
	seenItem := map[itemKey]bool{}
	for _, ref := range input.Items {
		if ref.Type != "journal_line" && ref.Type != "opening_item" {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Item type must be journal_line or opening_item", "items")
		}
		if ref.ID == uuid.Nil {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide a valid item id", "items")
		}
		ik := itemKey{itemType: ref.Type, id: ref.ID}
		if seenItem[ik] {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Duplicate item in match request", "items")
		}
		seenItem[ik] = true
	}

	var result ReconciliationDetail
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		snap, err := getReconciliation(ctx, tx, identity.CompanyID, reconciliationID)
		if err != nil {
			return err
		}
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, snap.BankAccountID)
		if err != nil {
			return err
		}
		rec, err := getReconciliationForUpdate(ctx, tx, identity.CompanyID, reconciliationID)
		if err != nil {
			return err
		}
		if rec.Status != "draft" {
			return problem("conflict", "Only draft reconciliations can match statement lines")
		}

		sl, err := getStatementLineForUpdate(ctx, tx, identity.CompanyID, acct.ID, input.StatementLineID)
		if err != nil {
			return err
		}
		if sl.Status != "unmatched" {
			return problem("conflict", "Only unmatched statement lines can be matched")
		}

		total := new(big.Rat)
		for _, ref := range input.Items {
			amtStr, err := resolveAndLinkItem(ctx, tx, identity.CompanyID, acct, rec, ref, sl.ID)
			if err != nil {
				return err
			}
			r, ok := new(big.Rat).SetString(amtStr)
			if !ok {
				return problem("internal_error", "Invalid item amount")
			}
			total.Add(total, r)
		}

		slRat, ok := new(big.Rat).SetString(sl.Amount)
		if !ok || total.Cmp(slRat) != 0 {
			return problem("validation_failed", fmt.Sprintf("Selected items total (%s) does not equal statement line amount (%s)", total.FloatString(2), sl.Amount))
		}

		if err := setStatementLineMatched(ctx, tx, identity.CompanyID, identity.UserID, role, sl); err != nil {
			return err
		}
		result, err = buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, rec)
		if err != nil {
			return err
		}
		return recordReconciliationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, rec.ID, "reconciliation_manual_matched", nil, reconciliationSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) CreateTransactionFromStatementLine(ctx context.Context, identity auth.Identity, lineID uuid.UUID, input CreateTransactionFromLineInput) (CreateTransactionFromLineResult, error) {
	var result CreateTransactionFromLineResult
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		row := tx.QueryRow(ctx, `SELECT `+stmtLineColumns+` FROM banking.bank_statement_lines WHERE company_id = $1 AND id = $2 FOR UPDATE`, identity.CompanyID, lineID)
		line, err := scanStatementLine(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatementLineNotFound
		}
		if err != nil {
			return err
		}
		if line.Status != "unmatched" {
			return problem("conflict", "Transactions can only be created from unmatched statement lines")
		}
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, line.BankAccountID)
		if err != nil {
			return err
		}
		amtRat, ok := new(big.Rat).SetString(line.Amount)
		if !ok || amtRat.Sign() == 0 {
			return problem("validation_failed", "Statement line amount must be non-zero")
		}
		kind := "deposit"
		if amtRat.Sign() < 0 {
			kind = "withdrawal"
			amtRat.Neg(amtRat)
		}
		absAmt := amtRat.FloatString(2)

		suggested := suggestCounterAccount(acct, line.Description)
		counterID := input.CounterAccountID
		if counterID == nil || *counterID == uuid.Nil {
			counterID = suggested
		}
		if counterID == nil || *counterID == uuid.Nil {
			return fieldProblem("validation_failed", "Select a counter_account_id", "counter_account_id")
		}

		desc := line.Description
		if input.Description != nil && strings.TrimSpace(*input.Description) != "" {
			desc = strings.TrimSpace(*input.Description)
		}
		if utf8.RuneCountInString(desc) > 500 {
			desc = string([]rune(desc)[:500])
		}

		prep, err := validateBankTxnFields(kind, acct.ID, counterID, nil, line.TxnDate, absAmt, line.Reference, desc)
		if err != nil {
			return err
		}
		if _, _, err := s.validateBankTxnAccounts(ctx, tx, identity.CompanyID, prep.kind, prep.bankAccountID, prep.counterAcctID, prep.toBankAccountID, false); err != nil {
			return err
		}

		insRow := tx.QueryRow(ctx, `
			INSERT INTO banking.bank_transactions (
				company_id, kind, bank_account_id, counter_account_id, to_bank_account_id,
				txn_date, amount, reference, description, batch_id, created_by
			) VALUES ($1, $2, $3, $4, NULL, $5, $6::numeric, $7, $8, NULL, $9)
			RETURNING `+bankTxnColumns,
			identity.CompanyID, prep.kind, prep.bankAccountID, prep.counterAcctID,
			pgtype.Date{Time: prep.txnDate, Valid: true}, prep.amount, prep.reference, prep.description, identity.UserID,
		)
		txn, err := scanBankTxn(insRow)
		if err != nil {
			return err
		}
		result = CreateTransactionFromLineResult{
			Transaction:               txn,
			SuggestedCounterAccountID: suggested,
		}
		return recordBankTxnAudit(ctx, tx, identity.CompanyID, identity.UserID, role, txn.ID, "bank_transaction_created", nil, bankTxnSnapshot(txn))
	}, company.Admin, company.Finance)
	return result, err
}

func getStatementLineForUpdate(ctx context.Context, tx pgx.Tx, companyID, bankAccountID, lineID uuid.UUID) (BankStatementLine, error) {
	row := tx.QueryRow(ctx, `
		SELECT `+stmtLineColumns+`
		FROM banking.bank_statement_lines
		WHERE company_id = $1 AND bank_account_id = $2 AND id = $3
		FOR UPDATE`, companyID, bankAccountID, lineID)
	sl, err := scanStatementLine(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BankStatementLine{}, errStatementLineNotFound
	}
	return sl, err
}

func resolveAndLinkItem(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, acct BankAccount, rec Reconciliation, ref ReconciliationItemRef, stmtLineID uuid.UUID) (string, error) {
	if ref.Type == "journal_line" {
		if err := tickJournalLine(ctx, tx, companyID, acct, rec, ref.ID); err != nil {
			return "", err
		}
		var signedAmount string
		err := tx.QueryRow(ctx, `
			UPDATE banking.reconciliation_items
			SET statement_line_id = $4
			WHERE company_id = $1 AND reconciliation_id = $2 AND journal_line_id = $3 AND is_active = true
			  AND (statement_line_id IS NULL OR statement_line_id = $4)
			RETURNING signed_amount::text`,
			companyID, rec.ID, ref.ID, stmtLineID,
		).Scan(&signedAmount)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", problem("conflict", "Item is already matched to another statement line")
		}
		return signedAmount, err
	}
	if err := tickOpeningItem(ctx, tx, companyID, acct, rec, ref.ID); err != nil {
		return "", err
	}
	var signedAmount string
	err := tx.QueryRow(ctx, `
		UPDATE banking.reconciliation_items
		SET statement_line_id = $4
		WHERE company_id = $1 AND reconciliation_id = $2 AND opening_item_id = $3 AND is_active = true
		  AND (statement_line_id IS NULL OR statement_line_id = $4)
		RETURNING signed_amount::text`,
		companyID, rec.ID, ref.ID, stmtLineID,
	).Scan(&signedAmount)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", problem("conflict", "Item is already matched to another statement line")
	}
	return signedAmount, err
}

func setStatementLineMatched(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, before BankStatementLine) error {
	row := tx.QueryRow(ctx, `
		UPDATE banking.bank_statement_lines
		SET status = 'matched'
		WHERE company_id = $1 AND id = $2
		RETURNING `+stmtLineColumns,
		companyID, before.ID,
	)
	after, err := scanStatementLine(row)
	if err != nil {
		return err
	}
	return recordStatementAudit(ctx, tx, companyID, userID, role, "bank_statement_line", after.ID, "bank_statement_line_updated",
		audit.Snapshot{"id": before.ID, "company_id": before.CompanyID, "statement_id": before.StatementID, "bank_account_id": before.BankAccountID, "line_number": before.LineNumber, "txn_date": before.TxnDate, "amount": before.Amount, "status": before.Status},
		audit.Snapshot{"id": after.ID, "company_id": after.CompanyID, "statement_id": after.StatementID, "bank_account_id": after.BankAccountID, "line_number": after.LineNumber, "txn_date": after.TxnDate, "amount": after.Amount, "status": after.Status},
	)
}

func releaseUnlinkedStatementLines(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, stmtLineIDs []uuid.UUID) error {
	if len(stmtLineIDs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `
		UPDATE banking.bank_statement_lines bsl
		SET status = 'unmatched'
		WHERE bsl.company_id = $1
		  AND bsl.id = ANY($2)
		  AND bsl.status = 'matched'
		  AND NOT EXISTS (
			SELECT 1 FROM banking.reconciliation_items ri
			WHERE ri.company_id = bsl.company_id
			  AND ri.statement_line_id = bsl.id
			  AND ri.is_active = true
		  )
		RETURNING `+stmtLineColumns,
		companyID, stmtLineIDs,
	)
	if err != nil {
		return err
	}
	var released []BankStatementLine
	for rows.Next() {
		l, err := scanStatementLine(rows)
		if err != nil {
			rows.Close()
			return err
		}
		released = append(released, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, after := range released {
		if err := recordStatementAudit(ctx, tx, companyID, userID, role, "bank_statement_line", after.ID, "bank_statement_line_updated",
			audit.Snapshot{"id": after.ID, "company_id": after.CompanyID, "statement_id": after.StatementID, "bank_account_id": after.BankAccountID, "line_number": after.LineNumber, "txn_date": after.TxnDate, "amount": after.Amount, "status": "matched"},
			audit.Snapshot{"id": after.ID, "company_id": after.CompanyID, "statement_id": after.StatementID, "bank_account_id": after.BankAccountID, "line_number": after.LineNumber, "txn_date": after.TxnDate, "amount": after.Amount, "status": after.Status},
		); err != nil {
			return err
		}
	}
	return nil
}
