package partners

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
)

var errVendorNotFound = problem("not_found", "Vendor not found")

type Vendor struct {
	ID                       uuid.UUID  `json:"id"`
	CompanyID                uuid.UUID  `json:"company_id"`
	Code                     string     `json:"code"`
	Name                     string     `json:"name"`
	TIN                      string     `json:"tin"`
	VATRegistrationNumber    string     `json:"vat_registration_number"`
	ContactName              string     `json:"contact_name"`
	Phone                    string     `json:"phone"`
	Email                    string     `json:"email"`
	Address                  string     `json:"address"`
	BankName                 string     `json:"bank_name"`
	BankAccountNumber        string     `json:"bank_account_number"`
	PaymentTermsDays         int32      `json:"payment_terms_days"`
	DefaultWithholdingRateID *uuid.UUID `json:"default_withholding_rate_id"`
	IsActive                 bool       `json:"is_active"`
	Notes                    string     `json:"notes"`
	CreatedBy                uuid.UUID  `json:"created_by"`
	CreatedAt                time.Time  `json:"created_at"`
	UpdatedAt                time.Time  `json:"updated_at"`
	Warnings                 []string   `json:"warnings"`
}

type VendorBalance struct {
	VendorID         uuid.UUID `json:"vendor_id"`
	BillsOutstanding string    `json:"bills_outstanding"`
	UnappliedCredits string    `json:"unapplied_credits"`
	NetBalance       string    `json:"net_balance"`
}

