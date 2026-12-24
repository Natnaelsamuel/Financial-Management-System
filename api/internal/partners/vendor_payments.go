package partners

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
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
	errVendorPaymentNotFound     = problem("not_found", "Vendor payment not found")
	errVendorPaymentNotDraft     = problem("conflict", "Only draft vendor payments can be edited, deleted, or posted")
	errVendorPaymentVersion      = fieldProblem("version_conflict", "Vendor payment has changed. Reload it before saving", "version")
	errPayableAllocationNotFound = problem("not_found", "Payable allocation not found")
)

type PayableAllocation struct {
	ID          uuid.UUID  `json:"id"`
	CompanyID   uuid.UUID  `json:"company_id"`
	VendorID    uuid.UUID  `json:"vendor_id"`
	BillID      uuid.UUID  `json:"bill_id"`
	PaymentID   *uuid.UUID `json:"payment_id"`
	DebitNoteID *uuid.UUID `json:"debit_note_id"`
	Amount      string     `json:"amount"`
	Status      string     `json:"status"`
	AppliedOn   string     `json:"applied_on"`
	ReversedOn  *string    `json:"reversed_on"`
	CreatedBy   uuid.UUID  `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
}

type VendorPayment struct {
	ID                uuid.UUID           `json:"id"`
	CompanyID         uuid.UUID           `json:"company_id"`
	VendorID          uuid.UUID           `json:"vendor_id"`
	PaymentNumber     *string             `json:"payment_number"`
	NumberSeq         *int64              `json:"number_seq"`
	PaymentDate       string              `json:"payment_date"`
	AccountID         uuid.UUID           `json:"account_id"`
	PaymentMethod     string              `json:"payment_method"`
	Reference         string              `json:"reference"`
	AmountPaid        string              `json:"amount_paid"`
	WithholdingAmount string              `json:"withholding_amount"`
	TotalSettled      string              `json:"total_settled"`
	Status            string              `json:"status"`
	JournalEntryID    *uuid.UUID          `json:"journal_entry_id"`
	Notes             string              `json:"notes"`
	Version           int32               `json:"version"`
	CreatedBy         uuid.UUID           `json:"created_by"`
	CreatedAt         time.Time           `json:"created_at"`
	UpdatedAt         time.Time           `json:"updated_at"`
	PostedBy          *uuid.UUID          `json:"posted_by"`
	PostedAt          *time.Time          `json:"posted_at"`
	VoidedBy          *uuid.UUID          `json:"voided_by"`
	VoidedAt          *time.Time          `json:"voided_at"`
	VoidReason        *string             `json:"void_reason"`
	VoidEntryID       *uuid.UUID          `json:"void_entry_id"`
	AmountAllocated   string              `json:"amount_allocated"`
	UnappliedAmount   string              `json:"unapplied_amount"`
	Allocations       []PayableAllocation `json:"allocations,omitempty"`
}

type ProposedBillAllocation struct {
	BillID uuid.UUID `json:"bill_id"`
	Amount string    `json:"amount"`
}

type NewVendorPayment struct {
	VendorID          uuid.UUID                `json:"vendor_id"`
	PaymentDate       string                   `json:"payment_date"`
	AccountID         uuid.UUID                `json:"account_id"`
	PaymentMethod     string                   `json:"payment_method"`
	Reference         string                   `json:"reference"`
	AmountPaid        string                   `json:"amount_paid"`
	WithholdingAmount *string                  `json:"withholding_amount"`
	Notes             string                   `json:"notes"`
	Allocations       []ProposedBillAllocation `json:"allocations"`
}

type UpdateVendorPaymentInput struct {
	NewVendorPayment
	Version int32 `json:"version"`
}

type VoidVendorPaymentInput struct {
	Reason   string  `json:"reason"`
	VoidDate *string `json:"void_date"`
}

type vendorPaymentFilters struct {
	status   string
	vendorID *uuid.UUID
	fromDate pgtype.Date
	toDate   pgtype.Date
	search   string
}

func parseVendorPaymentFilters(query url.Values) (vendorPaymentFilters, error) {
	f := vendorPaymentFilters{status: query.Get("status"), search: strings.TrimSpace(query.Get("q"))}
	switch f.status {
	case "", "draft", "posted", "void":
	default:
		return vendorPaymentFilters{}, fieldProblem("validation_failed", "Status must be draft, posted, or void", "status")
	}
	if vid := query.Get("vendor_id"); vid != "" {
		id, err := uuid.Parse(vid)
		if err != nil || id == uuid.Nil {
			return vendorPaymentFilters{}, fieldProblem("validation_failed", "Provide a valid vendor_id", "vendor_id")
		}
		f.vendorID = &id
	}
	if from := query.Get("from"); from != "" {
		d, err := parseDate(from, "from")
		if err != nil {
			return vendorPaymentFilters{}, err
		}
		f.fromDate = pgtype.Date{Time: d, Valid: true}
	}
	if to := query.Get("to"); to != "" {
		d, err := parseDate(to, "to")
		if err != nil {
			return vendorPaymentFilters{}, err
		}
		f.toDate = pgtype.Date{Time: d, Valid: true}
	}
	if strings.ContainsRune(f.search, 0) {
		return vendorPaymentFilters{}, fieldProblem("validation_failed", "Search must be valid text", "q")
	}
	return f, nil
}

func (s *Service) ListVendorPayments(ctx context.Context, identity auth.Identity, filters vendorPaymentFilters, page, size int32) (Page[VendorPayment], error) {
	result := Page[VendorPayment]{Items: []VendorPayment{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := partnerssql.New(tx).ListVendorPayments(ctx, partnerssql.ListVendorPaymentsParams{
			CompanyID:  identity.CompanyID,
			Status:     filters.status,
			VendorID:   filters.vendorID,
			FromDate:   filters.fromDate,
			ToDate:     filters.toDate,
			SearchText: filters.search,
			PageSize:   size,
			PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, vendorPaymentFrom(row, nil))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetVendorPayment(ctx context.Context, identity auth.Identity, id uuid.UUID) (VendorPayment, error) {
	var result VendorPayment
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		row, err := q.GetVendorPayment(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errVendorPaymentNotFound
		}
		if err != nil {
			return err
		}
		allocs, err := q.ListPaymentAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = vendorPaymentFrom(row, allocs)
		return nil
	})
	return result, err
}

func (s *Service) CreateVendorPayment(ctx context.Context, identity auth.Identity, input NewVendorPayment) (VendorPayment, error) {
	var result VendorPayment
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		prep, err := s.prepareVendorPaymentDraft(ctx, tx, q, identity.CompanyID, role, input)
		if err != nil {
			return err
		}
		if err := lockAndCheckBillsForAllocations(ctx, q, identity.CompanyID, input.VendorID, prep.allocs); err != nil {
			return err
		}
		row, err := q.CreateVendorPayment(ctx, partnerssql.CreateVendorPaymentParams{
			CompanyID:         identity.CompanyID,
			VendorID:          input.VendorID,
			PaymentDate:       prep.paymentDate,
			AccountID:         input.AccountID,
			PaymentMethod:     input.PaymentMethod,
			Reference:         prep.reference,
			AmountPaid:        prep.paidNum,
			WithholdingAmount: prep.whtNum,
			TotalSettled:      prep.settledNum,
			Notes:             prep.notes,
			CreatedBy:         identity.UserID,
		})
		if err != nil {
			return err
		}
		allocRows, err := replacePaymentPendingAllocations(ctx, q, identity.CompanyID, input.VendorID, row.ID, prep.paymentDate, identity.UserID, prep.allocs)
		if err != nil {
			return err
		}
		row, err = q.GetVendorPayment(ctx, identity.CompanyID, row.ID)
		if err != nil {
			return err
		}
		result = vendorPaymentFrom(row, allocRows)
		return recordVendorPaymentAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "vendor_payment_created", result.ID, nil, vendorPaymentSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateVendorPayment(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateVendorPaymentInput) (VendorPayment, error) {
	if input.Version <= 0 {
		return VendorPayment{}, fieldProblem("validation_failed", "Provide a valid vendor payment version", "version")
	}
	var result VendorPayment
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockVendorPayment(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errVendorPaymentNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errVendorPaymentNotDraft
		}
		if beforeRow.Version != input.Version {
			return errVendorPaymentVersion
		}
		beforeAllocs, err := q.ListPaymentAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := vendorPaymentFrom(beforeRow, beforeAllocs)

		prep, err := s.prepareVendorPaymentDraft(ctx, tx, q, identity.CompanyID, role, input.NewVendorPayment)
		if err != nil {
			return err
		}
		if err := lockAndCheckBillsForAllocations(ctx, q, identity.CompanyID, input.VendorID, prep.allocs); err != nil {
			return err
		}
		if _, err := q.UpdateVendorPaymentDraft(ctx, partnerssql.UpdateVendorPaymentDraftParams{
			CompanyID:         identity.CompanyID,
			ID:                id,
			Version:           input.Version,
			VendorID:          input.VendorID,
			PaymentDate:       prep.paymentDate,
			AccountID:         input.AccountID,
			PaymentMethod:     input.PaymentMethod,
			Reference:         prep.reference,
			AmountPaid:        prep.paidNum,
			WithholdingAmount: prep.whtNum,
			TotalSettled:      prep.settledNum,
			Notes:             prep.notes,
		}); errors.Is(err, pgx.ErrNoRows) {
			return errVendorPaymentVersion
		} else if err != nil {
			return err
		}
		if err := q.DeletePendingPaymentAllocations(ctx, identity.CompanyID, id); err != nil {
			return err
		}
		allocRows, err := replacePaymentPendingAllocations(ctx, q, identity.CompanyID, input.VendorID, id, prep.paymentDate, identity.UserID, prep.allocs)
		if err != nil {
			return err
		}
		afterRow, err := q.GetVendorPayment(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = vendorPaymentFrom(afterRow, allocRows)
		return recordVendorPaymentAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "vendor_payment_updated", id, vendorPaymentSnapshot(before), vendorPaymentSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeleteVendorPayment(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockVendorPayment(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errVendorPaymentNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errVendorPaymentNotDraft
		}
		beforeAllocs, err := q.ListPaymentAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := vendorPaymentFrom(beforeRow, beforeAllocs)
		deleted, err := q.DeleteVendorPaymentDraft(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if deleted != 1 {
			return errVendorPaymentNotDraft
		}
		return recordVendorPaymentAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "vendor_payment_deleted", id, vendorPaymentSnapshot(before), nil)
	}, company.Admin, company.Finance)
}

func (s *Service) PostVendorPayment(ctx context.Context, identity auth.Identity, id uuid.UUID) (VendorPayment, error) {
	var result VendorPayment
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if settings.Mode == company.PostingBatch {
			return problem("batch_mode_requires_batch", "This company uses batch posting; add the draft to a batch and post the batch")
		}
		posted, _, err := s.postVendorPaymentInTx(ctx, tx, identity.CompanyID, identity.UserID, role, id, nil)
		if err != nil {
			return err
		}
		result = posted
		return nil
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) postVendorPaymentInTx(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, batchID *uuid.UUID) (VendorPayment, accounting.JournalEntryDetail, error) {
	q := partnerssql.New(tx)
	snap, err := q.GetVendorPayment(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return VendorPayment{}, accounting.JournalEntryDetail{}, errVendorPaymentNotFound
	}
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	beforeAllocs, err := q.ListPaymentAllocations(ctx, companyID, id)
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	pendingAllocs := make([]preparedBillAlloc, 0, len(beforeAllocs))
	for _, a := range beforeAllocs {
		if a.Status == "pending" {
			pendingAllocs = append(pendingAllocs, preparedBillAlloc{
				billID: a.BillID,
				cents:  parseCentsString(a.Amount),
			})
		}
	}

	// Lock order: vendor, bills ordered by id, payment, number_sequences.
	vend, err := q.LockVendor(ctx, companyID, snap.VendorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return VendorPayment{}, accounting.JournalEntryDetail{}, errVendorPaymentNotFound
	}
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	if err := lockAndCheckBillsForAllocations(ctx, q, companyID, vend.ID, pendingAllocs); err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	pay, err := q.LockVendorPayment(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return VendorPayment{}, accounting.JournalEntryDetail{}, errVendorPaymentNotFound
	}
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	if pay.VendorID != vend.ID {
		return VendorPayment{}, accounting.JournalEntryDetail{}, problem("conflict", "Payment vendor changed; retry posting")
	}
	if pay.Status != "draft" {
		return VendorPayment{}, accounting.JournalEntryDetail{}, errVendorPaymentNotDraft
	}
	if !vend.IsActive && role != company.Admin {
		return VendorPayment{}, accounting.JournalEntryDetail{}, problem("forbidden", "Only company admins can post payments for inactive vendors")
	}
	if err := s.validateCashOrBankAccount(ctx, tx, companyID, pay.AccountID); err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}

	paidCents := parseCentsString(pay.AmountPaid)
	whtCents := parseCentsString(pay.WithholdingAmount)
	settledCents := parseCentsString(pay.TotalSettled)

	apMapping, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_payable")
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, fieldProblem("validation_failed", "Configure the accounts payable mapping before posting vendor payments", "accounts_payable")
	}
	var whtAccountID *uuid.UUID
	if whtCents > 0 {
		whtMapping, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "withholding_payable")
		if err != nil {
			return VendorPayment{}, accounting.JournalEntryDetail{}, fieldProblem("validation_failed", "Configure the withholding payable mapping before posting payments with withholding", "withholding_payable")
		}
		whtAccountID = &whtMapping.AccountID
	}

	seq, err := s.accounting.NextNumber(ctx, tx, companyID, "vendor_payment")
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	payNumber := fmt.Sprintf("PAY-%06d", seq)

	journalLines := buildVendorPaymentJournalLines(apMapping.AccountID, pay.AccountID, whtAccountID, vend.ID, payNumber, paidCents, whtCents, settledCents)
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	je, err := (accounting.Poster{}).Post(audit.WithActor(ctx, actor), tx, accounting.NewEntry{
		CompanyID:  companyID,
		SourceType: "vendor_payment",
		SourceID:   &pay.ID,
		BatchID:    batchID,
		NewJournalDraft: accounting.NewJournalDraft{
			EntryDate:   pay.PaymentDate.Time.Format(time.DateOnly),
			Description: fmt.Sprintf("Vendor payment %s — %s", payNumber, vend.Name),
			Lines:       journalLines,
		},
	})
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, mapAccountingError(err)
	}

	updated, err := q.MarkVendorPaymentPosted(ctx, partnerssql.MarkVendorPaymentPostedParams{
		CompanyID: companyID, ID: id, PaymentNumber: payNumber, NumberSeq: seq,
		JournalEntryID: je.ID, PostedBy: userID,
	})
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	if updated != 1 {
		return VendorPayment{}, accounting.JournalEntryDetail{}, errVendorPaymentNotDraft
	}
	if err := q.ActivatePaymentAllocations(ctx, companyID, id, pay.PaymentDate); err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}

	afterRow, err := q.GetVendorPayment(ctx, companyID, id)
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	afterAllocs, err := q.ListPaymentAllocations(ctx, companyID, id)
	if err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	before := vendorPaymentFrom(pay, beforeAllocs)
	result := vendorPaymentFrom(afterRow, afterAllocs)
	if err := recordVendorPaymentAudit(ctx, tx, companyID, userID, role, "vendor_payment_posted", id, vendorPaymentSnapshot(before), vendorPaymentSnapshot(result)); err != nil {
		return VendorPayment{}, accounting.JournalEntryDetail{}, err
	}
	return result, je, nil
}

func buildVendorPaymentJournalLines(apAccountID, bankAccountID uuid.UUID, whtAccountID *uuid.UUID, vendorID uuid.UUID, payNumber string, paidCents, whtCents, settledCents int64) []accounting.NewJournalLine {
	zeroStr := "0.00"
	settledStr := formatCents(settledCents)
	journalLines := []accounting.NewJournalLine{
		{AccountID: apAccountID, Debit: &settledStr, Credit: &zeroStr, Memo: payNumber, PartnerID: &vendorID},
	}
	if paidCents > 0 {
		paidStr := formatCents(paidCents)
		journalLines = append(journalLines, accounting.NewJournalLine{
			AccountID: bankAccountID, Debit: &zeroStr, Credit: &paidStr, Memo: payNumber,
		})
	}
	if whtCents > 0 && whtAccountID != nil {
		whtStr := formatCents(whtCents)
		journalLines = append(journalLines, accounting.NewJournalLine{
			AccountID: *whtAccountID, Debit: &zeroStr, Credit: &whtStr, Memo: payNumber,
		})
	}
	return journalLines
}

func (s *Service) VoidVendorPayment(ctx context.Context, identity auth.Identity, id uuid.UUID, input VoidVendorPaymentInput) (VendorPayment, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return VendorPayment{}, fieldProblem("validation_failed", "Provide a valid void reason", "reason")
	}
	voidDate := time.Now().UTC().Format(time.DateOnly)
	if input.VoidDate != nil {
		voidDate = *input.VoidDate
		if _, err := parseDate(voidDate, "void_date"); err != nil {
			return VendorPayment{}, err
		}
	}
	parsedVoidDate, _ := time.Parse(time.DateOnly, voidDate)

	var result VendorPayment
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		snap, err := q.GetVendorPayment(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errVendorPaymentNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockVendor(ctx, identity.CompanyID, snap.VendorID); err != nil {
			return err
		}
		pay, err := q.LockVendorPayment(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if pay.Status != "posted" || pay.JournalEntryID == nil {
			return problem("conflict", "Only posted vendor payments can be voided")
		}
		if s.paymentRefundChecker != nil {
			hasRefund, err := s.paymentRefundChecker(ctx, tx, identity.CompanyID, id)
			if err != nil {
				return err
			}
			if hasRefund {
				return problem("has_refunds", "Voiding is refused while this payment has posted refunds")
			}
		} else {
			refundedTotals, err := q.GetSourceRefundedTotals(ctx, partnerssql.GetSourceRefundedTotalsParams{
				CompanyID: identity.CompanyID, SourcePaymentID: &id,
			})
			if err != nil {
				return err
			}
			if parseCentsString(refundedTotals.PaymentRefunded) > 0 {
				return problem("has_refunds", "Voiding is refused while this payment has posted refunds")
			}
		}
		beforeAllocs, err := q.ListPaymentAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}

		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		revEntry, err := (accounting.Poster{}).ReverseDocument(audit.WithActor(ctx, actor), tx, identity.CompanyID, *pay.JournalEntryID, voidDate, reason)
		if err != nil {
			return mapAccountingError(err)
		}

		if err := q.ReversePaymentAllocations(ctx, identity.CompanyID, id, pgtype.Date{Time: parsedVoidDate, Valid: true}); err != nil {
			return err
		}
		updated, err := q.MarkVendorPaymentVoid(ctx, partnerssql.MarkVendorPaymentVoidParams{
			CompanyID: identity.CompanyID, ID: id, VoidedBy: identity.UserID, VoidReason: reason, VoidEntryID: revEntry.ID,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return problem("conflict", "Only posted vendor payments can be voided")
		}

		afterRow, err := q.GetVendorPayment(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterAllocs, err := q.ListPaymentAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := vendorPaymentFrom(pay, beforeAllocs)
		result = vendorPaymentFrom(afterRow, afterAllocs)
		return recordVendorPaymentAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, "vendor_payment_voided", id, vendorPaymentSnapshot(before), vendorPaymentSnapshot(result))
	})
	return result, err
}

func (s *Service) AllocateVendorPayment(ctx context.Context, identity auth.Identity, paymentID uuid.UUID, input ProposedBillAllocation) (VendorPayment, error) {
	if input.BillID == uuid.Nil {
		return VendorPayment{}, fieldProblem("validation_failed", "Provide a valid bill_id", "bill_id")
	}
	amtRat, amtNum, err := parsePositiveDecimal(input.Amount, "amount", false)
	if err != nil {
		return VendorPayment{}, err
	}
	amtCents := roundHalfUpCents(amtRat)

	var result VendorPayment
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		snap, err := q.GetVendorPayment(ctx, identity.CompanyID, paymentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errVendorPaymentNotFound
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
		pay, err := q.LockVendorPayment(ctx, identity.CompanyID, paymentID)
		if err != nil {
			return err
		}
		if pay.Status != "posted" {
			return problem("conflict", "Only posted vendor payments can be allocated")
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
			CompanyID: identity.CompanyID, SourcePaymentID: &paymentID,
		})
		if err != nil {
			return err
		}
		unapplied := parseCentsString(pay.TotalSettled) - parseCentsString(pay.AmountAllocated) - parseCentsString(refundedTotals.PaymentRefunded)
		if amtCents > unapplied {
			return problem("conflict", "Allocation exceeds the vendor payment unapplied balance")
		}

		createdAlloc, err := q.CreatePayableAllocation(ctx, partnerssql.CreatePayableAllocationParams{
			CompanyID: identity.CompanyID, VendorID: pay.VendorID, BillID: input.BillID,
			PaymentID: &paymentID, Amount: amtNum, Status: "active", AppliedOn: pay.PaymentDate,
			CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		if err := recordPayableAllocationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "payable_allocation_created", createdAlloc.ID, nil, payableAllocationSnapshot(payableAllocationFrom(createdAlloc))); err != nil {
			return err
		}

		afterRow, err := q.GetVendorPayment(ctx, identity.CompanyID, paymentID)
		if err != nil {
			return err
		}
		afterAllocs, err := q.ListPaymentAllocations(ctx, identity.CompanyID, paymentID)
		if err != nil {
			return err
		}
		result = vendorPaymentFrom(afterRow, afterAllocs)
		return nil
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) ReversePayableAllocation(ctx context.Context, identity auth.Identity, allocationID uuid.UUID) (PayableAllocation, error) {
	var result PayableAllocation
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockPayableAllocation(ctx, identity.CompanyID, allocationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errPayableAllocationNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "active" {
			return problem("conflict", "Only active payable allocations can be reversed")
		}
		today := time.Now().UTC()
		todayDate := pgtype.Date{Time: time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
		afterRow, err := q.ReversePayableAllocation(ctx, identity.CompanyID, allocationID, todayDate)
		if err != nil {
			return err
		}
		before := payableAllocationFrom(beforeRow)
		result = payableAllocationFrom(afterRow)
		return recordPayableAllocationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "payable_allocation_reversed", allocationID, payableAllocationSnapshot(before), payableAllocationSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

type preparedBillAlloc struct {
	billID uuid.UUID
	num    pgtype.Numeric
	cents  int64
}

type preparedVendorPayment struct {
	paymentDate pgtype.Date
	reference   string
	notes       string
	paidNum     pgtype.Numeric
	whtNum      pgtype.Numeric
	settledNum  pgtype.Numeric
	allocs      []preparedBillAlloc
}

func (s *Service) prepareVendorPaymentDraft(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, role string, input NewVendorPayment) (preparedVendorPayment, error) {
	if input.VendorID == uuid.Nil {
		return preparedVendorPayment{}, fieldProblem("validation_failed", "Provide a valid vendor_id", "vendor_id")
	}
	vend, err := q.GetVendor(ctx, partnerssql.GetVendorParams{CompanyID: companyID, ID: input.VendorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return preparedVendorPayment{}, fieldProblem("validation_failed", "Select a vendor in this company", "vendor_id")
	}
	if err != nil {
		return preparedVendorPayment{}, err
	}
	if !vend.IsActive && role != company.Admin {
		return preparedVendorPayment{}, problem("forbidden", "Only company admins can create payments for inactive vendors")
	}
	payDate, err := parseDate(input.PaymentDate, "payment_date")
	if err != nil {
		return preparedVendorPayment{}, err
	}
	if input.AccountID == uuid.Nil {
		return preparedVendorPayment{}, fieldProblem("validation_failed", "Provide a valid cash or bank account_id", "account_id")
	}
	if err := s.validateCashOrBankAccount(ctx, tx, companyID, input.AccountID); err != nil {
		return preparedVendorPayment{}, err
	}
	switch input.PaymentMethod {
	case "cash", "bank_transfer", "cheque", "mobile_money", "other":
	default:
		return preparedVendorPayment{}, fieldProblem("validation_failed", "Payment method must be cash, bank_transfer, cheque, mobile_money, or other", "payment_method")
	}
	ref := strings.TrimSpace(input.Reference)
	notes := strings.TrimSpace(input.Notes)
	if utf8.RuneCountInString(ref) > 100 || strings.ContainsRune(ref, 0) {
		return preparedVendorPayment{}, fieldProblem("validation_failed", "Reference must be up to 100 characters", "reference")
	}
	if utf8.RuneCountInString(notes) > 2000 || strings.ContainsRune(notes, 0) {
		return preparedVendorPayment{}, fieldProblem("validation_failed", "Notes must be up to 2000 characters", "notes")
	}

	paidRat, _, err := parsePositiveDecimal(input.AmountPaid, "amount_paid", true)
	if err != nil {
		return preparedVendorPayment{}, err
	}
	paidCents := roundHalfUpCents(paidRat)
	var whtCents int64
	if input.WithholdingAmount != nil && strings.TrimSpace(*input.WithholdingAmount) != "" {
		whtRat, _, err := parsePositiveDecimal(*input.WithholdingAmount, "withholding_amount", true)
		if err != nil {
			return preparedVendorPayment{}, err
		}
		whtCents = roundHalfUpCents(whtRat)
	}
	settledCents := paidCents + whtCents
	if settledCents <= 0 {
		return preparedVendorPayment{}, fieldProblem("validation_failed", "Total settled amount must be greater than zero", "amount_paid")
	}
	if whtCents > settledCents {
		return preparedVendorPayment{}, fieldProblem("validation_failed", "Withholding amount cannot exceed total settled", "withholding_amount")
	}

	allocs := make([]preparedBillAlloc, 0, len(input.Allocations))
	var allocTotal int64
	for i, a := range input.Allocations {
		prefix := fmt.Sprintf("allocations[%d]", i)
		if a.BillID == uuid.Nil {
			return preparedVendorPayment{}, fieldProblem("validation_failed", "Provide a valid bill_id", prefix+".bill_id")
		}
		amtRat, amtNum, err := parsePositiveDecimal(a.Amount, prefix+".amount", false)
		if err != nil {
			return preparedVendorPayment{}, err
		}
		cents := roundHalfUpCents(amtRat)
		allocTotal += cents
		allocs = append(allocs, preparedBillAlloc{billID: a.BillID, num: amtNum, cents: cents})
	}
	if allocTotal > settledCents {
		return preparedVendorPayment{}, problem("conflict", "Allocations exceed the vendor payment total settled")
	}

	return preparedVendorPayment{
		paymentDate: pgtype.Date{Time: payDate, Valid: true},
		reference:   ref,
		notes:       notes,
		paidNum:     centsToNumeric(paidCents),
		whtNum:      centsToNumeric(whtCents),
		settledNum:  centsToNumeric(settledCents),
		allocs:      allocs,
	}, nil
}

func replacePaymentPendingAllocations(ctx context.Context, q *partnerssql.Queries, companyID, vendorID, paymentID uuid.UUID, appliedOn pgtype.Date, userID uuid.UUID, allocs []preparedBillAlloc) ([]partnerssql.PayableAllocationRow, error) {
	rows := make([]partnerssql.PayableAllocationRow, 0, len(allocs))
	for _, a := range allocs {
		row, err := q.CreatePayableAllocation(ctx, partnerssql.CreatePayableAllocationParams{
			CompanyID: companyID, VendorID: vendorID, BillID: a.billID,
			PaymentID: &paymentID, Amount: a.num, Status: "pending", AppliedOn: appliedOn,
			CreatedBy: userID,
		})
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func lockAndCheckBillsForAllocations(ctx context.Context, q *partnerssql.Queries, companyID, vendorID uuid.UUID, allocs []preparedBillAlloc) error {
	if len(allocs) == 0 {
		return nil
	}
	perBill := make(map[uuid.UUID]int64, len(allocs))
	ids := make([]uuid.UUID, 0, len(allocs))
	for _, a := range allocs {
		if _, seen := perBill[a.billID]; !seen {
			ids = append(ids, a.billID)
		}
		perBill[a.billID] += a.cents
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })

	bills, err := q.LockPurchaseBillsByIDs(ctx, companyID, ids)
	if err != nil {
		return err
	}
	if len(bills) != len(ids) {
		return problem("conflict", "Allocations must target posted purchase bills for the same vendor")
	}
	for _, bill := range bills {
		if bill.VendorID != vendorID || bill.Status != "posted" {
			return problem("conflict", "Allocations must target posted purchase bills for the same vendor")
		}
		alreadyAllocated, err := q.GetBillActiveAllocationsTotal(ctx, companyID, bill.ID)
		if err != nil {
			return err
		}
		balDue := parseCentsString(bill.Total) - parseCentsString(alreadyAllocated)
		if perBill[bill.ID] > balDue {
			return problem("conflict", "Allocation exceeds the purchase bill balance due")
		}
	}
	return nil
}

func vendorPaymentFrom(row partnerssql.VendorPaymentRow, allocRows []partnerssql.PayableAllocationRow) VendorPayment {
	allocated := row.AmountAllocated
	if allocated == "" {
		allocated = "0.00"
	}
	refunded := row.AmountRefunded
	if refunded == "" {
		refunded = "0.00"
	}
	unapplied := subtractDecimals(subtractDecimals(row.TotalSettled, allocated), refunded)
	if row.Status == "void" {
		unapplied = "0.00"
	}
	p := VendorPayment{
		ID:                row.ID,
		CompanyID:         row.CompanyID,
		VendorID:          row.VendorID,
		PaymentNumber:     row.PaymentNumber,
		NumberSeq:         row.NumberSeq,
		PaymentDate:       row.PaymentDate.Time.Format(time.DateOnly),
		AccountID:         row.AccountID,
		PaymentMethod:     row.PaymentMethod,
		Reference:         row.Reference,
		AmountPaid:        row.AmountPaid,
		WithholdingAmount: row.WithholdingAmount,
		TotalSettled:      row.TotalSettled,
		Status:            row.Status,
		JournalEntryID:    row.JournalEntryID,
		Notes:             row.Notes,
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
		p.PostedAt = &t
	}
	if row.VoidedAt.Valid {
		t := row.VoidedAt.Time
		p.VoidedAt = &t
	}
	if allocRows != nil {
		p.Allocations = make([]PayableAllocation, 0, len(allocRows))
		for _, ar := range allocRows {
			p.Allocations = append(p.Allocations, payableAllocationFrom(ar))
		}
	}
	return p
}

func payableAllocationFrom(row partnerssql.PayableAllocationRow) PayableAllocation {
	a := PayableAllocation{
		ID:          row.ID,
		CompanyID:   row.CompanyID,
		VendorID:    row.VendorID,
		BillID:      row.BillID,
		PaymentID:   row.PaymentID,
		DebitNoteID: row.DebitNoteID,
		Amount:      row.Amount,
		Status:      row.Status,
		AppliedOn:   row.AppliedOn.Time.Format(time.DateOnly),
		CreatedBy:   row.CreatedBy,
		CreatedAt:   row.CreatedAt.Time,
	}
	if row.ReversedOn.Valid {
		s := row.ReversedOn.Time.Format(time.DateOnly)
		a.ReversedOn = &s
	}
	return a
}

func vendorPaymentSnapshot(p VendorPayment) audit.Snapshot {
	return audit.Snapshot{
		"vendor_id":          p.VendorID,
		"payment_number":     p.PaymentNumber,
		"payment_date":       p.PaymentDate,
		"account_id":         p.AccountID,
		"payment_method":     p.PaymentMethod,
		"amount_paid":        p.AmountPaid,
		"withholding_amount": p.WithholdingAmount,
		"total_settled":      p.TotalSettled,
		"status":             p.Status,
		"journal_entry_id":   p.JournalEntryID,
		"void_reason":        p.VoidReason,
		"void_entry_id":      p.VoidEntryID,
	}
}

func payableAllocationSnapshot(a PayableAllocation) audit.Snapshot {
	return audit.Snapshot{
		"vendor_id":     a.VendorID,
		"bill_id":       a.BillID,
		"payment_id":    a.PaymentID,
		"debit_note_id": a.DebitNoteID,
		"amount":        a.Amount,
		"status":        a.Status,
		"applied_on":    a.AppliedOn,
		"reversed_on":   a.ReversedOn,
	}
}

func recordVendorPaymentAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "vendor_payment", EntityID: entityID, Action: action, Before: before, After: after,
	})
}

func recordPayableAllocationAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "payable_allocation", EntityID: entityID, Action: action, Before: before, After: after,
	})
}
