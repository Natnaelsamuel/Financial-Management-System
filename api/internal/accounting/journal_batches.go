package accounting

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

type JournalBatch struct {
	ID           uuid.UUID  `json:"id"`
	CompanyID    uuid.UUID  `json:"company_id"`
	BatchNumber  string     `json:"batch_number"`
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	Status       string     `json:"status"`
	ControlTotal *string    `json:"control_total"`
	Version      int32      `json:"version"`
	CreatedBy    uuid.UUID  `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	PostedBy     *uuid.UUID `json:"posted_by"`
	PostedAt     *time.Time `json:"posted_at"`
}

type NewJournalBatch struct {
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	ControlTotal *string `json:"control_total"`
}

type ChangeJournalBatch struct {
	Version      int32                  `json:"version"`
	Name         *string                `json:"name"`
	Description  *string                `json:"description"`
	ControlTotal NullableChange[string] `json:"control_total"`
}

var (
	errBatchNotFound = problem("not_found", "Journal batch not found")
	errBatchNotOpen  = problem("conflict", "This operation requires an open journal batch")
	errBatchVersion  = fieldProblem("version_conflict", "Journal batch has changed. Reload it before saving", "version")
)

func (s *Service) listJournalBatches(ctx context.Context, identity auth.Identity, status, search string, page, size int32) (Page[JournalBatch], error) {
	result := Page[JournalBatch]{Items: []JournalBatch{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := accountingsql.New(tx).ListJournalBatches(ctx, accountingsql.ListJournalBatchesParams{
			CompanyID: identity.CompanyID, Status: status, SearchText: search, PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			batch, err := journalBatchFrom(row)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, batch)
		}
		return nil
	})
	return result, err
}

func (s *Service) CreateJournalBatch(ctx context.Context, identity auth.Identity, input NewJournalBatch) (JournalBatch, error) {
	name := strings.TrimSpace(input.Name)
	if err := validateBatchText(name, input.Description); err != nil {
		return JournalBatch{}, err
	}
	controlTotal, err := parseBatchControlTotal(input.ControlTotal)
	if err != nil {
		return JournalBatch{}, err
	}
	var result JournalBatch
	err = s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		q := accountingsql.New(tx)
		number, err := q.TakeNumber(ctx, accountingsql.TakeNumberParams{CompanyID: identity.CompanyID, Key: "batch"})
		if err != nil {
			return err
		}
		row, err := q.CreateJournalBatch(ctx, accountingsql.CreateJournalBatchParams{
			CompanyID: identity.CompanyID, BatchNumber: fmt.Sprintf("B-%06d", number), Name: name,
			Description: input.Description, ControlTotal: controlTotal, CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		result, err = journalBatchFrom(row)
		if err != nil {
			return err
		}
		return recordBatch(ctx, tx, result, "journal_batch_created", nil, result.snapshot())
	})
	return result, err
}

func (s *Service) UpdateJournalBatch(ctx context.Context, identity auth.Identity, id uuid.UUID, input ChangeJournalBatch) (JournalBatch, error) {
	if input.Version < 1 {
		return JournalBatch{}, fieldProblem("validation_failed", "Provide the current batch version", "version")
	}
	if input.Name == nil && input.Description == nil && !input.ControlTotal.Set {
		return JournalBatch{}, problem("validation_failed", "Provide a batch field to change")
	}
	var result JournalBatch
	err := s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		q := accountingsql.New(tx)
		row, err := lockOpenJournalBatch(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if row.Version != input.Version {
			return errBatchVersion
		}
		before, err := journalBatchFrom(row)
		if err != nil {
			return err
		}
		name, description, total := row.Name, row.Description, row.ControlTotal
		if input.Name != nil {
			name = strings.TrimSpace(*input.Name)
		}
		if input.Description != nil {
			description = *input.Description
		}
		if err := validateBatchText(name, description); err != nil {
			return err
		}
		if input.ControlTotal.Set {
			total, err = parseBatchControlTotal(input.ControlTotal.Value)
			if err != nil {
				return err
			}
		}
		updated, err := q.UpdateJournalBatch(ctx, accountingsql.UpdateJournalBatchParams{
			CompanyID: identity.CompanyID, ID: id, Name: name, Description: description, ControlTotal: total, OldVersion: input.Version,
		})
		if err != nil {
			return err
		}
		result, err = journalBatchFrom(updated)
		if err != nil {
			return err
		}
		return recordBatch(ctx, tx, result, "journal_batch_updated", before.snapshot(), result.snapshot())
	})
	return result, err
}

func (s *Service) DeleteJournalBatch(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		q := accountingsql.New(tx)
		row, err := lockOpenJournalBatch(ctx, q, identity.CompanyID, id)
		if err != nil {
			return err
		}
		for _, provider := range s.batchProviders {
			items, err := provider.ListBatchItems(ctx, tx, identity.CompanyID, id, false)
			if err != nil {
				return err
			}
			if len(items) > 0 {
				return problem("conflict", "Only an empty journal batch can be deleted")
			}
		}
		batch, err := journalBatchFrom(row)
		if err != nil {
			return err
		}
		if err := q.DeleteJournalBatch(ctx, accountingsql.DeleteJournalBatchParams{CompanyID: identity.CompanyID, ID: id}); err != nil {
			return err
		}
		return recordBatch(ctx, tx, batch, "journal_batch_deleted", batch.snapshot(), nil)
	})
}

func lockOpenJournalBatch(ctx context.Context, q *accountingsql.Queries, companyID, id uuid.UUID) (accountingsql.AccountingJournalBatch, error) {
	row, err := q.LockJournalBatch(ctx, accountingsql.LockJournalBatchParams{CompanyID: companyID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, errBatchNotFound
	}
	if err == nil && row.Status != "open" {
		return row, errBatchNotOpen
	}
	return row, err
}

func validateBatchText(name, description string) error {
	if name == "" || utf8.RuneCountInString(name) > 200 || strings.ContainsRune(name, 0) {
		return fieldProblem("validation_failed", "Provide a batch name of up to 200 characters", "name")
	}
	if strings.ContainsRune(description, 0) {
		return fieldProblem("validation_failed", "Description must be valid text", "description")
	}
	return nil
}

func parseBatchControlTotal(total *string) (pgtype.Numeric, error) {
	if total == nil {
		return pgtype.Numeric{}, nil
	}
	return parseJournalAmount(total, "control_total")
}

func journalBatchFrom(row accountingsql.AccountingJournalBatch) (JournalBatch, error) {
	value, err := row.ControlTotal.Value()
	if err != nil {
		return JournalBatch{}, err
	}
	var total *string
	if amount, ok := value.(string); ok {
		total = &amount
	}
	return JournalBatch{
		ID: row.ID, CompanyID: row.CompanyID, BatchNumber: row.BatchNumber, Name: row.Name, Description: row.Description,
		Status: row.Status, ControlTotal: total, Version: row.Version, CreatedBy: row.CreatedBy,
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(), PostedBy: row.PostedBy, PostedAt: nullableUTCTime(row.PostedAt),
	}, nil
}

func (batch JournalBatch) snapshot() audit.Snapshot {
	return audit.Snapshot{
		"id": batch.ID, "company_id": batch.CompanyID, "batch_number": batch.BatchNumber, "name": batch.Name, "description": batch.Description,
		"status": batch.Status, "control_total": batch.ControlTotal, "version": batch.Version, "created_by": batch.CreatedBy,
		"created_at": batch.CreatedAt, "updated_at": batch.UpdatedAt, "posted_by": batch.PostedBy, "posted_at": batch.PostedAt,
	}
}

func recordBatch(ctx context.Context, tx pgx.Tx, batch JournalBatch, action string, before, after audit.Snapshot) error {
	return audit.Record(ctx, tx, audit.Entry{
		CompanyID: batch.CompanyID, EntityType: "journal_batch", EntityID: batch.ID, Action: action, Before: before, After: after,
	})
}
