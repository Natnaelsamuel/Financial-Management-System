package partners

import (
	"context"
	"errors"
	"fmt"
	"math/big"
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
	errDebitNoteNotFound = problem("not_found", "Debit note not found")
	errDebitNoteNotDraft = problem("conflict", "Only draft debit notes can be edited, deleted, or posted")
	errDebitNoteVersion  = fieldProblem("version_conflict", "Debit note has changed. Reload it before saving", "version")
)

type DebitNote struct {
	ID              uuid.UUID           `json:"id"`
	CompanyID       uuid.UUID           `json:"company_id"`
	VendorID        uuid.UUID           `json:"vendor_id"`
	OriginalBillID  *uuid.UUID          `json:"original_bill_id"`
	DebitNoteNumber *string             `json:"debit_note_number"`
	NumberSeq       *int64              `json:"number_seq"`
	DebitNoteDate   string              `json:"debit_note_date"`
	Reason          string              `json:"reason"`
	Status          string              `json:"status"`
	VendorReference string              `json:"vendor_reference"`
	Notes           string              `json:"notes"`
	Subtotal        string              `json:"subtotal"`
	VATTotal        string              `json:"vat_total"`
	Total           string              `json:"total"`
	JournalEntryID  *uuid.UUID          `json:"journal_entry_id"`
	Version         int32               `json:"version"`
	CreatedBy       uuid.UUID           `json:"created_by"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
	PostedBy        *uuid.UUID          `json:"posted_by"`
	PostedAt        *time.Time          `json:"posted_at"`
	VoidedBy        *uuid.UUID          `json:"voided_by"`
	VoidedAt        *time.Time          `json:"voided_at"`
	VoidReason      *string             `json:"void_reason"`
	VoidEntryID     *uuid.UUID          `json:"void_entry_id"`
	AmountAllocated string              `json:"amount_allocated"`
	UnappliedAmount string              `json:"unapplied_amount"`
	Lines           []PurchaseBillLine  `json:"lines,omitempty"`
	Allocations     []PayableAllocation `json:"allocations,omitempty"`
}

type NewDebitNote struct {
	VendorID        uuid.UUID                `json:"vendor_id"`
	OriginalBillID  *uuid.UUID               `json:"original_bill_id"`
	DebitNoteDate   string                   `json:"debit_note_date"`
	Reason          string                   `json:"reason"`
	VendorReference string                   `json:"vendor_reference"`
	Notes           string                   `json:"notes"`
	Lines           []NewPurchaseBillLine    `json:"lines"`
	Allocations     []ProposedBillAllocation `json:"allocations"`
}

type UpdateDebitNoteInput struct {
	NewDebitNote
	Version int32 `json:"version"`
}

type VoidDebitNoteInput struct {
	Reason   string  `json:"reason"`
	VoidDate *string `json:"void_date"`
}

type debitNoteFilters struct {
	status   string
	vendorID *uuid.UUID
	fromDate pgtype.Date
	toDate   pgtype.Date
	search   string
}

func parseDebitNoteFilters(query url.Values) (debitNoteFilters, error) {
	vf, err := parseVendorPaymentFilters(query)
	if err != nil {
		return debitNoteFilters{}, err
	}
	return debitNoteFilters(vf), nil
}

func (s *Service) ListDebitNotes(ctx context.Context, identity auth.Identity, filters debitNoteFilters, page, size int32) (Page[DebitNote], error) {
	result := Page[DebitNote]{Items: []DebitNote{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := partnerssql.New(tx).ListDebitNotes(ctx, partnerssql.ListDebitNotesParams{
			CompanyID: identity.CompanyID, Status: filters.status, VendorID: filters.vendorID,
			FromDate: filters.fromDate, ToDate: filters.toDate, SearchText: filters.search,
			PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, debitNoteFrom(row, nil, nil))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetDebitNote(ctx context.Context, identity auth.Identity, id uuid.UUID) (DebitNote, error) {
	var result DebitNote
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		row, err := q.GetDebitNote(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errDebitNoteNotFound
		}
		if err != nil {
			return err
		}
		lines, err := q.ListDebitNoteLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		allocs, err := q.ListDebitNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = debitNoteFrom(row, lines, allocs)
		return nil
	})
	return result, err
}

func (s *Service) CreateDebitNote(ctx context.Context, identity auth.Identity, input NewDebitNote) (DebitNote, error) {
	var result DebitNote
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		prep, err := s.prepareDebitNoteDraft(ctx, tx, q, identity.CompanyID, input, false)
		if err != nil {
			return err
		}
		if err := lockAndCheckBillsForAllocations(ctx, q, identity.CompanyID, input.VendorID, prep.allocs); err != nil {
			return err
		}
		row, err := q.CreateDebitNote(ctx, partnerssql.CreateDebitNoteParams{
			CompanyID: identity.CompanyID, VendorID: input.VendorID, OriginalBillID: input.OriginalBillID,
			DebitNoteDate: prep.debitNoteDate, Reason: prep.reason, VendorReference: prep.vendorRef, Notes: prep.notes,
			Subtotal: prep.subtotalNum, VatTotal: prep.vatNum, Total: prep.totalNum, CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		lineRows, err := replaceDebitNoteLines(ctx, q, identity.CompanyID, row.ID, prep.lines)
		if err != nil {
			return err
		}
		allocRows, err := replaceDebitNotePendingAllocations(ctx, q, identity.CompanyID, input.VendorID, row.ID, prep.debitNoteDate, identity.UserID, prep.allocs)
		if err != nil {
			return err
		}
		row, err = q.GetDebitNote(ctx, identity.CompanyID, row.ID)
		if err != nil {
			return err
		}
		result = debitNoteFrom(row, lineRows, allocRows)
		return recordDebitNoteAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "debit_note_created", result.ID, nil, debitNoteSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateDebitNote(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateDebitNoteInput) (DebitNote, error) {
	if input.Version <= 0 {
		return DebitNote{}, fieldProblem("validation_failed", "Provide a valid debit note version", "version")
	}
	var result DebitNote
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockDebitNote(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errDebitNoteNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errDebitNoteNotDraft
		}
		if beforeRow.Version != input.Version {
			return errDebitNoteVersion
		}
		beforeLines, err := q.ListDebitNoteLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		beforeAllocs, err := q.ListDebitNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := debitNoteFrom(beforeRow, beforeLines, beforeAllocs)

		prep, err := s.prepareDebitNoteDraft(ctx, tx, q, identity.CompanyID, input.NewDebitNote, false)
		if err != nil {
			return err
		}
		if err := lockAndCheckBillsForAllocations(ctx, q, identity.CompanyID, input.VendorID, prep.allocs); err != nil {
			return err
		}
		if _, err := q.UpdateDebitNoteDraft(ctx, partnerssql.UpdateDebitNoteDraftParams{
			CompanyID: identity.CompanyID, ID: id, Version: input.Version,
			VendorID: input.VendorID, OriginalBillID: input.OriginalBillID,
			DebitNoteDate: prep.debitNoteDate, Reason: prep.reason, VendorReference: prep.vendorRef, Notes: prep.notes,
			Subtotal: prep.subtotalNum, VatTotal: prep.vatNum, Total: prep.totalNum,
		}); errors.Is(err, pgx.ErrNoRows) {
			return errDebitNoteVersion
		} else if err != nil {
			return err
		}
		if err := q.DeleteDebitNoteLines(ctx, identity.CompanyID, id); err != nil {
			return err
		}
		if err := q.DeletePendingDebitNoteAllocations(ctx, identity.CompanyID, id); err != nil {
			return err
		}
		lineRows, err := replaceDebitNoteLines(ctx, q, identity.CompanyID, id, prep.lines)
		if err != nil {
			return err
		}
		allocRows, err := replaceDebitNotePendingAllocations(ctx, q, identity.CompanyID, input.VendorID, id, prep.debitNoteDate, identity.UserID, prep.allocs)
		if err != nil {
			return err
		}
		afterRow, err := q.GetDebitNote(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = debitNoteFrom(afterRow, lineRows, allocRows)
		return recordDebitNoteAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "debit_note_updated", id, debitNoteSnapshot(before), debitNoteSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeleteDebitNote(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockDebitNote(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errDebitNoteNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errDebitNoteNotDraft
		}
		beforeLines, err := q.ListDebitNoteLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		beforeAllocs, err := q.ListDebitNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := debitNoteFrom(beforeRow, beforeLines, beforeAllocs)
		deleted, err := q.DeleteDebitNoteDraft(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if deleted != 1 {
			return errDebitNoteNotDraft
		}
		return recordDebitNoteAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "debit_note_deleted", id, debitNoteSnapshot(before), nil)
	}, company.Admin, company.Finance)
}

func (s *Service) PostDebitNote(ctx context.Context, identity auth.Identity, id uuid.UUID) (DebitNote, error) {
	var result DebitNote
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if settings.Mode == company.PostingBatch {
			return problem("batch_mode_requires_batch", "This company uses batch posting; add the draft to a batch and post the batch")
		}
		posted, _, err := s.postDebitNoteInTx(ctx, tx, identity.CompanyID, identity.UserID, role, id, nil)
		if err != nil {
			return err
		}
		result = posted
		return nil
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) postDebitNoteInTx(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, batchID *uuid.UUID) (DebitNote, accounting.JournalEntryDetail, error) {
	q := partnerssql.New(tx)
	snap, err := q.GetDebitNote(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return DebitNote{}, accounting.JournalEntryDetail{}, errDebitNoteNotFound
	}
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	beforeAllocs, err := q.ListDebitNoteAllocations(ctx, companyID, id)
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	pendingAllocs := make([]preparedBillAlloc, 0, len(beforeAllocs))
	for _, a := range beforeAllocs {
		if a.Status == "pending" {
			pendingAllocs = append(pendingAllocs, preparedBillAlloc{
				billID: a.BillID, cents: parseCentsString(a.Amount),
			})
		}
	}

	// Lock order: vendor, bills ordered by id (including original_bill_id), debit note, number_sequences.
	vend, err := q.LockVendor(ctx, companyID, snap.VendorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return DebitNote{}, accounting.JournalEntryDetail{}, errDebitNoteNotFound
	}
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	if snap.OriginalBillID != nil {
		if _, err := q.LockPurchaseBillsByIDs(ctx, companyID, []uuid.UUID{*snap.OriginalBillID}); err != nil {
			return DebitNote{}, accounting.JournalEntryDetail{}, err
		}
	}
	if err := lockAndCheckBillsForAllocations(ctx, q, companyID, vend.ID, pendingAllocs); err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	dn, err := q.LockDebitNote(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return DebitNote{}, accounting.JournalEntryDetail{}, errDebitNoteNotFound
	}
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	if dn.VendorID != vend.ID {
		return DebitNote{}, accounting.JournalEntryDetail{}, problem("conflict", "Debit note vendor changed; retry posting")
	}
	if dn.Status != "draft" {
		return DebitNote{}, accounting.JournalEntryDetail{}, errDebitNoteNotDraft
	}
	if !vend.IsActive {
		return DebitNote{}, accounting.JournalEntryDetail{}, problem("conflict", "Inactive vendors cannot receive new posted debit notes")
	}

	lineRows, err := q.ListDebitNoteLines(ctx, companyID, id)
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	reinput := NewDebitNote{
		VendorID:        dn.VendorID,
		OriginalBillID:  dn.OriginalBillID,
		DebitNoteDate:   dn.DebitNoteDate.Time.Format(time.DateOnly),
		Reason:          dn.Reason,
		VendorReference: dn.VendorReference,
		Notes:           dn.Notes,
		Lines:           make([]NewPurchaseBillLine, 0, len(lineRows)),
	}
	for _, lr := range lineRows {
		reinput.Lines = append(reinput.Lines, NewPurchaseBillLine{
			Description: lr.Description, Quantity: lr.Quantity, UnitPrice: lr.UnitPrice,
			AccountID: lr.AccountID, TaxRateID: lr.TaxRateID,
		})
	}
	for _, a := range beforeAllocs {
		if a.Status == "pending" {
			reinput.Allocations = append(reinput.Allocations, ProposedBillAllocation{
				BillID: a.BillID, Amount: a.Amount,
			})
		}
	}
	prep, err := s.prepareDebitNoteDraft(ctx, tx, q, companyID, reinput, true)
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	apMapping, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_payable")
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, fieldProblem("validation_failed", "Configure the accounts payable mapping before posting debit notes", "accounts_payable")
	}

	seq, err := s.accounting.NextNumber(ctx, tx, companyID, "debit_note")
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	dnNumber := fmt.Sprintf("DN-%06d", seq)

	journalLines := buildDebitNoteJournalLines(apMapping.AccountID, vend.ID, dnNumber, prep)
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	je, err := (accounting.Poster{}).Post(audit.WithActor(ctx, actor), tx, accounting.NewEntry{
		CompanyID:  companyID,
		SourceType: "debit_note",
		SourceID:   &dn.ID,
		BatchID:    batchID,
		NewJournalDraft: accounting.NewJournalDraft{
			EntryDate:   dn.DebitNoteDate.Time.Format(time.DateOnly),
			Description: fmt.Sprintf("Debit note %s — %s", dnNumber, vend.Name),
			Lines:       journalLines,
		},
	})
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, mapAccountingError(err)
	}

	updated, err := q.MarkDebitNotePosted(ctx, partnerssql.MarkDebitNotePostedParams{
		CompanyID: companyID, ID: id, DebitNoteNumber: dnNumber, NumberSeq: seq,
		Subtotal: prep.subtotalNum, VatTotal: prep.vatNum, Total: prep.totalNum,
		JournalEntryID: je.ID, PostedBy: userID,
	})
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	if updated != 1 {
		return DebitNote{}, accounting.JournalEntryDetail{}, errDebitNoteNotDraft
	}
	if err := q.ActivateDebitNoteAllocations(ctx, companyID, id, dn.DebitNoteDate); err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}

	afterRow, err := q.GetDebitNote(ctx, companyID, id)
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	afterLines, err := q.ListDebitNoteLines(ctx, companyID, id)
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	afterAllocs, err := q.ListDebitNoteAllocations(ctx, companyID, id)
	if err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	before := debitNoteFrom(dn, lineRows, beforeAllocs)
	result := debitNoteFrom(afterRow, afterLines, afterAllocs)
	if err := recordDebitNoteAudit(ctx, tx, companyID, userID, role, "debit_note_posted", id, debitNoteSnapshot(before), debitNoteSnapshot(result)); err != nil {
		return DebitNote{}, accounting.JournalEntryDetail{}, err
	}
	return result, je, nil
}

func buildDebitNoteJournalLines(apAccountID, vendorID uuid.UUID, dnNumber string, prep preparedDebitNote) []accounting.NewJournalLine {
	zeroStr := "0.00"
	totalStr := formatCents(prep.totalCents)
	lines := []accounting.NewJournalLine{
		{AccountID: apAccountID, Debit: &totalStr, Credit: &zeroStr, Memo: dnNumber, PartnerID: &vendorID},
	}

	expOrder := make([]uuid.UUID, 0, len(prep.lines))
	expSums := make(map[uuid.UUID]int64)
	vatOrder := make([]uuid.UUID, 0, len(prep.lines))
	vatSums := make(map[uuid.UUID]int64)

	for _, l := range prep.lines {
		if l.netCents > 0 {
			if _, ok := expSums[l.accountID]; !ok {
				expOrder = append(expOrder, l.accountID)
			}
			expSums[l.accountID] += l.netCents
		}
		if l.vatCents > 0 && l.vatAccountID != nil {
			if _, ok := vatSums[*l.vatAccountID]; !ok {
				vatOrder = append(vatOrder, *l.vatAccountID)
			}
			vatSums[*l.vatAccountID] += l.vatCents
		}
	}

	for _, acctID := range expOrder {
		amt := formatCents(expSums[acctID])
		lines = append(lines, accounting.NewJournalLine{AccountID: acctID, Debit: &zeroStr, Credit: &amt, Memo: dnNumber})
	}
	for _, acctID := range vatOrder {
		amt := formatCents(vatSums[acctID])
		lines = append(lines, accounting.NewJournalLine{AccountID: acctID, Debit: &zeroStr, Credit: &amt, Memo: dnNumber})
	}
	return lines
}

func (s *Service) VoidDebitNote(ctx context.Context, identity auth.Identity, id uuid.UUID, input VoidDebitNoteInput) (DebitNote, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return DebitNote{}, fieldProblem("validation_failed", "Provide a valid void reason", "reason")
	}
	voidDate := time.Now().UTC().Format(time.DateOnly)
	if input.VoidDate != nil {
		voidDate = *input.VoidDate
		if _, err := parseDate(voidDate, "void_date"); err != nil {
			return DebitNote{}, err
		}
	}

	var result DebitNote
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		snap, err := q.GetDebitNote(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errDebitNoteNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockVendor(ctx, identity.CompanyID, snap.VendorID); err != nil {
			return err
		}
		dn, err := q.LockDebitNote(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if dn.Status != "posted" || dn.JournalEntryID == nil {
			return problem("conflict", "Only posted debit notes can be voided")
		}
		hasAlloc, err := q.HasActiveDebitNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if hasAlloc {
			return problem("conflict", "Voiding is refused while this debit note has active allocations")
		}
		if s.debitNoteRefundChecker != nil {
			hasRefund, err := s.debitNoteRefundChecker(ctx, tx, identity.CompanyID, id)
			if err != nil {
				return err
			}
			if hasRefund {
				return problem("has_refunds", "Voiding is refused while this debit note has posted refunds")
			}
		} else {
			refundedTotals, err := q.GetSourceRefundedTotals(ctx, partnerssql.GetSourceRefundedTotalsParams{
				CompanyID: identity.CompanyID, SourceDebitNoteID: &id,
			})
			if err != nil {
				return err
			}
			if parseCentsString(refundedTotals.DebitNoteRefunded) > 0 {
				return problem("has_refunds", "Voiding is refused while this debit note has posted refunds")
			}
		}

		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		revEntry, err := (accounting.Poster{}).ReverseDocument(audit.WithActor(ctx, actor), tx, identity.CompanyID, *dn.JournalEntryID, voidDate, reason)
		if err != nil {
			return mapAccountingError(err)
		}

		updated, err := q.MarkDebitNoteVoid(ctx, partnerssql.MarkDebitNoteVoidParams{
			CompanyID: identity.CompanyID, ID: id, VoidedBy: identity.UserID, VoidReason: reason, VoidEntryID: revEntry.ID,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return problem("conflict", "Only posted debit notes can be voided")
		}

		lineRows, err := q.ListDebitNoteLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		allocRows, err := q.ListDebitNoteAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterRow, err := q.GetDebitNote(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := debitNoteFrom(dn, lineRows, allocRows)
		result = debitNoteFrom(afterRow, lineRows, allocRows)
		return recordDebitNoteAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, "debit_note_voided", id, debitNoteSnapshot(before), debitNoteSnapshot(result))
	})
	return result, err
}

func (s *Service) AllocateDebitNote(ctx context.Context, identity auth.Identity, debitNoteID uuid.UUID, input ProposedBillAllocation) (DebitNote, error) {
	if input.BillID == uuid.Nil {
		return DebitNote{}, fieldProblem("validation_failed", "Provide a valid bill_id", "bill_id")
	}
	amtRat, amtNum, err := parsePositiveDecimal(input.Amount, "amount", false)
	if err != nil {
		return DebitNote{}, err
	}
	amtCents := roundHalfUpCents(amtRat)

	var result DebitNote
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		snap, err := q.GetDebitNote(ctx, identity.CompanyID, debitNoteID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errDebitNoteNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockVendor(ctx, identity.CompanyID, snap.VendorID); err != nil {
			return err
		}
		bills, err := q.LockPurchaseBillsByIDs(ctx, identity.CompanyID, []uuid.UUID{input.BillID})
		if err != nil {
			return err
		}
		if len(bills) != 1 || bills[0].VendorID != snap.VendorID || bills[0].Status != "posted" {
			return problem("conflict", "Allocations must target a posted purchase bill for the same vendor")
		}
		dn, err := q.LockDebitNote(ctx, identity.CompanyID, debitNoteID)
		if err != nil {
			return err
		}
		if dn.Status != "posted" {
			return problem("conflict", "Only posted debit notes can be allocated")
		}

		billAllocated, err := q.GetBillActiveAllocationsTotal(ctx, identity.CompanyID, input.BillID)
		if err != nil {
			return err
		}
		billBalanceDue := parseCentsString(bills[0].Total) - parseCentsString(billAllocated)
		if amtCents > billBalanceDue {
			return problem("conflict", "Allocation exceeds the purchase bill balance due")
		}
		refundedTotals, err := q.GetSourceRefundedTotals(ctx, partnerssql.GetSourceRefundedTotalsParams{
			CompanyID: identity.CompanyID, SourceDebitNoteID: &debitNoteID,
		})
		if err != nil {
			return err
		}
		unapplied := parseCentsString(dn.Total) - parseCentsString(dn.AmountAllocated) - parseCentsString(refundedTotals.DebitNoteRefunded)
		if amtCents > unapplied {
			return problem("conflict", "Allocation exceeds the debit note unapplied balance")
		}

		createdAlloc, err := q.CreatePayableAllocation(ctx, partnerssql.CreatePayableAllocationParams{
			CompanyID: identity.CompanyID, VendorID: dn.VendorID, BillID: input.BillID,
			DebitNoteID: &debitNoteID, Amount: amtNum, Status: "active", AppliedOn: dn.DebitNoteDate,
			CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		if err := recordPayableAllocationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "payable_allocation_created", createdAlloc.ID, nil, payableAllocationSnapshot(payableAllocationFrom(createdAlloc))); err != nil {
			return err
		}

		afterRow, err := q.GetDebitNote(ctx, identity.CompanyID, debitNoteID)
		if err != nil {
			return err
		}
		lines, err := q.ListDebitNoteLines(ctx, identity.CompanyID, debitNoteID)
		if err != nil {
			return err
		}
		allocs, err := q.ListDebitNoteAllocations(ctx, identity.CompanyID, debitNoteID)
		if err != nil {
			return err
		}
		result = debitNoteFrom(afterRow, lines, allocs)
		return nil
	}, company.Admin, company.Finance)
	return result, err
}

type preparedDebitNote struct {
	debitNoteDate pgtype.Date
	reason        string
	vendorRef     string
	notes         string
	subtotalNum   pgtype.Numeric
	vatNum        pgtype.Numeric
	totalNum      pgtype.Numeric
	totalCents    int64
	lines         []preparedLine
	allocs        []preparedBillAlloc
}

func (s *Service) prepareDebitNoteDraft(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, input NewDebitNote, forPosting bool) (preparedDebitNote, error) {
	if input.VendorID == uuid.Nil {
		return preparedDebitNote{}, fieldProblem("validation_failed", "Provide a valid vendor_id", "vendor_id")
	}
	vend, err := q.GetVendor(ctx, partnerssql.GetVendorParams{CompanyID: companyID, ID: input.VendorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return preparedDebitNote{}, fieldProblem("validation_failed", "Select a vendor in this company", "vendor_id")
	}
	if err != nil {
		return preparedDebitNote{}, err
	}
	if forPosting && !vend.IsActive {
		return preparedDebitNote{}, problem("conflict", "Inactive vendors cannot receive new posted debit notes")
	}

	dnDate, err := parseDate(input.DebitNoteDate, "debit_note_date")
	if err != nil {
		return preparedDebitNote{}, err
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return preparedDebitNote{}, fieldProblem("validation_failed", "Provide a debit note reason of up to 500 characters", "reason")
	}
	vendorRef := strings.TrimSpace(input.VendorReference)
	notes := strings.TrimSpace(input.Notes)
	if utf8.RuneCountInString(vendorRef) > 100 || strings.ContainsRune(vendorRef, 0) {
		return preparedDebitNote{}, fieldProblem("validation_failed", "Vendor reference must be up to 100 characters", "vendor_reference")
	}
	if utf8.RuneCountInString(notes) > 2000 || strings.ContainsRune(notes, 0) {
		return preparedDebitNote{}, fieldProblem("validation_failed", "Notes must be up to 2000 characters", "notes")
	}
	if len(input.Lines) == 0 || len(input.Lines) > 200 {
		return preparedDebitNote{}, fieldProblem("validation_failed", "Provide between 1 and 200 debit note lines", "lines")
	}

	var arControlID *uuid.UUID
	if arMap, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable"); err == nil {
		arControlID = &arMap.AccountID
	}

	var subtotalCents, vatTotalCents int64
	lines := make([]preparedLine, 0, len(input.Lines))
	for i, line := range input.Lines {
		prefix := fmt.Sprintf("lines[%d]", i)
		desc := strings.TrimSpace(line.Description)
		if utf8.RuneCountInString(desc) > 500 || strings.ContainsRune(desc, 0) {
			return preparedDebitNote{}, fieldProblem("validation_failed", "Line description must be up to 500 characters", prefix+".description")
		}
		qtyRat, qtyNum, err := parsePositiveDecimal(line.Quantity, prefix+".quantity", false)
		if err != nil {
			return preparedDebitNote{}, err
		}
		priceRat, priceNum, err := parsePositiveDecimal(line.UnitPrice, prefix+".unit_price", true)
		if err != nil {
			return preparedDebitNote{}, err
		}
		if line.AccountID == uuid.Nil {
			return preparedDebitNote{}, fieldProblem("validation_failed", "Provide a valid expense or asset account ID", prefix+".account_id")
		}
		acct, err := s.accounting.GetAccountInTx(ctx, tx, companyID, line.AccountID)
		if err != nil || !acct.IsActive || !acct.IsPostable || (acct.Type != "expense" && acct.Type != "asset") {
			return preparedDebitNote{}, fieldProblem("validation_failed", "Select an active postable expense or asset account in this company", prefix+".account_id")
		}
		if arControlID != nil && acct.ID == *arControlID {
			return preparedDebitNote{}, fieldProblem("validation_failed", "Control accounts cannot be used on debit note lines", prefix+".account_id")
		}

		netRat := new(big.Rat).Mul(qtyRat, priceRat)
		netCents := roundHalfUpCents(netRat)

		var vatCents int64
		var vatAcctID *uuid.UUID
		if line.TaxRateID != nil {
			tr, err := s.accounting.GetTaxRateInTx(ctx, tx, companyID, *line.TaxRateID)
			if err != nil || !tr.IsActive || tr.Kind != "vat" || (tr.AppliesTo != "purchases" && tr.AppliesTo != "both") {
				return preparedDebitNote{}, fieldProblem("validation_failed", "Select an active purchase VAT rate", prefix+".tax_rate_id")
			}
			rateRat, ok := new(big.Rat).SetString(tr.Rate)
			if !ok {
				return preparedDebitNote{}, fieldProblem("validation_failed", "Invalid tax rate value", prefix+".tax_rate_id")
			}
			if rateRat.Sign() > 0 {
				if forPosting && tr.InputAccountID == nil {
					return preparedDebitNote{}, fieldProblem("validation_failed", "Tax rate must have an input VAT account configured", prefix+".tax_rate_id")
				}
				vatAcctID = tr.InputAccountID
				vatRat := new(big.Rat).Mul(big.NewRat(netCents, 100), rateRat)
				vatRat.Quo(vatRat, big.NewRat(100, 1))
				vatCents = roundHalfUpCents(vatRat)
			}
		}

		lineTotalCents := netCents + vatCents
		subtotalCents += netCents
		vatTotalCents += vatCents

		lines = append(lines, preparedLine{
			lineNumber:   int32(i + 1),
			description:  desc,
			qtyNum:       qtyNum,
			priceNum:     priceNum,
			netNum:       centsToNumeric(netCents),
			vatNum:       centsToNumeric(vatCents),
			totalNum:     centsToNumeric(lineTotalCents),
			netCents:     netCents,
			vatCents:     vatCents,
			accountID:    line.AccountID,
			taxRateID:    line.TaxRateID,
			vatAccountID: vatAcctID,
		})
	}

	totalCents := subtotalCents + vatTotalCents
	if totalCents <= 0 {
		return preparedDebitNote{}, fieldProblem("validation_failed", "Debit note total must be greater than zero", "total")
	}

	if input.OriginalBillID != nil {
		if *input.OriginalBillID == uuid.Nil {
			return preparedDebitNote{}, fieldProblem("validation_failed", "Provide a valid original_bill_id", "original_bill_id")
		}
		orig, err := q.GetPurchaseBill(ctx, companyID, *input.OriginalBillID)
		if errors.Is(err, pgx.ErrNoRows) || orig.VendorID != input.VendorID || orig.Status != "posted" {
			return preparedDebitNote{}, problem("conflict", "Original bill must be a posted purchase bill for the same vendor")
		}
		if err != nil {
			return preparedDebitNote{}, err
		}
		priorCredited, err := q.GetPostedDebitNotesTotalForBill(ctx, companyID, orig.ID)
		if err != nil {
			return preparedDebitNote{}, err
		}
		if parseCentsString(priorCredited)+totalCents > parseCentsString(orig.Total) {
			return preparedDebitNote{}, problem("conflict", "Debit note total exceeds the original purchase bill total")
		}
	}

	allocs := make([]preparedBillAlloc, 0, len(input.Allocations))
	var allocTotal int64
	for i, a := range input.Allocations {
		prefix := fmt.Sprintf("allocations[%d]", i)
		if a.BillID == uuid.Nil {
			return preparedDebitNote{}, fieldProblem("validation_failed", "Provide a valid bill_id", prefix+".bill_id")
		}
		amtRat, amtNum, err := parsePositiveDecimal(a.Amount, prefix+".amount", false)
		if err != nil {
			return preparedDebitNote{}, err
		}
		cents := roundHalfUpCents(amtRat)
		allocTotal += cents
		allocs = append(allocs, preparedBillAlloc{billID: a.BillID, num: amtNum, cents: cents})
	}
	if allocTotal > totalCents {
		return preparedDebitNote{}, problem("conflict", "Allocations exceed the debit note total")
	}

	return preparedDebitNote{
		debitNoteDate: pgtype.Date{Time: dnDate, Valid: true},
		reason:        reason,
		vendorRef:     vendorRef,
		notes:         notes,
		subtotalNum:   centsToNumeric(subtotalCents),
		vatNum:        centsToNumeric(vatTotalCents),
		totalNum:      centsToNumeric(totalCents),
		totalCents:    totalCents,
		lines:         lines,
		allocs:        allocs,
	}, nil
}

func replaceDebitNoteLines(ctx context.Context, q *partnerssql.Queries, companyID, debitNoteID uuid.UUID, lines []preparedLine) ([]partnerssql.DebitNoteLineRow, error) {
	rows := make([]partnerssql.DebitNoteLineRow, 0, len(lines))
	for _, l := range lines {
		row, err := q.InsertDebitNoteLine(ctx, partnerssql.InsertDebitNoteLineParams{
			CompanyID: companyID, DebitNoteID: debitNoteID, LineNumber: l.lineNumber, Description: l.description,
			Quantity: l.qtyNum, UnitPrice: l.priceNum, LineNet: l.netNum,
			AccountID: l.accountID, TaxRateID: l.taxRateID, VatAmount: l.vatNum, LineTotal: l.totalNum,
		})
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func replaceDebitNotePendingAllocations(ctx context.Context, q *partnerssql.Queries, companyID, vendorID, debitNoteID uuid.UUID, appliedOn pgtype.Date, userID uuid.UUID, allocs []preparedBillAlloc) ([]partnerssql.PayableAllocationRow, error) {
	rows := make([]partnerssql.PayableAllocationRow, 0, len(allocs))
	for _, a := range allocs {
		row, err := q.CreatePayableAllocation(ctx, partnerssql.CreatePayableAllocationParams{
			CompanyID: companyID, VendorID: vendorID, BillID: a.billID,
			DebitNoteID: &debitNoteID, Amount: a.num, Status: "pending", AppliedOn: appliedOn,
			CreatedBy: userID,
		})
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func debitNoteFrom(row partnerssql.DebitNoteRow, lineRows []partnerssql.DebitNoteLineRow, allocRows []partnerssql.PayableAllocationRow) DebitNote {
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
	dn := DebitNote{
		ID:              row.ID,
		CompanyID:       row.CompanyID,
		VendorID:        row.VendorID,
		OriginalBillID:  row.OriginalBillID,
		DebitNoteNumber: row.DebitNoteNumber,
		NumberSeq:       row.NumberSeq,
		DebitNoteDate:   row.DebitNoteDate.Time.Format(time.DateOnly),
		Reason:          row.Reason,
		Status:          row.Status,
		VendorReference: row.VendorReference,
		Notes:           row.Notes,
		Subtotal:        row.Subtotal,
		VATTotal:        row.VatTotal,
		Total:           row.Total,
		JournalEntryID:  row.JournalEntryID,
		Version:         row.Version,
		CreatedBy:       row.CreatedBy,
		CreatedAt:       row.CreatedAt.Time,
		UpdatedAt:       row.UpdatedAt.Time,
		PostedBy:        row.PostedBy,
		VoidedBy:        row.VoidedBy,
		VoidReason:      row.VoidReason,
		VoidEntryID:     row.VoidEntryID,
		AmountAllocated: allocated,
		UnappliedAmount: unapplied,
	}
	if row.PostedAt.Valid {
		t := row.PostedAt.Time
		dn.PostedAt = &t
	}
	if row.VoidedAt.Valid {
		t := row.VoidedAt.Time
		dn.VoidedAt = &t
	}
	if lineRows != nil {
		dn.Lines = make([]PurchaseBillLine, 0, len(lineRows))
		for _, lr := range lineRows {
			dn.Lines = append(dn.Lines, PurchaseBillLine{
				ID: lr.ID, LineNumber: lr.LineNumber, Description: lr.Description,
				Quantity: lr.Quantity, UnitPrice: lr.UnitPrice, LineNet: lr.LineNet,
				AccountID: lr.AccountID, TaxRateID: lr.TaxRateID, VATAmount: lr.VatAmount, LineTotal: lr.LineTotal,
			})
		}
	}
	if allocRows != nil {
		dn.Allocations = make([]PayableAllocation, 0, len(allocRows))
		for _, ar := range allocRows {
			dn.Allocations = append(dn.Allocations, payableAllocationFrom(ar))
		}
	}
	return dn
}

func debitNoteSnapshot(dn DebitNote) audit.Snapshot {
	return audit.Snapshot{
		"vendor_id":         dn.VendorID,
		"original_bill_id":  dn.OriginalBillID,
		"debit_note_number": dn.DebitNoteNumber,
		"debit_note_date":   dn.DebitNoteDate,
		"reason":            dn.Reason,
		"status":            dn.Status,
		"subtotal":          dn.Subtotal,
		"vat_total":         dn.VATTotal,
		"total":             dn.Total,
		"journal_entry_id":  dn.JournalEntryID,
		"void_reason":       dn.VoidReason,
		"void_entry_id":     dn.VoidEntryID,
	}
}

func recordDebitNoteAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "debit_note", EntityID: entityID, Action: action, Before: before, After: after,
	})
}
