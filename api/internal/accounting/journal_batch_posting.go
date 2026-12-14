package accounting

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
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
	Items       []BatchItemSummary  `json:"items"`
}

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
		inspection, err := s.inspectJournalBatch(ctx, tx, q, row, false)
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
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if settings.RequiresSecondPoster && row.CreatedBy == identity.UserID {
			return problem("same_user_cannot_post", "A different company member must post this batch")
		}
		inspection, err := s.inspectJournalBatch(ctx, tx, q, row, true)
		if err != nil {
			return err
		}
		if len(inspection.detail.Items) == 0 {
			return problem("conflict", "Add at least one draft before posting the batch")
		}
		if err := inspection.check(); err != nil {
			return err
		}

		result = inspection.detail
		before := result.snapshot()
		role := audit.ActorFrom(ctx).Role
		numbers := make([]string, 0, len(result.Items))
		jeIndex := make(map[uuid.UUID]int, len(result.Entries))
		for idx, e := range result.Entries {
			jeIndex[e.ID] = idx
		}

		for i, item := range result.Items {
			provider := s.batchProviders[item.ItemType]
			posted, err := provider.PostBatchItem(ctx, tx, identity.CompanyID, identity.UserID, role, id, item.ItemID)
			if err != nil {
				return err
			}
			result.Items[i].Status = "posted"
			result.Items[i].DocumentNumber = posted.DocumentNumber
			jeID := posted.JournalEntry.ID
			result.Items[i].JournalEntryID = &jeID
			if posted.DocumentNumber != nil {
				numbers = append(numbers, *posted.DocumentNumber)
			} else if posted.JournalEntry.EntryNumber != nil {
				numbers = append(numbers, *posted.JournalEntry.EntryNumber)
			}
			if idx, ok := jeIndex[item.ItemID]; ok && item.ItemType == "journal_entry" {
				result.Entries[idx].JournalEntryDetail = posted.JournalEntry
			}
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
	difference string
}

func (s *Service) inspectJournalBatch(ctx context.Context, tx pgx.Tx, q *accountingsql.Queries, row accountingsql.AccountingJournalBatch, lock bool) (batchInspection, error) {
	batch, err := journalBatchFrom(row)
	if err != nil {
		return batchInspection{}, err
	}

	var allItems []BatchItemSummary
	for _, provider := range s.batchProviders {
		items, err := provider.ListBatchItems(ctx, tx, row.CompanyID, row.ID, lock)
		if err != nil {
			return batchInspection{}, err
		}
		allItems = append(allItems, items...)
	}
	sortBatchItems(allItems)

	debits := make([]string, 0, len(allItems))
	credits := make([]string, 0, len(allItems))
	jeEntries := make([]JournalBatchEntry, 0)

	for i := range allItems {
		allItems[i].ValidationIssues = []Error{}
		if batch.Status == "open" {
			provider := s.batchProviders[allItems[i].ItemType]
			issues, err := provider.ValidateBatchItem(ctx, tx, row.CompanyID, allItems[i].ItemID, lock)
			if err != nil {
				return batchInspection{}, err
			}
			if issues != nil {
				allItems[i].ValidationIssues = issues
			}
		}
		debits = append(debits, allItems[i].DebitTotal)
		credits = append(credits, allItems[i].CreditTotal)
		if allItems[i].ItemType == "journal_entry" {
			entry, err := getJournalEntry(ctx, q, row.CompanyID, allItems[i].ItemID)
			if err != nil {
				return batchInspection{}, err
			}
			jeEntries = append(jeEntries, JournalBatchEntry{
				JournalEntryDetail: entry,
				ValidationIssues:   allItems[i].ValidationIssues,
			})
		}
	}

	totalDebit, err := sumBatchRat(debits)
	if err != nil {
		return batchInspection{}, err
	}
	totalCredit, err := sumBatchRat(credits)
	if err != nil {
		return batchInspection{}, err
	}
	diff := "0.00"
	if batch.ControlTotal != nil {
		diff, err = diffBatchRat(totalDebit, *batch.ControlTotal)
		if err != nil {
			return batchInspection{}, err
		}
	}

	return batchInspection{
		detail: JournalBatchDetail{
			JournalBatch: batch,
			EntryCount:   len(allItems),
			TotalDebit:   totalDebit,
			TotalCredit:  totalCredit,
			Entries:      jeEntries,
			Items:        allItems,
		},
		difference: diff,
	}, nil
}

func (inspection batchInspection) check() error {
	var failures []map[string]any
	for _, item := range inspection.detail.Items {
		if len(item.ValidationIssues) > 0 {
			failures = append(failures, map[string]any{
				"item_type": item.ItemType,
				"item_id":   item.ItemID,
				"entry_id":  item.ItemID,
				"issues":    item.ValidationIssues,
			})
		}
	}
	if len(failures) > 0 {
		return detailedError{issue: problem("batch_validation_failed", "Resolve the listed journal entry issues before posting the batch"), details: failures}
	}
	if expected := inspection.detail.ControlTotal; expected != nil && inspection.difference != "0.00" {
		return detailedError{
			issue:   problem("control_total_mismatch", "The batch debit total must match its control total"),
			details: []map[string]any{{"expected": *expected, "actual": inspection.detail.TotalDebit, "difference": inspection.difference}},
		}
	}
	return nil
}
