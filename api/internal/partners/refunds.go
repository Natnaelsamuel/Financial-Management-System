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
	errRefundNotFound = problem("not_found", "Refund not found")
	errRefundNotDraft = problem("conflict", "Only draft refunds can be edited, deleted, or posted")
	errRefundVersion  = fieldProblem("version_conflict", "Refund has changed. Reload it before saving", "version")
)

type Refund struct {
	ID                 uuid.UUID  `json:"id"`
	CompanyID          uuid.UUID  `json:"company_id"`
	Direction          string     `json:"direction"`
	CustomerID         *uuid.UUID `json:"customer_id"`
	VendorID           *uuid.UUID `json:"vendor_id"`
	RefundNumber       *string    `json:"refund_number"`
	NumberSeq          *int64     `json:"number_seq"`
	RefundDate         string     `json:"refund_date"`
	AccountID          uuid.UUID  `json:"account_id"`
	PaymentMethod      string     `json:"payment_method"`
	Reference          string     `json:"reference"`
	Amount             string     `json:"amount"`
	SourceReceiptID    *uuid.UUID `json:"source_receipt_id"`
	SourceCreditNoteID *uuid.UUID `json:"source_credit_note_id"`
	SourcePaymentID    *uuid.UUID `json:"source_payment_id"`
	SourceDebitNoteID  *uuid.UUID `json:"source_debit_note_id"`
	Status             string     `json:"status"`
	JournalEntryID     *uuid.UUID `json:"journal_entry_id"`
	Notes              string     `json:"notes"`
	Version            int32      `json:"version"`
	CreatedBy          uuid.UUID  `json:"created_by"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	PostedBy           *uuid.UUID `json:"posted_by"`
	PostedAt           *time.Time `json:"posted_at"`
	VoidedBy           *uuid.UUID `json:"voided_by"`
	VoidedAt           *time.Time `json:"voided_at"`
	VoidReason         *string    `json:"void_reason"`
	VoidEntryID        *uuid.UUID `json:"void_entry_id"`
}

type NewRefund struct {
	Direction          string     `json:"direction"`
	CustomerID         *uuid.UUID `json:"customer_id"`
	VendorID           *uuid.UUID `json:"vendor_id"`
	RefundDate         string     `json:"refund_date"`
	AccountID          uuid.UUID  `json:"account_id"`
	PaymentMethod      string     `json:"payment_method"`
	Reference          string     `json:"reference"`
	Amount             string     `json:"amount"`
	SourceReceiptID    *uuid.UUID `json:"source_receipt_id"`
	SourceCreditNoteID *uuid.UUID `json:"source_credit_note_id"`
	SourcePaymentID    *uuid.UUID `json:"source_payment_id"`
	SourceDebitNoteID  *uuid.UUID `json:"source_debit_note_id"`
	Notes              string     `json:"notes"`
}

type UpdateRefundInput struct {
	NewRefund
	Version int32 `json:"version"`
}

type VoidRefundInput struct {
	Reason   string  `json:"reason"`
	VoidDate *string `json:"void_date"`
}

type refundFilters struct {
	direction  string
	status     string
	customerID *uuid.UUID
	vendorID   *uuid.UUID
	fromDate   pgtype.Date
	toDate     pgtype.Date
	search     string
}

func parseRefundFilters(query url.Values) (refundFilters, error) {
	f := refundFilters{
		direction: query.Get("direction"),
		status:    query.Get("status"),
		search:    strings.TrimSpace(query.Get("q")),
	}
	switch f.direction {
	case "", "customer", "vendor":
	default:
		return refundFilters{}, fieldProblem("validation_failed", "Direction must be customer or vendor", "direction")
	}
	switch f.status {
	case "", "draft", "posted", "void":
	default:
		return refundFilters{}, fieldProblem("validation_failed", "Status must be draft, posted, or void", "status")
	}
	if cid := query.Get("customer_id"); cid != "" {
		id, err := uuid.Parse(cid)
		if err != nil || id == uuid.Nil {
			return refundFilters{}, fieldProblem("validation_failed", "Provide a valid customer_id", "customer_id")
		}
		f.customerID = &id
	}
	if vid := query.Get("vendor_id"); vid != "" {
		id, err := uuid.Parse(vid)
		if err != nil || id == uuid.Nil {
			return refundFilters{}, fieldProblem("validation_failed", "Provide a valid vendor_id", "vendor_id")
		}
		f.vendorID = &id
	}
	if from := query.Get("from"); from != "" {
		d, err := parseDate(from, "from")
		if err != nil {
			return refundFilters{}, err
		}
		f.fromDate = pgtype.Date{Time: d, Valid: true}
	}
	if to := query.Get("to"); to != "" {
		d, err := parseDate(to, "to")
		if err != nil {
			return refundFilters{}, err
		}
		f.toDate = pgtype.Date{Time: d, Valid: true}
	}
	if strings.ContainsRune(f.search, 0) {
		return refundFilters{}, fieldProblem("validation_failed", "Search must be valid text", "q")
	}
	return f, nil
}

func (s *Service) ListRefunds(ctx context.Context, identity auth.Identity, filters refundFilters, page, size int32) (Page[Refund], error) {
	result := Page[Refund]{Items: []Refund{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := partnerssql.New(tx).ListRefunds(ctx, partnerssql.ListRefundsParams{
			CompanyID:  identity.CompanyID,
			Direction:  filters.direction,
			Status:     filters.status,
			CustomerID: filters.customerID,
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
			result.Items = append(result.Items, refundFrom(row))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetRefund(ctx context.Context, identity auth.Identity, id uuid.UUID) (Refund, error) {
	var result Refund
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		row, err := partnerssql.New(tx).GetRefund(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRefundNotFound
		}
		if err != nil {
			return err
		}
		result = refundFrom(row)
		return nil
	})
	return result, err
}

func (s *Service) CreateRefund(ctx context.Context, identity auth.Identity, input NewRefund) (Refund, error) {
	var result Refund
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		prep, err := s.prepareRefundDraft(ctx, tx, q, identity.CompanyID, input, false)
		if err != nil {
			return err
		}
		row, err := q.CreateRefund(ctx, partnerssql.CreateRefundParams{
			CompanyID:          identity.CompanyID,
			Direction:          input.Direction,
			CustomerID:         input.CustomerID,
			VendorID:           input.VendorID,
			RefundDate:         prep.refundDate,
			AccountID:          input.AccountID,
			PaymentMethod:      input.PaymentMethod,
			Reference:          prep.reference,
			Amount:             prep.amountNum,
			SourceReceiptID:    input.SourceReceiptID,
			SourceCreditNoteID: input.SourceCreditNoteID,
			SourcePaymentID:    input.SourcePaymentID,
			SourceDebitNoteID:  input.SourceDebitNoteID,
			Notes:              prep.notes,
			CreatedBy:          identity.UserID,
		})
		if err != nil {
			return err
		}
		result = refundFrom(row)
		return recordRefundAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "refund_created", result.ID, nil, refundSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateRefund(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateRefundInput) (Refund, error) {
	if input.Version <= 0 {
		return Refund{}, fieldProblem("validation_failed", "Provide a valid refund version", "version")
	}
	var result Refund
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockRefund(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRefundNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errRefundNotDraft
		}
		if beforeRow.Version != input.Version {
			return errRefundVersion
		}
		before := refundFrom(beforeRow)

		prep, err := s.prepareRefundDraft(ctx, tx, q, identity.CompanyID, input.NewRefund, false)
		if err != nil {
			return err
		}
		updated, err := q.UpdateRefundDraft(ctx, partnerssql.UpdateRefundDraftParams{
			CompanyID:          identity.CompanyID,
			ID:                 id,
			Version:            input.Version,
			Direction:          input.Direction,
			CustomerID:         input.CustomerID,
			VendorID:           input.VendorID,
			RefundDate:         prep.refundDate,
			AccountID:          input.AccountID,
			PaymentMethod:      input.PaymentMethod,
			Reference:          prep.reference,
			Amount:             prep.amountNum,
			SourceReceiptID:    input.SourceReceiptID,
			SourceCreditNoteID: input.SourceCreditNoteID,
			SourcePaymentID:    input.SourcePaymentID,
			SourceDebitNoteID:  input.SourceDebitNoteID,
			Notes:              prep.notes,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errRefundVersion
		}
		if err != nil {
			return err
		}
		result = refundFrom(updated)
		return recordRefundAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "refund_updated", id, refundSnapshot(before), refundSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeleteRefund(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockRefund(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRefundNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errRefundNotDraft
		}
		before := refundFrom(beforeRow)
		deleted, err := q.DeleteRefundDraft(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if deleted != 1 {
			return errRefundNotDraft
		}
		return recordRefundAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "refund_deleted", id, refundSnapshot(before), nil)
	}, company.Admin, company.Finance)
}

func (s *Service) PostRefund(ctx context.Context, identity auth.Identity, id uuid.UUID) (Refund, error) {
	var result Refund
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if settings.Mode == company.PostingBatch {
			return problem("batch_mode_requires_batch", "This company uses batch posting; add the draft to a batch and post the batch")
		}
		posted, _, err := s.postRefundInTx(ctx, tx, identity.CompanyID, identity.UserID, role, id, nil)
		if err != nil {
			return err
		}
		result = posted
		return nil
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) postRefundInTx(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, batchID *uuid.UUID) (Refund, accounting.JournalEntryDetail, error) {
	q := partnerssql.New(tx)
	snap, err := q.GetRefund(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Refund{}, accounting.JournalEntryDetail{}, errRefundNotFound
	}
	if err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, err
	}

	// Lock order: partner (customer or vendor), source document, refund, number_sequences.
	partnerName, err := lockRefundPartnerAndSource(ctx, q, companyID, snap)
	if err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, err
	}
	rf, err := q.LockRefund(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Refund{}, accounting.JournalEntryDetail{}, errRefundNotFound
	}
	if err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, err
	}
	if rf.Status != "draft" {
		return Refund{}, accounting.JournalEntryDetail{}, errRefundNotDraft
	}

	prep, err := s.prepareRefundDraft(ctx, tx, q, companyID, NewRefund{
		Direction:          rf.Direction,
		CustomerID:         rf.CustomerID,
		VendorID:           rf.VendorID,
		RefundDate:         rf.RefundDate.Time.Format(time.DateOnly),
		AccountID:          rf.AccountID,
		PaymentMethod:      rf.PaymentMethod,
		Reference:          rf.Reference,
		Amount:             rf.Amount,
		SourceReceiptID:    rf.SourceReceiptID,
		SourceCreditNoteID: rf.SourceCreditNoteID,
		SourcePaymentID:    rf.SourcePaymentID,
		SourceDebitNoteID:  rf.SourceDebitNoteID,
		Notes:              rf.Notes,
	}, true)
	if err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, err
	}

	var mappingKey string
	var partnerID uuid.UUID
	if rf.Direction == "customer" {
		mappingKey = "accounts_receivable"
		partnerID = *rf.CustomerID
	} else {
		mappingKey = "accounts_payable"
		partnerID = *rf.VendorID
	}
	mapping, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, mappingKey)
	if err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, fieldProblem("validation_failed", "Configure the "+mappingKey+" mapping before posting refunds", mappingKey)
	}

	seq, err := s.accounting.NextNumber(ctx, tx, companyID, "refund")
	if err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, err
	}
	rfNumber := fmt.Sprintf("RF-%06d", seq)

	amtStr := formatCents(prep.amountCents)
	journalLines := buildRefundJournalLines(rf.Direction, mapping.AccountID, rf.AccountID, partnerID, rfNumber, amtStr)

	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	je, err := (accounting.Poster{}).Post(audit.WithActor(ctx, actor), tx, accounting.NewEntry{
		CompanyID:  companyID,
		SourceType: "refund",
		SourceID:   &rf.ID,
		BatchID:    batchID,
		NewJournalDraft: accounting.NewJournalDraft{
			EntryDate:   rf.RefundDate.Time.Format(time.DateOnly),
			Description: fmt.Sprintf("Refund %s — %s", rfNumber, partnerName),
			Lines:       journalLines,
		},
	})
	if err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, mapAccountingError(err)
	}

	updated, err := q.MarkRefundPosted(ctx, partnerssql.MarkRefundPostedParams{
		CompanyID: companyID, ID: id, RefundNumber: rfNumber, NumberSeq: seq,
		JournalEntryID: je.ID, PostedBy: userID,
	})
	if err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, err
	}
	if updated != 1 {
		return Refund{}, accounting.JournalEntryDetail{}, errRefundNotDraft
	}

	afterRow, err := q.GetRefund(ctx, companyID, id)
	if err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, err
	}
	before := refundFrom(rf)
	result := refundFrom(afterRow)
	if err := recordRefundAudit(ctx, tx, companyID, userID, role, "refund_posted", id, refundSnapshot(before), refundSnapshot(result)); err != nil {
		return Refund{}, accounting.JournalEntryDetail{}, err
	}
	return result, je, nil
}

func (s *Service) VoidRefund(ctx context.Context, identity auth.Identity, id uuid.UUID, input VoidRefundInput) (Refund, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return Refund{}, fieldProblem("validation_failed", "Provide a valid void reason", "reason")
	}
	voidDate := time.Now().UTC().Format(time.DateOnly)
	if input.VoidDate != nil {
		voidDate = *input.VoidDate
		if _, err := parseDate(voidDate, "void_date"); err != nil {
			return Refund{}, err
		}
	}

	var result Refund
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		snap, err := q.GetRefund(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRefundNotFound
		}
		if err != nil {
			return err
		}
		if _, err := lockRefundPartnerAndSource(ctx, q, identity.CompanyID, snap); err != nil {
			return err
		}
		rf, err := q.LockRefund(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if rf.Status != "posted" || rf.JournalEntryID == nil {
			return problem("conflict", "Only posted refunds can be voided")
		}

		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		revEntry, err := (accounting.Poster{}).ReverseDocument(audit.WithActor(ctx, actor), tx, identity.CompanyID, *rf.JournalEntryID, voidDate, reason)
		if err != nil {
			return mapAccountingError(err)
		}

		updated, err := q.MarkRefundVoid(ctx, partnerssql.MarkRefundVoidParams{
			CompanyID: identity.CompanyID, ID: id, VoidedBy: identity.UserID, VoidReason: reason, VoidEntryID: revEntry.ID,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return problem("conflict", "Only posted refunds can be voided")
		}

		afterRow, err := q.GetRefund(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := refundFrom(rf)
		result = refundFrom(afterRow)
		return recordRefundAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, "refund_voided", id, refundSnapshot(before), refundSnapshot(result))
	})
	return result, err
}

func buildRefundJournalLines(direction string, controlAccountID, cashAccountID, partnerID uuid.UUID, rfNumber, amtStr string) []accounting.NewJournalLine {
	zeroStr := "0.00"
	if direction == "customer" {
		return []accounting.NewJournalLine{
			{AccountID: controlAccountID, Debit: &amtStr, Credit: &zeroStr, Memo: rfNumber, PartnerID: &partnerID},
			{AccountID: cashAccountID, Debit: &zeroStr, Credit: &amtStr, Memo: rfNumber},
		}
	}
	return []accounting.NewJournalLine{
		{AccountID: cashAccountID, Debit: &amtStr, Credit: &zeroStr, Memo: rfNumber},
		{AccountID: controlAccountID, Debit: &zeroStr, Credit: &amtStr, Memo: rfNumber, PartnerID: &partnerID},
	}
}

func lockRefundPartnerAndSource(ctx context.Context, q *partnerssql.Queries, companyID uuid.UUID, snap partnerssql.RefundRow) (string, error) {
	var partnerName string
	if snap.Direction == "customer" && snap.CustomerID != nil {
		cust, err := q.LockCustomer(ctx, companyID, *snap.CustomerID)
		if err != nil {
			return "", err
		}
		partnerName = cust.Name
	} else if snap.Direction == "vendor" && snap.VendorID != nil {
		vend, err := q.LockVendor(ctx, companyID, *snap.VendorID)
		if err != nil {
			return "", err
		}
		partnerName = vend.Name
	}
	switch {
	case snap.SourceReceiptID != nil:
		if _, err := q.LockReceipt(ctx, companyID, *snap.SourceReceiptID); err != nil {
			return "", err
		}
	case snap.SourceCreditNoteID != nil:
		if _, err := q.LockCreditNote(ctx, companyID, *snap.SourceCreditNoteID); err != nil {
			return "", err
		}
	case snap.SourcePaymentID != nil:
		if _, err := q.LockVendorPayment(ctx, companyID, *snap.SourcePaymentID); err != nil {
			return "", err
		}
	case snap.SourceDebitNoteID != nil:
		if _, err := q.LockDebitNote(ctx, companyID, *snap.SourceDebitNoteID); err != nil {
			return "", err
		}
	}
	return partnerName, nil
}

type preparedRefund struct {
	refundDate  pgtype.Date
	reference   string
	notes       string
	amountNum   pgtype.Numeric
	amountCents int64
}

func (s *Service) prepareRefundDraft(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, input NewRefund, forPosting bool) (preparedRefund, error) {
	if input.Direction != "customer" && input.Direction != "vendor" {
		return preparedRefund{}, fieldProblem("validation_failed", "Direction must be customer or vendor", "direction")
	}
	if err := validateRefundPartnerAndSource(input); err != nil {
		return preparedRefund{}, err
	}
	refDate, err := parseDate(input.RefundDate, "refund_date")
	if err != nil {
		return preparedRefund{}, err
	}
	if input.AccountID == uuid.Nil {
		return preparedRefund{}, fieldProblem("validation_failed", "Provide a valid cash or bank account_id", "account_id")
	}
	if err := s.validateCashOrBankAccount(ctx, tx, companyID, input.AccountID); err != nil {
		return preparedRefund{}, err
	}
	switch input.PaymentMethod {
	case "cash", "bank_transfer", "cheque", "mobile_money", "other":
	default:
		return preparedRefund{}, fieldProblem("validation_failed", "Payment method must be cash, bank_transfer, cheque, mobile_money, or other", "payment_method")
	}
	ref := strings.TrimSpace(input.Reference)
	notes := strings.TrimSpace(input.Notes)
	if utf8.RuneCountInString(ref) > 100 || strings.ContainsRune(ref, 0) {
		return preparedRefund{}, fieldProblem("validation_failed", "Reference must be up to 100 characters", "reference")
	}
	if utf8.RuneCountInString(notes) > 2000 || strings.ContainsRune(notes, 0) {
		return preparedRefund{}, fieldProblem("validation_failed", "Notes must be up to 2000 characters", "notes")
	}
	amtRat, amtNum, err := parsePositiveDecimal(input.Amount, "amount", false)
	if err != nil {
		return preparedRefund{}, err
	}
	amtCents := roundHalfUpCents(amtRat)

	remainder, err := checkRefundSourceRemainder(ctx, q, companyID, input, forPosting)
	if err != nil {
		return preparedRefund{}, err
	}
	if amtCents > remainder {
		return preparedRefund{}, problem("conflict", "Refund amount exceeds the source document unapplied remainder")
	}

	return preparedRefund{
		refundDate:  pgtype.Date{Time: refDate, Valid: true},
		reference:   ref,
		notes:       notes,
		amountNum:   amtNum,
		amountCents: amtCents,
	}, nil
}

func validateRefundPartnerAndSource(input NewRefund) error {
	srcCount := 0
	for _, p := range []*uuid.UUID{input.SourceReceiptID, input.SourceCreditNoteID, input.SourcePaymentID, input.SourceDebitNoteID} {
		if p != nil && *p != uuid.Nil {
			srcCount++
		}
	}
	if srcCount != 1 {
		return fieldProblem("validation_failed", "Provide exactly one source document ID", "source")
	}
	if input.Direction == "customer" {
		if input.CustomerID == nil || *input.CustomerID == uuid.Nil || input.VendorID != nil {
			return fieldProblem("validation_failed", "Customer refunds require customer_id and no vendor_id", "customer_id")
		}
		if input.SourceReceiptID == nil && input.SourceCreditNoteID == nil {
			return fieldProblem("validation_failed", "Customer refunds must reference a receipt or credit note", "source")
		}
	} else {
		if input.VendorID == nil || *input.VendorID == uuid.Nil || input.CustomerID != nil {
			return fieldProblem("validation_failed", "Vendor refunds require vendor_id and no customer_id", "vendor_id")
		}
		if input.SourcePaymentID == nil && input.SourceDebitNoteID == nil {
			return fieldProblem("validation_failed", "Vendor refunds must reference a vendor payment or debit note", "source")
		}
	}
	return nil
}

func checkRefundSourceRemainder(ctx context.Context, q *partnerssql.Queries, companyID uuid.UUID, input NewRefund, lock bool) (int64, error) {
	totals, err := q.GetSourceRefundedTotals(ctx, partnerssql.GetSourceRefundedTotalsParams{
		CompanyID:          companyID,
		SourceReceiptID:    input.SourceReceiptID,
		SourceCreditNoteID: input.SourceCreditNoteID,
		SourcePaymentID:    input.SourcePaymentID,
		SourceDebitNoteID:  input.SourceDebitNoteID,
	})
	if err != nil {
		return 0, err
	}

	switch {
	case input.SourceReceiptID != nil:
		var r partnerssql.ReceiptRow
		if lock {
			r, err = q.LockReceipt(ctx, companyID, *input.SourceReceiptID)
		} else {
			r, err = q.GetReceipt(ctx, companyID, *input.SourceReceiptID)
		}
		if errors.Is(err, pgx.ErrNoRows) || r.CustomerID != *input.CustomerID || r.Status != "posted" {
			return 0, problem("conflict", "Source receipt must be a posted receipt for the same customer")
		}
		if err != nil {
			return 0, err
		}
		return parseCentsString(r.TotalSettled) - parseCentsString(r.AmountAllocated) - parseCentsString(totals.ReceiptRefunded), nil

	case input.SourceCreditNoteID != nil:
		var cn partnerssql.CreditNoteRow
		if lock {
			cn, err = q.LockCreditNote(ctx, companyID, *input.SourceCreditNoteID)
		} else {
			cn, err = q.GetCreditNote(ctx, companyID, *input.SourceCreditNoteID)
		}
		if errors.Is(err, pgx.ErrNoRows) || cn.CustomerID != *input.CustomerID || cn.Status != "posted" {
			return 0, problem("conflict", "Source credit note must be a posted credit note for the same customer")
		}
		if err != nil {
			return 0, err
		}
		return parseCentsString(cn.Total) - parseCentsString(cn.AmountAllocated) - parseCentsString(totals.CreditNoteRefunded), nil

	case input.SourcePaymentID != nil:
		var p partnerssql.VendorPaymentRow
		if lock {
			p, err = q.LockVendorPayment(ctx, companyID, *input.SourcePaymentID)
		} else {
			p, err = q.GetVendorPayment(ctx, companyID, *input.SourcePaymentID)
		}
		if errors.Is(err, pgx.ErrNoRows) || p.VendorID != *input.VendorID || p.Status != "posted" {
			return 0, problem("conflict", "Source payment must be a posted vendor payment for the same vendor")
		}
		if err != nil {
			return 0, err
		}
		return parseCentsString(p.TotalSettled) - parseCentsString(p.AmountAllocated) - parseCentsString(totals.PaymentRefunded), nil

	case input.SourceDebitNoteID != nil:
		var dn partnerssql.DebitNoteRow
		if lock {
			dn, err = q.LockDebitNote(ctx, companyID, *input.SourceDebitNoteID)
		} else {
			dn, err = q.GetDebitNote(ctx, companyID, *input.SourceDebitNoteID)
		}
		if errors.Is(err, pgx.ErrNoRows) || dn.VendorID != *input.VendorID || dn.Status != "posted" {
			return 0, problem("conflict", "Source debit note must be a posted debit note for the same vendor")
		}
		if err != nil {
			return 0, err
		}
		return parseCentsString(dn.Total) - parseCentsString(dn.AmountAllocated) - parseCentsString(totals.DebitNoteRefunded), nil
	}
	return 0, fieldProblem("validation_failed", "Provide a valid source document", "source")
}

func refundFrom(row partnerssql.RefundRow) Refund {
	r := Refund{
		ID:                 row.ID,
		CompanyID:          row.CompanyID,
		Direction:          row.Direction,
		CustomerID:         row.CustomerID,
		VendorID:           row.VendorID,
		RefundNumber:       row.RefundNumber,
		NumberSeq:          row.NumberSeq,
		RefundDate:         row.RefundDate.Time.Format(time.DateOnly),
		AccountID:          row.AccountID,
		PaymentMethod:      row.PaymentMethod,
		Reference:          row.Reference,
		Amount:             row.Amount,
		SourceReceiptID:    row.SourceReceiptID,
		SourceCreditNoteID: row.SourceCreditNoteID,
		SourcePaymentID:    row.SourcePaymentID,
		SourceDebitNoteID:  row.SourceDebitNoteID,
		Status:             row.Status,
		JournalEntryID:     row.JournalEntryID,
		Notes:              row.Notes,
		Version:            row.Version,
		CreatedBy:          row.CreatedBy,
		CreatedAt:          row.CreatedAt.Time,
		UpdatedAt:          row.UpdatedAt.Time,
		PostedBy:           row.PostedBy,
		VoidedBy:           row.VoidedBy,
		VoidReason:         row.VoidReason,
		VoidEntryID:        row.VoidEntryID,
	}
	if row.PostedAt.Valid {
		t := row.PostedAt.Time
		r.PostedAt = &t
	}
	if row.VoidedAt.Valid {
		t := row.VoidedAt.Time
		r.VoidedAt = &t
	}
	return r
}

func refundSnapshot(r Refund) audit.Snapshot {
	return audit.Snapshot{
		"direction":             r.Direction,
		"customer_id":           r.CustomerID,
		"vendor_id":             r.VendorID,
		"refund_number":         r.RefundNumber,
		"refund_date":           r.RefundDate,
		"account_id":            r.AccountID,
		"payment_method":        r.PaymentMethod,
		"amount":                r.Amount,
		"source_receipt_id":     r.SourceReceiptID,
		"source_credit_note_id": r.SourceCreditNoteID,
		"source_payment_id":     r.SourcePaymentID,
		"source_debit_note_id":  r.SourceDebitNoteID,
		"status":                r.Status,
		"journal_entry_id":      r.JournalEntryID,
		"void_reason":           r.VoidReason,
		"void_entry_id":         r.VoidEntryID,
	}
}

func recordRefundAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "refund", EntityID: entityID, Action: action, Before: before, After: after,
	})
}
