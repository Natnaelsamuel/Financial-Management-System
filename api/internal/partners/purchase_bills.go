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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
)

var (
	errBillNotFound = problem("not_found", "Purchase bill not found")
	errBillNotDraft = problem("conflict", "Only draft purchase bills can be edited, deleted, or posted")
	errBillVersion  = fieldProblem("version_conflict", "Purchase bill has changed. Reload it before saving", "version")
)

type PurchaseBillLine struct {
	ID          uuid.UUID  `json:"id"`
	LineNumber  int32      `json:"line_number"`
	Description string     `json:"description"`
	Quantity    string     `json:"quantity"`
	UnitPrice   string     `json:"unit_price"`
	LineNet     string     `json:"line_net"`
	AccountID   uuid.UUID  `json:"account_id"`
	TaxRateID   *uuid.UUID `json:"tax_rate_id"`
	VATAmount   string     `json:"vat_amount"`
	LineTotal   string     `json:"line_total"`
}

type PurchaseBill struct {
	ID                  uuid.UUID          `json:"id"`
	CompanyID           uuid.UUID          `json:"company_id"`
	VendorID            uuid.UUID          `json:"vendor_id"`
	BillNumber          *string            `json:"bill_number"`
	NumberSeq           *int64             `json:"number_seq"`
	VendorInvoiceNumber string             `json:"vendor_invoice_number"`
	BillDate            string             `json:"bill_date"`
	DueDate             string             `json:"due_date"`
	Status              string             `json:"status"`
	Notes               string             `json:"notes"`
	Subtotal            string             `json:"subtotal"`
	VATTotal            string             `json:"vat_total"`
	Total               string             `json:"total"`
	JournalEntryID      *uuid.UUID         `json:"journal_entry_id"`
	IsOpening           bool               `json:"is_opening"`
	Version             int32              `json:"version"`
	CreatedBy           uuid.UUID          `json:"created_by"`
	CreatedAt           time.Time          `json:"created_at"`
	UpdatedAt           time.Time          `json:"updated_at"`
	PostedBy            *uuid.UUID         `json:"posted_by"`
	PostedAt            *time.Time         `json:"posted_at"`
	VoidedBy            *uuid.UUID         `json:"voided_by"`
	VoidedAt            *time.Time         `json:"voided_at"`
	VoidReason          *string            `json:"void_reason"`
	VoidEntryID         *uuid.UUID         `json:"void_entry_id"`
	AmountAllocated     string             `json:"amount_allocated"`
	BalanceDue          string             `json:"balance_due"`
	PaymentStatus       string             `json:"payment_status"`
	Lines               []PurchaseBillLine `json:"lines,omitempty"`
}

type NewPurchaseBillLine struct {
	Description string     `json:"description"`
	Quantity    string     `json:"quantity"`
	UnitPrice   string     `json:"unit_price"`
	AccountID   uuid.UUID  `json:"account_id"`
	TaxRateID   *uuid.UUID `json:"tax_rate_id"`
}

type NewPurchaseBill struct {
	VendorID            uuid.UUID             `json:"vendor_id"`
	VendorInvoiceNumber string                `json:"vendor_invoice_number"`
	BillDate            string                `json:"bill_date"`
	DueDate             *string               `json:"due_date"`
	Notes               string                `json:"notes"`
	Lines               []NewPurchaseBillLine `json:"lines"`
}

type UpdatePurchaseBillInput struct {
	NewPurchaseBill
	Version int32 `json:"version"`
}

type VoidPurchaseBillInput struct {
	Reason   string  `json:"reason"`
	VoidDate *string `json:"void_date"`
}

type billFilters struct {
	status   string
	vendorID *uuid.UUID
	fromDate pgtype.Date
	toDate   pgtype.Date
	dueFrom  pgtype.Date
	dueTo    pgtype.Date
	overdue  *bool
	search   string
}

