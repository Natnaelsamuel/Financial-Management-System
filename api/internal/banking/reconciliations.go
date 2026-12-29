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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

var (
	errReconciliationNotFound = problem("not_found", "Reconciliation not found")
	errReconciliationVersion  = fieldProblem("version_conflict", "Reconciliation has changed. Reload it before saving", "version")
	errAlreadyCleared         = problem("already_cleared", "This item is already cleared in another reconciliation")
)

type Reconciliation struct {
	ID                     uuid.UUID  `json:"id"`
	CompanyID              uuid.UUID  `json:"company_id"`
	BankAccountID          uuid.UUID  `json:"bank_account_id"`
	ReconciliationNumber   *string    `json:"reconciliation_number"`
	NumberSeq              *int64     `json:"number_seq"`
	StatementID            *uuid.UUID `json:"statement_id"`
	StatementDate          string     `json:"statement_date"`
	StatementEndingBalance string     `json:"statement_ending_balance"`
	BeginningBalance       string     `json:"beginning_balance"`
	Status                 string     `json:"status"`
	Version                int32      `json:"version"`
	CreatedBy              uuid.UUID  `json:"created_by"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
	CompletedBy            *uuid.UUID `json:"completed_by"`
	CompletedAt            *time.Time `json:"completed_at"`
	UndoneBy               *uuid.UUID `json:"undone_by"`
	UndoneAt               *time.Time `json:"undone_at"`
	UndoReason             string     `json:"undo_reason"`
}

type ReconciliationCandidate struct {
	Type            string     `json:"type"`
	ID              uuid.UUID  `json:"id"`
	Date            string     `json:"date"`
	Number          string     `json:"number"`
	Description     string     `json:"description"`
	Source          string     `json:"source"`
	SignedAmount    string     `json:"signed_amount"`
	Ticked          bool       `json:"ticked"`
	StatementLineID *uuid.UUID `json:"statement_line_id"`
}

type ReconciliationDetail struct {
	Reconciliation
	ClearedTotal   string                    `json:"cleared_total"`
	ClearedBalance string                    `json:"cleared_balance"`
	Difference     string                    `json:"difference"`
	TickedCount    int                       `json:"ticked_count"`
	UntickedCount  int                       `json:"unticked_count"`
	Candidates     []ReconciliationCandidate `json:"candidates"`
}

type NewReconciliationInput struct {
	StatementDate          string     `json:"statement_date"`
	StatementEndingBalance string     `json:"statement_ending_balance"`
	StatementID            *uuid.UUID `json:"statement_id"`
}

type UpdateReconciliationInput struct {
	Version                int32  `json:"version"`
	StatementDate          string `json:"statement_date"`
	StatementEndingBalance string `json:"statement_ending_balance"`
}

type ReconciliationItemRef struct {
	Type string    `json:"type"`
	ID   uuid.UUID `json:"id"`
}

type UpdateReconciliationItemsInput struct {
	Tick   []ReconciliationItemRef `json:"tick"`
	Untick []ReconciliationItemRef `json:"untick"`
}

type UndoReconciliationInput struct {
	Reason string `json:"reason"`
}

const recColumns = `
	id, company_id, bank_account_id, reconciliation_number, number_seq,
	statement_id, statement_date::text, statement_ending_balance::text, beginning_balance::text,
	status, version, created_by, created_at, updated_at,
	completed_by, completed_at, undone_by, undone_at, undo_reason
`

func scanReconciliation(row pgx.Row) (Reconciliation, error) {
	var r Reconciliation
	err := row.Scan(
		&r.ID, &r.CompanyID, &r.BankAccountID, &r.ReconciliationNumber, &r.NumberSeq,
		&r.StatementID, &r.StatementDate, &r.StatementEndingBalance, &r.BeginningBalance,
		&r.Status, &r.Version, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt,
		&r.CompletedBy, &r.CompletedAt, &r.UndoneBy, &r.UndoneAt, &r.UndoReason,
	)
	return r, err
}

// FindClearedReconciliations implements accounting.ClearedLineChecker.
// It returns reconciliation references for any journal line of entryID actively cleared in a draft or completed reconciliation.
func FindClearedReconciliations(ctx context.Context, tx pgx.Tx, companyID, entryID uuid.UUID) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT COALESCE(r.reconciliation_number, 'draft:' || r.id::text) AS ref
		FROM accounting.journal_lines jl
		JOIN banking.reconciliation_items ri
		  ON ri.company_id = jl.company_id AND ri.journal_line_id = jl.id
		JOIN banking.reconciliations r
		  ON r.company_id = ri.company_id AND r.id = ri.reconciliation_id
		WHERE jl.company_id = $1
		  AND jl.entry_id = $2
		  AND ri.is_active = true
		ORDER BY ref`,
		companyID, entryID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []string
	for rows.Next() {
		var ref string
		if err := rows.Scan(&ref); err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}

func (s *Service) CreateReconciliation(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, input NewReconciliationInput) (ReconciliationDetail, error) {
	stmtDate, err := time.Parse(time.DateOnly, strings.TrimSpace(input.StatementDate))
	if err != nil {
		return ReconciliationDetail{}, fieldProblem("validation_failed", "statement_date must be a valid YYYY-MM-DD date", "statement_date")
	}
	stmtDateStr := stmtDate.Format(time.DateOnly)
	_, endBalStr, err := parseSignedDecimal(input.StatementEndingBalance, ".", "")
	if err != nil {
		return ReconciliationDetail{}, fieldProblem("validation_failed", "statement_ending_balance must be a valid decimal", "statement_ending_balance")
	}

	var result ReconciliationDetail
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, bankAccountID)
		if err != nil {
			return err
		}
		if acct.Kind != "bank" {
			return problem("validation_failed", "Cash accounts cannot be reconciled")
		}
		if acct.ReconcileActivatedAt == nil || acct.ReconcileStartDate == nil || acct.ReconcileStartBalance == nil {
			return problem("conflict", "Activate reconciliation setup before creating a reconciliation")
		}
		if input.StatementID != nil {
			var stmtOK bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (
					SELECT 1 FROM banking.bank_statements
					WHERE company_id = $1 AND bank_account_id = $2 AND id = $3
				)`, identity.CompanyID, bankAccountID, *input.StatementID,
			).Scan(&stmtOK); err != nil {
				return err
			}
			if !stmtOK {
				return fieldProblem("validation_failed", "statement_id must belong to this bank account", "statement_id")
			}
		}

		begBal, err := validateReconciliationDateAndBeginning(ctx, tx, identity.CompanyID, acct, stmtDateStr)
		if err != nil {
			return err
		}

		var hasDraft bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM banking.reconciliations
				WHERE company_id = $1 AND bank_account_id = $2 AND status = 'draft'
			)`, identity.CompanyID, bankAccountID,
		).Scan(&hasDraft); err != nil {
			return err
		}
		if hasDraft {
			return problem("conflict", "A draft reconciliation already exists for this bank account")
		}

		row := tx.QueryRow(ctx, `
			INSERT INTO banking.reconciliations (
				company_id, bank_account_id, statement_id, statement_date,
				statement_ending_balance, beginning_balance, created_by
			) VALUES ($1, $2, $3, $4, $5::numeric, $6::numeric, $7)
			RETURNING `+recColumns,
			identity.CompanyID, bankAccountID, input.StatementID,
			pgtype.Date{Time: stmtDate, Valid: true}, endBalStr, begBal, identity.UserID,
		)
		rec, err := scanReconciliation(row)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "reconciliations_one_draft_idx" {
				return problem("conflict", "A draft reconciliation already exists for this bank account")
			}
			return err
		}

		// Pre-tick qualifying reversal pairs that net to zero.
		if err := preTickReversalPairs(ctx, tx, identity.CompanyID, acct, rec.ID, stmtDateStr); err != nil {
			return err
		}

		result, err = buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, rec)
		if err != nil {
			return err
		}
		return recordReconciliationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, rec.ID, "reconciliation_created", nil, reconciliationSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) ListReconciliations(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, page, size int32) (Page[Reconciliation], error) {
	result := Page[Reconciliation]{Items: []Reconciliation{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		if _, err := getBankAccount(ctx, tx, identity.CompanyID, bankAccountID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT `+recColumns+` FROM banking.reconciliations
			WHERE company_id = $1 AND bank_account_id = $2
			ORDER BY statement_date DESC, id DESC
			LIMIT $3 OFFSET $4`,
			identity.CompanyID, bankAccountID, size, int64(page-1)*int64(size),
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanReconciliation(rows)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, r)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Service) GetReconciliation(ctx context.Context, identity auth.Identity, id uuid.UUID) (ReconciliationDetail, error) {
	var result ReconciliationDetail
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		rec, err := getReconciliation(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		acct, err := getBankAccount(ctx, tx, identity.CompanyID, rec.BankAccountID)
		if err != nil {
			return err
		}
		result, err = buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, rec)
		return err
	})
	return result, err
}

func (s *Service) UpdateReconciliation(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateReconciliationInput) (ReconciliationDetail, error) {
	if input.Version < 1 {
		return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide the current version", "version")
	}
	stmtDate, err := time.Parse(time.DateOnly, strings.TrimSpace(input.StatementDate))
	if err != nil {
		return ReconciliationDetail{}, fieldProblem("validation_failed", "statement_date must be a valid YYYY-MM-DD date", "statement_date")
	}
	stmtDateStr := stmtDate.Format(time.DateOnly)
	_, endBalStr, err := parseSignedDecimal(input.StatementEndingBalance, ".", "")
	if err != nil {
		return ReconciliationDetail{}, fieldProblem("validation_failed", "statement_ending_balance must be a valid decimal", "statement_ending_balance")
	}

	var result ReconciliationDetail
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		snap, err := getReconciliation(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, snap.BankAccountID)
		if err != nil {
			return err
		}
		before, err := getReconciliationForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.Status != "draft" {
			return problem("conflict", "Only draft reconciliations can be updated")
		}
		if before.Version != input.Version {
			return errReconciliationVersion
		}
		if _, err := validateReconciliationDateAndBeginning(ctx, tx, identity.CompanyID, acct, stmtDateStr); err != nil {
			return err
		}
		// Ensure no currently ticked item falls after the new statement_date.
		var hasLaterTicked bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM banking.reconciliation_items ri
				LEFT JOIN accounting.journal_lines jl ON jl.company_id = ri.company_id AND jl.id = ri.journal_line_id
				LEFT JOIN accounting.journal_entries je ON je.company_id = jl.company_id AND je.id = jl.entry_id
				LEFT JOIN banking.opening_items oi ON oi.company_id = ri.company_id AND oi.id = ri.opening_item_id
				WHERE ri.company_id = $1 AND ri.reconciliation_id = $2 AND ri.is_active = true
				  AND COALESCE(je.entry_date, oi.item_date) > $3
			)`, identity.CompanyID, id, pgtype.Date{Time: stmtDate, Valid: true},
		).Scan(&hasLaterTicked); err != nil {
			return err
		}
		if hasLaterTicked {
			return problem("conflict", "Untick items dated after the new statement_date before saving")
		}

		beforeDetail, err := buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, before)
		if err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			UPDATE banking.reconciliations
			SET statement_date = $3, statement_ending_balance = $4::numeric, version = version + 1, updated_at = now()
			WHERE company_id = $1 AND id = $2
			RETURNING `+recColumns,
			identity.CompanyID, id, pgtype.Date{Time: stmtDate, Valid: true}, endBalStr,
		)
		updated, err := scanReconciliation(row)
		if err != nil {
			return err
		}
		result, err = buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, updated)
		if err != nil {
			return err
		}
		return recordReconciliationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, id, "reconciliation_updated", reconciliationSnapshot(beforeDetail), reconciliationSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateReconciliationItems(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateReconciliationItemsInput) (ReconciliationDetail, error) {
	for _, ref := range input.Tick {
		if ref.Type != "journal_line" && ref.Type != "opening_item" {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Item type must be journal_line or opening_item", "tick")
		}
		if ref.ID == uuid.Nil {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide a valid item id", "tick")
		}
	}
	for _, ref := range input.Untick {
		if ref.Type != "journal_line" && ref.Type != "opening_item" {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Item type must be journal_line or opening_item", "untick")
		}
		if ref.ID == uuid.Nil {
			return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide a valid item id", "untick")
		}
	}

	var result ReconciliationDetail
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		snap, err := getReconciliation(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, snap.BankAccountID)
		if err != nil {
			return err
		}
		rec, err := getReconciliationForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if rec.Status != "draft" {
			return problem("conflict", "Only draft reconciliations can be modified")
		}

		// Ensure deterministic ordering of journal line IDs before processing ticks.
		lineIDs := make([]uuid.UUID, 0, len(input.Tick))
		for _, ref := range input.Tick {
			if ref.Type == "journal_line" {
				lineIDs = append(lineIDs, ref.ID)
			}
		}
		sortUUIDs(lineIDs)

		// Process unticks first and track any linked statement lines to release if no longer referenced.
		var releasedLineIDs []uuid.UUID
		for _, ref := range input.Untick {
			var stmtLineID *uuid.UUID
			var err error
			if ref.Type == "journal_line" {
				err = tx.QueryRow(ctx, `
					DELETE FROM banking.reconciliation_items
					WHERE company_id = $1 AND reconciliation_id = $2 AND journal_line_id = $3
					RETURNING statement_line_id`,
					identity.CompanyID, rec.ID, ref.ID,
				).Scan(&stmtLineID)
			} else {
				err = tx.QueryRow(ctx, `
					DELETE FROM banking.reconciliation_items
					WHERE company_id = $1 AND reconciliation_id = $2 AND opening_item_id = $3
					RETURNING statement_line_id`,
					identity.CompanyID, rec.ID, ref.ID,
				).Scan(&stmtLineID)
			}
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if stmtLineID != nil {
				releasedLineIDs = append(releasedLineIDs, *stmtLineID)
			}
		}
		if err := releaseUnlinkedStatementLines(ctx, tx, identity.CompanyID, identity.UserID, role, releasedLineIDs); err != nil {
			return err
		}

		// Process ticks
		for _, ref := range input.Tick {
			if ref.Type == "journal_line" {
				if err := tickJournalLine(ctx, tx, identity.CompanyID, acct, rec, ref.ID); err != nil {
					return err
				}
			} else {
				if err := tickOpeningItem(ctx, tx, identity.CompanyID, acct, rec, ref.ID); err != nil {
					return err
				}
			}
		}

		result, err = buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, rec)
		if err != nil {
			return err
		}
		return recordReconciliationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, rec.ID, "reconciliation_items_updated", nil, reconciliationSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) CompleteReconciliation(ctx context.Context, identity auth.Identity, id uuid.UUID) (ReconciliationDetail, error) {
	var result ReconciliationDetail
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		snap, err := getReconciliation(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		// Lock order: bank account -> reconciliation -> journal lines ordered by id -> number sequences.
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, snap.BankAccountID)
		if err != nil {
			return err
		}
		rec, err := getReconciliationForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if rec.Status != "draft" {
			return problem("conflict", "Only draft reconciliations can be completed")
		}

		// Lock active reconciliation items in deterministic line-ID order
		// (journal_lines is immutable and fin_app has no UPDATE privilege on it).
		rows, err := tx.Query(ctx, `
			SELECT id FROM banking.reconciliation_items
			WHERE company_id = $1 AND reconciliation_id = $2 AND is_active = true
			ORDER BY journal_line_id NULLS LAST, opening_item_id NULLS LAST, id
			FOR UPDATE`, identity.CompanyID, rec.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		beforeDetail, err := buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, rec)
		if err != nil {
			return err
		}
		if beforeDetail.Difference != "0.00" {
			return problem("conflict", fmt.Sprintf("Reconciliation difference must be 0.00 before completing (current difference: %s)", beforeDetail.Difference))
		}

		seq, err := s.accounting.NextNumber(ctx, tx, identity.CompanyID, "reconciliation")
		if err != nil {
			return err
		}
		recNum := fmt.Sprintf("REC-%06d", seq)

		row := tx.QueryRow(ctx, `
			UPDATE banking.reconciliations
			SET status = 'completed', reconciliation_number = $3, number_seq = $4,
				completed_by = $5, completed_at = now(), version = version + 1, updated_at = now()
			WHERE company_id = $1 AND id = $2
			RETURNING `+recColumns,
			identity.CompanyID, rec.ID, recNum, seq, identity.UserID,
		)
		completed, err := scanReconciliation(row)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == "reconciliation_balance_check" {
				return problem("conflict", "Reconciliation difference must be 0.00 before completing")
			}
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE banking.opening_items oi
			SET cleared_in_reconciliation_id = $2
			FROM banking.reconciliation_items ri
			WHERE ri.company_id = $1 AND ri.reconciliation_id = $2
			  AND ri.opening_item_id = oi.id AND ri.is_active = true`,
			identity.CompanyID, rec.ID,
		); err != nil {
			return err
		}

		result, err = buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, completed)
		if err != nil {
			return err
		}
		return recordReconciliationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, rec.ID, "reconciliation_completed", reconciliationSnapshot(beforeDetail), reconciliationSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeleteReconciliation(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		snap, err := getReconciliation(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, snap.BankAccountID)
		if err != nil {
			return err
		}
		before, err := getReconciliationForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.Status != "draft" {
			return problem("conflict", "Only draft reconciliations can be deleted")
		}
		beforeDetail, err := buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, before)
		if err != nil {
			return err
		}
		var linkedLineIDs []uuid.UUID
		for _, c := range beforeDetail.Candidates {
			if c.Ticked && c.StatementLineID != nil {
				linkedLineIDs = append(linkedLineIDs, *c.StatementLineID)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM banking.reconciliations WHERE company_id = $1 AND id = $2`, identity.CompanyID, id); err != nil {
			return err
		}
		if err := releaseUnlinkedStatementLines(ctx, tx, identity.CompanyID, identity.UserID, role, linkedLineIDs); err != nil {
			return err
		}
		return recordReconciliationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, before.ID, "reconciliation_deleted", reconciliationSnapshot(beforeDetail), nil)
	}, company.Admin, company.Finance)
}

func (s *Service) UndoReconciliation(ctx context.Context, identity auth.Identity, id uuid.UUID, input UndoReconciliationInput) (ReconciliationDetail, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return ReconciliationDetail{}, fieldProblem("validation_failed", "Provide a valid undo reason", "reason")
	}

	var result ReconciliationDetail
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		snap, err := getReconciliation(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, snap.BankAccountID)
		if err != nil {
			return err
		}
		before, err := getReconciliationForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.Status != "completed" {
			return problem("conflict", "Only completed reconciliations can be undone")
		}

		// Must be the latest completed reconciliation for this bank account.
		var latestID uuid.UUID
		if err := tx.QueryRow(ctx, `
			SELECT id FROM banking.reconciliations
			WHERE company_id = $1 AND bank_account_id = $2 AND status = 'completed'
			ORDER BY statement_date DESC, number_seq DESC, id DESC
			LIMIT 1`, identity.CompanyID, before.BankAccountID,
		).Scan(&latestID); err != nil {
			return err
		}
		if latestID != before.ID {
			return problem("conflict", "Only the latest completed reconciliation can be undone")
		}

		beforeDetail, err := buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, before)
		if err != nil {
			return err
		}

		row := tx.QueryRow(ctx, `
			UPDATE banking.reconciliations
			SET status = 'undone', undone_by = $3, undone_at = now(), undo_reason = $4,
				version = version + 1, updated_at = now()
			WHERE company_id = $1 AND id = $2
			RETURNING `+recColumns,
			identity.CompanyID, before.ID, identity.UserID, reason,
		)
		undone, err := scanReconciliation(row)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE banking.reconciliation_items
			SET is_active = false
			WHERE company_id = $1 AND reconciliation_id = $2`,
			identity.CompanyID, before.ID,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE banking.opening_items
			SET cleared_in_reconciliation_id = NULL
			WHERE company_id = $1 AND cleared_in_reconciliation_id = $2`,
			identity.CompanyID, before.ID,
		); err != nil {
			return err
		}
		var linkedLineIDs []uuid.UUID
		for _, c := range beforeDetail.Candidates {
			if c.StatementLineID != nil {
				linkedLineIDs = append(linkedLineIDs, *c.StatementLineID)
			}
		}
		if err := releaseUnlinkedStatementLines(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, linkedLineIDs); err != nil {
			return err
		}

		result, err = buildReconciliationDetail(ctx, tx, identity.CompanyID, acct, undone)
		if err != nil {
			return err
		}
		after := reconciliationSnapshot(result)
		after["undo_reason"] = reason
		return recordReconciliationAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, before.ID, "reconciliation_undone", reconciliationSnapshot(beforeDetail), after)
	})
	return result, err
}

func validateReconciliationDateAndBeginning(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, acct BankAccount, stmtDateStr string) (string, error) {
	if stmtDateStr < *acct.ReconcileStartDate {
		return "", fieldProblem("validation_failed", fmt.Sprintf("statement_date cannot be before reconciliation start date (%s)", *acct.ReconcileStartDate), "statement_date")
	}
	var lastDate, lastEndBal string
	err := tx.QueryRow(ctx, `
		SELECT statement_date::text, statement_ending_balance::text
		FROM banking.reconciliations
		WHERE company_id = $1 AND bank_account_id = $2 AND status = 'completed'
		ORDER BY statement_date DESC, number_seq DESC, id DESC
		LIMIT 1`, companyID, acct.ID,
	).Scan(&lastDate, &lastEndBal)
	if errors.Is(err, pgx.ErrNoRows) {
		return *acct.ReconcileStartBalance, nil
	}
	if err != nil {
		return "", err
	}
	if stmtDateStr <= lastDate {
		return "", fieldProblem("validation_failed", fmt.Sprintf("statement_date must be after the last completed reconciliation date (%s)", lastDate), "statement_date")
	}
	return lastEndBal, nil
}

func preTickReversalPairs(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, acct BankAccount, recID uuid.UUID, stmtDateStr string) error {
	type pairLine struct {
		lineID          uuid.UUID
		entryID         uuid.UUID
		reversesEntryID *uuid.UUID
		signedAmount    string
		rat             *big.Rat
	}
	rows, err := tx.Query(ctx, `
		SELECT jl.id, jl.entry_id, je.reverses_entry_id, (jl.debit - jl.credit)::text
		FROM accounting.journal_lines jl
		JOIN accounting.journal_entries je ON je.company_id = jl.company_id AND je.id = jl.entry_id
		WHERE jl.company_id = $1
		  AND jl.account_id = $2
		  AND je.status = 'posted'
		  AND je.entry_date > $3::date
		  AND je.entry_date <= $4::date
		  AND NOT EXISTS (
			SELECT 1 FROM banking.reconciliation_items ri
			WHERE ri.company_id = jl.company_id AND ri.journal_line_id = jl.id AND ri.is_active = true
		  )
		ORDER BY jl.id`,
		companyID, acct.AccountID, *acct.ReconcileStartDate, stmtDateStr,
	)
	if err != nil {
		return err
	}
	byEntry := map[uuid.UUID][]pairLine{}
	var all []pairLine
	for rows.Next() {
		var p pairLine
		if err := rows.Scan(&p.lineID, &p.entryID, &p.reversesEntryID, &p.signedAmount); err != nil {
			rows.Close()
			return err
		}
		r, ok := new(big.Rat).SetString(p.signedAmount)
		if !ok {
			rows.Close()
			return problem("internal_error", "Invalid journal line amount")
		}
		p.rat = r
		all = append(all, p)
		byEntry[p.entryID] = append(byEntry[p.entryID], p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	inserted := map[uuid.UUID]bool{}
	for _, rev := range all {
		if rev.reversesEntryID == nil {
			continue
		}
		origLines := byEntry[*rev.reversesEntryID]
		revLines := byEntry[rev.entryID]
		if len(origLines) == 0 || len(revLines) == 0 {
			continue
		}
		// Avoid duplicating the same pair when iterating over multiple lines of the reversal entry.
		sum := new(big.Rat)
		for _, l := range origLines {
			sum.Add(sum, l.rat)
		}
		for _, l := range revLines {
			sum.Add(sum, l.rat)
		}
		if sum.Sign() != 0 {
			continue
		}
		for _, group := range [][]pairLine{origLines, revLines} {
			for _, l := range group {
				if inserted[l.lineID] {
					continue
				}
				inserted[l.lineID] = true
				if _, err := tx.Exec(ctx, `
					INSERT INTO banking.reconciliation_items (
						company_id, reconciliation_id, bank_account_id, journal_line_id, signed_amount, is_active
					) VALUES ($1, $2, $3, $4, $5::numeric, true)`,
					companyID, recID, acct.ID, l.lineID, l.signedAmount,
				); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func tickJournalLine(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, acct BankAccount, rec Reconciliation, lineID uuid.UUID) error {
	// Check if already active in any reconciliation
	var existingRecID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT reconciliation_id FROM banking.reconciliation_items
		WHERE company_id = $1 AND journal_line_id = $2 AND is_active = true`,
		companyID, lineID,
	).Scan(&existingRecID)
	if err == nil {
		if existingRecID == rec.ID {
			return nil
		}
		return errAlreadyCleared
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	var signedAmount string
	err = tx.QueryRow(ctx, `
		SELECT (jl.debit - jl.credit)::text
		FROM accounting.journal_lines jl
		JOIN accounting.journal_entries je ON je.company_id = jl.company_id AND je.id = jl.entry_id
		WHERE jl.company_id = $1
		  AND jl.id = $2
		  AND jl.account_id = $3
		  AND je.status = 'posted'
		  AND je.entry_date > $4::date
		  AND je.entry_date <= $5::date`,
		companyID, lineID, acct.AccountID, *acct.ReconcileStartDate, rec.StatementDate,
	).Scan(&signedAmount)
	if errors.Is(err, pgx.ErrNoRows) {
		return fieldProblem("validation_failed", "Journal line is not eligible for this reconciliation", "tick")
	}
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO banking.reconciliation_items (
			company_id, reconciliation_id, bank_account_id, journal_line_id, signed_amount, is_active
		) VALUES ($1, $2, $3, $4, $5::numeric, true)`,
		companyID, rec.ID, acct.ID, lineID, signedAmount,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "reconciliation_items_active_journal_line_idx" {
			return errAlreadyCleared
		}
		return err
	}
	return nil
}

func tickOpeningItem(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, acct BankAccount, rec Reconciliation, itemID uuid.UUID) error {
	var existingRecID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT reconciliation_id FROM banking.reconciliation_items
		WHERE company_id = $1 AND opening_item_id = $2 AND is_active = true`,
		companyID, itemID,
	).Scan(&existingRecID)
	if err == nil {
		if existingRecID == rec.ID {
			return nil
		}
		return errAlreadyCleared
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	var kind, amtStr string
	err = tx.QueryRow(ctx, `
		SELECT kind, amount::text
		FROM banking.opening_items
		WHERE company_id = $1
		  AND id = $2
		  AND bank_account_id = $3
		  AND cleared_in_reconciliation_id IS NULL
		  AND item_date <= $4::date`,
		companyID, itemID, acct.ID, rec.StatementDate,
	).Scan(&kind, &amtStr)
	if errors.Is(err, pgx.ErrNoRows) {
		return fieldProblem("validation_failed", "Opening item is not eligible for this reconciliation", "tick")
	}
	if err != nil {
		return err
	}
	r, ok := new(big.Rat).SetString(amtStr)
	if !ok {
		return problem("internal_error", "Invalid opening item amount")
	}
	if kind == "outstanding_payment" {
		r.Neg(r)
	}
	signedAmount := r.FloatString(2)

	if _, err := tx.Exec(ctx, `
		INSERT INTO banking.reconciliation_items (
			company_id, reconciliation_id, bank_account_id, opening_item_id, signed_amount, is_active
		) VALUES ($1, $2, $3, $4, $5::numeric, true)`,
		companyID, rec.ID, acct.ID, itemID, signedAmount,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "reconciliation_items_active_opening_item_idx" {
			return errAlreadyCleared
		}
		return err
	}
	return nil
}

func buildReconciliationDetail(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, acct BankAccount, rec Reconciliation) (ReconciliationDetail, error) {
	candidates := []ReconciliationCandidate{}
	clearedRat := new(big.Rat)
	tickedCount, untickedCount := 0, 0

	if rec.Status == "draft" {
		// Candidate journal lines: posted, after start date, on or before statement date, not cleared in another active reconciliation.
		jRows, err := tx.Query(ctx, `
			SELECT jl.id, je.entry_date::text, COALESCE(je.entry_number, ''),
				CASE WHEN jl.memo <> '' THEN jl.memo ELSE je.description END,
				je.source_type, (jl.debit - jl.credit)::text,
				(ri.id IS NOT NULL) AS ticked,
				ri.statement_line_id
			FROM accounting.journal_lines jl
			JOIN accounting.journal_entries je ON je.company_id = jl.company_id AND je.id = jl.entry_id
			LEFT JOIN banking.reconciliation_items ri
			  ON ri.company_id = jl.company_id AND ri.journal_line_id = jl.id
			 AND ri.reconciliation_id = $3 AND ri.is_active = true
			WHERE jl.company_id = $1
			  AND jl.account_id = $2
			  AND je.status = 'posted'
			  AND je.entry_date > $4::date
			  AND je.entry_date <= $5::date
			  AND NOT EXISTS (
				SELECT 1 FROM banking.reconciliation_items other
				WHERE other.company_id = jl.company_id AND other.journal_line_id = jl.id
				  AND other.is_active = true AND other.reconciliation_id <> $3
			  )
			ORDER BY je.entry_date, je.number_seq, jl.line_number`,
			companyID, acct.AccountID, rec.ID, *acct.ReconcileStartDate, rec.StatementDate,
		)
		if err != nil {
			return ReconciliationDetail{}, err
		}
		for jRows.Next() {
			var c ReconciliationCandidate
			c.Type = "journal_line"
			if err := jRows.Scan(&c.ID, &c.Date, &c.Number, &c.Description, &c.Source, &c.SignedAmount, &c.Ticked, &c.StatementLineID); err != nil {
				jRows.Close()
				return ReconciliationDetail{}, err
			}
			candidates = append(candidates, c)
		}
		jRows.Close()
		if err := jRows.Err(); err != nil {
			return ReconciliationDetail{}, err
		}

		// Candidate opening items: uncleared, on or before statement date.
		oRows, err := tx.Query(ctx, `
			SELECT oi.id, oi.item_date::text, oi.reference, oi.description, oi.kind,
				CASE WHEN oi.kind = 'deposit_in_transit' THEN oi.amount::text ELSE (-oi.amount)::text END,
				(ri.id IS NOT NULL) AS ticked,
				ri.statement_line_id
			FROM banking.opening_items oi
			LEFT JOIN banking.reconciliation_items ri
			  ON ri.company_id = oi.company_id AND ri.opening_item_id = oi.id
			 AND ri.reconciliation_id = $3 AND ri.is_active = true
			WHERE oi.company_id = $1
			  AND oi.bank_account_id = $2
			  AND oi.cleared_in_reconciliation_id IS NULL
			  AND oi.item_date <= $4::date
			  AND NOT EXISTS (
				SELECT 1 FROM banking.reconciliation_items other
				WHERE other.company_id = oi.company_id AND other.opening_item_id = oi.id
				  AND other.is_active = true AND other.reconciliation_id <> $3
			  )
			ORDER BY oi.item_date, oi.id`,
			companyID, acct.ID, rec.ID, rec.StatementDate,
		)
		if err != nil {
			return ReconciliationDetail{}, err
		}
		for oRows.Next() {
			var c ReconciliationCandidate
			c.Type = "opening_item"
			if err := oRows.Scan(&c.ID, &c.Date, &c.Number, &c.Description, &c.Source, &c.SignedAmount, &c.Ticked, &c.StatementLineID); err != nil {
				oRows.Close()
				return ReconciliationDetail{}, err
			}
			candidates = append(candidates, c)
		}
		oRows.Close()
		if err := oRows.Err(); err != nil {
			return ReconciliationDetail{}, err
		}
	} else {
		// Completed or undone: return the reconciliation's stored items.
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
				ri.signed_amount::text,
				true,
				ri.statement_line_id
			FROM banking.reconciliation_items ri
			LEFT JOIN accounting.journal_lines jl ON jl.company_id = ri.company_id AND jl.id = ri.journal_line_id
			LEFT JOIN accounting.journal_entries je ON je.company_id = jl.company_id AND je.id = jl.entry_id
			LEFT JOIN banking.opening_items oi ON oi.company_id = ri.company_id AND oi.id = ri.opening_item_id
			WHERE ri.company_id = $1 AND ri.reconciliation_id = $2
			ORDER BY COALESCE(je.entry_date, oi.item_date), COALESCE(je.number_seq, 0), ri.id`,
			companyID, rec.ID,
		)
		if err != nil {
			return ReconciliationDetail{}, err
		}
		for rows.Next() {
			var c ReconciliationCandidate
			if err := rows.Scan(&c.Type, &c.ID, &c.Date, &c.Number, &c.Description, &c.Source, &c.SignedAmount, &c.Ticked, &c.StatementLineID); err != nil {
				rows.Close()
				return ReconciliationDetail{}, err
			}
			candidates = append(candidates, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return ReconciliationDetail{}, err
		}
	}

	for _, c := range candidates {
		if c.Ticked {
			tickedCount++
			r, ok := new(big.Rat).SetString(c.SignedAmount)
			if !ok {
				return ReconciliationDetail{}, problem("internal_error", "Invalid candidate signed amount")
			}
			clearedRat.Add(clearedRat, r)
		} else {
			untickedCount++
		}
	}

	begRat, ok := new(big.Rat).SetString(rec.BeginningBalance)
	if !ok {
		return ReconciliationDetail{}, problem("internal_error", "Invalid beginning balance")
	}
	endRat, ok := new(big.Rat).SetString(rec.StatementEndingBalance)
	if !ok {
		return ReconciliationDetail{}, problem("internal_error", "Invalid statement ending balance")
	}
	clearedBalRat := new(big.Rat).Add(begRat, clearedRat)
	diffRat := new(big.Rat).Sub(endRat, clearedBalRat)

	return ReconciliationDetail{
		Reconciliation: rec,
		ClearedTotal:   clearedRat.FloatString(2),
		ClearedBalance: clearedBalRat.FloatString(2),
		Difference:     diffRat.FloatString(2),
		TickedCount:    tickedCount,
		UntickedCount:  untickedCount,
		Candidates:     candidates,
	}, nil
}

func getReconciliation(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (Reconciliation, error) {
	row := tx.QueryRow(ctx, `SELECT `+recColumns+` FROM banking.reconciliations WHERE company_id = $1 AND id = $2`, companyID, id)
	r, err := scanReconciliation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Reconciliation{}, errReconciliationNotFound
	}
	return r, err
}

func getReconciliationForUpdate(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (Reconciliation, error) {
	row := tx.QueryRow(ctx, `SELECT `+recColumns+` FROM banking.reconciliations WHERE company_id = $1 AND id = $2 FOR UPDATE`, companyID, id)
	r, err := scanReconciliation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Reconciliation{}, errReconciliationNotFound
	}
	return r, err
}

func sortUUIDs(ids []uuid.UUID) {
	sort.Slice(ids, func(i, j int) bool {
		return ids[i].String() < ids[j].String()
	})
}

func reconciliationSnapshot(d ReconciliationDetail) audit.Snapshot {
	return audit.Snapshot{
		"id": d.ID, "company_id": d.CompanyID, "bank_account_id": d.BankAccountID,
		"reconciliation_number": d.ReconciliationNumber, "statement_date": d.StatementDate,
		"statement_ending_balance": d.StatementEndingBalance, "beginning_balance": d.BeginningBalance,
		"cleared_total": d.ClearedTotal, "cleared_balance": d.ClearedBalance,
		"difference": d.Difference, "ticked_count": d.TickedCount,
		"status": d.Status, "version": d.Version, "undo_reason": d.UndoReason,
	}
}

func recordReconciliationAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, action string, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, Action: action, EntityType: "reconciliation", EntityID: id, Before: before, After: after,
	})
}
