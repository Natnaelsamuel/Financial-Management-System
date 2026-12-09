package accounting

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

type FiscalYear struct {
	ID        uuid.UUID  `json:"id"`
	CompanyID uuid.UUID  `json:"company_id"`
	Name      string     `json:"name"`
	StartDate string     `json:"start_date"`
	EndDate   string     `json:"end_date"`
	Status    string     `json:"status"`
	ClosedBy  *uuid.UUID `json:"closed_by"`
	ClosedAt  *time.Time `json:"closed_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type FiscalYearDetail struct {
	FiscalYear
	Periods []FiscalPeriod `json:"periods"`
}

type FiscalPeriod struct {
	ID           uuid.UUID  `json:"id"`
	CompanyID    uuid.UUID  `json:"company_id"`
	FiscalYearID uuid.UUID  `json:"fiscal_year_id"`
	Number       int32      `json:"number"`
	Name         string     `json:"name"`
	StartDate    string     `json:"start_date"`
	EndDate      string     `json:"end_date"`
	Status       string     `json:"status"`
	ClosedBy     *uuid.UUID `json:"closed_by"`
	ClosedAt     *time.Time `json:"closed_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (s *Service) ListFiscalYears(ctx context.Context, identity auth.Identity, page, size int32) (Page[FiscalYear], error) {
	result := Page[FiscalYear]{Items: []FiscalYear{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := accountingsql.New(tx).ListFiscalYears(ctx, accountingsql.ListFiscalYearsParams{
			CompanyID: identity.CompanyID, PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, fiscalYearFrom(row))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetFiscalYear(ctx context.Context, identity auth.Identity, id uuid.UUID) (FiscalYearDetail, error) {
	var result FiscalYearDetail
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		year, err := getFiscalYear(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result.FiscalYear = fiscalYearFrom(year)
		result.Periods, err = listFiscalPeriods(ctx, q, accountingsql.ListFiscalPeriodsParams{CompanyID: identity.CompanyID, FiscalYearID: id})
		return err
	})
	return result, err
}

func (s *Service) ListFiscalPeriods(ctx context.Context, identity auth.Identity, yearID uuid.UUID, page, size int32) (Page[FiscalPeriod], error) {
	result := Page[FiscalPeriod]{Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		if _, err := getFiscalYear(ctx, q, identity.CompanyID, yearID); err != nil {
			return err
		}
		var err error
		result.Items, err = listFiscalPeriods(ctx, q, accountingsql.ListFiscalPeriodsParams{
			CompanyID: identity.CompanyID, FiscalYearID: yearID, PageSize: &size, PageOffset: int64(page-1) * int64(size),
		})
		return err
	})
	return result, err
}

func (s *Service) CreateFiscalYear(ctx context.Context, identity auth.Identity, input NewFiscalYear) (FiscalYearDetail, error) {
	year, err := prepareFiscalYear(input)
	if err != nil {
		return FiscalYearDetail{}, err
	}
	companyID := identity.CompanyID
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = identity.UserID, company.Admin
	ctx = audit.WithActor(ctx, actor)
	var result FiscalYearDetail
	// WithAdminTx locks the company before reading the latest year, including for the first year.
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		lastEnd, err := q.LatestFiscalYearEnd(ctx, companyID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if lastEnd.Valid && !year.start.Equal(lastEnd.Time.AddDate(0, 0, 1)) {
			return fieldProblem("conflict", "Start date must be the day after the latest fiscal year ends", "start_date")
		}
		row, err := q.CreateFiscalYear(ctx, accountingsql.CreateFiscalYearParams{
			CompanyID: companyID, Name: year.name,
			StartDate: pgtype.Date{Time: year.start, Valid: true}, EndDate: pgtype.Date{Time: year.end, Valid: true},
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23P01" && pgErr.ConstraintName == "fiscal_years_no_overlap" {
				return fieldProblem("conflict", "Fiscal years cannot overlap", "start_date")
			}
			return err
		}
		result.FiscalYear = fiscalYearFrom(row)
		if err := audit.Record(ctx, tx, audit.Entry{
			CompanyID: companyID, Action: "fiscal_year_created", EntityType: "fiscal_year", EntityID: row.ID, After: result.snapshot(),
		}); err != nil {
			return err
		}
		result.Periods = make([]FiscalPeriod, 0, len(year.periods))
		for i, period := range year.periods {
			row, err := q.CreateFiscalPeriod(ctx, accountingsql.CreateFiscalPeriodParams{
				CompanyID: companyID, FiscalYearID: result.ID, Number: int32(i + 1), Name: period.name,
				StartDate: pgtype.Date{Time: period.start, Valid: true}, EndDate: pgtype.Date{Time: period.end, Valid: true},
			})
			if err != nil {
				return err
			}
			created := fiscalPeriodFrom(row)
			if err := audit.Record(ctx, tx, audit.Entry{
				CompanyID: companyID, Action: "fiscal_period_created", EntityType: "fiscal_period", EntityID: created.ID, After: created.snapshot(),
			}); err != nil {
				return err
			}
			result.Periods = append(result.Periods, created)
		}
		return nil
	})
	if err != nil {
		return FiscalYearDetail{}, err
	}
	return result, nil
}

func getFiscalYear(ctx context.Context, q *accountingsql.Queries, companyID, yearID uuid.UUID) (accountingsql.AccountingFiscalYear, error) {
	row, err := q.GetFiscalYear(ctx, accountingsql.GetFiscalYearParams{CompanyID: companyID, ID: yearID})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, problem("not_found", "Fiscal year not found")
	}
	return row, err
}

