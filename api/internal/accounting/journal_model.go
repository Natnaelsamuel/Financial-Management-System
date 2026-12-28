package accounting

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
)

type JournalEntry struct {
	ID                uuid.UUID  `json:"id"`
	CompanyID         uuid.UUID  `json:"company_id"`
	EntryNumber       *string    `json:"entry_number"`
	NumberSeq         *int64     `json:"number_seq"`
	EntryDate         string     `json:"entry_date"`
	FiscalPeriodID    *uuid.UUID `json:"fiscal_period_id"`
	BatchID           *uuid.UUID `json:"batch_id"`
	Description       string     `json:"description"`
	SourceType        string     `json:"source_type"`
	SourceID          *uuid.UUID `json:"source_id"`
	Status            string     `json:"status"`
	Version           int32      `json:"version"`
	ReversesEntryID   *uuid.UUID `json:"reverses_entry_id"`
	ReversedByEntryID *uuid.UUID `json:"reversed_by_entry_id"`
	CreatedBy         uuid.UUID  `json:"created_by"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedBy         uuid.UUID  `json:"updated_by"`
	UpdatedAt         time.Time  `json:"updated_at"`
	PostedBy          *uuid.UUID `json:"posted_by"`
	PostedAt          *time.Time `json:"posted_at"`
	TotalDebit        string     `json:"total_debit"`
	TotalCredit       string     `json:"total_credit"`
	IsBalanced        bool       `json:"is_balanced"`
}

type JournalEntryDetail struct {
	JournalEntry
	Lines []JournalLine `json:"lines"`
}

type JournalLine struct {
	ID         uuid.UUID  `json:"id"`
	CompanyID  uuid.UUID  `json:"company_id"`
	EntryID    uuid.UUID  `json:"entry_id"`
	LineNumber int32      `json:"line_number"`
	AccountID  uuid.UUID  `json:"account_id"`
	Debit      string     `json:"debit"`
	Credit     string     `json:"credit"`
	Memo       string     `json:"memo"`
	PartnerID  *uuid.UUID `json:"partner_id,omitempty"`
}

func isDocumentSourceType(sourceType string) bool {
	switch sourceType {
	case "sales_invoice", "receipt", "credit_note",
		"purchase_bill", "vendor_payment", "debit_note", "refund",
		"bank_transaction":
		return true
	default:
		return false
	}
}

type NewJournalDraft struct {
	EntryDate   string           `json:"entry_date"`
	Description string           `json:"description"`
	Lines       []NewJournalLine `json:"lines"`
}

type CreateJournalEntryInput struct {
	NewJournalDraft
	SaveAsDraft bool       `json:"save_as_draft"`
	BatchID     *uuid.UUID `json:"batch_id"`
}

type ReplaceJournalDraft struct {
	NewJournalDraft
	Version int32 `json:"version"`
}

type NewJournalLine struct {
	AccountID uuid.UUID  `json:"account_id"`
	Debit     *string    `json:"debit"`
	Credit    *string    `json:"credit"`
	Memo      string     `json:"memo"`
	PartnerID *uuid.UUID `json:"-"`
}

type journalDraft struct {
	batchID         *uuid.UUID
	reversesEntryID *uuid.UUID
	sourceType      string
	sourceID        *uuid.UUID
	date            pgtype.Date
	description     string
	lines           []journalDraftLine
}

type journalDraftLine struct {
	accountID uuid.UUID
	debit     pgtype.Numeric
	credit    pgtype.Numeric
	memo      string
	partnerID *uuid.UUID
}

const maxJournalLines = 200

var journalAmountPattern = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,2})?$`)

func prepareJournalDraft(input NewJournalDraft) (journalDraft, error) {
	date, err := parseGregorianDate(input.EntryDate, "entry_date")
	if err != nil {
		return journalDraft{}, err
	}
	if strings.ContainsRune(input.Description, 0) {
		return journalDraft{}, fieldProblem("validation_failed", "Description must be valid text", "description")
	}
	if len(input.Lines) > maxJournalLines {
		return journalDraft{}, fieldProblem("validation_failed", "A journal entry may contain up to 200 lines", "lines")
	}
	draft := journalDraft{
		sourceType: "manual", date: pgtype.Date{Time: date, Valid: true}, description: input.Description,
		lines: make([]journalDraftLine, 0, len(input.Lines)),
	}
	for i, line := range input.Lines {
		prepared, err := prepareJournalLine(i, line)
		if err != nil {
			return journalDraft{}, err
		}
		draft.lines = append(draft.lines, prepared)
	}
	return draft, nil
}

