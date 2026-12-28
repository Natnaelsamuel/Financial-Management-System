package accounting

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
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

func (err detailedError) Error() string { return err.issue.Message }
func (err detailedError) Unwrap() error { return err.issue }

var errAccountNotFound = problem("not_found", "Account not found")

type CompanyTransactions interface {
	WithAdminTx(context.Context, auth.Identity, func(pgx.Tx) error) error
	WithMemberWriteTx(context.Context, auth.Identity, func(pgx.Tx, string) error, ...string) error
}

// TaxRateUsageChecker reports whether a tax rate has been used on a posted document.
type TaxRateUsageChecker func(ctx context.Context, tx pgx.Tx, companyID, taxRateID uuid.UUID) (bool, error)

// LinkedAccountChecker reports whether a ledger account is linked to a bank or cash account.
type LinkedAccountChecker func(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID) (bool, error)

// ClearedLineChecker reports reconciliation numbers for any actively cleared bank line on a journal entry.
type ClearedLineChecker func(ctx context.Context, tx pgx.Tx, companyID, entryID uuid.UUID) ([]string, error)

// BankPostingGuard checks whether posting to a ledger account on entryDate is permitted.
type BankPostingGuard func(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID, entryDate string) error

var (
	globalBankPostingGuard   atomic.Pointer[BankPostingGuard]
	globalClearedLineChecker atomic.Pointer[ClearedLineChecker]
)

// ErrorDetails returns structured error details attached to an accounting error, if any.
func ErrorDetails(err error) []map[string]any {
	var detailed detailedError
	if errors.As(err, &detailed) {
		return detailed.details
	}
	return nil
}

// ServiceOption configures optional dependencies for the accounting service.
type ServiceOption func(*Service)

// WithTaxRateUsageChecker configures how the service checks whether a tax rate is used on posted documents.
func WithTaxRateUsageChecker(checker TaxRateUsageChecker) ServiceOption {
	return func(s *Service) { s.taxRateUsed = checker }
}

// WithLinkedAccountChecker configures how the service checks whether a ledger account is linked to a bank account.
func WithLinkedAccountChecker(checker LinkedAccountChecker) ServiceOption {
	return func(s *Service) { s.linkedAccount = checker }
}

// WithClearedLineChecker configures how the service checks whether a journal entry has actively cleared bank lines.
func WithClearedLineChecker(checker ClearedLineChecker) ServiceOption {
	return func(s *Service) {
		if checker == nil {
			s.clearedLines = defaultClearedLineChecker
			globalClearedLineChecker.Store(nil)
			return
		}
		s.clearedLines = checker
		c := checker
		globalClearedLineChecker.Store(&c)
	}
}

func checkClearedBankLines(ctx context.Context, tx pgx.Tx, companyID, entryID uuid.UUID) error {
	cp := globalClearedLineChecker.Load()
	if cp == nil || *cp == nil {
		return nil
	}
	refs, err := (*cp)(ctx, tx, companyID, entryID)
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return nil
	}
	return detailedError{
		issue:   problem("has_cleared_bank_lines", "Cannot reverse or void a journal entry with actively cleared bank lines"),
		details: []map[string]any{{"reconciliation_numbers": refs}},
	}
}

// WithBankPostingGuard registers a guard called by Poster for each line's account and entry date.
func WithBankPostingGuard(guard BankPostingGuard) ServiceOption {
	return func(s *Service) {
		if guard == nil {
			globalBankPostingGuard.Store(nil)
			return
		}
		g := guard
		globalBankPostingGuard.Store(&g)
	}
}

func checkBankPostingGuard(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, entryDate string, accountIDs []uuid.UUID) ([]Error, error) {
	gp := globalBankPostingGuard.Load()
	if gp == nil || *gp == nil {
		return nil, nil
	}
	guard := *gp
	seen := make(map[uuid.UUID]struct{}, len(accountIDs))
	var issues []Error
	for _, id := range accountIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if err := guard(ctx, tx, companyID, id, entryDate); err != nil {
			var issue Error
			if errors.As(err, &issue) {
				issues = append(issues, issue)
				continue
			}
			return nil, err
		}
	}
	return issues, nil
}

