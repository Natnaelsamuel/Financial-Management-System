package accounting

import (
	"context"
	"errors"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

type TaxRate struct {
	ID             uuid.UUID  `json:"id"`
	CompanyID      uuid.UUID  `json:"company_id"`
	Name           string     `json:"name"`
	Rate           string     `json:"rate"`
	Kind           string     `json:"kind"`
	AppliesTo      string     `json:"applies_to"`
	AccountID      *uuid.UUID `json:"account_id"`
	InputAccountID *uuid.UUID `json:"input_account_id"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type NewTaxRate struct {
	Name           string     `json:"name"`
	Rate           string     `json:"rate"`
	Kind           string     `json:"kind"`
	AppliesTo      string     `json:"applies_to"`
	AccountID      *uuid.UUID `json:"account_id"`
	InputAccountID *uuid.UUID `json:"input_account_id"`
}

type UpdateTaxRateInput struct {
	Name           *string    `json:"name"`
	Rate           *string    `json:"rate"`
	Kind           *string    `json:"kind"`
	AppliesTo      *string    `json:"applies_to"`
	AccountID      *uuid.UUID `json:"account_id"`
	InputAccountID *uuid.UUID `json:"input_account_id"`
}

type AccountMapping struct {
	Key            string    `json:"key"`
	AccountID      uuid.UUID `json:"account_id"`
	AccountCode    string    `json:"account_code"`
	AccountName    string    `json:"account_name"`
	AccountType    string    `json:"account_type"`
	AccountSubtype string    `json:"account_subtype"`
}

type AccountMappingsList struct {
	Items       []AccountMapping     `json:"items"`
	Suggestions map[string]uuid.UUID `json:"suggestions"`
}

type PutAccountMappingInput struct {
	AccountID uuid.UUID `json:"account_id"`
}

var (
	taxRatePattern = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,4})?$`)
	maxTaxRate     = big.NewRat(100, 1)
)

func (s *Service) ListTaxRates(ctx context.Context, identity auth.Identity, page, size int32) (Page[TaxRate], error) {
	result := Page[TaxRate]{Items: []TaxRate{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := accountingsql.New(tx).ListTaxRates(ctx, accountingsql.ListTaxRatesParams{
			CompanyID: identity.CompanyID, Limit: size, Offset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, taxRateFrom(row))
		}
		return nil
	})
	return result, err
}

func (s *Service) CreateTaxRate(ctx context.Context, identity auth.Identity, input NewTaxRate) (TaxRate, error) {
	name, rateNum, err := validateTaxRateFields(input.Name, input.Rate, input.Kind, input.AppliesTo)
	if err != nil {
		return TaxRate{}, err
	}
	var result TaxRate
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		if err := validateTaxRateAccounts(ctx, q, identity.CompanyID, input.Kind, input.AppliesTo, input.AccountID, input.InputAccountID); err != nil {
			return err
		}
		row, err := q.CreateTaxRate(ctx, accountingsql.CreateTaxRateParams{
			CompanyID: identity.CompanyID, Name: name, Rate: rateNum, Kind: input.Kind,
			AppliesTo: input.AppliesTo, AccountID: input.AccountID, InputAccountID: input.InputAccountID, IsActive: true,
		})
		if err != nil {
			return taxRateWriteError(err)
		}
		result = taxRateFrom(row)
		return recordTaxAudit(ctx, tx, identity.CompanyID, "tax_rate", result.ID, "tax_rate_created", nil, taxRateSnapshot(result))
	})
	return result, err
}

func (s *Service) CreateDefaultTaxRates(ctx context.Context, identity auth.Identity) ([]TaxRate, error) {
	defaults := []NewTaxRate{
		{Name: "VAT 15%", Rate: "15.0000", Kind: "vat", AppliesTo: "sales"},
		{Name: "Zero-rated 0%", Rate: "0.0000", Kind: "vat", AppliesTo: "sales"},
	}
	result := make([]TaxRate, 0, len(defaults))
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		existingRows, err := q.ListTaxRates(ctx, accountingsql.ListTaxRatesParams{
			CompanyID: identity.CompanyID, Limit: 100, Offset: 0,
		})
		if err != nil {
			return err
		}
		byName := make(map[string]TaxRate, len(existingRows))
		for _, row := range existingRows {
			tr := taxRateFrom(row)
			byName[tr.Name] = tr
		}
		for _, def := range defaults {
			if existing, ok := byName[def.Name]; ok {
				result = append(result, existing)
				continue
			}
			_, rateNum, err := validateTaxRateFields(def.Name, def.Rate, def.Kind, def.AppliesTo)
			if err != nil {
				return err
			}
			row, err := q.CreateTaxRate(ctx, accountingsql.CreateTaxRateParams{
				CompanyID: identity.CompanyID, Name: def.Name, Rate: rateNum, Kind: def.Kind,
				AppliesTo: def.AppliesTo, AccountID: nil, IsActive: true,
			})
			if err != nil {
				return taxRateWriteError(err)
			}
			created := taxRateFrom(row)
			if err := recordTaxAudit(ctx, tx, identity.CompanyID, "tax_rate", created.ID, "tax_rate_created", nil, taxRateSnapshot(created)); err != nil {
				return err
			}
			result = append(result, created)
		}
		return nil
	})
	return result, err
}

