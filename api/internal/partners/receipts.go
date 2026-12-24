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
	errReceiptNotFound    = problem("not_found", "Receipt not found")
	errReceiptNotDraft    = problem("conflict", "Only draft receipts can be edited, deleted, or posted")
	errReceiptVersion     = fieldProblem("version_conflict", "Receipt has changed. Reload it before saving", "version")
	errAllocationNotFound = problem("not_found", "Allocation not found")
)

type Allocation struct {
	ID           uuid.UUID  `json:"id"`
	CompanyID    uuid.UUID  `json:"company_id"`
	CustomerID   uuid.UUID  `json:"customer_id"`
	InvoiceID    uuid.UUID  `json:"invoice_id"`
	ReceiptID    *uuid.UUID `json:"receipt_id"`
	CreditNoteID *uuid.UUID `json:"credit_note_id"`
	Amount       string     `json:"amount"`
	Status       string     `json:"status"`
	AppliedOn    string     `json:"applied_on"`
	ReversedOn   *string    `json:"reversed_on"`
	CreatedBy    uuid.UUID  `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
}

type Receipt struct {
	ID                uuid.UUID    `json:"id"`
	CompanyID         uuid.UUID    `json:"company_id"`
	CustomerID        uuid.UUID    `json:"customer_id"`
	ReceiptNumber     *string      `json:"receipt_number"`
	NumberSeq         *int64       `json:"number_seq"`
	ReceiptDate       string       `json:"receipt_date"`
	AccountID         uuid.UUID    `json:"account_id"`
	PaymentMethod     string       `json:"payment_method"`
	Reference         string       `json:"reference"`
	AmountReceived    string       `json:"amount_received"`
	WithholdingAmount string       `json:"withholding_amount"`
	TotalSettled      string       `json:"total_settled"`
	ForceWithholding  bool         `json:"force_withholding"`
	Status            string       `json:"status"`
	JournalEntryID    *uuid.UUID   `json:"journal_entry_id"`
	Notes             string       `json:"notes"`
	Version           int32        `json:"version"`
	CreatedBy         uuid.UUID    `json:"created_by"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
	PostedBy          *uuid.UUID   `json:"posted_by"`
	PostedAt          *time.Time   `json:"posted_at"`
	VoidedBy          *uuid.UUID   `json:"voided_by"`
	VoidedAt          *time.Time   `json:"voided_at"`
	VoidReason        *string      `json:"void_reason"`
	VoidEntryID       *uuid.UUID   `json:"void_entry_id"`
	AmountAllocated   string       `json:"amount_allocated"`
	UnappliedAmount   string       `json:"unapplied_amount"`
	Allocations       []Allocation `json:"allocations,omitempty"`
}

type ProposedAllocation struct {
	InvoiceID uuid.UUID `json:"invoice_id"`
	Amount    string    `json:"amount"`
}

type NewReceipt struct {
	CustomerID        uuid.UUID            `json:"customer_id"`
	ReceiptDate       string               `json:"receipt_date"`
	AccountID         uuid.UUID            `json:"account_id"`
	PaymentMethod     string               `json:"payment_method"`
	Reference         string               `json:"reference"`
	AmountReceived    string               `json:"amount_received"`
	WithholdingAmount *string              `json:"withholding_amount"`
	ForceWithholding  bool                 `json:"force_withholding"`
	Notes             string               `json:"notes"`
	Allocations       []ProposedAllocation `json:"allocations"`
}

type UpdateReceiptInput struct {
	NewReceipt
	Version int32 `json:"version"`
}

type VoidReceiptInput struct {
	Reason   string  `json:"reason"`
	VoidDate *string `json:"void_date"`
}

type receiptFilters struct {
	status     string
	customerID *uuid.UUID
	fromDate   pgtype.Date
	toDate     pgtype.Date
	search     string
}