type Service struct {
	db             *db.Pool
	companies      CompanyTransactions
	taxRateUsed    TaxRateUsageChecker
	linkedAccount  LinkedAccountChecker
	clearedLines   ClearedLineChecker
	batchProviders map[string]BatchItemProvider
}

func defaultClearedLineChecker(context.Context, pgx.Tx, uuid.UUID, uuid.UUID) ([]string, error) {
	return nil, nil
}

func NewService(pool *db.Pool, companies CompanyTransactions, opts ...ServiceOption) *Service {
	s := &Service{
		db:             pool,
		companies:      companies,
		clearedLines:   defaultClearedLineChecker,
		batchProviders: map[string]BatchItemProvider{"journal_entry": &journalEntryBatchProvider{}},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

// NextNumber allocates the next sequential number for key in the caller's company-scoped transaction.
func (s *Service) NextNumber(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, key string) (int64, error) {
	return accountingsql.New(tx).TakeNumber(ctx, accountingsql.TakeNumberParams{CompanyID: companyID, Key: key})
}

func (s *Service) Get(ctx context.Context, identity auth.Identity, id uuid.UUID) (Account, error) {
	var account Account
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		var err error
		account, err = getAccount(ctx, accountingsql.New(tx), identity.CompanyID, id)
		return err
	})
	return account, err
}

func (s *Service) List(ctx context.Context, identity auth.Identity, page, size int32) (Page[Account], error) {
	result := Page[Account]{Items: []Account{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := accountingsql.New(tx).ListAccounts(ctx, accountingsql.ListAccountsParams{
			CompanyID: identity.CompanyID, PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, accountFrom(row))
		}
		return nil
	})
	return result, err
}

func (s *Service) Tree(ctx context.Context, identity auth.Identity, page, size int32) (Page[*AccountNode], error) {
	result := Page[*AccountNode]{Items: []*AccountNode{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := accountingsql.New(tx).ListAccountTree(ctx, accountingsql.ListAccountTreeParams{
			CompanyID: identity.CompanyID, PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		nodes := make(map[uuid.UUID]*AccountNode, len(rows))
		for _, row := range rows {
			nodes[row.ID] = &AccountNode{Account: accountFrom(row), Children: []*AccountNode{}}
		}
		for _, row := range rows {
			node := nodes[row.ID]
			if node.ParentID == nil {
				result.Items = append(result.Items, node)
				continue
			}
			parent := nodes[*node.ParentID]
			parent.Children = append(parent.Children, node)
		}
		return nil
	})
	return result, err
}

func (s *Service) Create(ctx context.Context, identity auth.Identity, input NewAccount) (Account, error) {
	account := Account{
		CompanyID: identity.CompanyID, Code: input.Code, Name: strings.TrimSpace(input.Name), Type: input.Type,
		Subtype: input.Subtype, ParentID: input.ParentID, IsPostable: input.IsPostable == nil || *input.IsPostable,
	}
	if err := validate(account); err != nil {
		return Account{}, err
	}
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		if err := validateParent(ctx, q, account, 1); err != nil {
			return err
		}
		var err error
		account, err = insertAccount(ctx, tx, q, identity, account)
		return err
	})
	return account, err
}

func insertAccount(ctx context.Context, tx pgx.Tx, q *accountingsql.Queries, identity auth.Identity, account Account) (Account, error) {
	row, err := q.CreateAccount(ctx, accountingsql.CreateAccountParams{
		CompanyID: account.CompanyID, Code: account.Code, Name: account.Name, Type: account.Type,
		Subtype: account.Subtype, ParentID: account.ParentID, IsPostable: account.IsPostable, IsSystem: account.IsSystem,
	})
	if err != nil {
		return Account{}, accountWriteError(err)
	}
	account = accountFrom(row)
	return account, record(ctx, tx, identity, "account_created", account.ID, nil, snapshot(account))
}

