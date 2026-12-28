package banking

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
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

var (
	errBankTxnNotFound = problem("not_found", "Bank transaction not found")
	errBankTxnNotDraft = problem("conflict", "Only draft bank transactions can be edited, deleted, or posted")
	errBankTxnVersion  = fieldProblem("version_conflict", "Bank transaction has changed. Reload it before saving", "version")
	errBatchRequired   = problem("batch_mode_requires_batch", "Post this bank transaction through a journal batch")
	moneyPattern       = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,2})?$`)
)

type BankTransaction struct {
	ID              uuid.UUID  `json:"id"`
	CompanyID       uuid.UUID  `json:"company_id"`
	Kind            string     `json:"kind"`
	BankAccountID   uuid.UUID  `json:"bank_account_id"`
	CounterAcctID   *uuid.UUID `json:"counter_account_id"`
	ToBankAccountID *uuid.UUID `json:"to_bank_account_id"`
	TxnDate         string     `json:"txn_date"`
	Amount          string     `json:"amount"`
	Reference       string     `json:"reference"`
	Description     string     `json:"description"`
	Number          *string    `json:"number"`
	NumberSeq       *int64     `json:"number_seq"`
	Status          string     `json:"status"`
	JournalEntryID  *uuid.UUID `json:"journal_entry_id"`
	BatchID         *uuid.UUID `json:"batch_id"`
	Version         int32      `json:"version"`
	CreatedBy       uuid.UUID  `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	PostedBy        *uuid.UUID `json:"posted_by"`
	PostedAt        *time.Time `json:"posted_at"`
	VoidedBy        *uuid.UUID `json:"voided_by"`
	VoidedAt        *time.Time `json:"voided_at"`
	VoidReason      *string    `json:"void_reason"`
	VoidEntryID     *uuid.UUID `json:"void_entry_id"`
}

type NewBankTransaction struct {
	Kind            string     `json:"kind"`
	BankAccountID   uuid.UUID  `json:"bank_account_id"`
	CounterAcctID   *uuid.UUID `json:"counter_account_id"`
	ToBankAccountID *uuid.UUID `json:"to_bank_account_id"`
	TxnDate         string     `json:"txn_date"`
	Amount          string     `json:"amount"`
	Reference       string     `json:"reference"`
	Description     string     `json:"description"`
	BatchID         *uuid.UUID `json:"batch_id"`
}

type UpdateBankTransactionInput struct {
	Version         int32      `json:"version"`
	Kind            string     `json:"kind"`
	BankAccountID   uuid.UUID  `json:"bank_account_id"`
	CounterAcctID   *uuid.UUID `json:"counter_account_id"`
	ToBankAccountID *uuid.UUID `json:"to_bank_account_id"`
	TxnDate         string     `json:"txn_date"`
	Amount          string     `json:"amount"`
	Reference       string     `json:"reference"`
	Description     string     `json:"description"`
}

type VoidBankTransactionInput struct {
	Reason   string  `json:"reason"`
	VoidDate *string `json:"void_date"`
}

type bankTxnFilters struct {
	kind          string
	status        string
	bankAccountID *uuid.UUID
	fromDate      *time.Time
	toDate        *time.Time
	search        string
}

const bankTxnColumns = `
	id, company_id, kind, bank_account_id, counter_account_id, to_bank_account_id,
	txn_date::text, amount::text, reference, description, number, number_seq,
	status, journal_entry_id, batch_id, version, created_by, created_at, updated_at,
	posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id
`

func scanBankTxn(row pgx.Row) (BankTransaction, error) {
	var t BankTransaction
	err := row.Scan(
		&t.ID, &t.CompanyID, &t.Kind, &t.BankAccountID, &t.CounterAcctID, &t.ToBankAccountID,
		&t.TxnDate, &t.Amount, &t.Reference, &t.Description, &t.Number, &t.NumberSeq,
		&t.Status, &t.JournalEntryID, &t.BatchID, &t.Version, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
		&t.PostedBy, &t.PostedAt, &t.VoidedBy, &t.VoidedAt, &t.VoidReason, &t.VoidEntryID,
	)
	return t, err
}

