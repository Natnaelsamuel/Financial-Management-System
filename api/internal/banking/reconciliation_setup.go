package banking

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

var errOpeningItemNotFound = problem("not_found", "Opening item not found")

type OpeningItem struct {
	ID                        uuid.UUID  `json:"id"`
	CompanyID                 uuid.UUID  `json:"company_id"`
	BankAccountID             uuid.UUID  `json:"bank_account_id"`
	Kind                      string     `json:"kind"`
	ItemDate                  string     `json:"item_date"`
	Reference                 string     `json:"reference"`
	Description               string     `json:"description"`
	Amount                    string     `json:"amount"`
	ClearedInReconciliationID *uuid.UUID `json:"cleared_in_reconciliation_id"`
	CreatedBy                 uuid.UUID  `json:"created_by"`
	CreatedAt                 time.Time  `json:"created_at"`
}

type ReconciliationSetup struct {
	BankAccountID         uuid.UUID     `json:"bank_account_id"`
	IsActivated           bool          `json:"is_activated"`
	ReconcileStartDate    *string       `json:"reconcile_start_date"`
	ReconcileStartBalance *string       `json:"reconcile_start_balance"`
	ReconcileActivatedBy  *uuid.UUID    `json:"reconcile_activated_by"`
	ReconcileActivatedAt  *time.Time    `json:"reconcile_activated_at"`
	LedgerBalance         string        `json:"ledger_balance"`
	OpeningItemsTotal     string        `json:"opening_items_total"`
	Difference            string        `json:"difference"`
	Items                 []OpeningItem `json:"items"`
}

type ReconciliationSetupInput struct {
	StartDate    string `json:"start_date"`
	StartBalance string `json:"start_balance"`
}

