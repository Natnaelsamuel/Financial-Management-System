package accounting

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

type JournalBatchEntry struct {
	JournalEntryDetail
	ValidationIssues []Error `json:"validation_issues"`
}

type JournalBatchDetail struct {
	JournalBatch
	EntryCount  int                 `json:"entry_count"`
	TotalDebit  string              `json:"total_debit"`
	TotalCredit string              `json:"total_credit"`
	Entries     []JournalBatchEntry `json:"entries"`
}

type batchError struct {
	issue   Error
	details []map[string]any
}

func (err batchError) Error() string { return err.issue.Message }
func (err batchError) Unwrap() error { return err.issue }

type batchItem interface {
	validate(context.Context, *accountingsql.Queries, bool) ([]Error, error)
	post(context.Context, pgx.Tx) (JournalEntryDetail, error)
}

type journalBatchItem struct {
	entry    JournalEntryDetail
	periodID uuid.UUID
}

func (item *journalBatchItem) validate(ctx context.Context, q *accountingsql.Queries, lockAccounts bool) ([]Error, error) {
	periodID, issues, err := validatePosting(ctx, q, item.entry, lockAccounts)
	item.periodID = periodID
	return issues, err
}

func (item *journalBatchItem) post(ctx context.Context, tx pgx.Tx) (JournalEntryDetail, error) {
	return (Poster{}).postValidated(ctx, tx, item.entry, item.periodID)
}

func (s *Service) GetJournalBatch(ctx context.Context, identity auth.Identity, id uuid.UUID) (JournalBatchDetail, error) {
	var result JournalBatchDetail
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		row, err := q.GetJournalBatch(ctx, accountingsql.GetJournalBatchParams{CompanyID: identity.CompanyID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errBatchNotFound
		}
		if err != nil {
			return err
		}
		ids, err := q.GetJournalBatchEntryIDs(ctx, accountingsql.GetJournalBatchEntryIDsParams{CompanyID: identity.CompanyID, BatchID: &id})
		if err != nil {
			return err
		}
		inspection, err := inspectJournalBatch(ctx, q, row, ids, false)
		result = inspection.detail
		return err
	})
	return result, err
}

func (s *Service) PostJournalBatch(ctx context.Context, identity auth.Identity, id uuid.UUID) (JournalBatchDetail, error) {
	var result JournalBatchDetail
	err := s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		q := accountingsql.New(tx)
		row, err := lockOpenJournalBatch(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		ids, err := q.LockJournalBatchEntries(ctx, accountingsql.LockJournalBatchEntriesParams{CompanyID: identity.CompanyID, BatchID: &id})
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return problem("conflict", "Add at least one draft before posting the batch")
		}
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if settings.RequiresSecondPoster && row.CreatedBy == identity.UserID {
			return problem("same_user_cannot_post", "A different company member must post this batch")
		}
		inspection, err := inspectJournalBatch(ctx, q, row, ids, true)
		if err != nil {
			return err
		}
		if err := inspection.check(); err != nil {
			return err
		}

		result = inspection.detail
		before := result.snapshot()
		numbers := make([]string, 0, len(ids))
		for i, item := range inspection.items {
			entry, err := item.post(ctx, tx)
			if err != nil {
				return err
			}
			result.Entries[i].JournalEntryDetail = entry
			numbers = append(numbers, *entry.EntryNumber)
		}
		posted, err := q.MarkJournalBatchPosted(ctx, accountingsql.MarkJournalBatchPostedParams{CompanyID: identity.CompanyID, ID: id, PostedBy: identity.UserID})
		if err != nil {
			return err
		}
		result.JournalBatch, err = journalBatchFrom(posted)
		if err != nil {
			return err
		}
		after := result.snapshot()
		after["entry_count"] = result.EntryCount
		after["total_debit"] = result.TotalDebit
		after["total_credit"] = result.TotalCredit
		after["entry_numbers"] = numbers
		return recordBatch(ctx, tx, result.JournalBatch, "journal_batch_posted", before, after)
	})
	return result, err
}

type batchInspection struct {
	detail     JournalBatchDetail
	items      []batchItem
	difference string
}

func inspectJournalBatch(ctx context.Context, q *accountingsql.Queries, row accountingsql.AccountingJournalBatch, ids []uuid.UUID, lockAccounts bool) (batchInspection, error) {
	batch, err := journalBatchFrom(row)
	if err != nil {
		return batchInspection{}, err
	}
	totals, err := q.GetJournalBatchTotals(ctx, accountingsql.GetJournalBatchTotalsParams{CompanyID: row.CompanyID, BatchID: &row.ID, ControlTotal: row.ControlTotal})
	if err != nil {
		return batchInspection{}, err
	}
	result := batchInspection{
		detail: JournalBatchDetail{JournalBatch: batch, EntryCount: len(ids), TotalDebit: totals.TotalDebit, TotalCredit: totals.TotalCredit,
			Entries: make([]JournalBatchEntry, 0, len(ids))},
		difference: totals.Difference,
	}
	for _, id := range ids {
		entry, err := getJournalEntry(ctx, q, row.CompanyID, id)
		if err != nil {
			return batchInspection{}, err
		}
		issues := []Error{}
		if batch.Status == "open" {
			var item batchItem = &journalBatchItem{entry: entry}
			issues, err = item.validate(ctx, q, lockAccounts)
			if err != nil {
				return batchInspection{}, err
			}
			if lockAccounts {
				result.items = append(result.items, item)
			}
		}
		result.detail.Entries = append(result.detail.Entries, JournalBatchEntry{JournalEntryDetail: entry, ValidationIssues: issues})
	}
	return result, nil
}

func (inspection batchInspection) check() error {
	var failures []map[string]any
	for _, entry := range inspection.detail.Entries {
		if len(entry.ValidationIssues) > 0 {
			failures = append(failures, map[string]any{"entry_id": entry.ID, "issues": entry.ValidationIssues})
		}
	}
	if len(failures) > 0 {
		return batchError{issue: problem("batch_validation_failed", "Resolve the listed journal entry issues before posting the batch"), details: failures}
	}
	if expected := inspection.detail.ControlTotal; expected != nil && inspection.difference != "0.00" {
		return batchError{
			issue:   problem("control_total_mismatch", "The batch debit total must match its control total"),
			details: []map[string]any{{"expected": *expected, "actual": inspection.detail.TotalDebit, "difference": inspection.difference}},
		}
	}
	return nil
}
