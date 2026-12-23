package partners

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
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
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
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

var errCustomerNotFound = problem("not_found", "Customer not found")

type CompanyTransactions interface {
	WithAdminTx(context.Context, auth.Identity, func(pgx.Tx) error) error
	WithMemberWriteTx(context.Context, auth.Identity, func(pgx.Tx, string) error, ...string) error
	Membership(context.Context, auth.Identity) (company.Membership, error)
}

type Accounting interface {
	NextNumber(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, key string) (int64, error)
	GetAccountInTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (accounting.Account, error)
	GetAccountMappingInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, key string) (accounting.AccountMapping, error)
	GetTaxRateInTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (accounting.TaxRate, error)
	GetOpeningBalanceARAmountInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (string, bool, error)
	GetOpeningBalanceAPAmountInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (string, bool, error)
	GetEntryDatesInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, entryIDs []uuid.UUID) (map[uuid.UUID]time.Time, error)
	GetARReconciliationInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, asOf time.Time) (accounting.ARReconciliation, error)
	GetAPReconciliationInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, asOf time.Time) (accounting.APReconciliation, error)
	ValidateDraftJournalLinesInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, entryDate, sourceType string, lines []accounting.NewJournalLine, lockAccounts bool) ([]accounting.Error, error)
}

type BalanceCalculator func(ctx context.Context, tx pgx.Tx, companyID, customerID uuid.UUID) (CustomerBalance, error)
type VendorBalanceCalculator func(ctx context.Context, tx pgx.Tx, companyID, vendorID uuid.UUID) (VendorBalance, error)
type AllocationChecker func(ctx context.Context, tx pgx.Tx, companyID, invoiceID uuid.UUID) (bool, error)

type ServiceOption func(*Service)

func WithBalanceCalculator(calc BalanceCalculator) ServiceOption {
	return func(s *Service) { s.balanceCalc = calc }
}

func WithVendorBalanceCalculator(calc VendorBalanceCalculator) ServiceOption {
	return func(s *Service) { s.vendorBalanceCalc = calc }
}

func WithAllocationChecker(checker AllocationChecker) ServiceOption {
	return func(s *Service) { s.allocChecker = checker }
}

func WithBillAllocationChecker(checker AllocationChecker) ServiceOption {
	return func(s *Service) { s.billAllocChecker = checker }
}

func WithPaymentRefundChecker(checker AllocationChecker) ServiceOption {
	return func(s *Service) { s.paymentRefundChecker = checker }
}

func WithDebitNoteRefundChecker(checker AllocationChecker) ServiceOption {
	return func(s *Service) { s.debitNoteRefundChecker = checker }
}

type Service struct {
	db                     *db.Pool
	companies              CompanyTransactions
	accounting             Accounting
	balanceCalc            BalanceCalculator
	vendorBalanceCalc      VendorBalanceCalculator
	allocChecker           AllocationChecker
	billAllocChecker       AllocationChecker
	paymentRefundChecker   AllocationChecker
	debitNoteRefundChecker AllocationChecker
}