type NewVendor struct {
	Name                     string     `json:"name"`
	TIN                      string     `json:"tin"`
	VATRegistrationNumber    string     `json:"vat_registration_number"`
	ContactName              string     `json:"contact_name"`
	Phone                    string     `json:"phone"`
	Email                    string     `json:"email"`
	Address                  string     `json:"address"`
	BankName                 string     `json:"bank_name"`
	BankAccountNumber        string     `json:"bank_account_number"`
	PaymentTermsDays         *int32     `json:"payment_terms_days"`
	DefaultWithholdingRateID *uuid.UUID `json:"default_withholding_rate_id"`
	Notes                    string     `json:"notes"`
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

type UpdateVendorInput struct {
	Name                     *string      `json:"name"`
	TIN                      *string      `json:"tin"`
	VATRegistrationNumber    *string      `json:"vat_registration_number"`
	ContactName              *string      `json:"contact_name"`
	Phone                    *string      `json:"phone"`
	Email                    *string      `json:"email"`
	Address                  *string      `json:"address"`
	BankName                 *string      `json:"bank_name"`
	BankAccountNumber        *string      `json:"bank_account_number"`
	PaymentTermsDays         *int32       `json:"payment_terms_days"`
	DefaultWithholdingRateID OptionalUUID `json:"default_withholding_rate_id"`
	Notes                    *string      `json:"notes"`
}

func (s *Service) ListVendors(ctx context.Context, identity auth.Identity, isActive *bool, search string, page, size int32) (Page[Vendor], error) {
	result := Page[Vendor]{Items: []Vendor{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := partnerssql.New(tx).ListVendors(ctx, partnerssql.ListVendorsParams{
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
			result.Items = append(result.Items, vendorFrom(row, nil))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetVendor(ctx context.Context, identity auth.Identity, id uuid.UUID) (Vendor, error) {
	var result Vendor
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		row, err := getVendorRow(ctx, partnerssql.New(tx), identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = vendorFrom(row, nil)
		return nil
	})
	return result, err
}

func (s *Service) CreateVendor(ctx context.Context, identity auth.Identity, input NewVendor) (Vendor, error) {
	terms := int32(0)
	if input.PaymentTermsDays != nil {
		terms = *input.PaymentTermsDays
	}
	fields := vendorFields{
		name: input.Name, tin: input.TIN, vat: input.VATRegistrationNumber,
		contact: input.ContactName, phone: input.Phone, email: input.Email, address: input.Address,
		bankName: input.BankName, bankAccountNumber: input.BankAccountNumber,
		terms: terms, whtRateID: input.DefaultWithholdingRateID, notes: input.Notes,
	}
	clean, err := validateVendorFields(fields)
	if err != nil {
		return Vendor{}, err
	}

	var result Vendor
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		if err := s.validateVendorWithholdingRate(ctx, tx, identity.CompanyID, clean.whtRateID); err != nil {
			return err
		}
		q := partnerssql.New(tx)
		seq, err := s.accounting.NextNumber(ctx, tx, identity.CompanyID, "vendor")
		if err != nil {
			return err
		}
		warnings, err := duplicateVendorTINWarnings(ctx, q, identity.CompanyID, clean.tin, nil)
		if err != nil {
			return err
		}
		row, err := q.CreateVendor(ctx, partnerssql.CreateVendorParams{
			CompanyID: identity.CompanyID, Code: fmt.Sprintf("V-%06d", seq),
			Name: clean.name, Tin: clean.tin, VatRegistrationNumber: clean.vat,
			ContactName: clean.contact, Phone: clean.phone, Email: clean.email, Address: clean.address,
			BankName: clean.bankName, BankAccountNumber: clean.bankAccountNumber,
			PaymentTermsDays: clean.terms, DefaultWithholdingRateID: clean.whtRateID,
			IsActive: true, Notes: clean.notes, CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		result = vendorFrom(row, warnings)
		return recordVendorAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "vendor_created", result.ID, nil, vendorSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateVendor(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateVendorInput) (Vendor, error) {
	if input.Name == nil && input.TIN == nil && input.VATRegistrationNumber == nil &&
		input.ContactName == nil && input.Phone == nil && input.Email == nil && input.Address == nil &&
		input.BankName == nil && input.BankAccountNumber == nil &&
		input.PaymentTermsDays == nil && !input.DefaultWithholdingRateID.Set && input.Notes == nil {
		return Vendor{}, problem("validation_failed", "Provide at least one editable vendor field")
	}

	var result Vendor
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := getVendorRow(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := vendorFrom(beforeRow, nil)
		fields := vendorFields{
			name: before.Name, tin: before.TIN, vat: before.VATRegistrationNumber,
			contact: before.ContactName, phone: before.Phone, email: before.Email, address: before.Address,
			bankName: before.BankName, bankAccountNumber: before.BankAccountNumber,
			terms: before.PaymentTermsDays, whtRateID: before.DefaultWithholdingRateID, notes: before.Notes,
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
		if input.BankName != nil {
			fields.bankName = *input.BankName
		}
		if input.BankAccountNumber != nil {
			fields.bankAccountNumber = *input.BankAccountNumber
		}
		if input.PaymentTermsDays != nil {
			fields.terms = *input.PaymentTermsDays
		}
		if input.DefaultWithholdingRateID.Set {
			fields.whtRateID = input.DefaultWithholdingRateID.Value
		}
		if input.Notes != nil {
			fields.notes = *input.Notes
		}
		clean, err := validateVendorFields(fields)
		if err != nil {
			return err
		}
		if input.DefaultWithholdingRateID.Set {
			if err := s.validateVendorWithholdingRate(ctx, tx, identity.CompanyID, clean.whtRateID); err != nil {
				return err
			}
		}
		warnings, err := duplicateVendorTINWarnings(ctx, q, identity.CompanyID, clean.tin, &id)
		if err != nil {
			return err
		}
		updated, err := q.UpdateVendor(ctx, partnerssql.UpdateVendorParams{
			CompanyID: identity.CompanyID, ID: id,
			Name: clean.name, Tin: clean.tin, VatRegistrationNumber: clean.vat,
			ContactName: clean.contact, Phone: clean.phone, Email: clean.email, Address: clean.address,
			BankName: clean.bankName, BankAccountNumber: clean.bankAccountNumber,
			PaymentTermsDays: clean.terms, DefaultWithholdingRateID: clean.whtRateID, Notes: clean.notes,
		})
		if err != nil {
			return err
		}
		result = vendorFrom(updated, warnings)
		return recordVendorAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "vendor_updated", id, vendorSnapshot(before), vendorSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) SetVendorActive(ctx context.Context, identity auth.Identity, id uuid.UUID, active bool) (Vendor, error) {
	var result Vendor
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		beforeRow, err := getVendorRow(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := vendorFrom(beforeRow, nil)
		if before.IsActive == active {
			result = before
			return nil
		}
		updated, err := q.SetVendorActive(ctx, partnerssql.SetVendorActiveParams{
			CompanyID: identity.CompanyID, ID: id, IsActive: active,
		})
		if err != nil {
			return err
		}
		action := "vendor_deactivated"
		if active {
			action = "vendor_reactivated"
		}
		result = vendorFrom(updated, nil)
		return recordVendorAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, action, id, vendorSnapshot(before), vendorSnapshot(result))
	})
	return result, err
}

func (s *Service) GetVendorBalance(ctx context.Context, identity auth.Identity, id uuid.UUID) (VendorBalance, error) {
	var result VendorBalance
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		if _, err := getVendorRow(ctx, partnerssql.New(tx), identity.CompanyID, id); err != nil {
			return err
		}
		if s.vendorBalanceCalc != nil {
			var err error
			result, err = s.vendorBalanceCalc(ctx, tx, identity.CompanyID, id)
			return err
		}
		bal, err := partnerssql.New(tx).GetVendorBalanceAmounts(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = VendorBalance{
			VendorID:         id,
			BillsOutstanding: bal.BillsOutstanding,
			UnappliedCredits: bal.UnappliedCredits,
			NetBalance:       subtractDecimals(bal.BillsOutstanding, bal.UnappliedCredits),
		}
		return nil
	})
	return result, err
}

func (s *Service) validateVendorWithholdingRate(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, rateID *uuid.UUID) error {
	if rateID == nil {
		return nil
	}
	if *rateID == uuid.Nil {
		return fieldProblem("validation_failed", "Provide a valid withholding rate ID", "default_withholding_rate_id")
	}
	rate, err := s.accounting.GetTaxRateInTx(ctx, tx, companyID, *rateID)
	if err != nil {
		var acctErr accounting.Error
		if errors.As(err, &acctErr) && acctErr.Code == "not_found" {
			return fieldProblem("validation_failed", "Select an active withholding rate for purchases in this company", "default_withholding_rate_id")
		}
		return err
	}
	if !rate.IsActive || rate.Kind != "withholding" || (rate.AppliesTo != "purchases" && rate.AppliesTo != "both") {
		return fieldProblem("validation_failed", "Select an active withholding rate for purchases in this company", "default_withholding_rate_id")
	}
	return nil
}

type vendorFields struct {
	name, tin, vat, contact, phone, email, address, bankName, bankAccountNumber string
	terms                                                                       int32
	whtRateID                                                                   *uuid.UUID
	notes                                                                       string
}

func validateVendorFields(in vendorFields) (vendorFields, error) {
	in.name = strings.TrimSpace(in.name)
	if in.name == "" || utf8.RuneCountInString(in.name) > 200 || strings.ContainsRune(in.name, 0) {
		return vendorFields{}, fieldProblem("validation_failed", "Provide a vendor name of up to 200 characters", "name")
	}
	in.tin = strings.TrimSpace(in.tin)
	in.vat = strings.TrimSpace(in.vat)
	in.contact = strings.TrimSpace(in.contact)
	in.phone = strings.TrimSpace(in.phone)
	in.email = strings.TrimSpace(in.email)
	in.address = strings.TrimSpace(in.address)
	in.bankName = strings.TrimSpace(in.bankName)
	in.bankAccountNumber = strings.TrimSpace(in.bankAccountNumber)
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
		{in.bankName, "bank_name", 200},
		{in.bankAccountNumber, "bank_account_number", 100},
		{in.notes, "notes", 2000},
	} {
		if utf8.RuneCountInString(check.val) > check.limit || strings.ContainsRune(check.val, 0) {
			return vendorFields{}, fieldProblem("validation_failed", fmt.Sprintf("Field must be valid text of up to %d characters", check.limit), check.field)
		}
	}
	if in.email != "" {
		if addr, err := mail.ParseAddress(in.email); err != nil || addr.Address != in.email {
			return vendorFields{}, fieldProblem("validation_failed", "Provide a valid email address", "email")
		}
	}
	if in.terms < 0 {
		return vendorFields{}, fieldProblem("validation_failed", "Payment terms days cannot be negative", "payment_terms_days")
	}
	return in, nil
}

func duplicateVendorTINWarnings(ctx context.Context, q *partnerssql.Queries, companyID uuid.UUID, tin string, excludeID *uuid.UUID) ([]string, error) {
	if tin == "" {
		return []string{}, nil
	}
	dup, err := q.HasDuplicateVendorTIN(ctx, partnerssql.HasDuplicateVendorTINParams{
		CompanyID: companyID, Tin: tin, ID: excludeID,
	})
	if err != nil {
		return nil, err
	}
	if dup {
		return []string{"Another vendor in this company already uses this TIN"}, nil
	}
	return []string{}, nil
}

func getVendorRow(ctx context.Context, q *partnerssql.Queries, companyID, id uuid.UUID) (partnerssql.PartnersVendor, error) {
	row, err := q.GetVendor(ctx, partnerssql.GetVendorParams{CompanyID: companyID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return partnerssql.PartnersVendor{}, errVendorNotFound
	}
	return row, err
}

func vendorFrom(row partnerssql.PartnersVendor, warnings []string) Vendor {
	if warnings == nil {
		warnings = []string{}
	}
	return Vendor{
		ID:                       row.ID,
		CompanyID:                row.CompanyID,
		Code:                     row.Code,
		Name:                     row.Name,
		TIN:                      row.Tin,
		VATRegistrationNumber:    row.VatRegistrationNumber,
		ContactName:              row.ContactName,
		Phone:                    row.Phone,
		Email:                    row.Email,
		Address:                  row.Address,
		BankName:                 row.BankName,
		BankAccountNumber:        row.BankAccountNumber,
		PaymentTermsDays:         row.PaymentTermsDays,
		DefaultWithholdingRateID: row.DefaultWithholdingRateID,
		IsActive:                 row.IsActive,
		Notes:                    row.Notes,
		CreatedBy:                row.CreatedBy,
		CreatedAt:                row.CreatedAt.Time,
		UpdatedAt:                row.UpdatedAt.Time,
		Warnings:                 warnings,
	}
}

func vendorSnapshot(v Vendor) audit.Snapshot {
	return audit.Snapshot{
		"code":                        v.Code,
		"name":                        v.Name,
		"tin":                         v.TIN,
		"vat_registration_number":     v.VATRegistrationNumber,
		"contact_name":                v.ContactName,
		"phone":                       v.Phone,
		"email":                       v.Email,
		"address":                     v.Address,
		"bank_name":                   v.BankName,
		"bank_account_number":         v.BankAccountNumber,
		"payment_terms_days":          v.PaymentTermsDays,
		"default_withholding_rate_id": v.DefaultWithholdingRateID,
		"is_active":                   v.IsActive,
		"notes":                       v.Notes,
	}
}

func recordVendorAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "vendor", EntityID: entityID, Action: action, Before: before, After: after,
	})
}
