package partners

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
)

var (
	errCreditNoteNotFound = problem("not_found", "Credit note not found")
	errCreditNoteNotDraft = problem("conflict", "Only draft credit notes can be edited, deleted, or posted")
	errCreditNoteVersion  = fieldProblem("version_conflict", "Credit note has changed. Reload it before saving", "version")
)

type CreditNote struct {
	ID                uuid.UUID          `json:"id"`
	CompanyID         uuid.UUID          `json:"company_id"`
	CustomerID        uuid.UUID          `json:"customer_id"`
	OriginalInvoiceID *uuid.UUID         `json:"original_invoice_id"`
	CreditNoteNumber  *string            `json:"credit_note_number"`
	NumberSeq         *int64             `json:"number_seq"`
	CreditNoteDate    string             `json:"credit_note_date"`
	Reason            string             `json:"reason"`
	Status            string             `json:"status"`
	Reference         string             `json:"reference"`
	Notes             string             `json:"notes"`
	Subtotal          string             `json:"subtotal"`
	VATTotal          string             `json:"vat_total"`
	Total             string             `json:"total"`
	JournalEntryID    *uuid.UUID         `json:"journal_entry_id"`
	IsOpening         bool               `json:"is_opening"`
	ExternalNumber    *string            `json:"external_number"`
	Version           int32              `json:"version"`
	CreatedBy         uuid.UUID          `json:"created_by"`
	CreatedAt         time.Time          `json:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at"`
	PostedBy          *uuid.UUID         `json:"posted_by"`
	PostedAt          *time.Time         `json:"posted_at"`
	VoidedBy          *uuid.UUID         `json:"voided_by"`
	VoidedAt          *time.Time         `json:"voided_at"`
	VoidReason        *string            `json:"void_reason"`
	VoidEntryID       *uuid.UUID         `json:"void_entry_id"`
	AmountAllocated   string             `json:"amount_allocated"`
	UnappliedAmount   string             `json:"unapplied_amount"`
	Lines             []SalesInvoiceLine `json:"lines,omitempty"`
	Allocations       []Allocation       `json:"allocations,omitempty"`
}

type NewCreditNote struct {
	CustomerID        uuid.UUID             `json:"customer_id"`
	OriginalInvoiceID *uuid.UUID            `json:"original_invoice_id"`
	CreditNoteDate    string                `json:"credit_note_date"`
	Reason            string                `json:"reason"`
	Reference         string                `json:"reference"`
	Notes             string                `json:"notes"`
	Lines             []NewSalesInvoiceLine `json:"lines"`
	Allocations       []ProposedAllocation  `json:"allocations"`
}

type UpdateCreditNoteInput struct {
	NewCreditNote
	Version int32 `json:"version"`
}

type VoidCreditNoteInput struct {
	Reason   string  `json:"reason"`
	VoidDate *string `json:"void_date"`
}

type creditNoteFilters struct {
	status     string
	customerID *uuid.UUID
	fromDate   pgtype.Date
	toDate     pgtype.Date
	search     string
}

func parseCreditNoteFilters(query url.Values) (creditNoteFilters, error) {
	rf, err := parseReceiptFilters(query)
	if err != nil {
		return creditNoteFilters{}, err
	}
	return creditNoteFilters(rf), nil
}