func (s *Service) UpdateTaxRate(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateTaxRateInput) (TaxRate, error) {
	if input.Name == nil && input.Rate == nil && input.Kind == nil && input.AppliesTo == nil && input.AccountID == nil && input.InputAccountID == nil {
		return TaxRate{}, problem("validation_failed", "Provide at least one tax rate field to update")
	}
	var result TaxRate
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		row, err := q.GetTaxRate(ctx, accountingsql.GetTaxRateParams{CompanyID: identity.CompanyID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return problem("not_found", "Tax rate not found")
		}
		if err != nil {
			return err
		}
		before := taxRateFrom(row)

		name := before.Name
		if input.Name != nil {
			name = *input.Name
		}
		rateStr := before.Rate
		if input.Rate != nil {
			rateStr = *input.Rate
		}
		kind := before.Kind
		if input.Kind != nil {
			kind = *input.Kind
		}
		appliesTo := before.AppliesTo
		if input.AppliesTo != nil {
			appliesTo = *input.AppliesTo
		}
		accountID := before.AccountID
		if input.AccountID != nil {
			accountID = input.AccountID
		}
		inputAccountID := before.InputAccountID
		if input.InputAccountID != nil {
			inputAccountID = input.InputAccountID
		}

		cleanName, rateNum, err := validateTaxRateFields(name, rateStr, kind, appliesTo)
		if err != nil {
			return err
		}
		rateChanged := !numericStringsEqual(before.Rate, rateStr)
		accountChanged := !uuidPtrEqual(before.AccountID, accountID)
		inputAccountChanged := !uuidPtrEqual(before.InputAccountID, inputAccountID)
		if before.Kind == "vat" && (rateChanged || accountChanged || inputAccountChanged) && s.taxRateUsed != nil {
			used, err := s.taxRateUsed(ctx, tx, identity.CompanyID, id)
			if err != nil {
				return err
			}
			if used {
				return problem("conflict", "A VAT rate used on a posted document cannot change its rate or accounts")
			}
		}
		if err := validateTaxRateAccounts(ctx, q, identity.CompanyID, kind, appliesTo, accountID, inputAccountID); err != nil {
			return err
		}
		updated, err := q.UpdateTaxRate(ctx, accountingsql.UpdateTaxRateParams{
			CompanyID: identity.CompanyID, ID: id, Name: cleanName, Rate: rateNum,
			Kind: kind, AppliesTo: appliesTo, AccountID: accountID, InputAccountID: inputAccountID,
		})
		if err != nil {
			return taxRateWriteError(err)
		}
		result = taxRateFrom(updated)
		return recordTaxAudit(ctx, tx, identity.CompanyID, "tax_rate", id, "tax_rate_updated", taxRateSnapshot(before), taxRateSnapshot(result))
	})
	return result, err
}

func (s *Service) DeactivateTaxRate(ctx context.Context, identity auth.Identity, id uuid.UUID) (TaxRate, error) {
	var result TaxRate
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		row, err := q.GetTaxRate(ctx, accountingsql.GetTaxRateParams{CompanyID: identity.CompanyID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return problem("not_found", "Tax rate not found")
		}
		if err != nil {
			return err
		}
		before := taxRateFrom(row)
		if !before.IsActive {
			result = before
			return nil
		}
		updated, err := q.SetTaxRateActive(ctx, accountingsql.SetTaxRateActiveParams{
			CompanyID: identity.CompanyID, ID: id, IsActive: false,
		})
		if err != nil {
			return err
		}
		result = taxRateFrom(updated)
		return recordTaxAudit(ctx, tx, identity.CompanyID, "tax_rate", id, "tax_rate_deactivated", taxRateSnapshot(before), taxRateSnapshot(result))
	})
	return result, err
}

