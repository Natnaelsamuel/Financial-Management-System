package accounting

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

// NewEntry selects an existing draft by ID or supplies the data to create and post a new entry.
type NewEntry struct {
	CompanyID  uuid.UUID
	DraftID    uuid.UUID
	SourceType string     `json:"-"`
	SourceID   *uuid.UUID `json:"-"`
	BatchID    *uuid.UUID `json:"-"`
	NewJournalDraft
	reversesEntryID *uuid.UUID
}

var (
	errPostingNotDraft = problem("conflict", "Only draft journal entries can be posted")
	errPostingBalance  = fieldProblem("validation_failed", "Posting requires at least two lines with equal, positive debit and credit totals", "lines")
	errPostingNoPeriod = fieldProblem("validation_failed", "A fiscal period must contain the journal entry date", "entry_date")
	errPostingClosed   = fieldProblem("period_closed", "The fiscal period is closed", "entry_date")
	errBatchRequired   = problem("batch_mode_requires_batch", "Post this entry through a journal batch")
)

func (s *Service) PostJournalEntry(ctx context.Context, identity auth.Identity, id uuid.UUID) (JournalEntryDetail, error) {
	var result JournalEntryDetail
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		var err error
		result, err = (Poster{}).Post(ctx, tx, NewEntry{CompanyID: identity.CompanyID, DraftID: id})
		return err
	})
	return result, err
}

// Post uses the caller's company-scoped transaction and audit actor. A savepoint makes each call atomic.
func (p Poster) Post(ctx context.Context, tx pgx.Tx, input NewEntry) (JournalEntryDetail, error) {
	actor := audit.ActorFrom(ctx)
	if input.CompanyID == uuid.Nil || actor.UserID == uuid.Nil || actor.IsPlatform {
		return JournalEntryDetail{}, company.ErrForbidden
	}
	var result JournalEntryDetail
	err := pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error {
		identity := auth.Identity{CompanyID: input.CompanyID, UserID: actor.UserID}
		roles := []string{company.Admin, company.Finance}
		if input.reversesEntryID != nil {
			roles = []string{company.Admin}
		}
		role, err := company.LockMemberForWrite(ctx, tx, identity, roles...)
		if err != nil {
			return err
		}
		actor.Role = role
		ctx := audit.WithActor(ctx, actor)
		settings, err := company.GetPostingSettings(ctx, tx, input.CompanyID)
		if err != nil {
			return err
		}
		id := input.DraftID
		if id == uuid.Nil {
			if settings.Mode == company.PostingBatch && input.reversesEntryID == nil && !isDocumentSourceType(input.SourceType) {
				return errBatchRequired
			}
			draft, err := prepareJournalDraft(input.NewJournalDraft)
			if err != nil {
				return err
			}
			if input.reversesEntryID != nil {
				draft.sourceType = "reversal"
				draft.reversesEntryID = input.reversesEntryID
			} else if isDocumentSourceType(input.SourceType) {
				draft.sourceType = input.SourceType
				draft.sourceID = input.SourceID
				draft.batchID = input.BatchID
			}
			created, err := p.saveDraft(ctx, tx, identity, uuid.Nil, 0, draft)
			if err != nil {
				return err
			}
			id = created.ID
		}
		result, err = p.postDraft(ctx, tx, input.CompanyID, id, settings.Mode)
		return err
	})
	if err != nil {
		return JournalEntryDetail{}, err
	}
	return result, nil
}

func (p Poster) postDraft(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID, mode string) (JournalEntryDetail, error) {
	q := accountingsql.New(tx)
	before, err := getLockedJournalEntry(ctx, q, companyID, id)
	if err != nil {
		return JournalEntryDetail{}, err
	}
	if before.Status != "draft" {
		return JournalEntryDetail{}, errPostingNotDraft
	}
	if (before.BatchID != nil && !isDocumentSourceType(before.SourceType)) || (mode == company.PostingBatch && before.SourceType == "manual") {
		return JournalEntryDetail{}, errBatchRequired
	}
	periodID, issues, err := validatePosting(ctx, tx, q, before, true)
	if err != nil {
		return JournalEntryDetail{}, err
	}
	if len(issues) > 0 {
		return JournalEntryDetail{}, issues[0]
	}
	return p.postValidated(ctx, tx, before, periodID)
}

