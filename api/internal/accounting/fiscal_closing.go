package accounting

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

const (
	fiscalOpen   = "open"
	fiscalClosed = "closed"
)

func (s *Service) setFiscalYearStatus(ctx context.Context, identity auth.Identity, id uuid.UUID, status, reason string) (FiscalYearDetail, error) {
	reason, err := fiscalReopenReason(status, reason)
	if err != nil {
		return FiscalYearDetail{}, err
	}
	companyID := identity.CompanyID
	ctx = fiscalAdminContext(ctx, identity)
	var result FiscalYearDetail
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		current, err := getFiscalYear(ctx, q, companyID, id)
		if err != nil {
			return err
		}
		if current.Status == status {
			return problem("conflict", "Fiscal year is already "+status)
		}
		periods, err := listFiscalPeriods(ctx, q, accountingsql.ListFiscalPeriodsParams{CompanyID: companyID, FiscalYearID: id})
		if err != nil {
			return err
		}
		if status == fiscalClosed {
			for _, period := range periods {
				if period.Status != fiscalClosed {
					return problem("conflict", "Close all fiscal periods before closing the fiscal year")
				}
			}
		}
		updated, err := q.UpdateFiscalYearStatus(ctx, accountingsql.UpdateFiscalYearStatusParams{
			CompanyID: companyID, ID: id, Status: status, UserID: identity.UserID,
		})
		if err != nil {
			return err
		}
		result = FiscalYearDetail{FiscalYear: fiscalYearFrom(updated), Periods: periods}
		return recordFiscalStatusChange(ctx, tx, audit.Entry{
			CompanyID: companyID, EntityType: "fiscal_year", EntityID: id,
			Before: fiscalYearFrom(current).snapshot(), After: result.snapshot(),
		}, status, reason)
	})
	return result, err
}

func (s *Service) setFiscalPeriodStatus(ctx context.Context, identity auth.Identity, id uuid.UUID, status, reason string) (FiscalPeriod, error) {
	reason, err := fiscalReopenReason(status, reason)
	if err != nil {
		return FiscalPeriod{}, err
	}
	companyID := identity.CompanyID
	ctx = fiscalAdminContext(ctx, identity)
	var result FiscalPeriod
	// The company lock serializes the draft check with saves and posts and the year check with year status changes.
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		current, err := q.GetFiscalPeriod(ctx, accountingsql.GetFiscalPeriodParams{CompanyID: companyID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return problem("not_found", "Fiscal period not found")
		}
		if err != nil {
			return err
		}
		if current.Status == status {
			return problem("conflict", "Fiscal period is already "+status)
		}
		if status == fiscalClosed {
			if err := checkFiscalPeriodDrafts(ctx, q, current); err != nil {
				return err
			}
		} else {
			year, err := getFiscalYear(ctx, q, companyID, current.FiscalYearID)
			if err != nil {
				return err
			}
			if year.Status == fiscalClosed {
				return problem("conflict", "Reopen the fiscal year before reopening this period")
			}
		}
		updated, err := q.UpdateFiscalPeriodStatus(ctx, accountingsql.UpdateFiscalPeriodStatusParams{
			CompanyID: companyID, ID: id, Status: status, UserID: identity.UserID,
		})
		if err != nil {
			return err
		}
		result = fiscalPeriodFrom(updated)
		return recordFiscalStatusChange(ctx, tx, audit.Entry{
			CompanyID: companyID, EntityType: "fiscal_period", EntityID: id,
			Before: fiscalPeriodFrom(current).snapshot(), After: result.snapshot(),
		}, status, reason)
	})
	return result, err
}

func checkFiscalPeriodDrafts(ctx context.Context, q *accountingsql.Queries, period accountingsql.AccountingFiscalPeriod) error {
	drafts, err := q.ListFiscalPeriodDrafts(ctx, accountingsql.ListFiscalPeriodDraftsParams{
		CompanyID: period.CompanyID, StartDate: period.StartDate, EndDate: period.EndDate,
	})
	if err != nil || len(drafts) == 0 {
		return err
	}
	draftIDs := make([]uuid.UUID, 0, len(drafts))
	batchIDs := []uuid.UUID{}
	batches := make(map[uuid.UUID]struct{})
	for _, draft := range drafts {
		draftIDs = append(draftIDs, draft.ID)
		if draft.BatchID == nil {
			continue
		}
		if _, seen := batches[*draft.BatchID]; !seen {
			batchIDs = append(batchIDs, *draft.BatchID)
			batches[*draft.BatchID] = struct{}{}
		}
	}
	return detailedError{
		issue:   problem("conflict", "Post or remove the listed drafts before closing the fiscal period"),
		details: []map[string]any{{"draft_ids": draftIDs, "batch_ids": batchIDs}},
	}
}

func fiscalReopenReason(status, reason string) (string, error) {
	if status == fiscalClosed {
		return "", nil
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || strings.ContainsRune(reason, 0) {
		return "", fieldProblem("validation_failed", "Provide a valid reopening reason", "reason")
	}
	return reason, nil
}

func fiscalAdminContext(ctx context.Context, identity auth.Identity) context.Context {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = identity.UserID, company.Admin
	return audit.WithActor(ctx, actor)
}

func recordFiscalStatusChange(ctx context.Context, tx pgx.Tx, entry audit.Entry, status, reason string) error {
	entry.Action = entry.EntityType + "_closed"
	if status == fiscalOpen {
		entry.Action = entry.EntityType + "_reopened"
		entry.After["reopen_reason"] = reason
	}
	return audit.Record(ctx, tx, entry)
}
