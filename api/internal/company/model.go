package company

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company/companysql"
)

const (
	Admin           = "admin"
	Finance         = "finance"
	PostingRealtime = "realtime"
	PostingBatch    = "batch"
)

type Fields struct {
	Name                      *string `json:"name" validate:"omitempty,min=1,max=200"`
	TIN                       *string `json:"tin" validate:"omitempty,max=50"`
	Address                   *string `json:"address" validate:"omitempty,max=500"`
	ContactPhone              *string `json:"contact_phone" validate:"omitempty,max=50"`
	RegistrationNotes         *string `json:"registration_notes" validate:"omitempty,max=2000"`
	BaseCurrency              *string `json:"base_currency" validate:"omitempty,len=3,alpha,uppercase"`
	FiscalYearStartMonth      *int32  `json:"fiscal_year_start_month" validate:"omitempty,min=1,max=12"`
	CalendarType              *string `json:"calendar_type" validate:"omitempty,oneof=gregorian ethiopian"`
	AccountingMethod          *string `json:"accounting_method" validate:"omitempty,oneof=accrual cash"`
	Language                  *string `json:"language" validate:"omitempty,min=2,max=16"`
	FinanceCanViewAllActivity *bool   `json:"finance_can_view_all_activity"`
	PostingMode               *string `json:"posting_mode" validate:"omitempty,oneof=realtime batch"`
	BatchRequiresSecondPoster *bool   `json:"batch_requires_second_poster"`
}

type RegistrationFields struct {
	Name              string `json:"name" validate:"required,max=200"`
	TIN               string `json:"tin" validate:"max=50"`
	Address           string `json:"address" validate:"max=500"`
	ContactPhone      string `json:"contact_phone" validate:"max=50"`
	RegistrationNotes string `json:"registration_notes" validate:"max=2000"`
}

type Company struct {
	ID                        uuid.UUID  `json:"id"`
	Name                      string     `json:"name"`
	TIN                       string     `json:"tin"`
	Address                   string     `json:"address"`
	ContactPhone              string     `json:"contact_phone"`
	RegistrationNotes         string     `json:"registration_notes"`
	BaseCurrency              string     `json:"base_currency"`
	FiscalYearStartMonth      int32      `json:"fiscal_year_start_month"`
	CalendarType              string     `json:"calendar_type"`
	AccountingMethod          string     `json:"accounting_method"`
	Language                  string     `json:"language"`
	FinanceCanViewAllActivity bool       `json:"finance_can_view_all_activity"`
	PostingMode               string     `json:"posting_mode"`
	BatchRequiresSecondPoster bool       `json:"batch_requires_second_poster"`
	Status                    string     `json:"status"`
	ReviewedBy                *uuid.UUID `json:"reviewed_by"`
	ReviewedAt                *time.Time `json:"reviewed_at"`
	RejectionReason           *string    `json:"rejection_reason"`
	PlanID                    *uuid.UUID `json:"plan_id"`
	CreatedAt                 time.Time  `json:"created_at"`
	UpdatedAt                 time.Time  `json:"updated_at"`
	accountingSetupFields     int32
}

type MemberCompany struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Status string    `json:"status"`
	Role   string    `json:"role"`
}

type CompanyPage struct {
	Items    []MemberCompany `json:"items"`
	Page     int32           `json:"page"`
	PageSize int32           `json:"page_size"`
}

type Membership struct {
	Company Company
	Role    string
}

func companyFrom(row companysql.CompanyCompany) Company {
	result := Company{
		ID: row.ID, Name: row.Name, TIN: row.Tin, Address: row.Address, ContactPhone: row.ContactPhone,
		RegistrationNotes: row.RegistrationNotes, BaseCurrency: row.BaseCurrency,
		FiscalYearStartMonth: row.FiscalYearStartMonth, CalendarType: row.CalendarType,
		AccountingMethod: row.AccountingMethod, Language: row.Language,
		FinanceCanViewAllActivity: row.FinanceCanViewAllActivity, Status: row.Status,
		PostingMode: row.PostingMode, BatchRequiresSecondPoster: row.BatchRequiresSecondPoster,
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		accountingSetupFields: row.AccountingSetupFields,
	}
	if row.ReviewedBy.Valid {
		reviewer := uuid.UUID(row.ReviewedBy.Bytes)
		result.ReviewedBy = &reviewer
	}
	if row.ReviewedAt.Valid {
		reviewed := row.ReviewedAt.Time.UTC()
		result.ReviewedAt = &reviewed
	}
	if row.RejectionReason.Valid {
		result.RejectionReason = &row.RejectionReason.String
	}
	if row.PlanID.Valid {
		plan := uuid.UUID(row.PlanID.Bytes)
		result.PlanID = &plan
	}
	return result
}

func valueOr[T any](value *T, fallback T) T {
	if value != nil {
		return *value
	}
	return fallback
}

func text(value *string) pgtype.Text {
	return pgtype.Text{String: valueOr(value, ""), Valid: value != nil}
}

func (f Fields) updateParams(companyID, userID uuid.UUID) companysql.UpdateCompanyParams {
	return companysql.UpdateCompanyParams{
		CompanyID: companyID, UserID: userID, Name: text(f.Name), Tin: text(f.TIN), Address: text(f.Address),
		ContactPhone: text(f.ContactPhone), RegistrationNotes: text(f.RegistrationNotes),
		BaseCurrency: text(f.BaseCurrency), CalendarType: text(f.CalendarType),
		AccountingMethod: text(f.AccountingMethod), Language: text(f.Language),
		FiscalYearStartMonth:      pgtype.Int4{Int32: valueOr(f.FiscalYearStartMonth, 0), Valid: f.FiscalYearStartMonth != nil},
		FinanceCanViewAllActivity: pgtype.Bool{Bool: valueOr(f.FinanceCanViewAllActivity, false), Valid: f.FinanceCanViewAllActivity != nil},
		PostingMode:               text(f.PostingMode),
		BatchRequiresSecondPoster: pgtype.Bool{Bool: valueOr(f.BatchRequiresSecondPoster, false), Valid: f.BatchRequiresSecondPoster != nil},
		AccountingSetupFields:     setupFields(f.FiscalYearStartMonth != nil, f.CalendarType != nil, f.AccountingMethod != nil, f.BaseCurrency != nil),
	}
}
