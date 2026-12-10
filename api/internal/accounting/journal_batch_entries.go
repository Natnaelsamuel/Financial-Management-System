package accounting

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

func (s *Service) AddJournalBatchEntries(ctx context.Context, identity auth.Identity, batchID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return fieldProblem("validation_failed", "Provide at least one draft ID", "entry_ids")
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; id == uuid.Nil || exists {
			return fieldProblem("validation_failed", "Provide distinct draft IDs", "entry_ids")
		}
		seen[id] = struct{}{}
	}
	return s.changeJournalBatchEntries(ctx, identity, batchID, ids, true)
}

func (s *Service) RemoveJournalBatchEntry(ctx context.Context, identity auth.Identity, batchID, id uuid.UUID) error {
	return s.changeJournalBatchEntries(ctx, identity, batchID, []uuid.UUID{id}, false)
}

func (s *Service) changeJournalBatchEntries(ctx context.Context, identity auth.Identity, batchID uuid.UUID, ids []uuid.UUID, add bool) error {
	return s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		q := accountingsql.New(tx)
		if _, err := lockOpenJournalBatch(ctx, q, identity.CompanyID, batchID); err != nil {
			return err
		}
		for _, id := range ids {
			entry, err := getJournalEntry(ctx, q, identity.CompanyID, id)
			if err != nil {
				return err
			}
			assigned := entry.BatchID != nil && *entry.BatchID == batchID
			if !add && !assigned {
				return problem("not_found", "Journal entry is not in this batch")
			}
			if entry.Status != "draft" {
				return errJournalNotDraft
			}
			if add && assigned {
				continue
			}
			if add && entry.BatchID != nil {
				return problem("conflict", "Journal entry already belongs to another batch")
			}
			var newBatchID *uuid.UUID
			if add {
				newBatchID = &batchID
			}
			if err := (Poster{}).setJournalEntryBatch(ctx, tx, entry, newBatchID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (Poster) setJournalEntryBatch(ctx context.Context, tx pgx.Tx, entry JournalEntryDetail, batchID *uuid.UUID) error {
	updated, err := accountingsql.New(tx).SetJournalEntryBatch(ctx, accountingsql.SetJournalEntryBatchParams{
		CompanyID: entry.CompanyID, ID: entry.ID, BatchID: batchID,
	})
	if err != nil {
		return err
	}
	if updated != 1 {
		return errJournalNotDraft
	}
	before := entry.snapshot()
	entry.BatchID = batchID
	return audit.Record(ctx, tx, audit.Entry{
		CompanyID: entry.CompanyID, EntityID: entry.ID, EntityType: "journal_entry",
		Action: "journal_entry_batch_changed", Before: before, After: entry.snapshot(),
	})
}