func prepareJournalLine(index int, input NewJournalLine) (journalDraftLine, error) {
	field := fmt.Sprintf("lines[%d]", index)
	if input.AccountID == uuid.Nil {
		return journalDraftLine{}, fieldProblem("validation_failed", "Provide a valid account ID", field+".account_id")
	}
	if utf8.RuneCountInString(input.Memo) > 500 || strings.ContainsRune(input.Memo, 0) {
		return journalDraftLine{}, fieldProblem("validation_failed", "Memo must be valid text of up to 500 characters", field+".memo")
	}
	debit, err := parseJournalAmount(input.Debit, field+".debit")
	if err != nil {
		return journalDraftLine{}, err
	}
	credit, err := parseJournalAmount(input.Credit, field+".credit")
	if err != nil {
		return journalDraftLine{}, err
	}
	if debit.Int.Sign() == credit.Int.Sign() {
		return journalDraftLine{}, fieldProblem("validation_failed", "A line must have exactly one positive debit or credit amount", field)
	}
	return journalDraftLine{accountID: input.AccountID, debit: debit, credit: credit, memo: input.Memo, partnerID: input.PartnerID}, nil
}

func parseJournalAmount(input *string, field string) (pgtype.Numeric, error) {
	value := "0"
	if input != nil {
		value = *input
	}
	var amount pgtype.Numeric
	if !journalAmountPattern.MatchString(value) || amount.Scan(value) != nil {
		return pgtype.Numeric{}, fieldProblem("validation_failed", "Use a nonnegative decimal string with up to 16 whole digits and 2 decimal places", field)
	}
	return amount, nil
}

func journalEntryFrom(row accountingsql.AccountingJournalEntry, debit, credit string, balanced bool) JournalEntry {
	return JournalEntry{
		ID: row.ID, CompanyID: row.CompanyID, EntryNumber: row.EntryNumber, NumberSeq: row.NumberSeq,
		EntryDate: row.EntryDate.Time.Format(time.DateOnly), FiscalPeriodID: row.FiscalPeriodID, BatchID: row.BatchID, Description: row.Description,
		SourceType: row.SourceType, SourceID: row.SourceID, Status: row.Status, Version: row.Version,
		ReversesEntryID: row.ReversesEntryID, ReversedByEntryID: row.ReversedByEntryID,
		CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt.Time.UTC(), UpdatedBy: row.UpdatedBy, UpdatedAt: row.UpdatedAt.Time.UTC(),
		PostedBy: row.PostedBy, PostedAt: nullableUTCTime(row.PostedAt), TotalDebit: debit, TotalCredit: credit, IsBalanced: balanced,
	}
}

func (entry JournalEntryDetail) snapshot() audit.Snapshot {
	lines := make([]audit.Snapshot, 0, len(entry.Lines))
	for _, line := range entry.Lines {
		lines = append(lines, audit.Snapshot{
			"id": line.ID, "company_id": line.CompanyID, "entry_id": line.EntryID, "line_number": line.LineNumber,
			"account_id": line.AccountID, "debit": line.Debit, "credit": line.Credit, "memo": line.Memo,
		})
	}
	return audit.Snapshot{
		"id": entry.ID, "company_id": entry.CompanyID, "entry_number": entry.EntryNumber, "number_seq": entry.NumberSeq,
		"entry_date": entry.EntryDate, "fiscal_period_id": entry.FiscalPeriodID, "batch_id": entry.BatchID, "description": entry.Description,
		"source_type": entry.SourceType, "source_id": entry.SourceID, "status": entry.Status, "version": entry.Version,
		"reverses_entry_id": entry.ReversesEntryID, "reversed_by_entry_id": entry.ReversedByEntryID,
		"created_by": entry.CreatedBy, "created_at": entry.CreatedAt, "updated_by": entry.UpdatedBy, "updated_at": entry.UpdatedAt,
		"posted_by": entry.PostedBy, "posted_at": entry.PostedAt, "total_debit": entry.TotalDebit, "total_credit": entry.TotalCredit,
		"is_balanced": entry.IsBalanced, "lines": lines,
	}
}