func (s *Service) ListCreditNotes(ctx context.Context, identity auth.Identity, filters creditNoteFilters, page, size int32) (Page[CreditNote], error) {
	result := Page[CreditNote]{Items: []CreditNote{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := partnerssql.New(tx).ListCreditNotes(ctx, partnerssql.ListCreditNotesParams{
			CompanyID: identity.CompanyID, Status: filters.status, CustomerID: filters.customerID,
			FromDate: filters.fromDate, ToDate: filters.toDate, SearchText: filters.search,
			PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, creditNoteFrom(row, nil, nil))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetCreditNote(ctx context.Context, identity auth.Identity, id uuid.UUID) (CreditNote, error) {
	var result CreditNote
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		row, err := q.GetCreditNote(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCreditNoteNotFound
		}
		if err != nil {
			return err
		}
		lines, err := q.ListCreditNoteLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		allocs, err := q.ListCreditNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = creditNoteFrom(row, lines, allocs)
		return nil
	})
	return result, err
}

func (s *Service) CreateCreditNote(ctx context.Context, identity auth.Identity, input NewCreditNote) (CreditNote, error) {
	var result CreditNote
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		prep, err := s.prepareCreditNoteDraft(ctx, tx, q, identity.CompanyID, input, false)
		if err != nil {
			return err
		}
		row, err := q.CreateCreditNoteDraft(ctx, partnerssql.CreateCreditNoteDraftParams{
			CompanyID: identity.CompanyID, CustomerID: input.CustomerID, OriginalInvoiceID: input.OriginalInvoiceID,
			CreditNoteDate: prep.cnDate, Reason: prep.reason, Reference: prep.reference, Notes: prep.notes,
			Subtotal: prep.subtotalNum, VATTotal: prep.vatNum, Total: prep.totalNum, CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		for _, line := range prep.lines {
			if err := q.CreateCreditNoteLine(ctx, partnerssql.CreateCreditNoteLineParams{
				CompanyID: identity.CompanyID, CreditNoteID: row.ID, LineNumber: line.lineNumber,
				Description: line.description, Quantity: line.qtyNum, UnitPrice: line.priceNum,
				LineNet: line.netNum, AccountID: line.accountID, TaxRateID: line.taxRateID,
				VATAmount: line.vatNum, LineTotal: line.totalNum,
			}); err != nil {
				return err
			}
		}
		for _, alloc := range prep.allocations {
			if _, err := q.CreateAllocation(ctx, partnerssql.CreateAllocationParams{
				CompanyID: identity.CompanyID, CustomerID: input.CustomerID, InvoiceID: alloc.invoiceID,
				CreditNoteID: &row.ID, Amount: alloc.amountNum, Status: "pending", AppliedOn: prep.cnDate,
				CreatedBy: identity.UserID,
			}); err != nil {
				return err
			}
		}
		lineRows, err := q.ListCreditNoteLines(ctx, identity.CompanyID, row.ID)
		if err != nil {
			return err
		}
		allocRows, err := q.ListCreditNoteAllocations(ctx, identity.CompanyID, row.ID)
		if err != nil {
			return err
		}
		result = creditNoteFrom(row, lineRows, allocRows)
		return recordCreditNoteAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "credit_note_created", result.ID, nil, creditNoteSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateCreditNote(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateCreditNoteInput) (CreditNote, error) {
	if input.Version < 1 {
		return CreditNote{}, fieldProblem("validation_failed", "Provide the current credit note version", "version")
	}
	var result CreditNote
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockCreditNote(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCreditNoteNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errCreditNoteNotDraft
		}
		if beforeRow.Version != input.Version {
			return errCreditNoteVersion
		}
		beforeLines, err := q.ListCreditNoteLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		beforeAllocs, err := q.ListCreditNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := creditNoteFrom(beforeRow, beforeLines, beforeAllocs)

		prep, err := s.prepareCreditNoteDraft(ctx, tx, q, identity.CompanyID, input.NewCreditNote, false)
		if err != nil {
			return err
		}
		updated, err := q.UpdateCreditNoteDraft(ctx, partnerssql.UpdateCreditNoteDraftParams{
			CompanyID: identity.CompanyID, ID: id, CustomerID: input.CustomerID, OriginalInvoiceID: input.OriginalInvoiceID,
			CreditNoteDate: prep.cnDate, Reason: prep.reason, Reference: prep.reference, Notes: prep.notes,
			Subtotal: prep.subtotalNum, VATTotal: prep.vatNum, Total: prep.totalNum, Version: input.Version,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return errCreditNoteVersion
		}
		if err := q.DeleteCreditNoteLines(ctx, identity.CompanyID, id); err != nil {
			return err
		}
		for _, line := range prep.lines {
			if err := q.CreateCreditNoteLine(ctx, partnerssql.CreateCreditNoteLineParams{
				CompanyID: identity.CompanyID, CreditNoteID: id, LineNumber: line.lineNumber,
				Description: line.description, Quantity: line.qtyNum, UnitPrice: line.priceNum,
				LineNet: line.netNum, AccountID: line.accountID, TaxRateID: line.taxRateID,
				VATAmount: line.vatNum, LineTotal: line.totalNum,
			}); err != nil {
				return err
			}
		}
		if err := q.DeletePendingCreditNoteAllocations(ctx, identity.CompanyID, id); err != nil {
			return err
		}
		for _, alloc := range prep.allocations {
			if _, err := q.CreateAllocation(ctx, partnerssql.CreateAllocationParams{
				CompanyID: identity.CompanyID, CustomerID: input.CustomerID, InvoiceID: alloc.invoiceID,
				CreditNoteID: &id, Amount: alloc.amountNum, Status: "pending", AppliedOn: prep.cnDate,
				CreatedBy: identity.UserID,
			}); err != nil {
				return err
			}
		}
		afterRow, err := q.GetCreditNote(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterLines, err := q.ListCreditNoteLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterAllocs, err := q.ListCreditNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = creditNoteFrom(afterRow, afterLines, afterAllocs)
		return recordCreditNoteAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "credit_note_updated", id, creditNoteSnapshot(before), creditNoteSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeleteCreditNote(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		row, err := q.LockCreditNote(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCreditNoteNotFound
		}
		if err != nil {
			return err
		}
		if row.Status != "draft" {
			return errCreditNoteNotDraft
		}
		lines, err := q.ListCreditNoteLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		allocs, err := q.ListCreditNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := creditNoteFrom(row, lines, allocs)
		deleted, err := q.DeleteCreditNoteDraft(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if deleted != 1 {
			return errCreditNoteNotDraft
		}
		return recordCreditNoteAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "credit_note_deleted", id, creditNoteSnapshot(before), nil)
	}, company.Admin, company.Finance)
}

func (s *Service) PostCreditNote(ctx context.Context, identity auth.Identity, id uuid.UUID) (CreditNote, error) {
	var result CreditNote
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if settings.Mode == company.PostingBatch {
			return problem("batch_mode_requires_batch", "This company uses batch posting; add the draft to a batch and post the batch")
		}
		doc, _, err := s.postCreditNoteInTx(ctx, tx, identity.CompanyID, identity.UserID, role, id, nil)
		result = doc
		return err
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) postCreditNoteInTx(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, batchID *uuid.UUID) (CreditNote, accounting.JournalEntryDetail, error) {
	q := partnerssql.New(tx)
	snap, err := q.GetCreditNote(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreditNote{}, accounting.JournalEntryDetail{}, errCreditNoteNotFound
	}
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	pendingAllocs, err := q.ListCreditNoteAllocations(ctx, companyID, id)
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}

	// Lock order: customer, then invoices ordered by id, then credit note, then number sequences.
	cust, err := q.LockCustomer(ctx, companyID, snap.CustomerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreditNote{}, accounting.JournalEntryDetail{}, errCreditNoteNotFound
	}
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	if err := lockCreditNoteInvoices(ctx, q, companyID, cust.ID, snap.OriginalInvoiceID, pendingAllocs); err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	cn, err := q.LockCreditNote(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreditNote{}, accounting.JournalEntryDetail{}, errCreditNoteNotFound
	}
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	if cn.CustomerID != cust.ID {
		return CreditNote{}, accounting.JournalEntryDetail{}, problem("conflict", "Credit note customer changed; retry posting")
	}
	if cn.Status != "draft" {
		return CreditNote{}, accounting.JournalEntryDetail{}, errCreditNoteNotDraft
	}

	lineRows, err := q.ListCreditNoteLines(ctx, companyID, id)
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	reinput := NewCreditNote{
		CustomerID:        cn.CustomerID,
		OriginalInvoiceID: cn.OriginalInvoiceID,
		CreditNoteDate:    cn.CreditNoteDate.Time.Format(time.DateOnly),
		Reason:            cn.Reason,
		Reference:         cn.Reference,
		Notes:             cn.Notes,
		Lines:             make([]NewSalesInvoiceLine, 0, len(lineRows)),
		Allocations:       make([]ProposedAllocation, 0, len(pendingAllocs)),
	}
	for _, lr := range lineRows {
		reinput.Lines = append(reinput.Lines, NewSalesInvoiceLine{
			Description: lr.Description, Quantity: lr.Quantity, UnitPrice: lr.UnitPrice,
			AccountID: lr.AccountID, TaxRateID: lr.TaxRateID,
		})
	}
	for _, ar := range pendingAllocs {
		reinput.Allocations = append(reinput.Allocations, ProposedAllocation{
			InvoiceID: ar.InvoiceID, Amount: ar.Amount,
		})
	}
	prep, err := s.prepareCreditNoteDraft(ctx, tx, q, companyID, reinput, true)
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}

	arMapping, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable")
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, fieldProblem("validation_failed", "Configure the accounts receivable mapping before posting credit notes", "accounts_receivable")
	}

	seq, err := s.accounting.NextNumber(ctx, tx, companyID, "credit_note")
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	cnNumber := fmt.Sprintf("CN-%06d", seq)

	journalLines := buildCreditNoteJournalLines(arMapping.AccountID, cust.ID, cnNumber, prep.preparedInvoice)
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	je, err := (accounting.Poster{}).Post(audit.WithActor(ctx, actor), tx, accounting.NewEntry{
		CompanyID:  companyID,
		SourceType: "credit_note",
		SourceID:   &cn.ID,
		BatchID:    batchID,
		NewJournalDraft: accounting.NewJournalDraft{
			EntryDate:   cn.CreditNoteDate.Time.Format(time.DateOnly),
			Description: fmt.Sprintf("Credit note %s — %s", cnNumber, cust.Name),
			Lines:       journalLines,
		},
	})
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, mapAccountingError(err)
	}

	updated, err := q.MarkCreditNotePosted(ctx, partnerssql.MarkCreditNotePostedParams{
		CompanyID: companyID, ID: id, CreditNoteNumber: cnNumber, NumberSeq: seq,
		Subtotal: prep.subtotalNum, VATTotal: prep.vatNum, Total: prep.totalNum,
		JournalEntryID: je.ID, PostedBy: userID,
	})
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	if updated != 1 {
		return CreditNote{}, accounting.JournalEntryDetail{}, errCreditNoteNotDraft
	}
	if err := q.ActivateCreditNoteAllocations(ctx, companyID, id, cn.CreditNoteDate); err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}

	afterRow, err := q.GetCreditNote(ctx, companyID, id)
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	afterLines, err := q.ListCreditNoteLines(ctx, companyID, id)
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	afterAllocs, err := q.ListCreditNoteAllocations(ctx, companyID, id)
	if err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	before := creditNoteFrom(cn, lineRows, pendingAllocs)
	result := creditNoteFrom(afterRow, afterLines, afterAllocs)
	if err := recordCreditNoteAudit(ctx, tx, companyID, userID, role, "credit_note_posted", id, creditNoteSnapshot(before), creditNoteSnapshot(result)); err != nil {
		return CreditNote{}, accounting.JournalEntryDetail{}, err
	}
	return result, je, nil
}

func (s *Service) VoidCreditNote(ctx context.Context, identity auth.Identity, id uuid.UUID, input VoidCreditNoteInput) (CreditNote, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return CreditNote{}, fieldProblem("validation_failed", "Provide a valid void reason", "reason")
	}
	voidDate := time.Now().UTC().Format(time.DateOnly)
	if input.VoidDate != nil {
		voidDate = *input.VoidDate
		if _, err := parseDate(voidDate, "void_date"); err != nil {
			return CreditNote{}, err
		}
	}

	var result CreditNote
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		snap, err := q.GetCreditNote(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCreditNoteNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockCustomer(ctx, identity.CompanyID, snap.CustomerID); err != nil {
			return err
		}
		cn, err := q.LockCreditNote(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if cn.Status != "posted" || cn.JournalEntryID == nil {
			return problem("conflict", "Only posted credit notes can be voided")
		}
		hasAlloc, err := q.HasActiveCreditNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if hasAlloc {
			return problem("conflict", "Voiding is refused while this credit note has active allocations")
		}
		refundedTotals, err := q.GetSourceRefundedTotals(ctx, partnerssql.GetSourceRefundedTotalsParams{
			CompanyID: identity.CompanyID, SourceCreditNoteID: &id,
		})
		if err != nil {
			return err
		}
		if parseCentsString(refundedTotals.CreditNoteRefunded) > 0 {
			return problem("has_refunds", "Voiding is refused while this credit note has posted refunds")
		}

		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		revEntry, err := (accounting.Poster{}).ReverseDocument(audit.WithActor(ctx, actor), tx, identity.CompanyID, *cn.JournalEntryID, voidDate, reason)
		if err != nil {
			return mapAccountingError(err)
		}

		updated, err := q.MarkCreditNoteVoid(ctx, partnerssql.MarkCreditNoteVoidParams{
			CompanyID: identity.CompanyID, ID: id, VoidedBy: identity.UserID, VoidReason: reason, VoidEntryID: revEntry.ID,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return problem("conflict", "Only posted credit notes can be voided")
		}

		lineRows, err := q.ListCreditNoteLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		allocRows, err := q.ListCreditNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterRow, err := q.GetCreditNote(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := creditNoteFrom(cn, lineRows, allocRows)
		result = creditNoteFrom(afterRow, lineRows, allocRows)
		return recordCreditNoteAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, "credit_note_voided", id, creditNoteSnapshot(before), creditNoteSnapshot(result))
	})
	return result, err
}

func (s *Service) AllocateCreditNote(ctx context.Context, identity auth.Identity, creditNoteID uuid.UUID, input ProposedAllocation) (CreditNote, error) {
	if input.InvoiceID == uuid.Nil {
		return CreditNote{}, fieldProblem("validation_failed", "Provide a valid invoice_id", "invoice_id")
	}
	amtRat, amtNum, err := parsePositiveDecimal(input.Amount, "amount", false)
	if err != nil {
		return CreditNote{}, err
	}
	amtCents := roundHalfUpCents(amtRat)

	var result CreditNote
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		snap, err := q.GetCreditNote(ctx, identity.CompanyID, creditNoteID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCreditNoteNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockCustomer(ctx, identity.CompanyID, snap.CustomerID); err != nil {
			return err
		}
		invs, err := q.LockSalesInvoicesByIDs(ctx, identity.CompanyID, []uuid.UUID{input.InvoiceID})
		if err != nil {
			return err
		}
		if len(invs) != 1 || invs[0].CustomerID != snap.CustomerID || invs[0].Status != "posted" {
			return problem("conflict", "Allocations must target a posted sales invoice for the same customer")
		}
		cn, err := q.LockCreditNote(ctx, identity.CompanyID, creditNoteID)
		if err != nil {
			return err
		}
		if cn.Status != "posted" {
			return problem("conflict", "Only posted credit notes can be allocated")
		}

		invAllocated, err := q.GetInvoiceActiveAllocationsTotal(ctx, identity.CompanyID, input.InvoiceID)
		if err != nil {
			return err
		}
		invBalanceDue := parseCentsString(invs[0].Total) - parseCentsString(invAllocated)
		if amtCents > invBalanceDue {
			return problem("conflict", "Allocation exceeds the sales invoice balance due")
		}
		refundedTotals, err := q.GetSourceRefundedTotals(ctx, partnerssql.GetSourceRefundedTotalsParams{
			CompanyID: identity.CompanyID, SourceCreditNoteID: &creditNoteID,
		})
		if err != nil {
			return err
		}
		unapplied := parseCentsString(cn.Total) - parseCentsString(cn.AmountAllocated) - parseCentsString(refundedTotals.CreditNoteRefunded)
		if amtCents > unapplied {
			return problem("conflict", "Allocation exceeds the credit note unapplied balance")
		}

		createdAlloc, err := q.CreateAllocation(ctx, partnerssql.CreateAllocationParams{
			CompanyID: identity.CompanyID, CustomerID: cn.CustomerID, InvoiceID: input.InvoiceID,
			CreditNoteID: &creditNoteID, Amount: amtNum, Status: "active", AppliedOn: cn.CreditNoteDate,
			CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		if err := recordAllocationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "allocation_created", createdAlloc.ID, nil, allocationSnapshot(allocationFrom(createdAlloc))); err != nil {
			return err
		}

		afterRow, err := q.GetCreditNote(ctx, identity.CompanyID, creditNoteID)
		if err != nil {
			return err
		}
		afterLines, err := q.ListCreditNoteLines(ctx, identity.CompanyID, creditNoteID)
		if err != nil {
			return err
		}
		afterAllocs, err := q.ListCreditNoteAllocations(ctx, identity.CompanyID, creditNoteID)
		if err != nil {
			return err
		}
		result = creditNoteFrom(afterRow, afterLines, afterAllocs)
		return nil
	}, company.Admin, company.Finance)
	return result, err
}

type preparedCreditNote struct {
	preparedInvoice
	cnDate      pgtype.Date
	reason      string
	allocations []preparedAllocation
}

func (s *Service) prepareCreditNoteDraft(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, input NewCreditNote, forPosting bool) (preparedCreditNote, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return preparedCreditNote{}, fieldProblem("validation_failed", "Provide a credit note reason of up to 500 characters", "reason")
	}
	invInput := NewSalesInvoice{
		CustomerID:  input.CustomerID,
		InvoiceDate: input.CreditNoteDate,
		Reference:   input.Reference,
		Notes:       input.Notes,
		Lines:       input.Lines,
	}
	prepInv, err := s.prepareInvoiceDraft(ctx, tx, q, companyID, invInput, forPosting)
	if err != nil {
		var issue Error
		if errors.As(err, &issue) && issue.Field == "invoice_date" {
			issue.Field = "credit_note_date"
			return preparedCreditNote{}, issue
		}
		return preparedCreditNote{}, err
	}

	if input.OriginalInvoiceID != nil {
		if *input.OriginalInvoiceID == uuid.Nil {
			return preparedCreditNote{}, fieldProblem("validation_failed", "Provide a valid original_invoice_id", "original_invoice_id")
		}
		orig, err := q.GetSalesInvoice(ctx, companyID, *input.OriginalInvoiceID)
		if errors.Is(err, pgx.ErrNoRows) || orig.CustomerID != input.CustomerID || orig.Status != "posted" {
			return preparedCreditNote{}, problem("conflict", "Original invoice must be a posted sales invoice for the same customer")
		}
		if err != nil {
			return preparedCreditNote{}, err
		}
		priorCreditsStr, err := q.GetInvoicePostedCreditNotesTotal(ctx, companyID, *input.OriginalInvoiceID)
		if err != nil {
			return preparedCreditNote{}, err
		}
		if parseCentsString(priorCreditsStr)+prepInv.totalCents > parseCentsString(orig.Total) {
			return preparedCreditNote{}, problem("conflict", "Credit notes linked to an invoice cannot exceed the invoice total")
		}
	}

	allocs := make([]preparedAllocation, 0, len(input.Allocations))
	var totalAllocCents int64
	invIDs := make([]uuid.UUID, 0, len(input.Allocations))
	perInvoice := make(map[uuid.UUID]int64, len(input.Allocations))
	for i, a := range input.Allocations {
		field := fmt.Sprintf("allocations[%d]", i)
		if a.InvoiceID == uuid.Nil {
			return preparedCreditNote{}, fieldProblem("validation_failed", "Provide a valid invoice_id", field+".invoice_id")
		}
		amtRat, amtNum, err := parsePositiveDecimal(a.Amount, field+".amount", false)
		if err != nil {
			return preparedCreditNote{}, err
		}
		amtCents := roundHalfUpCents(amtRat)
		totalAllocCents += amtCents
		if _, seen := perInvoice[a.InvoiceID]; !seen {
			invIDs = append(invIDs, a.InvoiceID)
		}
		perInvoice[a.InvoiceID] += amtCents
		allocs = append(allocs, preparedAllocation{invoiceID: a.InvoiceID, amountNum: amtNum})
	}
	if totalAllocCents > prepInv.totalCents {
		return preparedCreditNote{}, problem("conflict", "Total allocations cannot exceed credit note total")
	}
	if len(invIDs) > 0 {
		lockedInvs, err := q.LockSalesInvoicesByIDs(ctx, companyID, invIDs)
		if err != nil {
			return preparedCreditNote{}, err
		}
		if len(lockedInvs) != len(invIDs) {
			return preparedCreditNote{}, problem("conflict", "Allocations must target posted sales invoices in this company")
		}
		for _, inv := range lockedInvs {
			if inv.CustomerID != input.CustomerID || inv.Status != "posted" {
				return preparedCreditNote{}, problem("conflict", "Allocations must target posted sales invoices for the same customer")
			}
			alreadyAllocated, err := q.GetInvoiceActiveAllocationsTotal(ctx, companyID, inv.ID)
			if err != nil {
				return preparedCreditNote{}, err
			}
			balDue := parseCentsString(inv.Total) - parseCentsString(alreadyAllocated)
			if perInvoice[inv.ID] > balDue {
				return preparedCreditNote{}, problem("conflict", "Allocation exceeds the sales invoice balance due")
			}
		}
	}

	return preparedCreditNote{
		preparedInvoice: prepInv,
		cnDate:          prepInv.invoiceDate,
		reason:          reason,
		allocations:     allocs,
	}, nil
}