func NewService(pool *db.Pool, companies CompanyTransactions, acct Accounting, opts ...ServiceOption) *Service {
	s := &Service{db: pool, companies: companies, accounting: acct}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

// IsTaxRateUsed reports whether a tax rate is referenced by any posted or voided sales document.
func IsTaxRateUsed(ctx context.Context, tx pgx.Tx, companyID, taxRateID uuid.UUID) (bool, error) {
	return partnerssql.New(tx).IsTaxRateUsedOnPostedInvoice(ctx, companyID, taxRateID)
}

type Page[T any] struct {
	Items    []T   `json:"items"`
	Page     int32 `json:"page"`
	PageSize int32 `json:"page_size"`
}

type Customer struct {
	ID                    uuid.UUID `json:"id"`
	CompanyID             uuid.UUID `json:"company_id"`
	Code                  string    `json:"code"`
	Name                  string    `json:"name"`
	TIN                   string    `json:"tin"`
	VATRegistrationNumber string    `json:"vat_registration_number"`
	ContactName           string    `json:"contact_name"`
	Phone                 string    `json:"phone"`
	Email                 string    `json:"email"`
	Address               string    `json:"address"`
	PaymentTermsDays      int32     `json:"payment_terms_days"`
	CreditLimit           *string   `json:"credit_limit"`
	IsWithholdingAgent    bool      `json:"is_withholding_agent"`
	IsActive              bool      `json:"is_active"`
	Notes                 string    `json:"notes"`
	CreatedBy             uuid.UUID `json:"created_by"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
	Warnings              []string  `json:"warnings"`
}

type CustomerBalance struct {
	CustomerID          uuid.UUID `json:"customer_id"`
	InvoicesOutstanding string    `json:"invoices_outstanding"`
	UnappliedCredits    string    `json:"unapplied_credits"`
	NetBalance          string    `json:"net_balance"`
}

type NewCustomer struct {
	Name                  string  `json:"name"`
	TIN                   string  `json:"tin"`
	VATRegistrationNumber string  `json:"vat_registration_number"`
	ContactName           string  `json:"contact_name"`
	Phone                 string  `json:"phone"`
	Email                 string  `json:"email"`
	Address               string  `json:"address"`
	PaymentTermsDays      *int32  `json:"payment_terms_days"`
	CreditLimit           *string `json:"credit_limit"`
	IsWithholdingAgent    *bool   `json:"is_withholding_agent"`
	Notes                 string  `json:"notes"`
}

type OptionalString struct {
	Set   bool
	Value *string
}

func (o *OptionalString) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	o.Value = &s
	return nil
}

type UpdateCustomerInput struct {
	Name                  *string        `json:"name"`
	TIN                   *string        `json:"tin"`
	VATRegistrationNumber *string        `json:"vat_registration_number"`
	ContactName           *string        `json:"contact_name"`
	Phone                 *string        `json:"phone"`
	Email                 *string        `json:"email"`
	Address               *string        `json:"address"`
	PaymentTermsDays      *int32         `json:"payment_terms_days"`
	CreditLimit           OptionalString `json:"credit_limit"`
	IsWithholdingAgent    *bool          `json:"is_withholding_agent"`
	Notes                 *string        `json:"notes"`
}

var moneyPattern = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,2})?$`)

func (s *Service) ListCustomers(ctx context.Context, identity auth.Identity, isActive *bool, search string, page, size int32) (Page[Customer], error) {
	result := Page[Customer]{Items: []Customer{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := partnerssql.New(tx).ListCustomers(ctx, partnerssql.ListCustomersParams{
			CompanyID:  identity.CompanyID,
			IsActive:   isActive,
			SearchText: search,
			PageSize:   size,
			PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, customerFrom(row, nil))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetCustomer(ctx context.Context, identity auth.Identity, id uuid.UUID) (Customer, error) {
	var result Customer
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		row, err := getCustomerRow(ctx, partnerssql.New(tx), identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = customerFrom(row, nil)
		return nil
	})
	return result, err
}

func (s *Service) CreateCustomer(ctx context.Context, identity auth.Identity, input NewCustomer) (Customer, error) {
	terms := int32(0)
	if input.PaymentTermsDays != nil {
		terms = *input.PaymentTermsDays
	}
	wht := input.IsWithholdingAgent != nil && *input.IsWithholdingAgent
	fields := customerFields{
		name: input.Name, tin: input.TIN, vat: input.VATRegistrationNumber,
		contact: input.ContactName, phone: input.Phone, email: input.Email, address: input.Address,
		terms: terms, creditLimit: input.CreditLimit, wht: wht, notes: input.Notes,
	}
	clean, limitNum, err := validateCustomerFields(fields)
	if err != nil {
		return Customer{}, err
	}

	var result Customer
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		seq, err := s.accounting.NextNumber(ctx, tx, identity.CompanyID, "customer")
		if err != nil {
			return err
		}
		warnings, err := duplicateTINWarnings(ctx, q, identity.CompanyID, clean.tin, nil)
		if err != nil {
			return err
		}
		row, err := q.CreateCustomer(ctx, partnerssql.CreateCustomerParams{
			CompanyID: identity.CompanyID, Code: fmt.Sprintf("C-%06d", seq),
			Name: clean.name, TIN: clean.tin, VATRegistrationNumber: clean.vat,
			ContactName: clean.contact, Phone: clean.phone, Email: clean.email, Address: clean.address,
			PaymentTermsDays: clean.terms, CreditLimit: limitNum, IsWithholdingAgent: clean.wht,
			IsActive: true, Notes: clean.notes, CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		result = customerFrom(row, warnings)
		return recordCustomerAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "customer_created", result.ID, nil, customerSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateCustomer(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateCustomerInput) (Customer, error) {
	if input.Name == nil && input.TIN == nil && input.VATRegistrationNumber == nil &&
		input.ContactName == nil && input.Phone == nil && input.Email == nil && input.Address == nil &&
		input.PaymentTermsDays == nil && !input.CreditLimit.Set && input.IsWithholdingAgent == nil && input.Notes == nil {
		return Customer{}, problem("validation_failed", "Provide at least one editable customer field")
	}

	var result Customer
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := getCustomerRow(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := customerFrom(beforeRow, nil)
		fields := customerFields{
			name: before.Name, tin: before.TIN, vat: before.VATRegistrationNumber,
			contact: before.ContactName, phone: before.Phone, email: before.Email, address: before.Address,
			terms: before.PaymentTermsDays, creditLimit: before.CreditLimit, wht: before.IsWithholdingAgent, notes: before.Notes,
		}
		if input.Name != nil {
			fields.name = *input.Name
		}
		if input.TIN != nil {
			fields.tin = *input.TIN
		}
		if input.VATRegistrationNumber != nil {
			fields.vat = *input.VATRegistrationNumber
		}
		if input.ContactName != nil {
			fields.contact = *input.ContactName
		}
		if input.Phone != nil {
			fields.phone = *input.Phone
		}
		if input.Email != nil {
			fields.email = *input.Email
		}
		if input.Address != nil {
			fields.address = *input.Address
		}
		if input.PaymentTermsDays != nil {
			fields.terms = *input.PaymentTermsDays
		}
		if input.CreditLimit.Set {
			fields.creditLimit = input.CreditLimit.Value
		}
		if input.IsWithholdingAgent != nil {
			fields.wht = *input.IsWithholdingAgent
		}
		if input.Notes != nil {
			fields.notes = *input.Notes
		}
		clean, limitNum, err := validateCustomerFields(fields)
		if err != nil {
			return err
		}
		warnings, err := duplicateTINWarnings(ctx, q, identity.CompanyID, clean.tin, &id)
		if err != nil {
			return err
		}
		updated, err := q.UpdateCustomer(ctx, partnerssql.UpdateCustomerParams{
			CompanyID: identity.CompanyID, ID: id,
			Name: clean.name, TIN: clean.tin, VATRegistrationNumber: clean.vat,
			ContactName: clean.contact, Phone: clean.phone, Email: clean.email, Address: clean.address,
			PaymentTermsDays: clean.terms, CreditLimit: limitNum, IsWithholdingAgent: clean.wht, Notes: clean.notes,
		})
		if err != nil {
			return err
		}
		result = customerFrom(updated, warnings)
		return recordCustomerAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "customer_updated", id, customerSnapshot(before), customerSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) SetCustomerActive(ctx context.Context, identity auth.Identity, id uuid.UUID, active bool) (Customer, error) {
	var result Customer
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		beforeRow, err := getCustomerRow(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := customerFrom(beforeRow, nil)
		if before.IsActive == active {
			result = before
			return nil
		}
		updated, err := q.SetCustomerActive(ctx, partnerssql.SetCustomerActiveParams{
			CompanyID: identity.CompanyID, ID: id, IsActive: active,
		})
		if err != nil {
			return err
		}
		action := "customer_deactivated"
		if active {
			action = "customer_reactivated"
		}
		result = customerFrom(updated, nil)
		return recordCustomerAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, action, id, customerSnapshot(before), customerSnapshot(result))
	})
	return result, err
}

func (s *Service) GetCustomerBalance(ctx context.Context, identity auth.Identity, id uuid.UUID) (CustomerBalance, error) {
	var result CustomerBalance
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		if _, err := getCustomerRow(ctx, partnerssql.New(tx), identity.CompanyID, id); err != nil {
			return err
		}
		if s.balanceCalc != nil {
			var err error
			result, err = s.balanceCalc(ctx, tx, identity.CompanyID, id)
			return err
		}
		bal, err := partnerssql.New(tx).GetCustomerBalanceAmounts(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = CustomerBalance{
			CustomerID:          id,
			InvoicesOutstanding: bal.InvoicesOutstanding,
			UnappliedCredits:    bal.UnappliedCredits,
			NetBalance:          subtractDecimals(bal.InvoicesOutstanding, bal.UnappliedCredits),
		}
		return nil
	})
	return result, err
}

type customerFields struct {
	name, tin, vat, contact, phone, email, address string
	terms                                          int32
	creditLimit                                    *string
	wht                                            bool
	notes                                          string
}

func validateCustomerFields(in customerFields) (customerFields, pgtype.Numeric, error) {
	in.name = strings.TrimSpace(in.name)
	if in.name == "" || utf8.RuneCountInString(in.name) > 200 || strings.ContainsRune(in.name, 0) {
		return customerFields{}, pgtype.Numeric{}, fieldProblem("validation_failed", "Provide a customer name of up to 200 characters", "name")
	}
	in.tin = strings.TrimSpace(in.tin)
	in.vat = strings.TrimSpace(in.vat)
	in.contact = strings.TrimSpace(in.contact)
	in.phone = strings.TrimSpace(in.phone)
	in.email = strings.TrimSpace(in.email)
	in.address = strings.TrimSpace(in.address)
	in.notes = strings.TrimSpace(in.notes)

	for _, check := range []struct {
		val, field string
		limit      int
	}{
		{in.tin, "tin", 64},
		{in.vat, "vat_registration_number", 64},
		{in.contact, "contact_name", 200},
		{in.phone, "phone", 64},
		{in.email, "email", 254},
		{in.address, "address", 500},
		{in.notes, "notes", 2000},
	} {
		if utf8.RuneCountInString(check.val) > check.limit || strings.ContainsRune(check.val, 0) {
			return customerFields{}, pgtype.Numeric{}, fieldProblem("validation_failed", fmt.Sprintf("Field must be valid text of up to %d characters", check.limit), check.field)
		}
	}
	if in.email != "" {
		if addr, err := mail.ParseAddress(in.email); err != nil || addr.Address != in.email {
			return customerFields{}, pgtype.Numeric{}, fieldProblem("validation_failed", "Provide a valid email address", "email")
		}
	}
	if in.terms < 0 {
		return customerFields{}, pgtype.Numeric{}, fieldProblem("validation_failed", "Payment terms days cannot be negative", "payment_terms_days")
	}
	var limitNum pgtype.Numeric
	if in.creditLimit != nil {
		raw := strings.TrimSpace(*in.creditLimit)
		if !moneyPattern.MatchString(raw) || limitNum.Scan(raw) != nil {
			return customerFields{}, pgtype.Numeric{}, fieldProblem("validation_failed", "Credit limit must be a nonnegative decimal with up to 2 decimal places", "credit_limit")
		}
	}
	return in, limitNum, nil
}

func duplicateTINWarnings(ctx context.Context, q *partnerssql.Queries, companyID uuid.UUID, tin string, excludeID *uuid.UUID) ([]string, error) {
	if tin == "" {
		return []string{}, nil
	}
	dup, err := q.HasDuplicateCustomerTIN(ctx, partnerssql.HasDuplicateCustomerTINParams{
		CompanyID: companyID, TIN: tin, ExcludeID: excludeID,
	})
	if err != nil {
		return nil, err
	}
	if dup {
		return []string{"Another customer in this company already uses this TIN"}, nil
	}
	return []string{}, nil
}

func getCustomerRow(ctx context.Context, q *partnerssql.Queries, companyID, id uuid.UUID) (partnerssql.CustomerRow, error) {
	row, err := q.GetCustomer(ctx, partnerssql.GetCustomerParams{CompanyID: companyID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return partnerssql.CustomerRow{}, errCustomerNotFound
	}
	return row, err
}

func customerFrom(row partnerssql.CustomerRow, warnings []string) Customer {
	if warnings == nil {
		warnings = []string{}
	}
	return Customer{
		ID:                    row.ID,
		CompanyID:             row.CompanyID,
		Code:                  row.Code,
		Name:                  row.Name,
		TIN:                   row.TIN,
		VATRegistrationNumber: row.VATRegistrationNumber,
		ContactName:           row.ContactName,
		Phone:                 row.Phone,
		Email:                 row.Email,
		Address:               row.Address,
		PaymentTermsDays:      row.PaymentTermsDays,
		CreditLimit:           row.CreditLimit,
		IsWithholdingAgent:    row.IsWithholdingAgent,
		IsActive:              row.IsActive,
		Notes:                 row.Notes,
		CreatedBy:             row.CreatedBy,
		CreatedAt:             row.CreatedAt.Time,
		UpdatedAt:             row.UpdatedAt.Time,
		Warnings:              warnings,
	}
}

func customerSnapshot(c Customer) audit.Snapshot {
	return audit.Snapshot{
		"code":                    c.Code,
		"name":                    c.Name,
		"tin":                     c.TIN,
		"vat_registration_number": c.VATRegistrationNumber,
		"contact_name":            c.ContactName,
		"phone":                   c.Phone,
		"email":                   c.Email,
		"address":                 c.Address,
		"payment_terms_days":      c.PaymentTermsDays,
		"credit_limit":            c.CreditLimit,
		"is_withholding_agent":    c.IsWithholdingAgent,
		"is_active":               c.IsActive,
		"notes":                   c.Notes,
	}
}

func recordCustomerAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "customer", EntityID: entityID, Action: action, Before: before, After: after,
	})
}