func parseBillFilters(query url.Values) (billFilters, error) {
	f := billFilters{status: query.Get("status"), search: strings.TrimSpace(query.Get("q"))}
	switch f.status {
	case "", "draft", "posted", "void":
	default:
		return billFilters{}, fieldProblem("validation_failed", "Status must be draft, posted, or void", "status")
	}
	if vid := query.Get("vendor_id"); vid != "" {
		id, err := uuid.Parse(vid)
		if err != nil || id == uuid.Nil {
			return billFilters{}, fieldProblem("validation_failed", "Provide a valid vendor_id", "vendor_id")
		}
		f.vendorID = &id
	}
	for _, dp := range []struct {
		key string
		dst *pgtype.Date
	}{
		{"from", &f.fromDate},
		{"to", &f.toDate},
		{"due_from", &f.dueFrom},
		{"due_to", &f.dueTo},
	} {
		if raw := query.Get(dp.key); raw != "" {
			d, err := parseDate(raw, dp.key)
			if err != nil {
				return billFilters{}, err
			}
			*dp.dst = pgtype.Date{Time: d, Valid: true}
		}
	}
	switch query.Get("overdue") {
	case "":
	case "true":
		v := true
		f.overdue = &v
	case "false":
		v := false
		f.overdue = &v
	default:
		return billFilters{}, fieldProblem("validation_failed", "overdue must be true or false", "overdue")
	}
	if strings.ContainsRune(f.search, 0) {
		return billFilters{}, fieldProblem("validation_failed", "Search must be valid text", "q")
	}
	return f, nil
}