func validatePosting(ctx context.Context, tx pgx.Tx, q *accountingsql.Queries, entry JournalEntryDetail, lockAccounts bool) (uuid.UUID, []Error, error) {
	issues := []Error{}
	if entry.Status != "draft" {
		return uuid.Nil, append(issues, errPostingNotDraft), nil
	}
	if len(entry.Lines) < 2 || !entry.IsBalanced {
		issues = append(issues, errPostingBalance)
	}
	accountIDs := make([]uuid.UUID, 0, len(entry.Lines))
	for _, line := range entry.Lines {
		accountIDs = append(accountIDs, line.AccountID)
	}
	accountIssues, err := journalAccountIssues(ctx, q, entry.CompanyID, entry.SourceType, accountIDs, lockAccounts)
	if err != nil {
		return uuid.Nil, nil, err
	}
	issues = append(issues, accountIssues...)
	bankIssues, err := checkBankPostingGuard(ctx, tx, entry.CompanyID, entry.EntryDate, accountIDs)
	if err != nil {
		return uuid.Nil, nil, err
	}
	issues = append(issues, bankIssues...)
	date, err := parseGregorianDate(entry.EntryDate, "entry_date")
	if err != nil {
		return uuid.Nil, nil, err
	}
	period, err := q.FindPostingPeriod(ctx, accountingsql.FindPostingPeriodParams{CompanyID: entry.CompanyID, EntryDate: pgtype.Date{Time: date, Valid: true}})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		issues = append(issues, errPostingNoPeriod)
	case err != nil:
		return uuid.Nil, nil, err
	case period.Status != "open":
		issues = append(issues, errPostingClosed)
	}
	return period.ID, issues, nil
}

// ValidateDraftJournalLinesInTx validates account statuses and posting period for a document's projected journal lines.
func (s *Service) ValidateDraftJournalLinesInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, entryDate, sourceType string, lines []NewJournalLine, lockAccounts bool) ([]Error, error) {
	q := accountingsql.New(tx)
	issues := []Error{}
	accountIDs := make([]uuid.UUID, 0, len(lines))
	for _, l := range lines {
		accountIDs = append(accountIDs, l.AccountID)
	}
	accountIssues, err := journalAccountIssues(ctx, q, companyID, sourceType, accountIDs, lockAccounts)
	if err != nil {
		return nil, err
	}
	issues = append(issues, accountIssues...)
	bankIssues, err := checkBankPostingGuard(ctx, tx, companyID, entryDate, accountIDs)
	if err != nil {
		return nil, err
	}
	issues = append(issues, bankIssues...)
	date, err := parseGregorianDate(entryDate, "entry_date")
	if err != nil {
		issues = append(issues, fieldProblem("validation_failed", "Provide a valid document date", "entry_date"))
		return issues, nil
	}
	period, err := q.FindPostingPeriod(ctx, accountingsql.FindPostingPeriodParams{CompanyID: companyID, EntryDate: pgtype.Date{Time: date, Valid: true}})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		issues = append(issues, errPostingNoPeriod)
	case err != nil:
		return nil, err
	case period.Status != "open":
		issues = append(issues, errPostingClosed)
	}
	return issues, nil
}

func (Poster) postValidated(ctx context.Context, tx pgx.Tx, before JournalEntryDetail, periodID uuid.UUID) (JournalEntryDetail, error) {
	q := accountingsql.New(tx)
	companyID, id := before.CompanyID, before.ID
	number, err := q.TakeNumber(ctx, accountingsql.TakeNumberParams{CompanyID: companyID, Key: "journal"})
	if err != nil {
		return JournalEntryDetail{}, err
	}
	updated, err := q.MarkJournalPosted(ctx, accountingsql.MarkJournalPostedParams{
		CompanyID: companyID, ID: id, FiscalPeriodID: periodID,
		EntryNumber: fmt.Sprintf("JE-%06d", number), NumberSeq: number, PostedBy: audit.ActorFrom(ctx).UserID,
	})
	if err != nil {
		return JournalEntryDetail{}, postingWriteError(err)
	}
	if updated != 1 {
		return JournalEntryDetail{}, errPostingNotDraft
	}
	after, err := getJournalEntry(ctx, q, companyID, id)
	if err != nil {
		return JournalEntryDetail{}, err
	}
	return after, audit.Record(ctx, tx, audit.Entry{
		CompanyID: companyID, EntityType: "journal_entry", EntityID: id,
		Action: "journal_entry_posted", Before: before.snapshot(), After: after.snapshot(),
	})
}

func postingWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23514" {
		switch pgErr.ConstraintName {
		case "journal_posting_balance":
			return errPostingBalance
		case "journal_posting_period":
			return errPostingNoPeriod
		case "journal_posting_period_closed":
			return errPostingClosed
		}
	}
	return err
}