type NewOpeningItem struct {
	Kind        string `json:"kind"`
	ItemDate    string `json:"item_date"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Amount      string `json:"amount"`
}

const openingItemColumns = `
	id, company_id, bank_account_id, kind, item_date::text, reference, description,
	amount::text, cleared_in_reconciliation_id, created_by, created_at
`

func scanOpeningItem(row pgx.Row) (OpeningItem, error) {
	var o OpeningItem
	err := row.Scan(
		&o.ID, &o.CompanyID, &o.BankAccountID, &o.Kind, &o.ItemDate, &o.Reference, &o.Description,
		&o.Amount, &o.ClearedInReconciliationID, &o.CreatedBy, &o.CreatedAt,
	)
	return o, err
}

// CheckBankPostingDate implements accounting.BankPostingGuard.
// Once reconciliation is activated for a bank account, posting to its ledger account
// dated on or before reconcile_start_date is refused with before_reconciliation_start.
func CheckBankPostingDate(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID, entryDate string) error {
	var startDate *string
	err := tx.QueryRow(ctx, `
		SELECT reconcile_start_date::text
		FROM banking.bank_accounts
		WHERE company_id = $1 AND account_id = $2 AND reconcile_activated_at IS NOT NULL`,
		companyID, accountID,
	).Scan(&startDate)
	if errors.Is(err, pgx.ErrNoRows) || startDate == nil {
		return nil
	}
	if err != nil {
		return err
	}
	if entryDate <= *startDate {
		return accounting.Error{
			Code:    "before_reconciliation_start",
			Message: fmt.Sprintf("Cannot post to a reconciled bank account on or before its reconciliation start date (%s)", *startDate),
			Field:   "entry_date",
		}
	}
	return nil
}

func (s *Service) GetReconciliationSetup(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID) (ReconciliationSetup, error) {
	var result ReconciliationSetup
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		acct, err := getBankAccount(ctx, tx, identity.CompanyID, bankAccountID)
		if err != nil {
			return err
		}
		if acct.Kind != "bank" {
			return problem("validation_failed", "Cash accounts cannot be reconciled")
		}
		result, err = s.buildReconciliationSetup(ctx, tx, identity.CompanyID, acct)
		return err
	})
	return result, err
}

func (s *Service) SetReconciliationSetup(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, input ReconciliationSetupInput) (ReconciliationSetup, error) {
	startDate, err := time.Parse(time.DateOnly, strings.TrimSpace(input.StartDate))
	if err != nil {
		return ReconciliationSetup{}, fieldProblem("validation_failed", "start_date must be a valid YYYY-MM-DD date", "start_date")
	}
	_, startBalStr, err := parseSignedDecimal(input.StartBalance, ".", "")
	if err != nil {
		return ReconciliationSetup{}, fieldProblem("validation_failed", "start_balance must be a valid decimal", "start_balance")
	}
	var result ReconciliationSetup
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, bankAccountID)
		if err != nil {
			return err
		}
		if acct.Kind != "bank" {
			return problem("validation_failed", "Cash accounts cannot be reconciled")
		}
		if acct.ReconcileActivatedAt != nil {
			return problem("conflict", "Reconciliation setup is locked after activation")
		}
		var hasLater bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM banking.opening_items
				WHERE company_id = $1 AND bank_account_id = $2 AND item_date > $3
			)`, identity.CompanyID, bankAccountID, pgtype.Date{Time: startDate, Valid: true},
		).Scan(&hasLater); err != nil {
			return err
		}
		if hasLater {
			return problem("validation_failed", "Existing opening items are dated after the new start_date")
		}
		before := bankAccountSnapshot(acct)
		before["reconcile_start_date"] = acct.ReconcileStartDate
		before["reconcile_start_balance"] = acct.ReconcileStartBalance

		row := tx.QueryRow(ctx, `
			UPDATE banking.bank_accounts
			SET reconcile_start_date = $3, reconcile_start_balance = $4::numeric, updated_at = now()
			WHERE company_id = $1 AND id = $2
			RETURNING `+bankAccountColumns,
			identity.CompanyID, bankAccountID, pgtype.Date{Time: startDate, Valid: true}, startBalStr,
		)
		updated, err := scanBankAccount(row)
		if err != nil {
			return err
		}
		result, err = s.buildReconciliationSetup(ctx, tx, identity.CompanyID, updated)
		if err != nil {
			return err
		}
		after := bankAccountSnapshot(updated)
		after["reconcile_start_date"] = updated.ReconcileStartDate
		after["reconcile_start_balance"] = updated.ReconcileStartBalance
		after["ledger_balance"] = result.LedgerBalance
		after["opening_items_total"] = result.OpeningItemsTotal
		after["difference"] = result.Difference
		return recordBankAccountAudit(ctx, tx, identity.CompanyID, updated.ID, "reconciliation_setup_updated", before, after)
	})
	return result, err
}