func (s *Service) ListPurchaseBills(ctx context.Context, identity auth.Identity, filters billFilters, page, size int32) (Page[PurchaseBill], error) {
	result := Page[PurchaseBill]{Items: []PurchaseBill{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := partnerssql.New(tx).ListPurchaseBills(ctx, partnerssql.ListPurchaseBillsParams{
			CompanyID:  identity.CompanyID,
			Status:     filters.status,
			VendorID:   filters.vendorID,
			FromDate:   filters.fromDate,
			ToDate:     filters.toDate,
			DueFrom:    filters.dueFrom,
			DueTo:      filters.dueTo,
			Overdue:    filters.overdue,
			SearchText: filters.search,
			PageSize:   size,
			PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, purchaseBillFrom(row, nil))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetPurchaseBill(ctx context.Context, identity auth.Identity, id uuid.UUID) (PurchaseBill, error) {
	var result PurchaseBill
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		row, err := q.GetPurchaseBill(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errBillNotFound
		}
		if err != nil {
			return err
		}
		lines, err := q.ListPurchaseBillLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = purchaseBillFrom(row, lines)
		return nil
	})
	return result, err
}

func (s *Service) CreatePurchaseBill(ctx context.Context, identity auth.Identity, input NewPurchaseBill) (PurchaseBill, error) {
	var result PurchaseBill
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		prep, err := s.prepareBillDraft(ctx, tx, q, identity.CompanyID, input, false)
		if err != nil {
			return err
		}
		if err := ensureUniqueVendorInvoiceNumber(ctx, q, identity.CompanyID, input.VendorID, prep.vendorInvoiceNumber, nil); err != nil {
			return err
		}
		row, err := q.CreatePurchaseBill(ctx, partnerssql.CreatePurchaseBillParams{
			CompanyID:           identity.CompanyID,
			VendorID:            input.VendorID,
			VendorInvoiceNumber: prep.vendorInvoiceNumber,
			BillDate:            prep.billDate,
			DueDate:             prep.dueDate,
			Notes:               prep.notes,
			Subtotal:            prep.subtotalNum,
			VatTotal:            prep.vatNum,
			Total:               prep.totalNum,
			CreatedBy:           identity.UserID,
		})
		if err != nil {
			return mapPurchaseBillWriteError(err)
		}
		lineRows, err := replacePurchaseBillLines(ctx, q, identity.CompanyID, row.ID, prep.lines)
		if err != nil {
			return err
		}
		result = purchaseBillFrom(row, lineRows)
		return recordBillAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "purchase_bill_created", result.ID, nil, billSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdatePurchaseBill(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdatePurchaseBillInput) (PurchaseBill, error) {
	if input.Version <= 0 {
		return PurchaseBill{}, fieldProblem("validation_failed", "Provide a valid purchase bill version", "version")
	}
	var result PurchaseBill
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockPurchaseBill(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errBillNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errBillNotDraft
		}
		if beforeRow.Version != input.Version {
			return errBillVersion
		}
		beforeLines, err := q.ListPurchaseBillLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := purchaseBillFrom(beforeRow, beforeLines)

		prep, err := s.prepareBillDraft(ctx, tx, q, identity.CompanyID, input.NewPurchaseBill, false)
		if err != nil {
			return err
		}
		if err := ensureUniqueVendorInvoiceNumber(ctx, q, identity.CompanyID, input.VendorID, prep.vendorInvoiceNumber, &id); err != nil {
			return err
		}
		updated, err := q.UpdatePurchaseBillDraft(ctx, partnerssql.UpdatePurchaseBillDraftParams{
			CompanyID:           identity.CompanyID,
			ID:                  id,
			Version:             input.Version,
			VendorID:            input.VendorID,
			VendorInvoiceNumber: prep.vendorInvoiceNumber,
			BillDate:            prep.billDate,
			DueDate:             prep.dueDate,
			Notes:               prep.notes,
			Subtotal:            prep.subtotalNum,
			VatTotal:            prep.vatNum,
			Total:               prep.totalNum,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errBillVersion
		}
		if err != nil {
			return mapPurchaseBillWriteError(err)
		}
		if err := q.DeletePurchaseBillLines(ctx, identity.CompanyID, id); err != nil {
			return err
		}
		lineRows, err := replacePurchaseBillLines(ctx, q, identity.CompanyID, id, prep.lines)
		if err != nil {
			return err
		}
		result = purchaseBillFrom(updated, lineRows)
		return recordBillAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "purchase_bill_updated", id, billSnapshot(before), billSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeletePurchaseBill(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockPurchaseBill(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errBillNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errBillNotDraft
		}
		beforeLines, err := q.ListPurchaseBillLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := purchaseBillFrom(beforeRow, beforeLines)
		deleted, err := q.DeletePurchaseBillDraft(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if deleted != 1 {
			return errBillNotDraft
		}
		return recordBillAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "purchase_bill_deleted", id, billSnapshot(before), nil)
	}, company.Admin, company.Finance)
}

func (s *Service) PostPurchaseBill(ctx context.Context, identity auth.Identity, id uuid.UUID) (PurchaseBill, error) {
	var result PurchaseBill
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if settings.Mode == company.PostingBatch {
			return problem("batch_mode_requires_batch", "This company uses batch posting; add the draft to a batch and post the batch")
		}
		posted, _, err := s.postPurchaseBillInTx(ctx, tx, identity.CompanyID, identity.UserID, role, id, nil)
		if err != nil {
			return err
		}
		result = posted
		return nil
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) postPurchaseBillInTx(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, batchID *uuid.UUID) (PurchaseBill, accounting.JournalEntryDetail, error) {
	q := partnerssql.New(tx)
	snapshotRow, err := q.GetPurchaseBill(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, errBillNotFound
	}
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}

	// Lock order: vendor, then bill, then number sequences.
	vend, err := q.LockVendor(ctx, companyID, snapshotRow.VendorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, errBillNotFound
	}
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}
	bill, err := q.LockPurchaseBill(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, errBillNotFound
	}
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}
	if bill.VendorID != vend.ID {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, problem("conflict", "Bill vendor changed; retry posting")
	}
	if bill.Status != "draft" {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, errBillNotDraft
	}
	if !vend.IsActive {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, problem("conflict", "Inactive vendors cannot receive new posted bills")
	}

	lineRows, err := q.ListPurchaseBillLines(ctx, companyID, id)
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}
	reinput := NewPurchaseBill{
		VendorID:            bill.VendorID,
		VendorInvoiceNumber: bill.VendorInvoiceNumber,
		BillDate:            bill.BillDate.Time.Format(time.DateOnly),
		Notes:               bill.Notes,
		Lines:               make([]NewPurchaseBillLine, 0, len(lineRows)),
	}
	dueStr := bill.DueDate.Time.Format(time.DateOnly)
	reinput.DueDate = &dueStr
	for _, lr := range lineRows {
		reinput.Lines = append(reinput.Lines, NewPurchaseBillLine{
			Description: lr.Description,
			Quantity:    lr.Quantity,
			UnitPrice:   lr.UnitPrice,
			AccountID:   lr.AccountID,
			TaxRateID:   lr.TaxRateID,
		})
	}
	prep, err := s.prepareBillDraft(ctx, tx, q, companyID, reinput, true)
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}
	if err := ensureUniqueVendorInvoiceNumber(ctx, q, companyID, bill.VendorID, prep.vendorInvoiceNumber, &id); err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}
	apMapping, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_payable")
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, fieldProblem("validation_failed", "Configure the accounts payable mapping before posting purchase bills", "accounts_payable")
	}

	seq, err := s.accounting.NextNumber(ctx, tx, companyID, "purchase_bill")
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}
	billNumber := fmt.Sprintf("BILL-%06d", seq)

	journalLines := buildBillJournalLines(apMapping.AccountID, vend.ID, billNumber, prep)
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	je, err := (accounting.Poster{}).Post(audit.WithActor(ctx, actor), tx, accounting.NewEntry{
		CompanyID:  companyID,
		SourceType: "purchase_bill",
		SourceID:   &bill.ID,
		BatchID:    batchID,
		NewJournalDraft: accounting.NewJournalDraft{
			EntryDate:   bill.BillDate.Time.Format(time.DateOnly),
			Description: fmt.Sprintf("Purchase bill %s — %s", billNumber, vend.Name),
			Lines:       journalLines,
		},
	})
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, mapAccountingError(err)
	}

	updated, err := q.MarkPurchaseBillPosted(ctx, partnerssql.MarkPurchaseBillPostedParams{
		CompanyID: companyID, ID: id, BillNumber: billNumber, NumberSeq: seq,
		Subtotal: prep.subtotalNum, VatTotal: prep.vatNum, Total: prep.totalNum,
		JournalEntryID: je.ID, PostedBy: userID,
	})
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, mapPurchaseBillWriteError(err)
	}
	if updated != 1 {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, errBillNotDraft
	}

	afterRow, err := q.GetPurchaseBill(ctx, companyID, id)
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}
	afterLines, err := q.ListPurchaseBillLines(ctx, companyID, id)
	if err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}
	before := purchaseBillFrom(bill, lineRows)
	result := purchaseBillFrom(afterRow, afterLines)
	if err := recordBillAudit(ctx, tx, companyID, userID, role, "purchase_bill_posted", id, billSnapshot(before), billSnapshot(result)); err != nil {
		return PurchaseBill{}, accounting.JournalEntryDetail{}, err
	}
	return result, je, nil
}