func parseReceiptFilters(query url.Values) (receiptFilters, error) {
	f := receiptFilters{status: query.Get("status"), search: strings.TrimSpace(query.Get("q"))}
	switch f.status {
	case "", "draft", "posted", "void":
	default:
		return receiptFilters{}, fieldProblem("validation_failed", "Status must be draft, posted, or void", "status")
	}
	if cid := query.Get("customer_id"); cid != "" {
		id, err := uuid.Parse(cid)
		if err != nil || id == uuid.Nil {
			return receiptFilters{}, fieldProblem("validation_failed", "Provide a valid customer_id", "customer_id")
		}
		f.customerID = &id
	}
	if from := query.Get("from"); from != "" {
		d, err := parseDate(from, "from")
		if err != nil {
			return receiptFilters{}, err
		}
		f.fromDate = pgtype.Date{Time: d, Valid: true}
	}
	if to := query.Get("to"); to != "" {
		d, err := parseDate(to, "to")
		if err != nil {
			return receiptFilters{}, err
		}
		f.toDate = pgtype.Date{Time: d, Valid: true}
	}
	if f.fromDate.Valid && f.toDate.Valid && f.fromDate.Time.After(f.toDate.Time) {
		return receiptFilters{}, fieldProblem("validation_failed", "from date cannot be after to date", "from")
	}
	if strings.ContainsRune(f.search, 0) {
		return receiptFilters{}, fieldProblem("validation_failed", "Search must be valid text", "q")
	}
	return f, nil
}

