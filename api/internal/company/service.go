package company

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company/companysql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrValidation      Error = "validation_failed"
	ErrCompanyRequired Error = "active_company_required"
	ErrMembership      Error = "membership_inactive"
	ErrForbidden       Error = "forbidden"
	ErrPending         Error = "company_pending_approval"
	ErrRejected        Error = "company_rejected"
	ErrSuspended       Error = "company_suspended"
	ErrOpenBatches     Error = "open_batches_exist"
)

type Service struct {
	db               *db.Pool
	approvalRequired bool
}

func NewService(pool *db.Pool, approvalRequired bool) *Service {
	return &Service{db: pool, approvalRequired: approvalRequired}
}

func (s *Service) Register(ctx context.Context, userID uuid.UUID, fields RegistrationFields) (Company, error) {
	var company Company
	name := strings.TrimSpace(fields.Name)
	if name == "" {
		return company, ErrValidation
	}
	id := uuid.New()
	status := "pending_approval"
	if !s.approvalRequired {
		status = "trial"
	}
	err := s.db.WithTx(ctx, db.TxOptions{CompanyID: id.String(), UserID: userID.String()}, func(tx pgx.Tx) error {
		q := companysql.New(tx)
		row, err := q.RegisterCompany(ctx, companysql.RegisterCompanyParams{
			ID: id, Name: name, Tin: strings.TrimSpace(fields.TIN), Address: strings.TrimSpace(fields.Address),
			ContactPhone: fields.ContactPhone, RegistrationNotes: fields.RegistrationNotes, Status: status,
		})
		if err != nil {
			return err
		}
		if err := q.CreateInitialMembership(ctx, companysql.CreateInitialMembershipParams{CompanyID: id, UserID: userID}); err != nil {
			return err
		}
		company = companyFrom(row)
		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = userID, Admin
		return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
			Action: "company_registered", CompanyID: company.ID, EntityType: "company", EntityID: company.ID,
			After: companySnapshot(company),
		})
	})
	return company, err
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, page, size int32) (CompanyPage, error) {
	result := CompanyPage{Items: []MemberCompany{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, db.TxOptions{UserID: userID.String()}, func(tx pgx.Tx) error {
		rows, err := companysql.New(tx).ListMyCompanies(ctx, companysql.ListMyCompaniesParams{
			PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, MemberCompany(row))
		}
		return nil
	})
	return result, err
}

func (s *Service) ResolveCompanyRole(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	return companysql.New(tx).ResolveCompanyRole(ctx, id)
}

func (s *Service) Membership(ctx context.Context, identity auth.Identity) (Membership, error) {
	if identity.CompanyID == uuid.Nil {
		return Membership{}, ErrCompanyRequired
	}
	var membership Membership
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		row, err := companysql.New(tx).CompanyForMember(ctx, companysql.CompanyForMemberParams{
			ID: identity.CompanyID, UserID: identity.UserID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMembership
		}
		if err != nil {
			return err
		}
		membership = Membership{Company: companyFrom(row.CompanyCompany), Role: row.Role}
		return nil
	})
	return membership, err
}

func (s *Service) Update(ctx context.Context, identity auth.Identity, fields Fields) (Company, error) {
	if fields == (Fields{}) {
		return Company{}, ErrValidation
	}
	if fields.Name != nil {
		name := strings.TrimSpace(*fields.Name)
		if name == "" {
			return Company{}, ErrValidation
		}
		fields.Name = &name
	}
	var result Company
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := companysql.New(tx)
		old, err := q.LockCompanyForMember(ctx, companysql.LockCompanyForMemberParams{ID: identity.CompanyID, UserID: identity.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMembership
		}
		if err != nil {
			return err
		}
		if err := usableCompany(old.CompanyCompany.Status); err != nil {
			return err
		}
		if old.Role != Admin {
			return ErrForbidden
		}
		row, err := q.UpdateCompany(ctx, fields.updateParams(identity.CompanyID, identity.UserID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrForbidden
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "company_open_journal_batches" {
			return ErrOpenBatches
		}
		if err != nil {
			return err
		}
		result = companyFrom(row)
		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, old.Role
		return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
			Action: "company_updated", CompanyID: result.ID, EntityType: "company", EntityID: result.ID,
			Before: companySnapshot(companyFrom(old.CompanyCompany)), After: companySnapshot(result),
		})
	})
	return result, err
}

func companySnapshot(c Company) audit.Snapshot {
	return audit.Snapshot{
		"id": c.ID, "name": c.Name, "tin": c.TIN, "address": c.Address, "contact_phone": c.ContactPhone,
		"registration_notes": c.RegistrationNotes, "base_currency": c.BaseCurrency, "fiscal_year_start_month": c.FiscalYearStartMonth,
		"calendar_type": c.CalendarType, "accounting_method": c.AccountingMethod, "language": c.Language,
		"finance_can_view_all_activity": c.FinanceCanViewAllActivity, "status": c.Status, "reviewed_by": c.ReviewedBy,
		"posting_mode": c.PostingMode, "batch_requires_second_poster": c.BatchRequiresSecondPoster,
		"reviewed_at": c.ReviewedAt, "rejection_reason": c.RejectionReason, "plan_id": c.PlanID,
		"created_at": c.CreatedAt, "updated_at": c.UpdatedAt,
		"accounting_settings_complete": companySetup(c).Steps.AccountingSettings,
	}
}

type PostingSettings struct {
	Mode                 string
	RequiresSecondPoster bool
}

func GetPostingSettings(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (PostingSettings, error) {
	row, err := companysql.New(tx).GetPostingSettings(ctx, companyID)
	return PostingSettings{Mode: row.PostingMode, RequiresSecondPoster: row.BatchRequiresSecondPoster}, err
}

func usableCompany(status string) error {
	switch status {
	case "active", "trial":
		return nil
	case "pending_approval":
		return ErrPending
	case "rejected":
		return ErrRejected
	case "suspended":
		return ErrSuspended
	default:
		return ErrForbidden
	}
}
