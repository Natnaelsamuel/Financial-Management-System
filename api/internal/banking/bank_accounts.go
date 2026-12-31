package banking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func (e Error) Error() string { return e.Message }

func problem(code, message string) Error { return Error{Code: code, Message: message} }

func fieldProblem(code, message, field string) Error {
	return Error{Code: code, Message: message, Field: field}
}

type detailedError struct {
	issue   Error
	details []map[string]any
}

func (e detailedError) Error() string { return e.issue.Message }
func (e detailedError) Unwrap() error { return e.issue }

var (
	errBankAccountNotFound = problem("not_found", "Bank account not found")
	errBankAccountVersion  = fieldProblem("version_conflict", "Bank account has changed. Reload it before saving", "version")
)

type CompanyTransactions interface {
	WithAdminTx(context.Context, auth.Identity, func(pgx.Tx) error) error
	WithMemberWriteTx(context.Context, auth.Identity, func(pgx.Tx, string) error, ...string) error
}

// DraftTransactionChecker reports whether a bank account has any draft bank transactions.
type DraftTransactionChecker func(ctx context.Context, tx pgx.Tx, companyID, bankAccountID uuid.UUID) (bool, error)

// ServiceOption configures optional dependencies for the banking service.
type ServiceOption func(*Service)

// WithDraftTransactionChecker configures how deactivation checks for draft bank transactions.
func WithDraftTransactionChecker(checker DraftTransactionChecker) ServiceOption {
	return func(s *Service) { s.hasDraftTxns = checker }
}

type Service struct {
	db           *db.Pool
	companies    CompanyTransactions
	accounting   *accounting.Service
	hasDraftTxns DraftTransactionChecker
}

