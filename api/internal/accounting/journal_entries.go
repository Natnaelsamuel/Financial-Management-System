package accounting

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

type journalFilters struct {
	status    string
	from, to  pgtype.Date
	accountID *uuid.UUID
	search    string
}

var errJournalNotFound = problem("not_found", "Journal entry not found")

func parseJournalFilters(query url.Values) (journalFilters, error) {
	filters := journalFilters{status: query.Get("status"), search: strings.TrimSpace(query.Get("q"))}
	switch filters.status {
	case "", "draft", "posted":
	default:
		return journalFilters{}, fieldProblem("validation_failed", "Status must be draft or posted", "status")
	}
	if value := query.Get("from"); value != "" {
		date, err := parseGregorianDate(value, "from")
		if err != nil {
			return journalFilters{}, err
		}
		filters.from = pgtype.Date{Time: date, Valid: true}
	}
	if value := query.Get("to"); value != "" {
		date, err := parseGregorianDate(value, "to")
		if err != nil {
			return journalFilters{}, err
		}
		filters.to = pgtype.Date{Time: date, Valid: true}
	}
	if filters.from.Valid && filters.to.Valid && filters.to.Time.Before(filters.from.Time) {
		return journalFilters{}, fieldProblem("validation_failed", "End date must be on or after the start date", "to")
	}
	if value := query.Get("account_id"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil {
			return journalFilters{}, fieldProblem("validation_failed", "Provide a valid account ID", "account_id")
		}
		filters.accountID = &id
	}
	if strings.ContainsRune(filters.search, 0) {
		return journalFilters{}, fieldProblem("validation_failed", "Search must be valid text", "q")
	}
	return filters, nil
}

func (s *Service) listJournalEntries(ctx context.Context, identity auth.Identity, filters journalFilters, page, size int32) (Page[JournalEntry], error) {
	result := Page[JournalEntry]{Items: []JournalEntry{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := accountingsql.New(tx).ListJournalEntries(ctx, accountingsql.ListJournalEntriesParams{
			CompanyID: identity.CompanyID, Status: filters.status, FromDate: filters.from, ToDate: filters.to,
			AccountID: filters.accountID, SearchText: filters.search, PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, journalEntryFrom(row.AccountingJournalEntry, row.TotalDebit, row.TotalCredit, row.IsBalanced))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetJournalEntry(ctx context.Context, identity auth.Identity, id uuid.UUID) (JournalEntryDetail, error) {
	var result JournalEntryDetail
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		var err error
		result, err = getJournalEntry(ctx, accountingsql.New(tx), identity.CompanyID, id)
		return err
	})
	return result, err
}

func getLockedJournalEntry(ctx context.Context, q *accountingsql.Queries, companyID, id uuid.UUID) (JournalEntryDetail, error) {
	_, err := q.LockJournalEntry(ctx, accountingsql.LockJournalEntryParams{CompanyID: companyID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return JournalEntryDetail{}, errJournalNotFound
	}
	if err != nil {
		return JournalEntryDetail{}, err
	}
	return getJournalEntry(ctx, q, companyID, id)
}

func getJournalEntry(ctx context.Context, q *accountingsql.Queries, companyID, id uuid.UUID) (JournalEntryDetail, error) {
	// One statement keeps the header, lines, and totals on the same snapshot during draft replacement.
	row, err := q.GetJournalEntry(ctx, accountingsql.GetJournalEntryParams{CompanyID: companyID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return JournalEntryDetail{}, errJournalNotFound
	}
	if err != nil {
		return JournalEntryDetail{}, err
	}
	entry := JournalEntryDetail{JournalEntry: journalEntryFrom(row.AccountingJournalEntry, row.TotalDebit, row.TotalCredit, row.IsBalanced)}
	if err := json.Unmarshal(row.Lines, &entry.Lines); err != nil {
		return JournalEntryDetail{}, err
	}
	return entry, nil
}