func lockCreditNoteInvoices(ctx context.Context, q *partnerssql.Queries, companyID, customerID uuid.UUID, origID *uuid.UUID, allocs []partnerssql.AllocationRow) error {
	seen := make(map[uuid.UUID]struct{}, len(allocs)+1)
	invIDs := make([]uuid.UUID, 0, len(allocs)+1)
	if origID != nil {
		seen[*origID] = struct{}{}
		invIDs = append(invIDs, *origID)
	}
	for _, a := range allocs {
		if _, ok := seen[a.InvoiceID]; !ok {
			seen[a.InvoiceID] = struct{}{}
			invIDs = append(invIDs, a.InvoiceID)
		}
	}
	if len(invIDs) == 0 {
		return nil
	}
	lockedInvs, err := q.LockSalesInvoicesByIDs(ctx, companyID, invIDs)
	if err != nil {
		return err
	}
	if len(lockedInvs) != len(invIDs) {
		return problem("conflict", "Referenced sales invoices must exist in this company")
	}
	for _, inv := range lockedInvs {
		if inv.CustomerID != customerID || inv.Status != "posted" {
			return problem("conflict", "Referenced sales invoices must be posted for the same customer")
		}
	}
	return nil
}

func buildCreditNoteJournalLines(arAccountID, customerID uuid.UUID, cnNumber string, prep preparedInvoice) []accounting.NewJournalLine {
	totalStr := formatCents(prep.totalCents)
	zeroStr := "0.00"

	revOrder := make([]uuid.UUID, 0, len(prep.lines))
	revSums := make(map[uuid.UUID]int64)
	vatOrder := make([]uuid.UUID, 0, len(prep.lines))
	vatSums := make(map[uuid.UUID]int64)

	for _, l := range prep.lines {
		if l.netCents > 0 {
			if _, ok := revSums[l.accountID]; !ok {
				revOrder = append(revOrder, l.accountID)
			}
			revSums[l.accountID] += l.netCents
		}
		if l.vatCents > 0 && l.vatAccountID != nil {
			if _, ok := vatSums[*l.vatAccountID]; !ok {
				vatOrder = append(vatOrder, *l.vatAccountID)
			}
			vatSums[*l.vatAccountID] += l.vatCents
		}
	}

	lines := make([]accounting.NewJournalLine, 0, len(revOrder)+len(vatOrder)+1)
	for _, acctID := range revOrder {
		amt := formatCents(revSums[acctID])
		lines = append(lines, accounting.NewJournalLine{AccountID: acctID, Debit: &amt, Credit: &zeroStr, Memo: cnNumber})
	}
	for _, acctID := range vatOrder {
		amt := formatCents(vatSums[acctID])
		lines = append(lines, accounting.NewJournalLine{AccountID: acctID, Debit: &amt, Credit: &zeroStr, Memo: cnNumber})
	}
	lines = append(lines, accounting.NewJournalLine{
		AccountID: arAccountID, Debit: &zeroStr, Credit: &totalStr, Memo: cnNumber, PartnerID: &customerID,
	})
	return lines
}