func NewService(pool *db.Pool, companies CompanyTransactions, acct *accounting.Service, opts ...ServiceOption) *Service {
	s := &Service{
		db:           pool,
		companies:    companies,
		accounting:   acct,
		hasDraftTxns: HasDraftTransactions,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

// IsAccountLinked implements accounting.LinkedAccountChecker.
func IsAccountLinked(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM banking.bank_accounts WHERE company_id = $1 AND account_id = $2)`,
		companyID, accountID,
	).Scan(&exists)
	return exists, err
}

type Page[T any] struct {
	Items    []T   `json:"items"`
	Page     int32 `json:"page"`
	PageSize int32 `json:"page_size"`
}

type OptionalUUID struct {
	Set   bool
	Value *uuid.UUID
}

func (o *OptionalUUID) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var id uuid.UUID
	if err := json.Unmarshal(data, &id); err != nil {
		return err
	}
	o.Value = &id
	return nil
}

type BankAccount struct {
	ID                       uuid.UUID         `json:"id"`
	CompanyID                uuid.UUID         `json:"company_id"`
	Name                     string            `json:"name"`
	Kind                     string            `json:"kind"`
	AccountID                uuid.UUID         `json:"account_id"`
	BankName                 string            `json:"bank_name"`
	AccountNumber            string            `json:"account_number"`
	DefaultFeeAccountID      *uuid.UUID        `json:"default_fee_account_id"`
	DefaultInterestAccountID *uuid.UUID        `json:"default_interest_account_id"`
	ReconcileStartDate       *string           `json:"reconcile_start_date"`
	ReconcileStartBalance    *string           `json:"reconcile_start_balance"`
	ReconcileActivatedBy     *uuid.UUID        `json:"reconcile_activated_by"`
	ReconcileActivatedAt     *time.Time        `json:"reconcile_activated_at"`
	ImportProfile            *StatementMapping `json:"import_profile"`
	IsActive                 bool              `json:"is_active"`
	Notes                    string            `json:"notes"`
	Version                  int32             `json:"version"`
	CreatedBy                uuid.UUID         `json:"created_by"`
	CreatedAt                time.Time         `json:"created_at"`
	UpdatedAt                time.Time         `json:"updated_at"`
}

type NewBankAccount struct {
	Name                     string     `json:"name"`
	Kind                     string     `json:"kind"`
	AccountID                uuid.UUID  `json:"account_id"`
	BankName                 string     `json:"bank_name"`
	AccountNumber            string     `json:"account_number"`
	DefaultFeeAccountID      *uuid.UUID `json:"default_fee_account_id"`
	DefaultInterestAccountID *uuid.UUID `json:"default_interest_account_id"`
	Notes                    string     `json:"notes"`
}

type UpdateBankAccountInput struct {
	Version                  int32        `json:"version"`
	Name                     *string      `json:"name"`
	BankName                 *string      `json:"bank_name"`
	AccountNumber            *string      `json:"account_number"`
	DefaultFeeAccountID      OptionalUUID `json:"default_fee_account_id"`
	DefaultInterestAccountID OptionalUUID `json:"default_interest_account_id"`
	Notes                    *string      `json:"notes"`
}

type BankAccountBalance struct {
	BankAccountID uuid.UUID `json:"bank_account_id"`
	AsOf          string    `json:"as_of"`
	Balance       string    `json:"balance"`
}

const bankAccountColumns = `
	id, company_id, name, kind, account_id, bank_name, account_number,
	default_fee_account_id, default_interest_account_id,
	reconcile_start_date::text, reconcile_start_balance::text, reconcile_activated_by, reconcile_activated_at,
	import_profile, is_active, notes, version, created_by, created_at, updated_at
`

func scanBankAccount(row pgx.Row) (BankAccount, error) {
	var b BankAccount
	var rawProfile []byte
	err := row.Scan(
		&b.ID, &b.CompanyID, &b.Name, &b.Kind, &b.AccountID, &b.BankName, &b.AccountNumber,
		&b.DefaultFeeAccountID, &b.DefaultInterestAccountID,
		&b.ReconcileStartDate, &b.ReconcileStartBalance, &b.ReconcileActivatedBy, &b.ReconcileActivatedAt,
		&rawProfile, &b.IsActive, &b.Notes, &b.Version, &b.CreatedBy, &b.CreatedAt, &b.UpdatedAt,
	)
	if err == nil && len(rawProfile) > 0 {
		var mapping StatementMapping
		if unmarshalErr := json.Unmarshal(rawProfile, &mapping); unmarshalErr == nil {
			b.ImportProfile = &mapping
		}
	}
	return b, err
}

func (s *Service) ListBankAccounts(ctx context.Context, identity auth.Identity, kind string, isActive *bool, search string, page, size int32) (Page[BankAccount], error) {
	result := Page[BankAccount]{Items: []BankAccount{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		conditions := []string{"company_id = $1"}
		args := []any{identity.CompanyID}
		if kind != "" {
			args = append(args, kind)
			conditions = append(conditions, fmt.Sprintf("kind = $%d", len(args)))
		}
		if isActive != nil {
			args = append(args, *isActive)
			conditions = append(conditions, fmt.Sprintf("is_active = $%d", len(args)))
		}
		if search != "" {
			args = append(args, "%"+escapeLike(search)+"%")
			n := len(args)
			conditions = append(conditions, fmt.Sprintf("(name ILIKE $%d ESCAPE '\\' OR bank_name ILIKE $%d ESCAPE '\\' OR account_number ILIKE $%d ESCAPE '\\')", n, n, n))
		}
		args = append(args, size, int64(page-1)*int64(size))
		query := fmt.Sprintf(
			`SELECT %s FROM banking.bank_accounts WHERE %s ORDER BY name, id LIMIT $%d OFFSET $%d`,
			bankAccountColumns, strings.Join(conditions, " AND "), len(args)-1, len(args),
		)
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			b, err := scanBankAccount(rows)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, b)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Service) GetBankAccount(ctx context.Context, identity auth.Identity, id uuid.UUID) (BankAccount, error) {
	var result BankAccount
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		var err error
		result, err = getBankAccount(ctx, tx, identity.CompanyID, id)
		return err
	})
	return result, err
}

func (s *Service) CreateBankAccount(ctx context.Context, identity auth.Identity, input NewBankAccount) (BankAccount, error) {
	name, bankName, accountNumber, notes, err := validateBankAccountFields(input.Name, input.Kind, input.BankName, input.AccountNumber, input.Notes)
	if err != nil {
		return BankAccount{}, err
	}
	if input.AccountID == uuid.Nil {
		return BankAccount{}, fieldProblem("validation_failed", "Select a ledger account", "account_id")
	}
	var result BankAccount
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		if err := s.validateLinkedLedgerAccount(ctx, tx, identity.CompanyID, input.AccountID); err != nil {
			return err
		}
		if err := s.validateOptionalAccount(ctx, tx, identity.CompanyID, input.DefaultFeeAccountID, "expense", "default_fee_account_id", "Default fee account must be an active postable expense account"); err != nil {
			return err
		}
		if err := s.validateOptionalAccount(ctx, tx, identity.CompanyID, input.DefaultInterestAccountID, "revenue", "default_interest_account_id", "Default interest account must be an active postable revenue account"); err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO banking.bank_accounts (
				company_id, name, kind, account_id, bank_name, account_number,
				default_fee_account_id, default_interest_account_id, notes, created_by
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING `+bankAccountColumns,
			identity.CompanyID, name, input.Kind, input.AccountID, bankName, accountNumber,
			input.DefaultFeeAccountID, input.DefaultInterestAccountID, notes, identity.UserID,
		)
		var err error
		result, err = scanBankAccount(row)
		if err != nil {
			return bankAccountWriteError(err)
		}
		return recordBankAccountAudit(ctx, tx, identity.CompanyID, result.ID, "bank_account_created", nil, bankAccountSnapshot(result))
	})
	return result, err
}

