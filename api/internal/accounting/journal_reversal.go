package accounting

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

type ReverseJournalEntryInput struct {
	ReversalDate *string `json:"reversal_date"`
	Reason       string  `json:"reason"`
}

var errAlreadyReversed = problem("conflict", "This journal entry has already been reversed")

func (s *Service) ReverseJournalEntry(ctx context.Context, identity auth.Identity, id uuid.UUID, input ReverseJournalEntryInput) (JournalEntryDetail, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || strings.ContainsRune(reason, 0) {
		return JournalEntryDetail{}, fieldProblem("validation_failed", "Provide a valid reversal reason", "reason")
	}
	date := time.Now().UTC().Format(time.DateOnly)
	if input.ReversalDate != nil {
		date = *input.ReversalDate
		if _, err := parseGregorianDate(date, "reversal_date"); err != nil {
			return JournalEntryDetail{}, err
		}
	}
	var result JournalEntryDetail
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		var err error
		result, err = (Poster{}).reverse(audit.WithActor(ctx, actor), tx, identity.CompanyID, id, date, reason)
		return err
	})
	return result, err
}

func (p Poster) reverse(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID, date, reason string) (JournalEntryDetail, error) {
	q := accountingsql.New(tx)
	original, err := getLockedJournalEntry(ctx, q, companyID, id)
	if err != nil {
		return JournalEntryDetail{}, err
	}
	if isDocumentSourceType(original.SourceType) {
		return JournalEntryDetail{}, problem("managed_by_document", "Document journal entries can only be voided through their source document")
	}
	return p.reverseEntry(ctx, tx, companyID, original, date, reason)
}

// ReverseDocument reverses a posted document journal entry inside the caller's transaction.
func (p Poster) ReverseDocument(ctx context.Context, tx pgx.Tx, companyID, entryID uuid.UUID, date, reason string) (JournalEntryDetail, error) {
	original, err := getLockedJournalEntry(ctx, accountingsql.New(tx), companyID, entryID)
	if err != nil {
		return JournalEntryDetail{}, err
	}
	if !isDocumentSourceType(original.SourceType) {
		return JournalEntryDetail{}, problem("conflict", "Only document journal entries can be reversed by a document")
	}
	return p.reverseEntry(ctx, tx, companyID, original, date, reason)
}

func (p Poster) reverseEntry(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, original JournalEntryDetail, date, reason string) (JournalEntryDetail, error) {
	q := accountingsql.New(tx)
	id := original.ID
	if original.Status != "posted" {
		return JournalEntryDetail{}, problem("conflict", "Only a posted journal entry can be reversed")
	}
	if original.SourceType == "reversal" {
		return JournalEntryDetail{}, problem("conflict", "Create a new journal entry to undo a reversal")
	}
	if original.ReversedByEntryID != nil {
		return JournalEntryDetail{}, errAlreadyReversed
	}
	if err := checkClearedBankLines(ctx, tx, companyID, id); err != nil {
		return JournalEntryDetail{}, err
	}

	lines := journalLineInputs(original.Lines)
	for i := range lines {
		lines[i].Debit, lines[i].Credit = lines[i].Credit, lines[i].Debit
		lines[i].PartnerID = original.Lines[i].PartnerID
	}
	reversal, err := p.Post(ctx, tx, NewEntry{CompanyID: companyID, reversesEntryID: &original.ID, NewJournalDraft: NewJournalDraft{
		EntryDate: date, Description: "Reversal of " + *original.EntryNumber + " — " + reason, Lines: lines,
	}})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "journal_entries_company_reversal_key" {
			return JournalEntryDetail{}, errAlreadyReversed
		}
		var issue Error
		if errors.As(err, &issue) && issue.Field == "entry_date" {
			issue.Field = "reversal_date"
			return JournalEntryDetail{}, issue
		}
		return JournalEntryDetail{}, err
	}
	updated, err := q.LinkJournalReversal(ctx, accountingsql.LinkJournalReversalParams{CompanyID: companyID, ID: id, ReversalID: reversal.ID})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55000" && pgErr.ConstraintName == "journal_entry_cleared_bank_lines" {
			return JournalEntryDetail{}, problem("has_cleared_bank_lines", "Cannot reverse or void a journal entry with actively cleared bank lines")
		}
		return JournalEntryDetail{}, err
	}
	if updated != 1 {
		return JournalEntryDetail{}, errAlreadyReversed
	}

	before := original.snapshot()
	original.ReversedByEntryID = &reversal.ID
	after := original.snapshot()
	after["reversal_reason"] = reason
	return reversal, audit.Record(ctx, tx, audit.Entry{
		CompanyID: companyID, EntityType: "journal_entry", EntityID: id,
		Action: "journal_entry_reversed", Before: before, After: after,
	})
}

func (s *Service) CopyJournalEntry(ctx context.Context, identity auth.Identity, id uuid.UUID) (JournalEntryDetail, error) {
	date := time.Now().UTC().Format(time.DateOnly)
	var result JournalEntryDetail
	err := s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		source, err := getJournalEntry(ctx, accountingsql.New(tx), identity.CompanyID, id)
		if err != nil {
			return err
		}
		if isDocumentSourceType(source.SourceType) {
			return problem("managed_by_document", "Document journal entries cannot be copied manually")
		}
		draft, err := prepareJournalDraft(NewJournalDraft{
			EntryDate: date, Description: source.Description, Lines: journalLineInputs(source.Lines),
		})
		if err != nil {
			return err
		}
		result, err = (Poster{}).saveDraft(ctx, tx, identity, uuid.Nil, 0, draft)
		return err
	})
	return result, err
}

func journalLineInputs(lines []JournalLine) []NewJournalLine {
	inputs := make([]NewJournalLine, 0, len(lines))
	for _, line := range lines {
		inputs = append(inputs, NewJournalLine{AccountID: line.AccountID, Debit: &line.Debit, Credit: &line.Credit, Memo: line.Memo})
	}
	return inputs
}