func creditNoteFrom(row partnerssql.CreditNoteRow, lineRows []partnerssql.CreditNoteLineRow, allocRows []partnerssql.AllocationRow) CreditNote {
	allocated := row.AmountAllocated
	if allocated == "" {
		allocated = "0.00"
	}
	refunded := row.AmountRefunded
	if refunded == "" {
		refunded = "0.00"
	}
	unapplied := subtractDecimals(subtractDecimals(row.Total, allocated), refunded)
	if row.Status == "void" {
		unapplied = "0.00"
	}
	cn := CreditNote{
		ID:                row.ID,
		CompanyID:         row.CompanyID,
		CustomerID:        row.CustomerID,
		OriginalInvoiceID: row.OriginalInvoiceID,
		CreditNoteNumber:  row.CreditNoteNumber,
		NumberSeq:         row.NumberSeq,
		CreditNoteDate:    row.CreditNoteDate.Time.Format(time.DateOnly),
		Reason:            row.Reason,
		Status:            row.Status,
		Reference:         row.Reference,
		Notes:             row.Notes,
		Subtotal:          row.Subtotal,
		VATTotal:          row.VATTotal,
		Total:             row.Total,
		JournalEntryID:    row.JournalEntryID,
		IsOpening:         row.IsOpening,
		ExternalNumber:    row.ExternalNumber,
		Version:           row.Version,
		CreatedBy:         row.CreatedBy,
		CreatedAt:         row.CreatedAt.Time,
		UpdatedAt:         row.UpdatedAt.Time,
		PostedBy:          row.PostedBy,
		VoidedBy:          row.VoidedBy,
		VoidReason:        row.VoidReason,
		VoidEntryID:       row.VoidEntryID,
		AmountAllocated:   allocated,
		UnappliedAmount:   unapplied,
	}
	if row.PostedAt.Valid {
		t := row.PostedAt.Time
		cn.PostedAt = &t
	}
	if row.VoidedAt.Valid {
		t := row.VoidedAt.Time
		cn.VoidedAt = &t
	}
	if lineRows != nil {
		cn.Lines = make([]SalesInvoiceLine, 0, len(lineRows))
		for _, lr := range lineRows {
			cn.Lines = append(cn.Lines, SalesInvoiceLine{
				ID: lr.ID, LineNumber: lr.LineNumber, Description: lr.Description,
				Quantity: lr.Quantity, UnitPrice: lr.UnitPrice, LineNet: lr.LineNet,
				AccountID: lr.AccountID, TaxRateID: lr.TaxRateID, VATAmount: lr.VATAmount, LineTotal: lr.LineTotal,
			})
		}
	}
	if allocRows != nil {
		cn.Allocations = make([]Allocation, 0, len(allocRows))
		for _, ar := range allocRows {
			cn.Allocations = append(cn.Allocations, allocationFrom(ar))
		}
	}
	return cn
}

func creditNoteSnapshot(cn CreditNote) audit.Snapshot {
	return audit.Snapshot{
		"customer_id":         cn.CustomerID,
		"original_invoice_id": cn.OriginalInvoiceID,
		"credit_note_number":  cn.CreditNoteNumber,
		"credit_note_date":    cn.CreditNoteDate,
		"reason":              cn.Reason,
		"status":              cn.Status,
		"subtotal":            cn.Subtotal,
		"vat_total":           cn.VATTotal,
		"total":               cn.Total,
		"journal_entry_id":    cn.JournalEntryID,
		"void_reason":         cn.VoidReason,
		"void_entry_id":       cn.VoidEntryID,
	}
}

func recordCreditNoteAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "credit_note", EntityID: entityID, Action: action, Before: before, After: after,
	})
}
