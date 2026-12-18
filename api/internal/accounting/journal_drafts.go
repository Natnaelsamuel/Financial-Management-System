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

func (s *Service) CreateJournalEntry(ctx context.Context, identity auth.Identity, input CreateJournalEntryInput) (JournalEntryDetail, error) {
	draft, err := prepareJournalDraft(input.NewJournalDraft)
	if err != nil {
		return JournalEntryDetail{}, err
	}
	var result JournalEntryDetail
	err = s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if input.BatchID != nil {
			if *input.BatchID == uuid.Nil || settings.Mode != company.PostingBatch {
				return fieldProblem("validation_failed", "Select a valid batch ID while using batch posting mode", "batch_id")
			}
			if _, err := lockOpenJournalBatch(ctx, accountingsql.New(tx), identity.CompanyID, *input.BatchID); err != nil {
				return err
			}
			draft.batchID = input.BatchID
		}
		poster := Poster{}
		if settings.Mode == company.PostingRealtime && !input.SaveAsDraft {
			result, err = poster.Post(ctx, tx, NewEntry{CompanyID: identity.CompanyID, NewJournalDraft: input.NewJournalDraft})
			return err
		}
		result, err = poster.saveDraft(ctx, tx, identity, uuid.Nil, 0, draft)
		return err
	})
	return result, err
}

func (s *Service) ReplaceJournalDraft(ctx context.Context, identity auth.Identity, id uuid.UUID, input ReplaceJournalDraft) (JournalEntryDetail, error) {
	if input.Version < 1 {
		return JournalEntryDetail{}, fieldProblem("validation_failed", "Provide the current draft version", "version")
	}
	draft, err := prepareJournalDraft(input.NewJournalDraft)
	if err != nil {
		return JournalEntryDetail{}, err
	}
	var result JournalEntryDetail
	err = s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		result, err = (Poster{}).saveDraft(ctx, tx, identity, id, input.Version, draft)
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
	if err := validateJournalAccounts(ctx, q, companyID, draft.sourceType, accountIDs); err != nil {
		return JournalEntryDetail{}, err
	}

	action := "journal_entry_created"
	if version == 0 {
		createdID, err := q.CreateJournalDraft(ctx, accountingsql.CreateJournalDraftParams{
			CompanyID: companyID, EntryDate: draft.date, Description: draft.description, UserID: identity.UserID, BatchID: draft.batchID,
			SourceType: draft.sourceType, SourceID: draft.sourceID, ReversesEntryID: draft.reversesEntryID,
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
			Debit: line.debit, Credit: line.credit, Memo: line.memo, PartnerID: line.partnerID,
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

func validateJournalAccounts(ctx context.Context, q *accountingsql.Queries, companyID uuid.UUID, sourceType string, accountIDs []uuid.UUID) error {
	issues, err := journalAccountIssues(ctx, q, companyID, sourceType, accountIDs, true)
	if err != nil {
		return err
	}
	if len(issues) != 0 {
		return issues[0]
	}
	return nil
}

func journalAccountIssues(ctx context.Context, q *accountingsql.Queries, companyID uuid.UUID, sourceType string, accountIDs []uuid.UUID, lock bool) ([]Error, error) {
	if len(accountIDs) == 0 {
		return nil, nil
	}
	var accounts []uuid.UUID
	var err error
	if lock {
		accounts, err = q.LockJournalAccounts(ctx, accountingsql.LockJournalAccountsParams{CompanyID: companyID, AccountIds: accountIDs})
	} else {
		accounts, err = q.FindJournalAccounts(ctx, accountingsql.FindJournalAccountsParams{CompanyID: companyID, AccountIds: accountIDs})
	}
	if err != nil {
		return nil, err
	}
	eligible := make(map[uuid.UUID]struct{}, len(accounts))
	for _, id := range accounts {
		eligible[id] = struct{}{}
	}
	var controlAccounts map[uuid.UUID]struct{}
	if sourceType == "manual" {
		controls, err := q.FindControlAccounts(ctx, accountingsql.FindControlAccountsParams{CompanyID: companyID, AccountIds: accountIDs})
		if err != nil {
			return nil, err
		}
		if len(controls) > 0 {
			controlAccounts = make(map[uuid.UUID]struct{}, len(controls))
			for _, id := range controls {
				controlAccounts[id] = struct{}{}
			}
		}
	}
	var issues []Error
	for i, id := range accountIDs {
		field := fmt.Sprintf("lines[%d].account_id", i)
		if _, ok := eligible[id]; !ok {
			issues = append(issues, fieldProblem("validation_failed", "Select an active postable account in this company", field))
			continue
		}
		if _, blocked := controlAccounts[id]; blocked {
			issues = append(issues, fieldProblem("control_account_manual_entry", "Accounts mapped as accounts receivable or accounts payable cannot be used on manual journal lines", field))
		}
	}
	return issues, nil
}
