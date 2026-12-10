package accounting

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

func (s *Service) getOpeningBalance(ctx context.Context, identity auth.Identity) (JournalEntryDetail, error) {
	var entry JournalEntryDetail
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		id, err := q.GetCurrentOpeningBalanceID(ctx, identity.CompanyID)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem("not_found", "No current opening balance entry")
		}
		if err != nil {
			return err
		}
		entry, err = getJournalEntry(ctx, q, identity.CompanyID, id)
		return err
	})
	return entry, err
}

func (s *Service) importOpeningBalances(ctx context.Context, identity auth.Identity, openingDate, content string, dryRun bool) (openingBalancePreview, JournalEntryDetail, error) {
	date, err := parseGregorianDate(openingDate, "opening_date")
	if err != nil {
		return openingBalancePreview{}, JournalEntryDetail{}, err
	}
	rows, err := parseOpeningBalanceCSV(content)
	if err != nil {
		return openingBalancePreview{}, JournalEntryDetail{}, err
	}
	var preview openingBalancePreview
	var entry JournalEntryDetail
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		draft := journalDraft{
			sourceType: "opening_balance", description: "Opening balances", date: pgtype.Date{Time: date, Valid: true},
		}
		period, err := q.FindPostingPeriod(ctx, accountingsql.FindPostingPeriodParams{CompanyID: identity.CompanyID, EntryDate: draft.date})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return fieldProblem("validation_failed", "A fiscal period must contain the opening date", "opening_date")
		case err != nil:
			return err
		case period.Status != fiscalOpen:
			return fieldProblem("period_closed", "The fiscal period is closed", "opening_date")
		}
		chart, err := q.ChartAccounts(ctx, identity.CompanyID)
		if err != nil {
			return err
		}
		preview, draft.lines = planOpeningBalances(openingDate, rows, chart)
		if dryRun {
			return nil
		}
		if !preview.CanImport {
			return openingBalanceRowErrors(preview.Rows)
		}
		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		entry, err = (Poster{}).saveDraft(audit.WithActor(ctx, actor), tx, identity, uuid.Nil, 0, draft)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "journal_entries_company_opening_balance_key" {
			return problem("conflict", "Delete or reverse the current opening balance entry before importing again")
		}
		return err
	})
	return preview, entry, err
}

func openingBalanceRowErrors(rows []openingBalanceRow) error {
	var details []map[string]any
	for _, row := range rows {
		if len(row.Errors) != 0 {
			details = append(details, map[string]any{"line": row.Line, "account_code": row.AccountCode, "errors": row.Errors})
		}
	}
	return detailedError{issue: problem("validation_failed", "Correct the CSV row errors before importing"), details: details}
}