func (s *Service) ListAccountMappings(ctx context.Context, identity auth.Identity) (AccountMappingsList, error) {
	result := AccountMappingsList{
		Items:       []AccountMapping{},
		Suggestions: map[string]uuid.UUID{},
	}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		rows, err := q.ListAccountMappings(ctx, identity.CompanyID)
		if err != nil {
			return err
		}
		hasAR, hasAP := false, false
		for _, row := range rows {
			switch row.Key {
			case "accounts_receivable":
				hasAR = true
			case "accounts_payable":
				hasAP = true
			}
			result.Items = append(result.Items, accountMappingFrom(row))
		}
		if !hasAR {
			sub := "accounts_receivable"
			suggestedID, err := q.SuggestAccountBySubtype(ctx, accountingsql.SuggestAccountBySubtypeParams{
				CompanyID: identity.CompanyID, Subtype: &sub, Type: "asset",
			})
			if err == nil {
				result.Suggestions["accounts_receivable"] = suggestedID
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if !hasAP {
			sub := "accounts_payable"
			suggestedID, err := q.SuggestAccountBySubtype(ctx, accountingsql.SuggestAccountBySubtypeParams{
				CompanyID: identity.CompanyID, Subtype: &sub, Type: "liability",
			})
			if err == nil {
				result.Suggestions["accounts_payable"] = suggestedID
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		return nil
	})
	return result, err
}

func (s *Service) PutAccountMapping(ctx context.Context, identity auth.Identity, key string, input PutAccountMappingInput) (AccountMapping, error) {
	expectedType, ok := expectedMappingAccountType(key)
	if !ok {
		return AccountMapping{}, fieldProblem("validation_failed", "Unsupported account mapping key", "key")
	}
	if input.AccountID == uuid.Nil {
		return AccountMapping{}, fieldProblem("validation_failed", "Provide a valid account ID", "account_id")
	}
	var result AccountMapping
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		msg := "Select an active postable " + expectedType + " account in this company"
		acct, err := getAccount(ctx, q, identity.CompanyID, input.AccountID)
		if errors.Is(err, errAccountNotFound) {
			return fieldProblem("validation_failed", msg, "account_id")
		}
		if err != nil {
			return err
		}
		if !acct.IsActive || !acct.IsPostable || acct.Type != expectedType {
			return fieldProblem("validation_failed", msg, "account_id")
		}
		var before audit.Snapshot
		existing, err := q.GetAccountMapping(ctx, accountingsql.GetAccountMappingParams{CompanyID: identity.CompanyID, Key: key})
		if err == nil {
			before = accountMappingSnapshot(accountMappingFrom(existing))
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := q.UpsertAccountMapping(ctx, accountingsql.UpsertAccountMappingParams{
			CompanyID: identity.CompanyID, Key: key, AccountID: input.AccountID,
		}); err != nil {
			return err
		}
		updated, err := q.GetAccountMapping(ctx, accountingsql.GetAccountMappingParams{CompanyID: identity.CompanyID, Key: key})
		if err != nil {
			return err
		}
		result = accountMappingFrom(updated)
		return recordTaxAudit(ctx, tx, identity.CompanyID, "account_mapping", result.AccountID, "account_mapping_updated", before, accountMappingSnapshot(result))
	})
	return result, err
}

// GetAccountInTx returns an account in the caller's company-scoped transaction.
func (s *Service) GetAccountInTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (Account, error) {
	return getAccount(ctx, accountingsql.New(tx), companyID, id)
}

// IsControlAccountInTx reports whether the given account is mapped as a control account (AR or AP).
func (s *Service) IsControlAccountInTx(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID) (bool, error) {
	found, err := accountingsql.New(tx).FindControlAccounts(ctx, accountingsql.FindControlAccountsParams{
		CompanyID: companyID, AccountIds: []uuid.UUID{accountID},
	})
	return len(found) > 0, err
}

// GetAccountBalanceInTx returns the posted ledger balance for an account, optionally capped inclusively at asOf.
func (s *Service) GetAccountBalanceInTx(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID, asOf *time.Time) (string, error) {
	q := accountingsql.New(tx)
	account, err := getAccount(ctx, q, companyID, accountID)
	if err != nil {
		return "", err
	}
	direction := int32(1)
	if account.NormalBalance == "credit" {
		direction = -1
	}
	var toDate pgtype.Date
	if asOf != nil {
		toDate = pgtype.Date{Time: *asOf, Valid: true}
	}
	balances, err := q.GetAccountLedgerBalances(ctx, accountingsql.GetAccountLedgerBalancesParams{
		CompanyID: companyID, AccountID: accountID, FromDate: pgtype.Date{}, ToDate: toDate, Direction: direction,
	})
	if err != nil {
		return "", err
	}
	return balances.ClosingBalance, nil
}

// GetAccountMappingInTx returns a configured account mapping in the caller's transaction.
func (s *Service) GetAccountMappingInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, key string) (AccountMapping, error) {
	row, err := accountingsql.New(tx).GetAccountMapping(ctx, accountingsql.GetAccountMappingParams{
		CompanyID: companyID, Key: key,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return AccountMapping{}, problem("not_found", "Account mapping not configured")
	}
	if err != nil {
		return AccountMapping{}, err
	}
	return accountMappingFrom(row), nil
}

// GetTaxRateInTx returns a tax rate in the caller's company-scoped transaction.
func (s *Service) GetTaxRateInTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (TaxRate, error) {
	row, err := accountingsql.New(tx).GetTaxRate(ctx, accountingsql.GetTaxRateParams{
		CompanyID: companyID, ID: id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return TaxRate{}, problem("not_found", "Tax rate not found")
	}
	if err != nil {
		return TaxRate{}, err
	}
	return taxRateFrom(row), nil
}

// GetOpeningBalanceARAmountInTx returns the AR net amount in the company's posted non-reversed opening-balance entry.
func (s *Service) GetOpeningBalanceARAmountInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (string, bool, error) {
	return s.getOpeningBalanceMappedAmountInTx(ctx, tx, companyID, "accounts_receivable", false)
}

// GetOpeningBalanceAPAmountInTx returns the AP net amount in the company's posted non-reversed opening-balance entry.
func (s *Service) GetOpeningBalanceAPAmountInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (string, bool, error) {
	return s.getOpeningBalanceMappedAmountInTx(ctx, tx, companyID, "accounts_payable", true)
}

func (s *Service) getOpeningBalanceMappedAmountInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, key string, creditNormal bool) (string, bool, error) {
	mapping, err := accountingsql.New(tx).GetAccountMapping(ctx, accountingsql.GetAccountMappingParams{
		CompanyID: companyID, Key: key,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "0.00", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var entryID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM accounting.journal_entries
		WHERE company_id = $1 AND source_type = 'opening_balance' AND status = 'posted' AND reversed_by_entry_id IS NULL
		LIMIT 1
	`, companyID).Scan(&entryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "0.00", false, nil
	}
	if err != nil {
		return "", false, err
	}
	expr := "COALESCE(sum(debit - credit), 0.00)::text"
	if creditNormal {
		expr = "COALESCE(sum(credit - debit), 0.00)::text"
	}
	var amount string
	err = tx.QueryRow(ctx, `SELECT `+expr+` FROM accounting.journal_lines WHERE company_id = $1 AND entry_id = $2 AND account_id = $3`, companyID, entryID, mapping.AccountID).Scan(&amount)
	return amount, true, err
}

type ARReconciliation struct {
	HasMapping      bool
	LedgerARBalance string
	UnattributedAR  string
	PartnerBalances map[uuid.UUID]string
}

type APReconciliation struct {
	HasMapping      bool
	LedgerAPBalance string
	UnattributedAP  string
	PartnerBalances map[uuid.UUID]string
}

// GetEntryDatesInTx returns entry_date keyed by journal entry id for the given company.
func (s *Service) GetEntryDatesInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, entryIDs []uuid.UUID) (map[uuid.UUID]time.Time, error) {
	dates := make(map[uuid.UUID]time.Time, len(entryIDs))
	if len(entryIDs) == 0 {
		return dates, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id, entry_date
		FROM accounting.journal_entries
		WHERE company_id = $1 AND id = ANY($2::uuid[])
	`, companyID, entryIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var d pgtype.Date
		if err := rows.Scan(&id, &d); err != nil {
			return nil, err
		}
		if d.Valid {
			dates[id] = d.Time
		}
	}
	return dates, rows.Err()
}

// GetARReconciliationInTx returns the posted accounts receivable ledger balance and per-partner subtotals as of asOf.
func (s *Service) GetARReconciliationInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, asOf time.Time) (ARReconciliation, error) {
	has, total, unattributed, partners, err := s.getControlAccountReconciliationInTx(ctx, tx, companyID, "accounts_receivable", false, asOf)
	return ARReconciliation{
		HasMapping:      has,
		LedgerARBalance: total,
		UnattributedAR:  unattributed,
		PartnerBalances: partners,
	}, err
}

// GetAPReconciliationInTx returns the posted accounts payable ledger balance and per-partner subtotals as of asOf.
func (s *Service) GetAPReconciliationInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, asOf time.Time) (APReconciliation, error) {
	has, total, unattributed, partners, err := s.getControlAccountReconciliationInTx(ctx, tx, companyID, "accounts_payable", true, asOf)
	return APReconciliation{
		HasMapping:      has,
		LedgerAPBalance: total,
		UnattributedAP:  unattributed,
		PartnerBalances: partners,
	}, err
}

func (s *Service) getControlAccountReconciliationInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, key string, creditNormal bool, asOf time.Time) (bool, string, string, map[uuid.UUID]string, error) {
	partnerBalances := map[uuid.UUID]string{}
	mapping, err := accountingsql.New(tx).GetAccountMapping(ctx, accountingsql.GetAccountMappingParams{
		CompanyID: companyID, Key: key,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "0.00", "0.00", partnerBalances, nil
	}
	if err != nil {
		return false, "0.00", "0.00", partnerBalances, err
	}
	asOfDate := pgtype.Date{Time: asOf, Valid: true}
	expr := "jl.debit - jl.credit"
	if creditNormal {
		expr = "jl.credit - jl.debit"
	}

	var total, unattributed string
	if err := tx.QueryRow(ctx, `
		SELECT
			COALESCE(sum(`+expr+`), 0.00)::text,
			COALESCE(sum(`+expr+`) FILTER (WHERE jl.partner_id IS NULL), 0.00)::text
		FROM accounting.journal_lines jl
		JOIN accounting.journal_entries je
			ON je.company_id = jl.company_id AND je.id = jl.entry_id
		WHERE je.company_id = $1
		  AND je.status = 'posted'
		  AND je.entry_date <= $2
		  AND jl.account_id = $3
	`, companyID, asOfDate, mapping.AccountID).Scan(&total, &unattributed); err != nil {
		return true, "0.00", "0.00", partnerBalances, err
	}

	rows, err := tx.Query(ctx, `
		SELECT jl.partner_id, COALESCE(sum(`+expr+`), 0.00)::text
		FROM accounting.journal_lines jl
		JOIN accounting.journal_entries je
			ON je.company_id = jl.company_id AND je.id = jl.entry_id
		WHERE je.company_id = $1
		  AND je.status = 'posted'
		  AND je.entry_date <= $2
		  AND jl.account_id = $3
		  AND jl.partner_id IS NOT NULL
		GROUP BY jl.partner_id
	`, companyID, asOfDate, mapping.AccountID)
	if err != nil {
		return true, total, unattributed, partnerBalances, err
	}
	defer rows.Close()
	for rows.Next() {
		var partnerID uuid.UUID
		var bal string
		if err := rows.Scan(&partnerID, &bal); err != nil {
			return true, total, unattributed, partnerBalances, err
		}
		partnerBalances[partnerID] = bal
	}
	return true, total, unattributed, partnerBalances, rows.Err()
}

func expectedMappingAccountType(key string) (string, bool) {
	switch key {
	case "accounts_receivable", "withholding_receivable":
		return "asset", true
	case "accounts_payable", "withholding_payable":
		return "liability", true
	default:
		return "", false
	}
}

func validateTaxRateFields(name, rate, kind, appliesTo string) (string, pgtype.Numeric, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" || utf8.RuneCountInString(cleanName) > 200 || strings.ContainsRune(cleanName, 0) {
		return "", pgtype.Numeric{}, fieldProblem("validation_failed", "Provide a tax rate name of up to 200 characters", "name")
	}
	if !taxRatePattern.MatchString(rate) {
		return "", pgtype.Numeric{}, fieldProblem("validation_failed", "Rate must be between 0 and 100 with up to 4 decimal places", "rate")
	}
	r, ok := new(big.Rat).SetString(rate)
	if !ok || r.Sign() < 0 || r.Cmp(maxTaxRate) > 0 {
		return "", pgtype.Numeric{}, fieldProblem("validation_failed", "Rate must be between 0 and 100", "rate")
	}
	var num pgtype.Numeric
	if err := num.Scan(rate); err != nil {
		return "", pgtype.Numeric{}, fieldProblem("validation_failed", "Provide a valid decimal rate", "rate")
	}
	if kind != "vat" && kind != "withholding" {
		return "", pgtype.Numeric{}, fieldProblem("validation_failed", "Kind must be vat or withholding", "kind")
	}
	if appliesTo != "sales" && appliesTo != "purchases" && appliesTo != "both" {
		return "", pgtype.Numeric{}, fieldProblem("validation_failed", "Applies to must be sales, purchases, or both", "applies_to")
	}
	return cleanName, num, nil
}