func (s *Service) ListReceipts(ctx context.Context, identity auth.Identity, filters receiptFilters, page, size int32) (Page[Receipt], error) {
	result := Page[Receipt]{Items: []Receipt{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := partnerssql.New(tx).ListReceipts(ctx, partnerssql.ListReceiptsParams{
			CompanyID: identity.CompanyID, Status: filters.status, CustomerID: filters.customerID,
			FromDate: filters.fromDate, ToDate: filters.toDate, SearchText: filters.search,
			PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, receiptFrom(row, nil))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetReceipt(ctx context.Context, identity auth.Identity, id uuid.UUID) (Receipt, error) {
	var result Receipt
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		row, err := q.GetReceipt(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errReceiptNotFound
		}
		if err != nil {
			return err
		}
		allocRows, err := q.ListReceiptAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = receiptFrom(row, allocRows)
		return nil
	})
	return result, err
}

func (s *Service) CreateReceipt(ctx context.Context, identity auth.Identity, input NewReceipt) (Receipt, error) {
	var result Receipt
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		prep, err := s.prepareReceiptDraft(ctx, tx, q, identity.CompanyID, role, input)
		if err != nil {
			return err
		}
		row, err := q.CreateReceiptDraft(ctx, partnerssql.CreateReceiptDraftParams{
			CompanyID: identity.CompanyID, CustomerID: input.CustomerID,
			ReceiptDate: prep.receiptDate, AccountID: input.AccountID, PaymentMethod: input.PaymentMethod,
			Reference: prep.reference, AmountReceived: prep.receivedNum, WithholdingAmount: prep.whtNum,
			TotalSettled: prep.settledNum, ForceWithholding: input.ForceWithholding,
			Notes: prep.notes, CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		for _, alloc := range prep.allocations {
			if _, err := q.CreateAllocation(ctx, partnerssql.CreateAllocationParams{
				CompanyID: identity.CompanyID, CustomerID: input.CustomerID, InvoiceID: alloc.invoiceID,
				ReceiptID: &row.ID, Amount: alloc.amountNum, Status: "pending", AppliedOn: prep.receiptDate,
				CreatedBy: identity.UserID,
			}); err != nil {
				return err
			}
		}
		allocRows, err := q.ListReceiptAllocations(ctx, identity.CompanyID, row.ID)
		if err != nil {
			return err
		}
		result = receiptFrom(row, allocRows)
		return recordReceiptAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "receipt_created", result.ID, nil, receiptSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateReceipt(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateReceiptInput) (Receipt, error) {
	if input.Version < 1 {
		return Receipt{}, fieldProblem("validation_failed", "Provide the current receipt version", "version")
	}
	var result Receipt
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockReceipt(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errReceiptNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errReceiptNotDraft
		}
		if beforeRow.Version != input.Version {
			return errReceiptVersion
		}
		beforeAllocs, err := q.ListReceiptAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := receiptFrom(beforeRow, beforeAllocs)

		prep, err := s.prepareReceiptDraft(ctx, tx, q, identity.CompanyID, role, input.NewReceipt)
		if err != nil {
			return err
		}
		updated, err := q.UpdateReceiptDraft(ctx, partnerssql.UpdateReceiptDraftParams{
			CompanyID: identity.CompanyID, ID: id, CustomerID: input.CustomerID,
			ReceiptDate: prep.receiptDate, AccountID: input.AccountID, PaymentMethod: input.PaymentMethod,
			Reference: prep.reference, AmountReceived: prep.receivedNum, WithholdingAmount: prep.whtNum,
			TotalSettled: prep.settledNum, ForceWithholding: input.ForceWithholding,
			Notes: prep.notes, Version: input.Version,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return errReceiptVersion
		}
		if err := q.DeletePendingReceiptAllocations(ctx, identity.CompanyID, id); err != nil {
			return err
		}
		for _, alloc := range prep.allocations {
			if _, err := q.CreateAllocation(ctx, partnerssql.CreateAllocationParams{
				CompanyID: identity.CompanyID, CustomerID: input.CustomerID, InvoiceID: alloc.invoiceID,
				ReceiptID: &id, Amount: alloc.amountNum, Status: "pending", AppliedOn: prep.receiptDate,
				CreatedBy: identity.UserID,
			}); err != nil {
				return err
			}
		}
		afterRow, err := q.GetReceipt(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterAllocs, err := q.ListReceiptAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = receiptFrom(afterRow, afterAllocs)
		return recordReceiptAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "receipt_updated", id, receiptSnapshot(before), receiptSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeleteReceipt(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		row, err := q.LockReceipt(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errReceiptNotFound
		}
		if err != nil {
			return err
		}
		if row.Status != "draft" {
			return errReceiptNotDraft
		}
		allocRows, err := q.ListReceiptAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := receiptFrom(row, allocRows)
		deleted, err := q.DeleteReceiptDraft(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if deleted != 1 {
			return errReceiptNotDraft
		}
		return recordReceiptAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "receipt_deleted", id, receiptSnapshot(before), nil)
	}, company.Admin, company.Finance)
}

func (s *Service) PostReceipt(ctx context.Context, identity auth.Identity, id uuid.UUID) (Receipt, error) {
	var result Receipt
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if settings.Mode == company.PostingBatch {
			return problem("batch_mode_requires_batch", "This company uses batch posting; add the draft to a batch and post the batch")
		}
		doc, _, err := s.postReceiptInTx(ctx, tx, identity.CompanyID, identity.UserID, role, id, nil)
		result = doc
		return err
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) postReceiptInTx(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, batchID *uuid.UUID) (Receipt, accounting.JournalEntryDetail, error) {
	q := partnerssql.New(tx)
	snap, err := q.GetReceipt(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Receipt{}, accounting.JournalEntryDetail{}, errReceiptNotFound
	}
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}
	pendingAllocs, err := q.ListReceiptAllocations(ctx, companyID, id)
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}

	// Lock order: customer, then invoices ordered by id, then receipt, then number sequences.
	cust, err := q.LockCustomer(ctx, companyID, snap.CustomerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Receipt{}, accounting.JournalEntryDetail{}, errReceiptNotFound
	}
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}
	if err := lockAndCheckInvoicesForAllocations(ctx, q, companyID, cust.ID, pendingAllocs); err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}
	rct, err := q.LockReceipt(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Receipt{}, accounting.JournalEntryDetail{}, errReceiptNotFound
	}
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}
	if rct.CustomerID != cust.ID {
		return Receipt{}, accounting.JournalEntryDetail{}, problem("conflict", "Receipt customer changed; retry posting")
	}
	if rct.Status != "draft" {
		return Receipt{}, accounting.JournalEntryDetail{}, errReceiptNotDraft
	}
	if !cust.IsActive && role != company.Admin {
		return Receipt{}, accounting.JournalEntryDetail{}, problem("forbidden", "Only company admins can post receipts for inactive customers")
	}
	if err := s.validateCashOrBankAccount(ctx, tx, companyID, rct.AccountID); err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}

	receivedCents := parseCentsString(rct.AmountReceived)
	whtCents := parseCentsString(rct.WithholdingAmount)
	settledCents := parseCentsString(rct.TotalSettled)
	if !canApplyWithholding(whtCents, cust.IsWithholdingAgent, rct.ForceWithholding, role) {
		return Receipt{}, accounting.JournalEntryDetail{}, problem("forbidden", "Withholding tax requires a withholding agent customer or admin override")
	}

	arMapping, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable")
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, fieldProblem("validation_failed", "Configure the accounts receivable mapping before posting receipts", "accounts_receivable")
	}
	var whtAccountID *uuid.UUID
	if whtCents > 0 {
		whtMapping, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "withholding_receivable")
		if err != nil {
			return Receipt{}, accounting.JournalEntryDetail{}, fieldProblem("validation_failed", "Configure the withholding receivable mapping before posting receipts with withholding", "withholding_receivable")
		}
		whtAccountID = &whtMapping.AccountID
	}

	seq, err := s.accounting.NextNumber(ctx, tx, companyID, "receipt")
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}
	rctNumber := fmt.Sprintf("RCT-%06d", seq)

	journalLines := buildReceiptJournalLines(rct.AccountID, arMapping.AccountID, whtAccountID, cust.ID, rctNumber, receivedCents, whtCents, settledCents)
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	je, err := (accounting.Poster{}).Post(audit.WithActor(ctx, actor), tx, accounting.NewEntry{
		CompanyID:  companyID,
		SourceType: "receipt",
		SourceID:   &rct.ID,
		BatchID:    batchID,
		NewJournalDraft: accounting.NewJournalDraft{
			EntryDate:   rct.ReceiptDate.Time.Format(time.DateOnly),
			Description: fmt.Sprintf("Receipt %s — %s", rctNumber, cust.Name),
			Lines:       journalLines,
		},
	})
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, mapAccountingError(err)
	}

	updated, err := q.MarkReceiptPosted(ctx, partnerssql.MarkReceiptPostedParams{
		CompanyID: companyID, ID: id, ReceiptNumber: rctNumber, NumberSeq: seq,
		JournalEntryID: je.ID, PostedBy: userID,
	})
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}
	if updated != 1 {
		return Receipt{}, accounting.JournalEntryDetail{}, errReceiptNotDraft
	}
	if err := q.ActivateReceiptAllocations(ctx, companyID, id, rct.ReceiptDate); err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}

	afterRow, err := q.GetReceipt(ctx, companyID, id)
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}
	afterAllocs, err := q.ListReceiptAllocations(ctx, companyID, id)
	if err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}
	before := receiptFrom(rct, pendingAllocs)
	result := receiptFrom(afterRow, afterAllocs)
	if err := recordReceiptAudit(ctx, tx, companyID, userID, role, "receipt_posted", id, receiptSnapshot(before), receiptSnapshot(result)); err != nil {
		return Receipt{}, accounting.JournalEntryDetail{}, err
	}
	return result, je, nil
}