func (s *Service) VoidPurchaseBill(ctx context.Context, identity auth.Identity, id uuid.UUID, input VoidPurchaseBillInput) (PurchaseBill, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return PurchaseBill{}, fieldProblem("validation_failed", "Provide a valid void reason", "reason")
	}
	voidDate := time.Now().UTC().Format(time.DateOnly)
	if input.VoidDate != nil {
		voidDate = *input.VoidDate
		if _, err := parseDate(voidDate, "void_date"); err != nil {
			return PurchaseBill{}, err
		}
	}

	var result PurchaseBill
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		snapshotRow, err := q.GetPurchaseBill(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errBillNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockVendor(ctx, identity.CompanyID, snapshotRow.VendorID); err != nil {
			return err
		}
		bill, err := q.LockPurchaseBill(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if bill.Status != "posted" || bill.JournalEntryID == nil {
			if bill.IsOpening {
				return problem("conflict", "Opening balance bills cannot be voided")
			}
			return problem("conflict", "Only posted purchase bills can be voided")
		}
		hasAlloc := false
		if s.billAllocChecker != nil {
			hasAlloc, err = s.billAllocChecker(ctx, tx, identity.CompanyID, id)
		} else {
			hasAlloc, err = q.HasActiveBillAllocations(ctx, identity.CompanyID, id)
		}
		if err != nil {
			return err
		}
		if hasAlloc {
			return problem("conflict", "Voiding is refused while this bill has active allocations")
		}

		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		revEntry, err := (accounting.Poster{}).ReverseDocument(audit.WithActor(ctx, actor), tx, identity.CompanyID, *bill.JournalEntryID, voidDate, reason)
		if err != nil {
			return mapAccountingError(err)
		}

		updated, err := q.MarkPurchaseBillVoid(ctx, partnerssql.MarkPurchaseBillVoidParams{
			CompanyID: identity.CompanyID, ID: id, VoidedBy: identity.UserID, VoidReason: reason, VoidEntryID: revEntry.ID,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return problem("conflict", "Only posted purchase bills can be voided")
		}

		lineRows, err := q.ListPurchaseBillLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterRow, err := q.GetPurchaseBill(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := purchaseBillFrom(bill, lineRows)
		result = purchaseBillFrom(afterRow, lineRows)
		return recordBillAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, "purchase_bill_voided", id, billSnapshot(before), billSnapshot(result))
	})
	return result, err
}