func (s *Service) CreateOpeningItem(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, input NewOpeningItem) (OpeningItem, error) {
	if input.Kind != "deposit_in_transit" && input.Kind != "outstanding_payment" {
		return OpeningItem{}, fieldProblem("validation_failed", "kind must be deposit_in_transit or outstanding_payment", "kind")
	}
	itemDate, err := time.Parse(time.DateOnly, strings.TrimSpace(input.ItemDate))
	if err != nil {
		return OpeningItem{}, fieldProblem("validation_failed", "item_date must be a valid YYYY-MM-DD date", "item_date")
	}
	amount, err := normalizePositiveMoney(input.Amount)
	if err != nil {
		return OpeningItem{}, err
	}
	ref := strings.TrimSpace(input.Reference)
	if utf8.RuneCountInString(ref) > 120 || strings.ContainsRune(ref, 0) {
		return OpeningItem{}, fieldProblem("validation_failed", "reference must be at most 120 characters", "reference")
	}
	desc := strings.TrimSpace(input.Description)
	if utf8.RuneCountInString(desc) > 500 || strings.ContainsRune(desc, 0) {
		return OpeningItem{}, fieldProblem("validation_failed", "description must be at most 500 characters", "description")
	}

	var result OpeningItem
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, bankAccountID)
		if err != nil {
			return err
		}
		if acct.Kind != "bank" {
			return problem("validation_failed", "Cash accounts cannot have opening reconciliation items")
		}
		if acct.ReconcileActivatedAt != nil {
			return problem("conflict", "Opening items cannot be added after reconciliation is activated")
		}
		if acct.ReconcileStartDate == nil {
			return problem("validation_failed", "Configure reconciliation start_date before adding opening items")
		}
		if itemDate.Format(time.DateOnly) > *acct.ReconcileStartDate {
			return fieldProblem("validation_failed", fmt.Sprintf("item_date must be on or before start_date (%s)", *acct.ReconcileStartDate), "item_date")
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO banking.opening_items (
				company_id, bank_account_id, kind, item_date, reference, description, amount, created_by
			) VALUES ($1, $2, $3, $4, $5, $6, $7::numeric, $8)
			RETURNING `+openingItemColumns,
			identity.CompanyID, bankAccountID, input.Kind,
			pgtype.Date{Time: itemDate, Valid: true}, ref, desc, amount, identity.UserID,
		)
		result, err = scanOpeningItem(row)
		if err != nil {
			return err
		}
		return recordOpeningItemAudit(ctx, tx, identity.CompanyID, identity.UserID, "opening_item_created", result.ID, nil, openingItemSnapshot(result))
	})
	return result, err
}

func (s *Service) DeleteOpeningItem(ctx context.Context, identity auth.Identity, itemID uuid.UUID) error {
	return s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `SELECT `+openingItemColumns+` FROM banking.opening_items WHERE company_id = $1 AND id = $2`, identity.CompanyID, itemID)
		before, err := scanOpeningItem(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return errOpeningItemNotFound
		}
		if err != nil {
			return err
		}
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, before.BankAccountID)
		if err != nil {
			return err
		}
		if acct.ReconcileActivatedAt != nil {
			return problem("conflict", "Opening items cannot be deleted after reconciliation is activated")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM banking.opening_items WHERE company_id = $1 AND id = $2`, identity.CompanyID, itemID); err != nil {
			return err
		}
		return recordOpeningItemAudit(ctx, tx, identity.CompanyID, identity.UserID, "opening_item_deleted", before.ID, openingItemSnapshot(before), nil)
	})
}

func (s *Service) ActivateReconciliationSetup(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID) (ReconciliationSetup, error) {
	var result ReconciliationSetup
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, bankAccountID)
		if err != nil {
			return err
		}
		if acct.Kind != "bank" {
			return problem("validation_failed", "Cash accounts cannot be reconciled")
		}
		if acct.ReconcileActivatedAt != nil {
			return problem("conflict", "Reconciliation setup is already activated")
		}
		if acct.ReconcileStartDate == nil || acct.ReconcileStartBalance == nil {
			return problem("conflict", "Configure start_date and start_balance before activating reconciliation")
		}
		proof, err := s.buildReconciliationSetup(ctx, tx, identity.CompanyID, acct)
		if err != nil {
			return err
		}
		if proof.Difference != "0.00" {
			return problem("conflict", fmt.Sprintf("Reconciliation setup difference must be 0.00 before activation (current difference: %s)", proof.Difference))
		}
		before := bankAccountSnapshot(acct)
		before["reconcile_start_date"] = acct.ReconcileStartDate
		before["reconcile_start_balance"] = acct.ReconcileStartBalance

		row := tx.QueryRow(ctx, `
			UPDATE banking.bank_accounts
			SET reconcile_activated_by = $3, reconcile_activated_at = now(), updated_at = now()
			WHERE company_id = $1 AND id = $2
			RETURNING `+bankAccountColumns,
			identity.CompanyID, bankAccountID, identity.UserID,
		)
		updated, err := scanBankAccount(row)
		if err != nil {
			return err
		}
		result, err = s.buildReconciliationSetup(ctx, tx, identity.CompanyID, updated)
		if err != nil {
			return err
		}
		after := bankAccountSnapshot(updated)
		after["reconcile_start_date"] = updated.ReconcileStartDate
		after["reconcile_start_balance"] = updated.ReconcileStartBalance
		after["ledger_balance"] = result.LedgerBalance
		after["opening_items_total"] = result.OpeningItemsTotal
		after["difference"] = result.Difference
		return recordBankAccountAudit(ctx, tx, identity.CompanyID, updated.ID, "reconciliation_setup_activated", before, after)
	})
	return result, err
}