func buildReceiptJournalLines(depositAccountID, arAccountID uuid.UUID, whtAccountID *uuid.UUID, customerID uuid.UUID, rctNumber string, receivedCents, whtCents, settledCents int64) []accounting.NewJournalLine {
	zeroStr := "0.00"
	settledStr := formatCents(settledCents)
	var journalLines []accounting.NewJournalLine
	if receivedCents > 0 {
		recStr := formatCents(receivedCents)
		journalLines = append(journalLines, accounting.NewJournalLine{
			AccountID: depositAccountID, Debit: &recStr, Credit: &zeroStr, Memo: rctNumber,
		})
	}
	if whtCents > 0 && whtAccountID != nil {
		whtStr := formatCents(whtCents)
		journalLines = append(journalLines, accounting.NewJournalLine{
			AccountID: *whtAccountID, Debit: &whtStr, Credit: &zeroStr, Memo: rctNumber,
		})
	}
	journalLines = append(journalLines, accounting.NewJournalLine{
		AccountID: arAccountID, Debit: &zeroStr, Credit: &settledStr, Memo: rctNumber, PartnerID: &customerID,
	})
	return journalLines
}

func (s *Service) VoidReceipt(ctx context.Context, identity auth.Identity, id uuid.UUID, input VoidReceiptInput) (Receipt, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return Receipt{}, fieldProblem("validation_failed", "Provide a valid void reason", "reason")
	}
	voidDate := time.Now().UTC().Format(time.DateOnly)
	if input.VoidDate != nil {
		voidDate = *input.VoidDate
		if _, err := parseDate(voidDate, "void_date"); err != nil {
			return Receipt{}, err
		}
	}
	parsedVoidDate, _ := time.Parse(time.DateOnly, voidDate)

	var result Receipt
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		snap, err := q.GetReceipt(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errReceiptNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockCustomer(ctx, identity.CompanyID, snap.CustomerID); err != nil {
			return err
		}
		rct, err := q.LockReceipt(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if rct.Status != "posted" || rct.JournalEntryID == nil {
			return problem("conflict", "Only posted receipts can be voided")
		}
		refundedTotals, err := q.GetSourceRefundedTotals(ctx, partnerssql.GetSourceRefundedTotalsParams{
			CompanyID: identity.CompanyID, SourceReceiptID: &id,
		})
		if err != nil {
			return err
		}
		if parseCentsString(refundedTotals.ReceiptRefunded) > 0 {
			return problem("has_refunds", "Voiding is refused while this receipt has posted refunds")
		}
		beforeAllocs, err := q.ListReceiptAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}

		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		revEntry, err := (accounting.Poster{}).ReverseDocument(audit.WithActor(ctx, actor), tx, identity.CompanyID, *rct.JournalEntryID, voidDate, reason)
		if err != nil {
			return mapAccountingError(err)
		}

		if err := q.ReverseReceiptAllocations(ctx, identity.CompanyID, id, pgtype.Date{Time: parsedVoidDate, Valid: true}); err != nil {
			return err
		}
		updated, err := q.MarkReceiptVoid(ctx, partnerssql.MarkReceiptVoidParams{
			CompanyID: identity.CompanyID, ID: id, VoidedBy: identity.UserID, VoidReason: reason, VoidEntryID: revEntry.ID,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return problem("conflict", "Only posted receipts can be voided")
		}

		afterRow, err := q.GetReceipt(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterAllocs, err := q.ListReceiptAllocations(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := receiptFrom(rct, beforeAllocs)
		result = receiptFrom(afterRow, afterAllocs)
		return recordReceiptAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, "receipt_voided", id, receiptSnapshot(before), receiptSnapshot(result))
	})
	return result, err
}