func (s *Service) UpdateBankAccount(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateBankAccountInput) (BankAccount, error) {
	if input.Version < 1 {
		return BankAccount{}, fieldProblem("validation_failed", "Provide the current version", "version")
	}
	if input.Name == nil && input.BankName == nil && input.AccountNumber == nil &&
		!input.DefaultFeeAccountID.Set && !input.DefaultInterestAccountID.Set && input.Notes == nil {
		return BankAccount{}, problem("validation_failed", "Provide at least one field to update")
	}
	var result BankAccount
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		before, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.Version != input.Version {
			return errBankAccountVersion
		}
		name := before.Name
		if input.Name != nil {
			name = *input.Name
		}
		bankName := before.BankName
		if input.BankName != nil {
			bankName = *input.BankName
		}
		accountNumber := before.AccountNumber
		if input.AccountNumber != nil {
			accountNumber = *input.AccountNumber
		}
		notes := before.Notes
		if input.Notes != nil {
			notes = *input.Notes
		}
		name, bankName, accountNumber, notes, err = validateBankAccountFields(name, before.Kind, bankName, accountNumber, notes)
		if err != nil {
			return err
		}
		feeID := before.DefaultFeeAccountID
		if input.DefaultFeeAccountID.Set {
			feeID = input.DefaultFeeAccountID.Value
			if err := s.validateOptionalAccount(ctx, tx, identity.CompanyID, feeID, "expense", "default_fee_account_id", "Default fee account must be an active postable expense account"); err != nil {
				return err
			}
		}
		interestID := before.DefaultInterestAccountID
		if input.DefaultInterestAccountID.Set {
			interestID = input.DefaultInterestAccountID.Value
			if err := s.validateOptionalAccount(ctx, tx, identity.CompanyID, interestID, "revenue", "default_interest_account_id", "Default interest account must be an active postable revenue account"); err != nil {
				return err
			}
		}
		row := tx.QueryRow(ctx, `
			UPDATE banking.bank_accounts
			SET name = $3, bank_name = $4, account_number = $5,
				default_fee_account_id = $6, default_interest_account_id = $7,
				notes = $8, version = version + 1, updated_at = now()
			WHERE company_id = $1 AND id = $2
			RETURNING `+bankAccountColumns,
			identity.CompanyID, id, name, bankName, accountNumber, feeID, interestID, notes,
		)
		result, err = scanBankAccount(row)
		if err != nil {
			return bankAccountWriteError(err)
		}
		return recordBankAccountAudit(ctx, tx, identity.CompanyID, result.ID, "bank_account_updated", bankAccountSnapshot(before), bankAccountSnapshot(result))
	})
	return result, err
}

func (s *Service) SetBankAccountActive(ctx context.Context, identity auth.Identity, id uuid.UUID, active bool) (BankAccount, error) {
	var result BankAccount
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		before, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.IsActive == active {
			result = before
			return nil
		}
		if !active {
			balance, err := s.accounting.GetAccountBalanceInTx(ctx, tx, identity.CompanyID, before.AccountID, nil)
			if err != nil {
				return err
			}
			if balance != "0.00" {
				return problem("conflict", fmt.Sprintf("Bank account cannot be deactivated while its ledger balance is non-zero (%s)", balance))
			}
			hasDrafts, err := s.hasDraftTxns(ctx, tx, identity.CompanyID, before.ID)
			if err != nil {
				return err
			}
			if hasDrafts {
				return problem("conflict", "Bank account cannot be deactivated while it has draft transactions")
			}
		}
		row := tx.QueryRow(ctx, `
			UPDATE banking.bank_accounts
			SET is_active = $3, version = version + 1, updated_at = now()
			WHERE company_id = $1 AND id = $2
			RETURNING `+bankAccountColumns,
			identity.CompanyID, id, active,
		)
		result, err = scanBankAccount(row)
		if err != nil {
			return err
		}
		action := "bank_account_deactivated"
		if active {
			action = "bank_account_reactivated"
		}
		return recordBankAccountAudit(ctx, tx, identity.CompanyID, result.ID, action, bankAccountSnapshot(before), bankAccountSnapshot(result))
	})
	return result, err
}

func (s *Service) GetBankAccountBalance(ctx context.Context, identity auth.Identity, id uuid.UUID, asOf time.Time) (BankAccountBalance, error) {
	var result BankAccountBalance
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		acct, err := getBankAccount(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		balance, err := s.accounting.GetAccountBalanceInTx(ctx, tx, identity.CompanyID, acct.AccountID, &asOf)
		if err != nil {
			return err
		}
		result = BankAccountBalance{
			BankAccountID: acct.ID,
			AsOf:          asOf.Format(time.DateOnly),
			Balance:       balance,
		}
		return nil
	})
	return result, err
}