type preparedBill struct {
	vendorInvoiceNumber string
	billDate            pgtype.Date
	dueDate             pgtype.Date
	notes               string
	subtotalNum         pgtype.Numeric
	vatNum              pgtype.Numeric
	totalNum            pgtype.Numeric
	totalCents          int64
	lines               []preparedLine
}

func (s *Service) prepareBillDraft(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, input NewPurchaseBill, forPosting bool) (preparedBill, error) {
	if input.VendorID == uuid.Nil {
		return preparedBill{}, fieldProblem("validation_failed", "Provide a valid vendor_id", "vendor_id")
	}
	vend, err := q.GetVendor(ctx, partnerssql.GetVendorParams{CompanyID: companyID, ID: input.VendorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return preparedBill{}, fieldProblem("validation_failed", "Select a vendor in this company", "vendor_id")
	}
	if err != nil {
		return preparedBill{}, err
	}
	if forPosting && !vend.IsActive {
		return preparedBill{}, problem("conflict", "Inactive vendors cannot receive new posted bills")
	}

	vin := strings.TrimSpace(input.VendorInvoiceNumber)
	if vin == "" || utf8.RuneCountInString(vin) > 100 || strings.ContainsRune(vin, 0) {
		return preparedBill{}, fieldProblem("validation_failed", "Provide a vendor invoice number of up to 100 characters", "vendor_invoice_number")
	}

	billDate, err := parseDate(input.BillDate, "bill_date")
	if err != nil {
		return preparedBill{}, err
	}
	dueDate := billDate.AddDate(0, 0, int(vend.PaymentTermsDays))
	if input.DueDate != nil && *input.DueDate != "" {
		dueDate, err = parseDate(*input.DueDate, "due_date")
		if err != nil {
			return preparedBill{}, err
		}
	}
	if dueDate.Before(billDate) {
		return preparedBill{}, fieldProblem("validation_failed", "Due date cannot be earlier than bill date", "due_date")
	}

	notes := strings.TrimSpace(input.Notes)
	if utf8.RuneCountInString(notes) > 2000 || strings.ContainsRune(notes, 0) {
		return preparedBill{}, fieldProblem("validation_failed", "Notes must be up to 2000 characters", "notes")
	}
	if len(input.Lines) == 0 || len(input.Lines) > 200 {
		return preparedBill{}, fieldProblem("validation_failed", "Provide between 1 and 200 bill lines", "lines")
	}

	// Check if an accounts_receivable control account is mapped so we can reject it on asset lines.
	var arControlID *uuid.UUID
	if arMap, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable"); err == nil {
		arControlID = &arMap.AccountID
	}

	var subtotalCents, vatTotalCents int64
	lines := make([]preparedLine, 0, len(input.Lines))
	for i, line := range input.Lines {
		fieldPrefix := fmt.Sprintf("lines[%d]", i)
		desc := strings.TrimSpace(line.Description)
		if utf8.RuneCountInString(desc) > 500 || strings.ContainsRune(desc, 0) {
			return preparedBill{}, fieldProblem("validation_failed", "Line description must be up to 500 characters", fieldPrefix+".description")
		}
		qtyRat, qtyNum, err := parsePositiveDecimal(line.Quantity, fieldPrefix+".quantity", false)
		if err != nil {
			return preparedBill{}, err
		}
		priceRat, priceNum, err := parsePositiveDecimal(line.UnitPrice, fieldPrefix+".unit_price", true)
		if err != nil {
			return preparedBill{}, err
		}
		if line.AccountID == uuid.Nil {
			return preparedBill{}, fieldProblem("validation_failed", "Provide a valid expense or asset account ID", fieldPrefix+".account_id")
		}
		acct, err := s.accounting.GetAccountInTx(ctx, tx, companyID, line.AccountID)
		if err != nil || !acct.IsActive || !acct.IsPostable || (acct.Type != "expense" && acct.Type != "asset") {
			return preparedBill{}, fieldProblem("validation_failed", "Select an active postable expense or asset account in this company", fieldPrefix+".account_id")
		}
		if arControlID != nil && acct.ID == *arControlID {
			return preparedBill{}, fieldProblem("validation_failed", "Control accounts cannot be used on purchase bill lines", fieldPrefix+".account_id")
		}

		netRat := new(big.Rat).Mul(qtyRat, priceRat)
		netCents := roundHalfUpCents(netRat)

		var vatCents int64
		var vatAcctID *uuid.UUID
		if line.TaxRateID != nil {
			tr, err := s.accounting.GetTaxRateInTx(ctx, tx, companyID, *line.TaxRateID)
			if err != nil || !tr.IsActive || tr.Kind != "vat" || (tr.AppliesTo != "purchases" && tr.AppliesTo != "both") {
				return preparedBill{}, fieldProblem("validation_failed", "Select an active purchase VAT rate", fieldPrefix+".tax_rate_id")
			}
			rateRat, ok := new(big.Rat).SetString(tr.Rate)
			if !ok {
				return preparedBill{}, fieldProblem("validation_failed", "Invalid tax rate value", fieldPrefix+".tax_rate_id")
			}
			if rateRat.Sign() > 0 {
				if forPosting && tr.InputAccountID == nil {
					return preparedBill{}, fieldProblem("validation_failed", "Tax rate must have an input VAT account configured", fieldPrefix+".tax_rate_id")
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
		return preparedBill{}, fieldProblem("validation_failed", "Bill total must be greater than zero", "total")
	}

	return preparedBill{
		vendorInvoiceNumber: vin,
		billDate:            pgtype.Date{Time: billDate, Valid: true},
		dueDate:             pgtype.Date{Time: dueDate, Valid: true},
		notes:               notes,
		subtotalNum:         centsToNumeric(subtotalCents),
		vatNum:              centsToNumeric(vatTotalCents),
		totalNum:            centsToNumeric(totalCents),
		totalCents:          totalCents,
		lines:               lines,
	}, nil
}

func buildBillJournalLines(apAccountID, vendorID uuid.UUID, billNumber string, prep preparedBill) []accounting.NewJournalLine {
	zeroStr := "0.00"
	lines := make([]accounting.NewJournalLine, 0, len(prep.lines)+2)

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
		lines = append(lines, accounting.NewJournalLine{AccountID: acctID, Debit: &amt, Credit: &zeroStr, Memo: billNumber})
	}
	for _, acctID := range vatOrder {
		amt := formatCents(vatSums[acctID])
		lines = append(lines, accounting.NewJournalLine{AccountID: acctID, Debit: &amt, Credit: &zeroStr, Memo: billNumber})
	}

	totalStr := formatCents(prep.totalCents)
	lines = append(lines, accounting.NewJournalLine{AccountID: apAccountID, Debit: &zeroStr, Credit: &totalStr, Memo: billNumber, PartnerID: &vendorID})
	return lines
}

func replacePurchaseBillLines(ctx context.Context, q *partnerssql.Queries, companyID, billID uuid.UUID, lines []preparedLine) ([]partnerssql.PurchaseBillLineRow, error) {
	rows := make([]partnerssql.PurchaseBillLineRow, 0, len(lines))
	for _, line := range lines {
		row, err := q.InsertPurchaseBillLine(ctx, partnerssql.InsertPurchaseBillLineParams{
			CompanyID:   companyID,
			BillID:      billID,
			LineNumber:  line.lineNumber,
			Description: line.description,
			Quantity:    line.qtyNum,
			UnitPrice:   line.priceNum,
			LineNet:     line.netNum,
			AccountID:   line.accountID,
			TaxRateID:   line.taxRateID,
			VatAmount:   line.vatNum,
			LineTotal:   line.totalNum,
		})
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func ensureUniqueVendorInvoiceNumber(ctx context.Context, q *partnerssql.Queries, companyID, vendorID uuid.UUID, vin string, excludeID *uuid.UUID) error {
	dup, err := q.HasDuplicateVendorInvoiceNumber(ctx, partnerssql.HasDuplicateVendorInvoiceNumberParams{
		CompanyID: companyID, VendorID: vendorID, VendorInvoiceNumber: vin, ExcludeID: excludeID,
	})
	if err != nil {
		return err
	}
	if dup {
		return fieldProblem("duplicate_vendor_invoice", "A non-void bill for this vendor already uses this vendor invoice number", "vendor_invoice_number")
	}
	return nil
}

func mapPurchaseBillWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "purchase_bills_vendor_invoice_key" {
		return fieldProblem("duplicate_vendor_invoice", "A non-void bill for this vendor already uses this vendor invoice number", "vendor_invoice_number")
	}
	return err
}

func purchaseBillFrom(row partnerssql.PurchaseBillRow, lineRows []partnerssql.PurchaseBillLineRow) PurchaseBill {
	allocated := row.AmountAllocated
	if allocated == "" {
		allocated = "0.00"
	}
	balanceDue := subtractDecimals(row.Total, allocated)
	paymentStatus := derivePaymentStatus(row.Status, row.DueDate.Time, allocated, balanceDue)
	out := PurchaseBill{
		ID:                  row.ID,
		CompanyID:           row.CompanyID,
		VendorID:            row.VendorID,
		BillNumber:          row.BillNumber,
		NumberSeq:           row.NumberSeq,
		VendorInvoiceNumber: row.VendorInvoiceNumber,
		BillDate:            row.BillDate.Time.Format(time.DateOnly),
		DueDate:             row.DueDate.Time.Format(time.DateOnly),
		Status:              row.Status,
		Notes:               row.Notes,
		Subtotal:            row.Subtotal,
		VATTotal:            row.VatTotal,
		Total:               row.Total,
		JournalEntryID:      row.JournalEntryID,
		IsOpening:           row.IsOpening,
		Version:             row.Version,
		CreatedBy:           row.CreatedBy,
		CreatedAt:           row.CreatedAt.Time,
		UpdatedAt:           row.UpdatedAt.Time,
		PostedBy:            row.PostedBy,
		VoidedBy:            row.VoidedBy,
		VoidReason:          row.VoidReason,
		VoidEntryID:         row.VoidEntryID,
		AmountAllocated:     allocated,
		BalanceDue:          balanceDue,
		PaymentStatus:       paymentStatus,
	}
	if row.PostedAt.Valid {
		t := row.PostedAt.Time
		out.PostedAt = &t
	}
	if row.VoidedAt.Valid {
		t := row.VoidedAt.Time
		out.VoidedAt = &t
	}
	if lineRows != nil {
		out.Lines = make([]PurchaseBillLine, 0, len(lineRows))
		for _, lr := range lineRows {
			out.Lines = append(out.Lines, PurchaseBillLine{
				ID:          lr.ID,
				LineNumber:  lr.LineNumber,
				Description: lr.Description,
				Quantity:    lr.Quantity,
				UnitPrice:   lr.UnitPrice,
				LineNet:     lr.LineNet,
				AccountID:   lr.AccountID,
				TaxRateID:   lr.TaxRateID,
				VATAmount:   lr.VatAmount,
				LineTotal:   lr.LineTotal,
			})
		}
	}
	return out
}

func billSnapshot(b PurchaseBill) audit.Snapshot {
	return audit.Snapshot{
		"vendor_id":             b.VendorID,
		"bill_number":           b.BillNumber,
		"vendor_invoice_number": b.VendorInvoiceNumber,
		"bill_date":             b.BillDate,
		"due_date":              b.DueDate,
		"status":                b.Status,
		"subtotal":              b.Subtotal,
		"vat_total":             b.VATTotal,
		"total":                 b.Total,
		"journal_entry_id":      b.JournalEntryID,
		"void_reason":           b.VoidReason,
		"void_entry_id":         b.VoidEntryID,
	}
}

func recordBillAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "purchase_bill", EntityID: entityID, Action: action, Before: before, After: after,
	})
}