func (s *Service) AllocateReceipt(ctx context.Context, identity auth.Identity, receiptID uuid.UUID, input ProposedAllocation) (Receipt, error) {
	if input.InvoiceID == uuid.Nil {
		return Receipt{}, fieldProblem("validation_failed", "Provide a valid invoice_id", "invoice_id")
	}
	amtRat, amtNum, err := parsePositiveDecimal(input.Amount, "amount", false)
	if err != nil {
		return Receipt{}, err
	}
	amtCents := roundHalfUpCents(amtRat)

	var result Receipt
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		snap, err := q.GetReceipt(ctx, identity.CompanyID, receiptID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errReceiptNotFound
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
		rct, err := q.LockReceipt(ctx, identity.CompanyID, receiptID)
		if err != nil {
			return err
		}
		if rct.Status != "posted" {
			return problem("conflict", "Only posted receipts can be allocated")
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
			CompanyID: identity.CompanyID, SourceReceiptID: &receiptID,
		})
		if err != nil {
			return err
		}
		unapplied := parseCentsString(rct.TotalSettled) - parseCentsString(rct.AmountAllocated) - parseCentsString(refundedTotals.ReceiptRefunded)
		if amtCents > unapplied {
			return problem("conflict", "Allocation exceeds the receipt unapplied balance")
		}

		createdAlloc, err := q.CreateAllocation(ctx, partnerssql.CreateAllocationParams{
			CompanyID: identity.CompanyID, CustomerID: rct.CustomerID, InvoiceID: input.InvoiceID,
			ReceiptID: &receiptID, Amount: amtNum, Status: "active", AppliedOn: rct.ReceiptDate,
			CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		if err := recordAllocationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "allocation_created", createdAlloc.ID, nil, allocationSnapshot(allocationFrom(createdAlloc))); err != nil {
			return err
		}

		afterRow, err := q.GetReceipt(ctx, identity.CompanyID, receiptID)
		if err != nil {
			return err
		}
		afterAllocs, err := q.ListReceiptAllocations(ctx, identity.CompanyID, receiptID)
		if err != nil {
			return err
		}
		result = receiptFrom(afterRow, afterAllocs)
		return nil
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) ReverseAllocation(ctx context.Context, identity auth.Identity, allocationID uuid.UUID) (Allocation, error) {
	var result Allocation
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockAllocation(ctx, identity.CompanyID, allocationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errAllocationNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "active" {
			return problem("conflict", "Only active allocations can be reversed")
		}
		today := time.Now().UTC()
		todayDate := pgtype.Date{Time: time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
		afterRow, err := q.ReverseAllocation(ctx, identity.CompanyID, allocationID, todayDate)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem("conflict", "Only active allocations can be reversed")
		}
		if err != nil {
			return err
		}
		before := allocationFrom(beforeRow)
		result = allocationFrom(afterRow)
		return recordAllocationAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "allocation_reversed", allocationID, allocationSnapshot(before), allocationSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

type preparedAllocation struct {
	invoiceID uuid.UUID
	amountNum pgtype.Numeric
}

type preparedReceipt struct {
	receiptDate pgtype.Date
	reference   string
	notes       string
	receivedNum pgtype.Numeric
	whtNum      pgtype.Numeric
	settledNum  pgtype.Numeric
	allocations []preparedAllocation
}

func (s *Service) prepareReceiptDraft(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, role string, input NewReceipt) (preparedReceipt, error) {
	if input.CustomerID == uuid.Nil {
		return preparedReceipt{}, fieldProblem("validation_failed", "Provide a valid customer_id", "customer_id")
	}
	cust, err := getCustomerRow(ctx, q, companyID, input.CustomerID)
	if err != nil {
		if errors.Is(err, errCustomerNotFound) {
			return preparedReceipt{}, fieldProblem("validation_failed", "Select a customer in this company", "customer_id")
		}
		return preparedReceipt{}, err
	}
	if !cust.IsActive && role != company.Admin {
		return preparedReceipt{}, problem("forbidden", "Only company admins can create receipts for inactive customers")
	}

	rctDate, err := parseDate(input.ReceiptDate, "receipt_date")
	if err != nil {
		return preparedReceipt{}, err
	}
	if input.AccountID == uuid.Nil {
		return preparedReceipt{}, fieldProblem("validation_failed", "Provide a valid cash or bank account_id", "account_id")
	}
	if err := s.validateCashOrBankAccount(ctx, tx, companyID, input.AccountID); err != nil {
		return preparedReceipt{}, err
	}

	switch input.PaymentMethod {
	case "cash", "bank_transfer", "cheque", "mobile_money", "other":
	default:
		return preparedReceipt{}, fieldProblem("validation_failed", "Payment method must be cash, bank_transfer, cheque, mobile_money, or other", "payment_method")
	}

	ref := strings.TrimSpace(input.Reference)
	notes := strings.TrimSpace(input.Notes)
	if utf8.RuneCountInString(ref) > 100 || strings.ContainsRune(ref, 0) {
		return preparedReceipt{}, fieldProblem("validation_failed", "Reference must be up to 100 characters", "reference")
	}
	if utf8.RuneCountInString(notes) > 2000 || strings.ContainsRune(notes, 0) {
		return preparedReceipt{}, fieldProblem("validation_failed", "Notes must be up to 2000 characters", "notes")
	}

	recRat, recNum, err := parsePositiveDecimal(input.AmountReceived, "amount_received", true)
	if err != nil {
		return preparedReceipt{}, err
	}
	recCents := roundHalfUpCents(recRat)

	whtStr := "0.00"
	if input.WithholdingAmount != nil && strings.TrimSpace(*input.WithholdingAmount) != "" {
		whtStr = *input.WithholdingAmount
	}
	whtRat, whtNum, err := parsePositiveDecimal(whtStr, "withholding_amount", true)
	if err != nil {
		return preparedReceipt{}, err
	}
	whtCents := roundHalfUpCents(whtRat)

	settledCents := recCents + whtCents
	if settledCents <= 0 {
		return preparedReceipt{}, fieldProblem("validation_failed", "Total settled amount must be greater than zero", "amount_received")
	}
	if input.ForceWithholding && role != company.Admin {
		return preparedReceipt{}, problem("forbidden", "Only company admins can override withholding tax rules")
	}
	if !canApplyWithholding(whtCents, cust.IsWithholdingAgent, input.ForceWithholding, role) {
		return preparedReceipt{}, problem("forbidden", "Withholding tax is only allowed for withholding agent customers")
	}

	allocs := make([]preparedAllocation, 0, len(input.Allocations))
	var totalAllocCents int64
	invIDs := make([]uuid.UUID, 0, len(input.Allocations))
	perInvoice := make(map[uuid.UUID]int64, len(input.Allocations))

	for i, a := range input.Allocations {
		field := fmt.Sprintf("allocations[%d]", i)
		if a.InvoiceID == uuid.Nil {
			return preparedReceipt{}, fieldProblem("validation_failed", "Provide a valid invoice_id", field+".invoice_id")
		}
		amtRat, amtNum, err := parsePositiveDecimal(a.Amount, field+".amount", false)
		if err != nil {
			return preparedReceipt{}, err
		}
		amtCents := roundHalfUpCents(amtRat)
		totalAllocCents += amtCents
		if _, seen := perInvoice[a.InvoiceID]; !seen {
			invIDs = append(invIDs, a.InvoiceID)
		}
		perInvoice[a.InvoiceID] += amtCents
		allocs = append(allocs, preparedAllocation{invoiceID: a.InvoiceID, amountNum: amtNum})
	}
	if totalAllocCents > settledCents {
		return preparedReceipt{}, problem("conflict", "Total allocations cannot exceed total settled amount")
	}

	if len(invIDs) > 0 {
		lockedInvs, err := q.LockSalesInvoicesByIDs(ctx, companyID, invIDs)
		if err != nil {
			return preparedReceipt{}, err
		}
		if len(lockedInvs) != len(invIDs) {
			return preparedReceipt{}, problem("conflict", "Allocations must target posted sales invoices in this company")
		}
		for _, inv := range lockedInvs {
			if inv.CustomerID != input.CustomerID || inv.Status != "posted" {
				return preparedReceipt{}, problem("conflict", "Allocations must target posted sales invoices for the same customer")
			}
			alreadyAllocated, err := q.GetInvoiceActiveAllocationsTotal(ctx, companyID, inv.ID)
			if err != nil {
				return preparedReceipt{}, err
			}
			balDue := parseCentsString(inv.Total) - parseCentsString(alreadyAllocated)
			if perInvoice[inv.ID] > balDue {
				return preparedReceipt{}, problem("conflict", "Allocation exceeds the sales invoice balance due")
			}
		}
	}

	return preparedReceipt{
		receiptDate: pgtype.Date{Time: rctDate, Valid: true},
		reference:   ref,
		notes:       notes,
		receivedNum: recNum,
		whtNum:      whtNum,
		settledNum:  centsToNumeric(settledCents),
		allocations: allocs,
	}, nil
}

func lockAndCheckInvoicesForAllocations(ctx context.Context, q *partnerssql.Queries, companyID, customerID uuid.UUID, allocs []partnerssql.AllocationRow) error {
	if len(allocs) == 0 {
		return nil
	}
	invIDs := make([]uuid.UUID, 0, len(allocs))
	perInvoice := make(map[uuid.UUID]int64, len(allocs))
	for _, a := range allocs {
		if _, seen := perInvoice[a.InvoiceID]; !seen {
			invIDs = append(invIDs, a.InvoiceID)
		}
		perInvoice[a.InvoiceID] += parseCentsString(a.Amount)
	}
	lockedInvs, err := q.LockSalesInvoicesByIDs(ctx, companyID, invIDs)
	if err != nil {
		return err
	}
	if len(lockedInvs) != len(invIDs) {
		return problem("conflict", "Allocations must target posted sales invoices in this company")
	}
	for _, inv := range lockedInvs {
		if inv.CustomerID != customerID || inv.Status != "posted" {
			return problem("conflict", "Allocations must target posted sales invoices for the same customer")
		}
		alreadyAllocated, err := q.GetInvoiceActiveAllocationsTotal(ctx, companyID, inv.ID)
		if err != nil {
			return err
		}
		balDue := parseCentsString(inv.Total) - parseCentsString(alreadyAllocated)
		if perInvoice[inv.ID] > balDue {
			return problem("conflict", "Allocation exceeds the sales invoice balance due")
		}
	}
	return nil
}

func canApplyWithholding(whtCents int64, isAgent, force bool, role string) bool {
	if whtCents <= 0 || isAgent {
		return true
	}
	return force && role == company.Admin
}

func (s *Service) validateCashOrBankAccount(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID) error {
	acct, err := s.accounting.GetAccountInTx(ctx, tx, companyID, accountID)
	if err != nil || !acct.IsActive || !acct.IsPostable || acct.Type != "asset" {
		return fieldProblem("validation_failed", "Select an active postable asset account in this company", "account_id")
	}
	return nil
}

func parseCentsString(raw string) int64 {
	r, ok := new(big.Rat).SetString(strings.TrimSpace(raw))
	if !ok {
		return 0
	}
	return roundHalfUpCents(r)
}

func receiptFrom(row partnerssql.ReceiptRow, allocRows []partnerssql.AllocationRow) Receipt {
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
	rct := Receipt{
		ID:                row.ID,
		CompanyID:         row.CompanyID,
		CustomerID:        row.CustomerID,
		ReceiptNumber:     row.ReceiptNumber,
		NumberSeq:         row.NumberSeq,
		ReceiptDate:       row.ReceiptDate.Time.Format(time.DateOnly),
		AccountID:         row.AccountID,
		PaymentMethod:     row.PaymentMethod,
		Reference:         row.Reference,
		AmountReceived:    row.AmountReceived,
		WithholdingAmount: row.WithholdingAmount,
		TotalSettled:      row.TotalSettled,
		ForceWithholding:  row.ForceWithholding,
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
		rct.PostedAt = &t
	}
	if row.VoidedAt.Valid {
		t := row.VoidedAt.Time
		rct.VoidedAt = &t
	}
	if allocRows != nil {
		rct.Allocations = make([]Allocation, 0, len(allocRows))
		for _, ar := range allocRows {
			rct.Allocations = append(rct.Allocations, allocationFrom(ar))
		}
	}
	return rct
}

func allocationFrom(row partnerssql.AllocationRow) Allocation {
	a := Allocation{
		ID:           row.ID,
		CompanyID:    row.CompanyID,
		CustomerID:   row.CustomerID,
		InvoiceID:    row.InvoiceID,
		ReceiptID:    row.ReceiptID,
		CreditNoteID: row.CreditNoteID,
		Amount:       row.Amount,
		Status:       row.Status,
		AppliedOn:    row.AppliedOn.Time.Format(time.DateOnly),
		CreatedBy:    row.CreatedBy,
		CreatedAt:    row.CreatedAt.Time,
	}
	if row.ReversedOn.Valid {
		s := row.ReversedOn.Time.Format(time.DateOnly)
		a.ReversedOn = &s
	}
	return a
}

func receiptSnapshot(r Receipt) audit.Snapshot {
	return audit.Snapshot{
		"customer_id":        r.CustomerID,
		"receipt_number":     r.ReceiptNumber,
		"receipt_date":       r.ReceiptDate,
		"account_id":         r.AccountID,
		"payment_method":     r.PaymentMethod,
		"amount_received":    r.AmountReceived,
		"withholding_amount": r.WithholdingAmount,
		"total_settled":      r.TotalSettled,
		"force_withholding":  r.ForceWithholding,
		"status":             r.Status,
		"journal_entry_id":   r.JournalEntryID,
		"void_reason":        r.VoidReason,
		"void_entry_id":      r.VoidEntryID,
	}
}

func allocationSnapshot(a Allocation) audit.Snapshot {
	return audit.Snapshot{
		"customer_id":    a.CustomerID,
		"invoice_id":     a.InvoiceID,
		"receipt_id":     a.ReceiptID,
		"credit_note_id": a.CreditNoteID,
		"amount":         a.Amount,
		"status":         a.Status,
		"applied_on":     a.AppliedOn,
		"reversed_on":    a.ReversedOn,
	}
}

func recordReceiptAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "receipt", EntityID: entityID, Action: action, Before: before, After: after,
	})
}

func recordAllocationAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "allocation", EntityID: entityID, Action: action, Before: before, After: after,
	})
}