// HasDraftTransactions reports whether a bank account is referenced by any draft bank transaction.
func HasDraftTransactions(ctx context.Context, tx pgx.Tx, companyID, bankAccountID uuid.UUID) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM banking.bank_transactions
			WHERE company_id = $1 AND status = 'draft'
			  AND (bank_account_id = $2 OR to_bank_account_id = $2)
		)`,
		companyID, bankAccountID,
	).Scan(&exists)
	return exists, err
}

func (s *Service) ListBankTransactions(ctx context.Context, identity auth.Identity, filters bankTxnFilters, page, size int32) (Page[BankTransaction], error) {
	result := Page[BankTransaction]{Items: []BankTransaction{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		conditions := []string{"company_id = $1"}
		args := []any{identity.CompanyID}
		if filters.kind != "" {
			args = append(args, filters.kind)
			conditions = append(conditions, fmt.Sprintf("kind = $%d", len(args)))
		}
		if filters.status != "" {
			args = append(args, filters.status)
			conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
		}
		if filters.bankAccountID != nil {
			args = append(args, *filters.bankAccountID)
			n := len(args)
			conditions = append(conditions, fmt.Sprintf("(bank_account_id = $%d OR to_bank_account_id = $%d)", n, n))
		}
		if filters.fromDate != nil {
			args = append(args, pgtype.Date{Time: *filters.fromDate, Valid: true})
			conditions = append(conditions, fmt.Sprintf("txn_date >= $%d", len(args)))
		}
		if filters.toDate != nil {
			args = append(args, pgtype.Date{Time: *filters.toDate, Valid: true})
			conditions = append(conditions, fmt.Sprintf("txn_date <= $%d", len(args)))
		}
		if filters.search != "" {
			args = append(args, "%"+escapeLike(filters.search)+"%")
			n := len(args)
			conditions = append(conditions, fmt.Sprintf("(COALESCE(number, '') ILIKE $%d ESCAPE '\\' OR reference ILIKE $%d ESCAPE '\\' OR description ILIKE $%d ESCAPE '\\')", n, n, n))
		}
		args = append(args, size, int64(page-1)*int64(size))
		query := fmt.Sprintf(
			`SELECT %s FROM banking.bank_transactions WHERE %s ORDER BY txn_date DESC, id DESC LIMIT $%d OFFSET $%d`,
			bankTxnColumns, strings.Join(conditions, " AND "), len(args)-1, len(args),
		)
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, err := scanBankTxn(rows)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, t)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Service) GetBankTransaction(ctx context.Context, identity auth.Identity, id uuid.UUID) (BankTransaction, error) {
	var result BankTransaction
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		var err error
		result, err = getBankTxn(ctx, tx, identity.CompanyID, id)
		return err
	})
	return result, err
}

func (s *Service) CreateBankTransaction(ctx context.Context, identity auth.Identity, input NewBankTransaction) (BankTransaction, error) {
	prep, err := validateBankTxnFields(input.Kind, input.BankAccountID, input.CounterAcctID, input.ToBankAccountID, input.TxnDate, input.Amount, input.Reference, input.Description)
	if err != nil {
		return BankTransaction{}, err
	}
	var result BankTransaction
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		if _, _, err := s.validateBankTxnAccounts(ctx, tx, identity.CompanyID, prep.kind, prep.bankAccountID, prep.counterAcctID, prep.toBankAccountID, false); err != nil {
			return err
		}
		if input.BatchID != nil {
			if err := ensureOpenBatch(ctx, tx, identity.CompanyID, *input.BatchID); err != nil {
				return err
			}
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO banking.bank_transactions (
				company_id, kind, bank_account_id, counter_account_id, to_bank_account_id,
				txn_date, amount, reference, description, batch_id, created_by
			) VALUES ($1, $2, $3, $4, $5, $6, $7::numeric, $8, $9, $10, $11)
			RETURNING `+bankTxnColumns,
			identity.CompanyID, prep.kind, prep.bankAccountID, prep.counterAcctID, prep.toBankAccountID,
			pgtype.Date{Time: prep.txnDate, Valid: true}, prep.amount, prep.reference, prep.description, input.BatchID, identity.UserID,
		)
		var err error
		result, err = scanBankTxn(row)
		if err != nil {
			return err
		}
		return recordBankTxnAudit(ctx, tx, identity.CompanyID, identity.UserID, role, result.ID, "bank_transaction_created", nil, bankTxnSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateBankTransaction(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateBankTransactionInput) (BankTransaction, error) {
	if input.Version < 1 {
		return BankTransaction{}, fieldProblem("validation_failed", "Provide the current version", "version")
	}
	prep, err := validateBankTxnFields(input.Kind, input.BankAccountID, input.CounterAcctID, input.ToBankAccountID, input.TxnDate, input.Amount, input.Reference, input.Description)
	if err != nil {
		return BankTransaction{}, err
	}
	var result BankTransaction
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		before, err := getBankTxnForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.Status != "draft" {
			return errBankTxnNotDraft
		}
		if before.Version != input.Version {
			return errBankTxnVersion
		}
		if _, _, err := s.validateBankTxnAccounts(ctx, tx, identity.CompanyID, prep.kind, prep.bankAccountID, prep.counterAcctID, prep.toBankAccountID, false); err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			UPDATE banking.bank_transactions
			SET kind = $3, bank_account_id = $4, counter_account_id = $5, to_bank_account_id = $6,
				txn_date = $7, amount = $8::numeric, reference = $9, description = $10,
				version = version + 1, updated_at = now()
			WHERE company_id = $1 AND id = $2
			RETURNING `+bankTxnColumns,
			identity.CompanyID, id, prep.kind, prep.bankAccountID, prep.counterAcctID, prep.toBankAccountID,
			pgtype.Date{Time: prep.txnDate, Valid: true}, prep.amount, prep.reference, prep.description,
		)
		result, err = scanBankTxn(row)
		if err != nil {
			return err
		}
		return recordBankTxnAudit(ctx, tx, identity.CompanyID, identity.UserID, role, result.ID, "bank_transaction_updated", bankTxnSnapshot(before), bankTxnSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeleteBankTransaction(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		before, err := getBankTxnForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.Status != "draft" {
			return errBankTxnNotDraft
		}
		if _, err := tx.Exec(ctx, `DELETE FROM banking.bank_transactions WHERE company_id = $1 AND id = $2`, identity.CompanyID, id); err != nil {
			return err
		}
		return recordBankTxnAudit(ctx, tx, identity.CompanyID, identity.UserID, role, before.ID, "bank_transaction_deleted", bankTxnSnapshot(before), nil)
	}, company.Admin, company.Finance)
}

func (s *Service) PostBankTransaction(ctx context.Context, identity auth.Identity, id uuid.UUID) (BankTransaction, error) {
	var result BankTransaction
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		snap, err := getBankTxn(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if snap.Status != "draft" {
			return errBankTxnNotDraft
		}
		if settings.Mode == company.PostingBatch || snap.BatchID != nil {
			return errBatchRequired
		}
		result, _, err = s.postBankTransactionInTx(ctx, tx, identity.CompanyID, identity.UserID, role, id, nil)
		return err
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) postBankTransactionInTx(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, batchID *uuid.UUID) (BankTransaction, accounting.JournalEntryDetail, error) {
	snap, err := getBankTxn(ctx, tx, companyID, id)
	if err != nil {
		return BankTransaction{}, accounting.JournalEntryDetail{}, err
	}
	// Lock bank accounts ordered by ID first, then lock the transaction row.
	srcBank, dstBank, err := s.validateBankTxnAccounts(ctx, tx, companyID, snap.Kind, snap.BankAccountID, snap.CounterAcctID, snap.ToBankAccountID, true)
	if err != nil {
		return BankTransaction{}, accounting.JournalEntryDetail{}, err
	}
	before, err := getBankTxnForUpdate(ctx, tx, companyID, id)
	if err != nil {
		return BankTransaction{}, accounting.JournalEntryDetail{}, err
	}
	if before.Status != "draft" {
		return BankTransaction{}, accounting.JournalEntryDetail{}, errBankTxnNotDraft
	}
	seqKey, prefix := bankTxnNumberSpec(before.Kind)
	seq, err := s.accounting.NextNumber(ctx, tx, companyID, seqKey)
	if err != nil {
		return BankTransaction{}, accounting.JournalEntryDetail{}, err
	}
	number := fmt.Sprintf("%s-%06d", prefix, seq)

	jLines := buildBankTxnJournalLines(before, srcBank.AccountID, dstBank.AccountID, number)
	desc := strings.TrimSpace(before.Description)
	if desc == "" {
		desc = fmt.Sprintf("Bank %s %s", before.Kind, number)
	}
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	je, err := (accounting.Poster{}).Post(audit.WithActor(ctx, actor), tx, accounting.NewEntry{
		CompanyID:  companyID,
		SourceType: "bank_transaction",
		SourceID:   &before.ID,
		BatchID:    batchID,
		NewJournalDraft: accounting.NewJournalDraft{
			EntryDate:   before.TxnDate,
			Description: desc,
			Lines:       jLines,
		},
	})
	if err != nil {
		return BankTransaction{}, accounting.JournalEntryDetail{}, mapAccountingError(err)
	}
	row := tx.QueryRow(ctx, `
		UPDATE banking.bank_transactions
		SET status = 'posted', number = $3, number_seq = $4, journal_entry_id = $5,
			posted_by = $6, posted_at = now(), updated_at = now()
		WHERE company_id = $1 AND id = $2
		RETURNING `+bankTxnColumns,
		companyID, id, number, seq, je.ID, userID,
	)
	after, err := scanBankTxn(row)
	if err != nil {
		return BankTransaction{}, accounting.JournalEntryDetail{}, err
	}
	if err := recordBankTxnAudit(ctx, tx, companyID, userID, role, after.ID, "bank_transaction_posted", bankTxnSnapshot(before), bankTxnSnapshot(after)); err != nil {
		return BankTransaction{}, accounting.JournalEntryDetail{}, err
	}
	return after, je, nil
}

func (s *Service) VoidBankTransaction(ctx context.Context, identity auth.Identity, id uuid.UUID, input VoidBankTransactionInput) (BankTransaction, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return BankTransaction{}, fieldProblem("validation_failed", "Provide a valid void reason", "reason")
	}
	voidDate := time.Now().UTC().Format(time.DateOnly)
	if input.VoidDate != nil && strings.TrimSpace(*input.VoidDate) != "" {
		voidDate = strings.TrimSpace(*input.VoidDate)
		if _, err := time.Parse(time.DateOnly, voidDate); err != nil {
			return BankTransaction{}, fieldProblem("validation_failed", "void_date must be a valid YYYY-MM-DD date", "void_date")
		}
	}
	var result BankTransaction
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		snap, err := getBankTxn(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if err := lockBankAccountsByID(ctx, tx, identity.CompanyID, snap.BankAccountID, snap.ToBankAccountID); err != nil {
			return err
		}
		before, err := getBankTxnForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.Status != "posted" || before.JournalEntryID == nil {
			return problem("conflict", "Only posted bank transactions can be voided")
		}
		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		revEntry, err := (accounting.Poster{}).ReverseDocument(audit.WithActor(ctx, actor), tx, identity.CompanyID, *before.JournalEntryID, voidDate, reason)
		if err != nil {
			return mapAccountingError(err)
		}
		row := tx.QueryRow(ctx, `
			UPDATE banking.bank_transactions
			SET status = 'void', voided_by = $3, voided_at = now(),
				void_reason = $4, void_entry_id = $5, updated_at = now()
			WHERE company_id = $1 AND id = $2
			RETURNING `+bankTxnColumns,
			identity.CompanyID, id, identity.UserID, reason, revEntry.ID,
		)
		result, err = scanBankTxn(row)
		if err != nil {
			return err
		}
		return recordBankTxnAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, result.ID, "bank_transaction_voided", bankTxnSnapshot(before), bankTxnSnapshot(result))
	})
	return result, err
}

type preparedBankTxn struct {
	kind            string
	bankAccountID   uuid.UUID
	counterAcctID   *uuid.UUID
	toBankAccountID *uuid.UUID
	txnDate         time.Time
	amount          string
	reference       string
	description     string
}

func validateBankTxnFields(kind string, bankID uuid.UUID, counterID, toBankID *uuid.UUID, dateStr, amountStr, ref, desc string) (preparedBankTxn, error) {
	if kind != "deposit" && kind != "withdrawal" && kind != "transfer" {
		return preparedBankTxn{}, fieldProblem("validation_failed", "Kind must be deposit, withdrawal, or transfer", "kind")
	}
	if bankID == uuid.Nil {
		return preparedBankTxn{}, fieldProblem("validation_failed", "Select a bank account", "bank_account_id")
	}
	switch kind {
	case "deposit", "withdrawal":
		if counterID == nil || *counterID == uuid.Nil {
			return preparedBankTxn{}, fieldProblem("validation_failed", "Select a counter account", "counter_account_id")
		}
		if toBankID != nil {
			return preparedBankTxn{}, fieldProblem("validation_failed", "Destination bank account must be empty for deposits and withdrawals", "to_bank_account_id")
		}
	case "transfer":
		if toBankID == nil || *toBankID == uuid.Nil {
			return preparedBankTxn{}, fieldProblem("validation_failed", "Select a destination bank account", "to_bank_account_id")
		}
		if *toBankID == bankID {
			return preparedBankTxn{}, fieldProblem("validation_failed", "Destination bank account must differ from source bank account", "to_bank_account_id")
		}
		if counterID != nil {
			return preparedBankTxn{}, fieldProblem("validation_failed", "Counter account must be empty for transfers", "counter_account_id")
		}
	}
	txnDate, err := time.Parse(time.DateOnly, strings.TrimSpace(dateStr))
	if err != nil {
		return preparedBankTxn{}, fieldProblem("validation_failed", "Provide a valid YYYY-MM-DD transaction date", "txn_date")
	}
	amount, err := normalizePositiveMoney(amountStr)
	if err != nil {
		return preparedBankTxn{}, err
	}
	ref = strings.TrimSpace(ref)
	if utf8.RuneCountInString(ref) > 120 || strings.ContainsRune(ref, 0) {
		return preparedBankTxn{}, fieldProblem("validation_failed", "Reference must be at most 120 characters", "reference")
	}
	desc = strings.TrimSpace(desc)
	if utf8.RuneCountInString(desc) > 500 || strings.ContainsRune(desc, 0) {
		return preparedBankTxn{}, fieldProblem("validation_failed", "Description must be at most 500 characters", "description")
	}
	return preparedBankTxn{
		kind: kind, bankAccountID: bankID, counterAcctID: counterID, toBankAccountID: toBankID,
		txnDate: txnDate, amount: amount, reference: ref, description: desc,
	}, nil
}

func normalizePositiveMoney(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !moneyPattern.MatchString(trimmed) {
		return "", fieldProblem("validation_failed", "Amount must be a positive decimal with up to 2 decimal places", "amount")
	}
	rat, ok := new(big.Rat).SetString(trimmed)
	if !ok || rat.Sign() <= 0 {
		return "", fieldProblem("validation_failed", "Amount must be greater than zero", "amount")
	}
	return rat.FloatString(2), nil
}

func lockBankAccountsByID(ctx context.Context, tx pgx.Tx, companyID, bankID uuid.UUID, toBankID *uuid.UUID) error {
	ids := []uuid.UUID{bankID}
	if toBankID != nil && *toBankID != uuid.Nil && *toBankID != bankID {
		ids = append(ids, *toBankID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	for _, id := range ids {
		if _, err := getBankAccountForUpdate(ctx, tx, companyID, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) validateBankTxnAccounts(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, kind string, bankID uuid.UUID, counterID, toBankID *uuid.UUID, lock bool) (BankAccount, BankAccount, error) {
	var srcBank, dstBank BankAccount
	ids := []uuid.UUID{bankID}
	if kind == "transfer" && toBankID != nil {
		ids = append(ids, *toBankID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })

	loaded := make(map[uuid.UUID]BankAccount, len(ids))
	for _, id := range ids {
		var b BankAccount
		var err error
		if lock {
			b, err = getBankAccountForUpdate(ctx, tx, companyID, id)
		} else {
			b, err = getBankAccount(ctx, tx, companyID, id)
		}
		if err != nil {
			field := "bank_account_id"
			if kind == "transfer" && toBankID != nil && id == *toBankID {
				field = "to_bank_account_id"
			}
			if errors.Is(err, errBankAccountNotFound) {
				return BankAccount{}, BankAccount{}, fieldProblem("validation_failed", "Bank account must exist in the selected company", field)
			}
			return BankAccount{}, BankAccount{}, err
		}
		if !b.IsActive {
			field := "bank_account_id"
			if kind == "transfer" && toBankID != nil && id == *toBankID {
				field = "to_bank_account_id"
			}
			return BankAccount{}, BankAccount{}, fieldProblem("conflict", "Bank account must be active", field)
		}
		loaded[id] = b
	}
	srcBank = loaded[bankID]
	if kind == "transfer" && toBankID != nil {
		dstBank = loaded[*toBankID]
		return srcBank, dstBank, nil
	}
	if counterID == nil {
		return BankAccount{}, BankAccount{}, fieldProblem("validation_failed", "Select a counter account", "counter_account_id")
	}
	acct, err := s.accounting.GetAccountInTx(ctx, tx, companyID, *counterID)
	if err != nil {
		var acctErr accounting.Error
		if errors.As(err, &acctErr) && acctErr.Code == "not_found" {
			return BankAccount{}, BankAccount{}, fieldProblem("validation_failed", "Counter account must exist in the selected company", "counter_account_id")
		}
		return BankAccount{}, BankAccount{}, err
	}
	if !acct.IsActive || !acct.IsPostable {
		return BankAccount{}, BankAccount{}, fieldProblem("validation_failed", "Counter account must be active and postable", "counter_account_id")
	}
	control, err := s.accounting.IsControlAccountInTx(ctx, tx, companyID, *counterID)
	if err != nil {
		return BankAccount{}, BankAccount{}, err
	}
	if control {
		return BankAccount{}, BankAccount{}, fieldProblem("validation_failed", "Control accounts cannot be used as counter accounts; use receipts or payments", "counter_account_id")
	}
	linked, err := IsAccountLinked(ctx, tx, companyID, *counterID)
	if err != nil {
		return BankAccount{}, BankAccount{}, err
	}
	if linked {
		return BankAccount{}, BankAccount{}, fieldProblem("validation_failed", "Bank-linked accounts cannot be used as counter accounts; use a transfer", "counter_account_id")
	}
	return srcBank, BankAccount{}, nil
}

func bankTxnNumberSpec(kind string) (string, string) {
	switch kind {
	case "deposit":
		return "bank_deposit", "DEP"
	case "withdrawal":
		return "bank_withdrawal", "WDL"
	default:
		return "bank_transfer", "TRF"
	}
}

func buildBankTxnJournalLines(txn BankTransaction, srcLedgerID, dstLedgerID uuid.UUID, memo string) []accounting.NewJournalLine {
	amt := txn.Amount
	if txn.Reference != "" {
		memo = memo + " (" + txn.Reference + ")"
	}
	switch txn.Kind {
	case "deposit":
		return []accounting.NewJournalLine{
			{AccountID: srcLedgerID, Debit: &amt, Memo: memo},
			{AccountID: *txn.CounterAcctID, Credit: &amt, Memo: memo},
		}
	case "withdrawal":
		return []accounting.NewJournalLine{
			{AccountID: *txn.CounterAcctID, Debit: &amt, Memo: memo},
			{AccountID: srcLedgerID, Credit: &amt, Memo: memo},
		}
	default:
		return []accounting.NewJournalLine{
			{AccountID: dstLedgerID, Debit: &amt, Memo: memo},
			{AccountID: srcLedgerID, Credit: &amt, Memo: memo},
		}
	}
}

func getBankTxn(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (BankTransaction, error) {
	row := tx.QueryRow(ctx, `SELECT `+bankTxnColumns+` FROM banking.bank_transactions WHERE company_id = $1 AND id = $2`, companyID, id)
	t, err := scanBankTxn(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BankTransaction{}, errBankTxnNotFound
	}
	return t, err
}

func getBankTxnForUpdate(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (BankTransaction, error) {
	row := tx.QueryRow(ctx, `SELECT `+bankTxnColumns+` FROM banking.bank_transactions WHERE company_id = $1 AND id = $2 FOR UPDATE`, companyID, id)
	t, err := scanBankTxn(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BankTransaction{}, errBankTxnNotFound
	}
	return t, err
}

func ensureOpenBatch(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID) error {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM accounting.journal_batches WHERE company_id = $1 AND id = $2 FOR SHARE`, companyID, batchID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return fieldProblem("validation_failed", "Batch must exist in the selected company", "batch_id")
	}
	if err != nil {
		return err
	}
	if status != "open" {
		return fieldProblem("conflict", "Only open batches can accept draft bank transactions", "batch_id")
	}
	return nil
}

func mapAccountingError(err error) error {
	var issue accounting.Error
	if errors.As(err, &issue) {
		mapped := Error{Code: issue.Code, Message: issue.Message, Field: issue.Field}
		if details := accounting.ErrorDetails(err); len(details) > 0 {
			return detailedError{issue: mapped, details: details}
		}
		return mapped
	}
	return err
}

func bankTxnSnapshot(t BankTransaction) audit.Snapshot {
	return audit.Snapshot{
		"id": t.ID, "company_id": t.CompanyID, "kind": t.Kind,
		"bank_account_id": t.BankAccountID, "counter_account_id": t.CounterAcctID,
		"to_bank_account_id": t.ToBankAccountID, "txn_date": t.TxnDate, "amount": t.Amount,
		"reference": t.Reference, "description": t.Description,
		"number": t.Number, "number_seq": t.NumberSeq, "status": t.Status,
		"journal_entry_id": t.JournalEntryID, "batch_id": t.BatchID, "version": t.Version,
		"void_reason": t.VoidReason, "void_entry_id": t.VoidEntryID,
	}
}

func recordBankTxnAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, action string, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, Action: action, EntityType: "bank_transaction", EntityID: id, Before: before, After: after,
	})
}