func validateTaxRateAccounts(ctx context.Context, q *accountingsql.Queries, companyID uuid.UUID, kind, appliesTo string, accountID, inputAccountID *uuid.UUID) error {
	if err := validateTaxRateAccountField(ctx, q, companyID, "account_id", accountID, func(acct Account) error {
		if kind == "vat" && (appliesTo == "sales" || appliesTo == "both") && acct.Type != "liability" {
			return fieldProblem("validation_failed", "Output VAT on sales must use a liability account", "account_id")
		}
		return nil
	}); err != nil {
		return err
	}
	return validateTaxRateAccountField(ctx, q, companyID, "input_account_id", inputAccountID, func(acct Account) error {
		if kind == "vat" && acct.Type != "asset" {
			return fieldProblem("validation_failed", "Input VAT on purchases must use an asset account", "input_account_id")
		}
		return nil
	})
}

func validateTaxRateAccountField(ctx context.Context, q *accountingsql.Queries, companyID uuid.UUID, field string, accountID *uuid.UUID, check func(Account) error) error {
	if accountID == nil {
		return nil
	}
	if *accountID == uuid.Nil {
		return fieldProblem("validation_failed", "Provide a valid account ID", field)
	}
	acct, err := getAccount(ctx, q, companyID, *accountID)
	if errors.Is(err, errAccountNotFound) {
		return fieldProblem("validation_failed", "Select an active postable account in this company", field)
	}
	if err != nil {
		return err
	}
	if !acct.IsActive || !acct.IsPostable {
		return fieldProblem("validation_failed", "Select an active postable account in this company", field)
	}
	return check(acct)
}