func (s *Service) buildReconciliationSetup(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, acct BankAccount) (ReconciliationSetup, error) {
	items := []OpeningItem{}
	rows, err := tx.Query(ctx, `
		SELECT `+openingItemColumns+` FROM banking.opening_items
		WHERE company_id = $1 AND bank_account_id = $2
		ORDER BY item_date, id`,
		companyID, acct.ID,
	)
	if err != nil {
		return ReconciliationSetup{}, err
	}
	defer rows.Close()
	itemsTotal := new(big.Rat)
	for rows.Next() {
		item, err := scanOpeningItem(rows)
		if err != nil {
			return ReconciliationSetup{}, err
		}
		r, ok := new(big.Rat).SetString(item.Amount)
		if !ok {
			return ReconciliationSetup{}, problem("internal_error", "Invalid opening item amount")
		}
		if item.Kind == "deposit_in_transit" {
			itemsTotal.Add(itemsTotal, r)
		} else {
			itemsTotal.Sub(itemsTotal, r)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ReconciliationSetup{}, err
	}

	ledgerBalStr := "0.00"
	ledgerRat := new(big.Rat)
	if acct.ReconcileStartDate != nil {
		parsed, err := time.Parse(time.DateOnly, *acct.ReconcileStartDate)
		if err != nil {
			return ReconciliationSetup{}, err
		}
		ledgerBalStr, err = s.accounting.GetAccountBalanceInTx(ctx, tx, companyID, acct.AccountID, &parsed)
		if err != nil {
			return ReconciliationSetup{}, err
		}
		var ok bool
		ledgerRat, ok = new(big.Rat).SetString(ledgerBalStr)
		if !ok {
			return ReconciliationSetup{}, problem("internal_error", "Invalid ledger balance")
		}
	}

	diffRat := new(big.Rat)
	if acct.ReconcileStartBalance != nil {
		startRat, ok := new(big.Rat).SetString(*acct.ReconcileStartBalance)
		if !ok {
			return ReconciliationSetup{}, problem("internal_error", "Invalid start balance")
		}
		diffRat.Add(startRat, itemsTotal)
		diffRat.Sub(diffRat, ledgerRat)
	}

	return ReconciliationSetup{
		BankAccountID:         acct.ID,
		IsActivated:           acct.ReconcileActivatedAt != nil,
		ReconcileStartDate:    acct.ReconcileStartDate,
		ReconcileStartBalance: acct.ReconcileStartBalance,
		ReconcileActivatedBy:  acct.ReconcileActivatedBy,
		ReconcileActivatedAt:  acct.ReconcileActivatedAt,
		LedgerBalance:         ledgerBalStr,
		OpeningItemsTotal:     itemsTotal.FloatString(2),
		Difference:            diffRat.FloatString(2),
		Items:                 items,
	}, nil
}

func openingItemSnapshot(o OpeningItem) audit.Snapshot {
	return audit.Snapshot{
		"id": o.ID, "company_id": o.CompanyID, "bank_account_id": o.BankAccountID,
		"kind": o.Kind, "item_date": o.ItemDate, "reference": o.Reference,
		"description": o.Description, "amount": o.Amount,
	}
}

func recordOpeningItemAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, action string, id uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, company.Admin
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, Action: action, EntityType: "opening_item", EntityID: id, Before: before, After: after,
	})
}
