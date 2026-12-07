package company

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company/companysql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
)

const ErrStatusConflict Error = "company_status_conflict"

type PlatformCompanyPage struct {
	Items    []Company `json:"items"`
	Page     int32     `json:"page"`
	PageSize int32     `json:"page_size"`
}

type PlatformCompany struct {
	Company
	MemberCount       int64 `json:"member_count"`
	ActiveMemberCount int64 `json:"active_member_count"`
}

type statusAction string

const (
	approveCompany    statusAction = "company_approved"
	rejectCompany     statusAction = "company_rejected"
	suspendCompany    statusAction = "company_suspended"
	reactivateCompany statusAction = "company_reactivated"
)

type statusChange struct {
	Action statusAction
	Status string
	Reason string
}

func (s *Service) withPlatformTx(ctx context.Context, fn func(pgx.Tx) error) error {
	actor := audit.ActorFrom(ctx)
	if !actor.IsPlatform || actor.UserID == uuid.Nil {
		return ErrForbidden
	}
	return s.db.WithTx(ctx, db.TxOptions{UserID: actor.UserID.String(), Platform: true}, fn)
}

func (s *Service) listPlatformCompanies(ctx context.Context, status string, page, size int32) (PlatformCompanyPage, error) {
	result := PlatformCompanyPage{Items: []Company{}, Page: page, PageSize: size}
	var filter *string
	switch status {
	case "pending_approval", "trial", "active", "suspended", "rejected":
		filter = &status
	case "":
	default:
		return result, ErrValidation
	}
	err := s.withPlatformTx(ctx, func(tx pgx.Tx) error {
		rows, err := companysql.New(tx).ListPlatformCompanies(ctx, companysql.ListPlatformCompaniesParams{
			Status: text(filter), PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, companyFrom(row))
		}
		return audit.Record(ctx, tx, audit.Entry{Action: "platform_companies_listed", EntityType: "company"})
	})
	return result, err
}

func (s *Service) getPlatformCompany(ctx context.Context, id uuid.UUID) (PlatformCompany, error) {
	var result PlatformCompany
	err := s.withPlatformTx(ctx, func(tx pgx.Tx) error {
		q := companysql.New(tx)
		row, err := q.GetPlatformCompany(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		counts, err := q.PlatformMemberCounts(ctx, id)
		if err != nil {
			return err
		}
		result = PlatformCompany{Company: companyFrom(row), MemberCount: counts.MemberCount, ActiveMemberCount: counts.ActiveMemberCount}
		return audit.Record(ctx, tx, audit.Entry{
			CompanyID: id, Action: "platform_company_viewed", EntityType: "company", EntityID: id,
		})
	})
	return result, err
}

func (s *Service) changePlatformStatus(ctx context.Context, id uuid.UUID, change statusChange, accounts Accounts, mailer email.Sender) (Company, error) {
	var result Company
	if change.Action == approveCompany && change.Status != "trial" && change.Status != "active" {
		return result, ErrValidation
	}
	change.Reason = strings.TrimSpace(change.Reason)
	if change.Action == rejectCompany && (change.Reason == "" || utf8.RuneCountInString(change.Reason) > 2000 || strings.ContainsRune(change.Reason, 0)) {
		return result, ErrValidation
	}
	err := s.withPlatformTx(ctx, func(tx pgx.Tx) error {
		q := companysql.New(tx)
		before, err := q.LockPlatformCompany(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		next, err := nextCompanyStatus(before, change)
		if err != nil {
			return err
		}
		params := companysql.SetPlatformCompanyStatusParams{CompanyID: id, Status: next}
		if change.Action == rejectCompany {
			params.Reason = text(&change.Reason)
		}
		after, err := q.SetPlatformCompanyStatus(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrStatusConflict
		}
		if err != nil {
			return err
		}
		result = companyFrom(after)
		if err := audit.Record(ctx, tx, audit.Entry{
			CompanyID: id, Action: string(change.Action), EntityType: "company", EntityID: id,
			Before: companySnapshot(companyFrom(before)), After: companySnapshot(result),
		}); err != nil {
			return err
		}
		if change.Action == approveCompany || change.Action == rejectCompany {
			return notifyApplicant(ctx, tx, q, accounts, mailer, result)
		}
		return nil
	})
	return result, err
}

func nextCompanyStatus(current companysql.CompanyCompany, change statusChange) (string, error) {
	switch change.Action {
	case approveCompany, rejectCompany:
		if current.Status == "pending_approval" {
			if change.Action == approveCompany {
				return change.Status, nil
			}
			return "rejected", nil
		}
	case suspendCompany:
		if current.Status == "trial" || current.Status == "active" {
			return "suspended", nil
		}
	case reactivateCompany:
		if current.Status == "suspended" {
			if current.StatusBeforeSuspension.Valid {
				return current.StatusBeforeSuspension.String, nil
			}
			return "active", nil
		}
	}
	return "", ErrStatusConflict
}

func notifyApplicant(ctx context.Context, tx pgx.Tx, q *companysql.Queries, accounts Accounts, mailer email.Sender, company Company) error {
	// Registration creates the applicant's membership before any invitations exist.
	applicant, err := q.CompanyApplicant(ctx, company.ID)
	if err != nil {
		return err
	}
	profiles, err := accounts.FindUsers(ctx, tx, []uuid.UUID{applicant})
	if err != nil {
		return err
	}
	profile, found := profiles[applicant]
	if !found {
		return errors.New("company applicant not found")
	}
	message := email.Message{
		To: profile.Email, Subject: "Company registration approved",
		Body: fmt.Sprintf("Your registration for %s was approved. Company status is %s. Sign in to complete setup.", company.Name, company.Status),
	}
	if company.Status == "rejected" {
		message.Subject = "Company registration rejected"
		message.Body = fmt.Sprintf("Your registration for %s was rejected.\r\n\r\nReason: %s\r\n\r\nYou can sign in and submit a new registration.", company.Name, valueOr(company.RejectionReason, ""))
	}
	if err := mailer.Send(ctx, message); err != nil {
		return ErrCompanyMail
	}
	return nil
}