func taxRateFrom(row accountingsql.TaxRateRow) TaxRate {
	return TaxRate{
		ID:             row.ID,
		CompanyID:      row.CompanyID,
		Name:           row.Name,
		Rate:           row.Rate,
		Kind:           row.Kind,
		AppliesTo:      row.AppliesTo,
		AccountID:      row.AccountID,
		InputAccountID: row.InputAccountID,
		IsActive:       row.IsActive,
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
	}
}

func accountMappingFrom(row accountingsql.AccountMappingRow) AccountMapping {
	return AccountMapping{
		Key:            row.Key,
		AccountID:      row.AccountID,
		AccountCode:    row.AccountCode,
		AccountName:    row.AccountName,
		AccountType:    row.AccountType,
		AccountSubtype: row.AccountSubtype,
	}
}

func taxRateWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "tax_rates_company_name_key" {
		return fieldProblem("conflict", "A tax rate already uses this name in the selected company", "name")
	}
	return err
}

func recordTaxAudit(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, entityType string, entityID uuid.UUID, action string, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.Role = company.Admin
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID:  companyID,
		EntityType: entityType,
		EntityID:   entityID,
		Action:     action,
		Before:     before,
		After:      after,
	})
}

func taxRateSnapshot(tr TaxRate) audit.Snapshot {
	return audit.Snapshot{
		"name":             tr.Name,
		"rate":             tr.Rate,
		"kind":             tr.Kind,
		"applies_to":       tr.AppliesTo,
		"account_id":       tr.AccountID,
		"input_account_id": tr.InputAccountID,
		"is_active":        tr.IsActive,
	}
}

func accountMappingSnapshot(m AccountMapping) audit.Snapshot {
	return audit.Snapshot{
		"key":          m.Key,
		"account_id":   m.AccountID,
		"account_code": m.AccountCode,
		"account_name": m.AccountName,
	}
}

func numericStringsEqual(a, b string) bool {
	ra, okA := new(big.Rat).SetString(a)
	rb, okB := new(big.Rat).SetString(b)
	return okA && okB && ra.Cmp(rb) == 0
}

func uuidPtrEqual(a, b *uuid.UUID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