func (s *Service) Update(ctx context.Context, identity auth.Identity, id uuid.UUID, changes Changes) (Account, error) {
	if changes == (Changes{}) {
		return Account{}, problem("validation_failed", "Provide at least one editable account field")
	}
	var result Account
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		before, err := getAccount(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		after := changes.apply(before)
		if err := validate(after); err != nil {
			return err
		}
		if err := validateUpdate(ctx, tx, q, s.linkedAccount, before, after); err != nil {
			return err
		}
		row, err := q.UpdateAccount(ctx, accountingsql.UpdateAccountParams{
			CompanyID: after.CompanyID, ID: id, Code: after.Code, Name: after.Name, Type: after.Type,
			Subtype: after.Subtype, ParentID: after.ParentID, IsPostable: after.IsPostable,
		})
		if err != nil {
			return accountWriteError(err)
		}
		result = accountFrom(row)
		return record(ctx, tx, identity, "account_updated", id, snapshot(before), snapshot(result))
	})
	return result, err
}

func (s *Service) SetActive(ctx context.Context, identity auth.Identity, id uuid.UUID, active bool) (Account, error) {
	var result Account
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		before, err := getAccount(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.IsSystem && !active {
			return problem("conflict", "System accounts cannot be deactivated")
		}
		if !active {
			mapped, err := q.AccountHasMappings(ctx, accountingsql.AccountHasMappingsParams{CompanyID: before.CompanyID, AccountID: id})
			if err != nil {
				return err
			}
			if mapped {
				return problem("conflict", "Mapped accounts cannot be deactivated")
			}
			if s.linkedAccount != nil {
				linked, err := s.linkedAccount(ctx, tx, before.CompanyID, id)
				if err != nil {
					return err
				}
				if linked {
					return problem("conflict", "Bank-linked accounts cannot be deactivated")
				}
			}
		}
		result, err = setActive(ctx, tx, q, identity, before, active)
		return err
	})
	return result, err
}

func (s *Service) Delete(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		before, err := getAccount(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if before.IsSystem {
			return problem("conflict", "System accounts cannot be deleted")
		}
		mapped, err := q.AccountHasMappings(ctx, accountingsql.AccountHasMappingsParams{CompanyID: before.CompanyID, AccountID: id})
		if err != nil {
			return err
		}
		if mapped {
			return problem("conflict", "Mapped accounts cannot be deleted or deactivated")
		}
		if s.linkedAccount != nil {
			linked, err := s.linkedAccount(ctx, tx, before.CompanyID, id)
			if err != nil {
				return err
			}
			if linked {
				return problem("conflict", "Bank-linked accounts cannot be deleted or deactivated")
			}
		}
		hasChildren, err := q.HasChildren(ctx, accountingsql.HasChildrenParams{CompanyID: before.CompanyID, ParentID: id})
		if err != nil {
			return err
		}
		if !hasChildren {
			used, err := q.AccountHasJournalLines(ctx, accountingsql.AccountHasJournalLinesParams{CompanyID: before.CompanyID, AccountID: id})
			if err != nil {
				return err
			}
			if !used {
				if err := q.DeleteAccount(ctx, accountingsql.DeleteAccountParams{CompanyID: before.CompanyID, ID: id}); err != nil {
					return err
				}
				return record(ctx, tx, identity, "account_deleted", id, snapshot(before), nil)
			}
		}
		_, err = setActive(ctx, tx, q, identity, before, false)
		return err
	})
}

func setActive(ctx context.Context, tx pgx.Tx, q *accountingsql.Queries, identity auth.Identity, before Account, active bool) (Account, error) {
	if before.IsActive == active {
		return before, nil
	}
	row, err := q.SetAccountActive(ctx, accountingsql.SetAccountActiveParams{CompanyID: before.CompanyID, ID: before.ID, IsActive: active})
	if err != nil {
		return Account{}, err
	}
	action := "account_deactivated"
	if active {
		action = "account_reactivated"
	}
	after := accountFrom(row)
	err = record(ctx, tx, identity, action, before.ID, snapshot(before), snapshot(after))
	return after, err
}

func getAccount(ctx context.Context, q *accountingsql.Queries, companyID, id uuid.UUID) (Account, error) {
	row, err := q.GetAccount(ctx, accountingsql.GetAccountParams{CompanyID: companyID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, errAccountNotFound
	}
	return accountFrom(row), err
}

func accountWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "accounts_company_code_key" {
		return fieldProblem("conflict", "An account already uses this code in the selected company", "code")
	}
	return err
}

func record(ctx context.Context, tx pgx.Tx, identity auth.Identity, action string, id uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.Role = company.Admin
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: identity.CompanyID, Action: action, EntityType: "account", EntityID: id, Before: before, After: after,
	})
}
