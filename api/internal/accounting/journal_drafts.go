package accounting

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

// Poster writes journal entries in the caller's accounting transaction.
type Poster struct{}

var (
	errJournalNotDraft = problem("conflict", "Only draft journal entries can be edited or deleted")
	errJournalVersion  = fieldProblem("version_conflict", "Journal entry has changed. Reload it before saving", "version")
)

func (s *Service) CreateJournalDraft(ctx context.Context, identity auth.Identity, input NewJournalDraft) (JournalEntryDetail, error) {
	return s.saveJournalDraft(ctx, identity, uuid.Nil, 0, input)
}

func (s *Service) ReplaceJournalDraft(ctx context.Context, identity auth.Identity, id uuid.UUID, input ReplaceJournalDraft) (JournalEntryDetail, error) {
	if input.Version < 1 {
		return JournalEntryDetail{}, fieldProblem("validation_failed", "Provide the current draft version", "version")
	}
	return s.saveJournalDraft(ctx, identity, id, input.Version, input.NewJournalDraft)
}

func (s *Service) saveJournalDraft(ctx context.Context, identity auth.Identity, id uuid.UUID, version int32, input NewJournalDraft) (JournalEntryDetail, error) {
	draft, err := prepareJournalDraft(input)
	if err != nil {
		return JournalEntryDetail{}, err
	}
	var result JournalEntryDetail
	err = s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		result, err = (Poster{}).saveDraft(ctx, tx, identity, id, version, draft)
		return err
	})
	return result, err
}

func (s *Service) DeleteJournalDraft(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		return (Poster{}).deleteDraft(ctx, tx, identity.CompanyID, id)
	})
}

func (s *Service) withJournalWriteTx(ctx context.Context, identity auth.Identity, fn func(context.Context, pgx.Tx) error) error {
	// Account changes use this same company lock, so validated accounts stay eligible until the draft is saved.
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, role
		return fn(audit.WithActor(ctx, actor), tx)
	}, company.Admin, company.Finance)
}

func (Poster) saveDraft(ctx context.Context, tx pgx.Tx, identity auth.Identity, id uuid.UUID, version int32, draft journalDraft) (JournalEntryDetail, error) {
	q := accountingsql.New(tx)
	companyID := identity.CompanyID
	var before audit.Snapshot
	if version != 0 {
		current, err := getJournalEntry(ctx, q, companyID, id)
		if err != nil {
			return JournalEntryDetail{}, err
		}
		if current.Status != "draft" {
			return JournalEntryDetail{}, errJournalNotDraft
		}
		if current.Version != version {
			return JournalEntryDetail{}, errJournalVersion
		}
		before = current.snapshot()
	}
	accountIDs := make([]uuid.UUID, 0, len(draft.lines))
	for _, line := range draft.lines {
		accountIDs = append(accountIDs, line.accountID)
	}
	if err := validateJournalAccounts(ctx, q, companyID, accountIDs); err != nil {
		return JournalEntryDetail{}, err
	}

	action := "journal_entry_created"
	if version == 0 {
		createdID, err := q.CreateJournalDraft(ctx, accountingsql.CreateJournalDraftParams{
			CompanyID: companyID, EntryDate: draft.date, Description: draft.description, UserID: identity.UserID,
		})
		if err != nil {
			return JournalEntryDetail{}, err
		}
		id = createdID
	} else {
		updated, err := q.UpdateJournalDraft(ctx, accountingsql.UpdateJournalDraftParams{
			CompanyID: companyID, ID: id, EntryDate: draft.date, Description: draft.description, UpdatedBy: identity.UserID, OldVersion: version,
		})
		if err != nil {
			return JournalEntryDetail{}, err
		}
		if updated != 1 {
			return JournalEntryDetail{}, errJournalVersion
		}
		if err := q.DeleteJournalLines(ctx, accountingsql.DeleteJournalLinesParams{CompanyID: companyID, EntryID: id}); err != nil {
			return JournalEntryDetail{}, err
		}
		action = "journal_entry_updated"
	}
	for i, line := range draft.lines {
		if err := q.CreateJournalLine(ctx, accountingsql.CreateJournalLineParams{
			CompanyID: companyID, EntryID: id, LineNumber: int32(i + 1), AccountID: line.accountID,
			Debit: line.debit, Credit: line.credit, Memo: line.memo,
		}); err != nil {
			return JournalEntryDetail{}, err
		}
	}
	entry, err := getJournalEntry(ctx, q, companyID, id)
	if err != nil {
		return JournalEntryDetail{}, err
	}
	return entry, audit.Record(ctx, tx, audit.Entry{
		CompanyID: companyID, Action: action, EntityType: "journal_entry", EntityID: id, Before: before, After: entry.snapshot(),
	})
}

func (Poster) deleteDraft(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) error {
	q := accountingsql.New(tx)
	entry, err := getJournalEntry(ctx, q, companyID, id)
	if err != nil {
		return err
	}
	if entry.Status != "draft" {
		return errJournalNotDraft
	}
	deleted, err := q.DeleteJournalDraft(ctx, accountingsql.DeleteJournalDraftParams{CompanyID: companyID, ID: id})
	if err != nil {
		return err
	}
	if deleted != 1 {
		return errJournalNotDraft
	}
	return audit.Record(ctx, tx, audit.Entry{
		CompanyID: companyID, Action: "journal_entry_deleted", EntityType: "journal_entry", EntityID: id, Before: entry.snapshot(),
	})
}

func validateJournalAccounts(ctx context.Context, q *accountingsql.Queries, companyID uuid.UUID, accountIDs []uuid.UUID) error {
	if len(accountIDs) == 0 {
		return nil
	}
	accounts, err := q.LockJournalAccounts(ctx, accountingsql.LockJournalAccountsParams{CompanyID: companyID, AccountIds: accountIDs})
	if err != nil {
		return err
	}
	eligible := make(map[uuid.UUID]struct{}, len(accounts))
	for _, id := range accounts {
		eligible[id] = struct{}{}
	}
	for i, id := range accountIDs {
		if _, ok := eligible[id]; !ok {
			return fieldProblem("validation_failed", "Select an active postable account in this company", fmt.Sprintf("lines[%d].account_id", i))
		}
	}
	return nil
}