func (s *Service) validateLinkedLedgerAccount(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID) error {
	acct, err := s.accounting.GetAccountInTx(ctx, tx, companyID, accountID)
	if err != nil {
		var acctErr accounting.Error
		if errors.As(err, &acctErr) && acctErr.Code == "not_found" {
			return fieldProblem("validation_failed", "Ledger account must exist in the selected company", "account_id")
		}
		return err
	}
	if !acct.IsActive || !acct.IsPostable || acct.Type != "asset" {
		return fieldProblem("validation_failed", "Ledger account must be an active postable asset account", "account_id")
	}
	control, err := s.accounting.IsControlAccountInTx(ctx, tx, companyID, accountID)
	if err != nil {
		return err
	}
	if control {
		return fieldProblem("validation_failed", "Control accounts cannot be linked to a bank account", "account_id")
	}
	linked, err := IsAccountLinked(ctx, tx, companyID, accountID)
	if err != nil {
		return err
	}
	if linked {
		return fieldProblem("conflict", "Ledger account is already linked to another bank account", "account_id")
	}
	return nil
}

func (s *Service) validateOptionalAccount(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, accountID *uuid.UUID, expectedType, field, message string) error {
	if accountID == nil {
		return nil
	}
	acct, err := s.accounting.GetAccountInTx(ctx, tx, companyID, *accountID)
	if err != nil {
		var acctErr accounting.Error
		if errors.As(err, &acctErr) && acctErr.Code == "not_found" {
			return fieldProblem("validation_failed", message, field)
		}
		return err
	}
	if !acct.IsActive || !acct.IsPostable || acct.Type != expectedType {
		return fieldProblem("validation_failed", message, field)
	}
	return nil
}

func validateBankAccountFields(name, kind, bankName, accountNumber, notes string) (string, string, string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 120 || strings.ContainsRune(name, 0) {
		return "", "", "", "", fieldProblem("validation_failed", "Provide a bank account name (1 to 120 characters)", "name")
	}
	if kind != "bank" && kind != "cash" {
		return "", "", "", "", fieldProblem("validation_failed", "Kind must be bank or cash", "kind")
	}
	bankName = strings.TrimSpace(bankName)
	if utf8.RuneCountInString(bankName) > 120 || strings.ContainsRune(bankName, 0) {
		return "", "", "", "", fieldProblem("validation_failed", "Bank name must be at most 120 characters", "bank_name")
	}
	accountNumber = strings.TrimSpace(accountNumber)
	if utf8.RuneCountInString(accountNumber) > 80 || strings.ContainsRune(accountNumber, 0) {
		return "", "", "", "", fieldProblem("validation_failed", "Account number must be at most 80 characters", "account_number")
	}
	notes = strings.TrimSpace(notes)
	if utf8.RuneCountInString(notes) > 2000 || strings.ContainsRune(notes, 0) {
		return "", "", "", "", fieldProblem("validation_failed", "Notes must be at most 2000 characters", "notes")
	}
	return name, bankName, accountNumber, notes, nil
}

func getBankAccount(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (BankAccount, error) {
	row := tx.QueryRow(ctx, `SELECT `+bankAccountColumns+` FROM banking.bank_accounts WHERE company_id = $1 AND id = $2`, companyID, id)
	b, err := scanBankAccount(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BankAccount{}, errBankAccountNotFound
	}
	return b, err
}

func getBankAccountForUpdate(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (BankAccount, error) {
	row := tx.QueryRow(ctx, `SELECT `+bankAccountColumns+` FROM banking.bank_accounts WHERE company_id = $1 AND id = $2 FOR UPDATE`, companyID, id)
	b, err := scanBankAccount(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BankAccount{}, errBankAccountNotFound
	}
	return b, err
}

func bankAccountWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "bank_accounts_company_id_account_id_key":
			return fieldProblem("conflict", "Ledger account is already linked to another bank account", "account_id")
		case "bank_accounts_company_id_name_key":
			return fieldProblem("conflict", "A bank account already uses this name", "name")
		}
	}
	return err
}

func bankAccountSnapshot(b BankAccount) audit.Snapshot {
	return audit.Snapshot{
		"id": b.ID, "company_id": b.CompanyID, "name": b.Name, "kind": b.Kind, "account_id": b.AccountID,
		"bank_name": b.BankName, "account_number": b.AccountNumber,
		"default_fee_account_id": b.DefaultFeeAccountID, "default_interest_account_id": b.DefaultInterestAccountID,
		"is_active": b.IsActive, "notes": b.Notes, "version": b.Version,
	}
}

func recordBankAccountAudit(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID, action string, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.Role = company.Admin
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, Action: action, EntityType: "bank_account", EntityID: id, Before: before, After: after,
	})
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