func listFiscalPeriods(ctx context.Context, q *accountingsql.Queries, params accountingsql.ListFiscalPeriodsParams) ([]FiscalPeriod, error) {
	rows, err := q.ListFiscalPeriods(ctx, params)
	if err != nil {
		return nil, err
	}
	periods := make([]FiscalPeriod, 0, len(rows))
	for _, row := range rows {
		periods = append(periods, fiscalPeriodFrom(row))
	}
	return periods, nil
}

func fiscalYearFrom(row accountingsql.AccountingFiscalYear) FiscalYear {
	return FiscalYear{
		ID: row.ID, CompanyID: row.CompanyID, Name: row.Name, Status: row.Status,
		StartDate: row.StartDate.Time.Format(time.DateOnly), EndDate: row.EndDate.Time.Format(time.DateOnly),
		ClosedBy: row.ClosedBy, ClosedAt: fiscalClosedAt(row.ClosedAt), CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
}

func fiscalPeriodFrom(row accountingsql.AccountingFiscalPeriod) FiscalPeriod {
	return FiscalPeriod{
		ID: row.ID, CompanyID: row.CompanyID, FiscalYearID: row.FiscalYearID, Number: row.Number, Name: row.Name, Status: row.Status,
		StartDate: row.StartDate.Time.Format(time.DateOnly), EndDate: row.EndDate.Time.Format(time.DateOnly),
		ClosedBy: row.ClosedBy, ClosedAt: fiscalClosedAt(row.ClosedAt), CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
}

func fiscalClosedAt(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	utc := value.Time.UTC()
	return &utc
}

func (year FiscalYear) snapshot() audit.Snapshot {
	return audit.Snapshot{
		"id": year.ID, "company_id": year.CompanyID, "name": year.Name, "start_date": year.StartDate, "end_date": year.EndDate, "status": year.Status,
		"closed_by": year.ClosedBy, "closed_at": year.ClosedAt, "created_at": year.CreatedAt, "updated_at": year.UpdatedAt,
	}
}

func (period FiscalPeriod) snapshot() audit.Snapshot {
	return audit.Snapshot{
		"id": period.ID, "company_id": period.CompanyID, "fiscal_year_id": period.FiscalYearID, "number": period.Number, "name": period.Name,
		"start_date": period.StartDate, "end_date": period.EndDate, "status": period.Status,
		"closed_by": period.ClosedBy, "closed_at": period.ClosedAt, "created_at": period.CreatedAt, "updated_at": period.UpdatedAt,
	}
}
