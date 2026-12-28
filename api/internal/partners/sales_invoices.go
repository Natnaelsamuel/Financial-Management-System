package partners

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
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
	errInvoiceNotFound = problem("not_found", "Sales invoice not found")
	errInvoiceNotDraft = problem("conflict", "Only draft sales invoices can be edited, deleted, or posted")
	errInvoiceVersion  = fieldProblem("version_conflict", "Sales invoice has changed. Reload it before saving", "version")
	qtyPricePattern    = regexp.MustCompile(`^[0-9]{1,14}(\.[0-9]{1,4})?$`)
)

type SalesInvoiceLine struct {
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

type SalesInvoice struct {
	ID              uuid.UUID          `json:"id"`
	CompanyID       uuid.UUID          `json:"company_id"`
	CustomerID      uuid.UUID          `json:"customer_id"`
	InvoiceNumber   *string            `json:"invoice_number"`
	NumberSeq       *int64             `json:"number_seq"`
	InvoiceDate     string             `json:"invoice_date"`
	DueDate         string             `json:"due_date"`
	Status          string             `json:"status"`
	Reference       string             `json:"reference"`
	Notes           string             `json:"notes"`
	Subtotal        string             `json:"subtotal"`
	VATTotal        string             `json:"vat_total"`
	Total           string             `json:"total"`
	JournalEntryID  *uuid.UUID         `json:"journal_entry_id"`
	IsOpening       bool               `json:"is_opening"`
	ExternalNumber  *string            `json:"external_number"`
	Version         int32              `json:"version"`
	CreatedBy       uuid.UUID          `json:"created_by"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	PostedBy        *uuid.UUID         `json:"posted_by"`
	PostedAt        *time.Time         `json:"posted_at"`
	VoidedBy        *uuid.UUID         `json:"voided_by"`
	VoidedAt        *time.Time         `json:"voided_at"`
	VoidReason      *string            `json:"void_reason"`
	VoidEntryID     *uuid.UUID         `json:"void_entry_id"`
	AmountAllocated string             `json:"amount_allocated"`
	BalanceDue      string             `json:"balance_due"`
	PaymentStatus   string             `json:"payment_status"`
	Warnings        []string           `json:"warnings"`
	Lines           []SalesInvoiceLine `json:"lines,omitempty"`
}

type NewSalesInvoiceLine struct {
	Description string     `json:"description"`
	Quantity    string     `json:"quantity"`
	UnitPrice   string     `json:"unit_price"`
	AccountID   uuid.UUID  `json:"account_id"`
	TaxRateID   *uuid.UUID `json:"tax_rate_id"`
}

type NewSalesInvoice struct {
	CustomerID  uuid.UUID             `json:"customer_id"`
	InvoiceDate string                `json:"invoice_date"`
	DueDate     *string               `json:"due_date"`
	Reference   string                `json:"reference"`
	Notes       string                `json:"notes"`
	Lines       []NewSalesInvoiceLine `json:"lines"`
}

type UpdateSalesInvoiceInput struct {
	NewSalesInvoice
	Version int32 `json:"version"`
}

type VoidSalesInvoiceInput struct {
	Reason   string  `json:"reason"`
	VoidDate *string `json:"void_date"`
}

type invoiceFilters struct {
	status     string
	customerID *uuid.UUID
	fromDate   pgtype.Date
	toDate     pgtype.Date
	overdue    *bool
	search     string
}

func parseInvoiceFilters(query url.Values) (invoiceFilters, error) {
	f := invoiceFilters{status: query.Get("status"), search: strings.TrimSpace(query.Get("q"))}
	switch f.status {
	case "", "draft", "posted", "void":
	default:
		return invoiceFilters{}, fieldProblem("validation_failed", "Status must be draft, posted, or void", "status")
	}
	if cid := query.Get("customer_id"); cid != "" {
		id, err := uuid.Parse(cid)
		if err != nil || id == uuid.Nil {
			return invoiceFilters{}, fieldProblem("validation_failed", "Provide a valid customer_id", "customer_id")
		}
		f.customerID = &id
	}
	if from := query.Get("from"); from != "" {
		d, err := parseDate(from, "from")
		if err != nil {
			return invoiceFilters{}, err
		}
		f.fromDate = pgtype.Date{Time: d, Valid: true}
	}
	if to := query.Get("to"); to != "" {
		d, err := parseDate(to, "to")
		if err != nil {
			return invoiceFilters{}, err
		}
		f.toDate = pgtype.Date{Time: d, Valid: true}
	}
	if f.fromDate.Valid && f.toDate.Valid && f.fromDate.Time.After(f.toDate.Time) {
		return invoiceFilters{}, fieldProblem("validation_failed", "from date cannot be after to date", "from")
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
		return invoiceFilters{}, fieldProblem("validation_failed", "overdue must be true or false", "overdue")
	}
	if strings.ContainsRune(f.search, 0) {
		return invoiceFilters{}, fieldProblem("validation_failed", "Search must be valid text", "q")
	}
	return f, nil
}

func (s *Service) ListSalesInvoices(ctx context.Context, identity auth.Identity, filters invoiceFilters, page, size int32) (Page[SalesInvoice], error) {
	result := Page[SalesInvoice]{Items: []SalesInvoice{}, Page: page, PageSize: size}
	today := time.Now().UTC()
	todayDate := pgtype.Date{Time: time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		rows, err := partnerssql.New(tx).ListSalesInvoices(ctx, partnerssql.ListSalesInvoicesParams{
			CompanyID: identity.CompanyID, Status: filters.status, CustomerID: filters.customerID,
			FromDate: filters.fromDate, ToDate: filters.toDate, Overdue: filters.overdue, Today: todayDate,
			SearchText: filters.search, PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, salesInvoiceFrom(row, nil, nil))
		}
		return nil
	})
	return result, err
}

func (s *Service) GetSalesInvoice(ctx context.Context, identity auth.Identity, id uuid.UUID) (SalesInvoice, error) {
	var result SalesInvoice
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		row, err := q.GetSalesInvoice(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvoiceNotFound
		}
		if err != nil {
			return err
		}
		lines, err := q.ListSalesInvoiceLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		var warnings []string
		if row.Status == "posted" {
			cust, err := q.GetCustomer(ctx, partnerssql.GetCustomerParams{CompanyID: identity.CompanyID, ID: row.CustomerID})
			if err != nil {
				return err
			}
			warnings, err = creditLimitWarnings(ctx, q, identity.CompanyID, row.CustomerID, cust.CreditLimit)
			if err != nil {
				return err
			}
		}
		result = salesInvoiceFrom(row, lines, warnings)
		return nil
	})
	return result, err
}

func (s *Service) CreateSalesInvoice(ctx context.Context, identity auth.Identity, input NewSalesInvoice) (SalesInvoice, error) {
	var result SalesInvoice
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		prep, err := s.prepareInvoiceDraft(ctx, tx, q, identity.CompanyID, input, false)
		if err != nil {
			return err
		}
		row, err := q.CreateSalesInvoiceDraft(ctx, partnerssql.CreateSalesInvoiceDraftParams{
			CompanyID: identity.CompanyID, CustomerID: input.CustomerID,
			InvoiceDate: prep.invoiceDate, DueDate: prep.dueDate,
			Reference: prep.reference, Notes: prep.notes,
			Subtotal: prep.subtotalNum, VATTotal: prep.vatNum, Total: prep.totalNum,
			CreatedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		for _, line := range prep.lines {
			if err := q.CreateSalesInvoiceLine(ctx, partnerssql.CreateSalesInvoiceLineParams{
				CompanyID: identity.CompanyID, InvoiceID: row.ID, LineNumber: line.lineNumber,
				Description: line.description, Quantity: line.qtyNum, UnitPrice: line.priceNum,
				LineNet: line.netNum, AccountID: line.accountID, TaxRateID: line.taxRateID,
				VATAmount: line.vatNum, LineTotal: line.totalNum,
			}); err != nil {
				return err
			}
		}
		lineRows, err := q.ListSalesInvoiceLines(ctx, identity.CompanyID, row.ID)
		if err != nil {
			return err
		}
		result = salesInvoiceFrom(row, lineRows, nil)
		return recordInvoiceAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "sales_invoice_created", result.ID, nil, invoiceSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) UpdateSalesInvoice(ctx context.Context, identity auth.Identity, id uuid.UUID, input UpdateSalesInvoiceInput) (SalesInvoice, error) {
	if input.Version < 1 {
		return SalesInvoice{}, fieldProblem("validation_failed", "Provide the current invoice version", "version")
	}
	var result SalesInvoice
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		beforeRow, err := q.LockSalesInvoice(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvoiceNotFound
		}
		if err != nil {
			return err
		}
		if beforeRow.Status != "draft" {
			return errInvoiceNotDraft
		}
		if beforeRow.Version != input.Version {
			return errInvoiceVersion
		}
		beforeLines, err := q.ListSalesInvoiceLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := salesInvoiceFrom(beforeRow, beforeLines, nil)

		prep, err := s.prepareInvoiceDraft(ctx, tx, q, identity.CompanyID, input.NewSalesInvoice, false)
		if err != nil {
			return err
		}
		updated, err := q.UpdateSalesInvoiceDraft(ctx, partnerssql.UpdateSalesInvoiceDraftParams{
			CompanyID: identity.CompanyID, ID: id, CustomerID: input.CustomerID,
			InvoiceDate: prep.invoiceDate, DueDate: prep.dueDate,
			Reference: prep.reference, Notes: prep.notes,
			Subtotal: prep.subtotalNum, VATTotal: prep.vatNum, Total: prep.totalNum,
			Version: input.Version,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return errInvoiceVersion
		}
		if err := q.DeleteSalesInvoiceLines(ctx, identity.CompanyID, id); err != nil {
			return err
		}
		for _, line := range prep.lines {
			if err := q.CreateSalesInvoiceLine(ctx, partnerssql.CreateSalesInvoiceLineParams{
				CompanyID: identity.CompanyID, InvoiceID: id, LineNumber: line.lineNumber,
				Description: line.description, Quantity: line.qtyNum, UnitPrice: line.priceNum,
				LineNet: line.netNum, AccountID: line.accountID, TaxRateID: line.taxRateID,
				VATAmount: line.vatNum, LineTotal: line.totalNum,
			}); err != nil {
				return err
			}
		}
		afterRow, err := q.GetSalesInvoice(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterLines, err := q.ListSalesInvoiceLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		result = salesInvoiceFrom(afterRow, afterLines, nil)
		return recordInvoiceAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "sales_invoice_updated", id, invoiceSnapshot(before), invoiceSnapshot(result))
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeleteSalesInvoice(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		q := partnerssql.New(tx)
		row, err := q.LockSalesInvoice(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvoiceNotFound
		}
		if err != nil {
			return err
		}
		if row.Status != "draft" {
			return errInvoiceNotDraft
		}
		lines, err := q.ListSalesInvoiceLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := salesInvoiceFrom(row, lines, nil)
		deleted, err := q.DeleteSalesInvoiceDraft(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if deleted != 1 {
			return errInvoiceNotDraft
		}
		return recordInvoiceAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "sales_invoice_deleted", id, invoiceSnapshot(before), nil)
	}, company.Admin, company.Finance)
}

func (s *Service) PostSalesInvoice(ctx context.Context, identity auth.Identity, id uuid.UUID) (SalesInvoice, error) {
	var result SalesInvoice
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		settings, err := company.GetPostingSettings(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		if settings.Mode == company.PostingBatch {
			return problem("batch_mode_requires_batch", "This company uses batch posting; add the draft to a batch and post the batch")
		}
		doc, _, err := s.postSalesInvoiceInTx(ctx, tx, identity.CompanyID, identity.UserID, role, id, nil)
		result = doc
		return err
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) postSalesInvoiceInTx(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, id uuid.UUID, batchID *uuid.UUID) (SalesInvoice, accounting.JournalEntryDetail, error) {
	q := partnerssql.New(tx)
	snapshotRow, err := q.GetSalesInvoice(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, errInvoiceNotFound
	}
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	// Lock order: customer, then invoice, then number sequences.
	cust, err := q.LockCustomer(ctx, companyID, snapshotRow.CustomerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, errInvoiceNotFound
	}
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	inv, err := q.LockSalesInvoice(ctx, companyID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, errInvoiceNotFound
	}
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	if inv.CustomerID != cust.ID {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, problem("conflict", "Invoice customer changed; retry posting")
	}
	if inv.Status != "draft" {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, errInvoiceNotDraft
	}
	if !cust.IsActive {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, problem("conflict", "Inactive customers cannot receive new posted invoices")
	}

	lineRows, err := q.ListSalesInvoiceLines(ctx, companyID, id)
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	reinput := NewSalesInvoice{
		CustomerID:  inv.CustomerID,
		InvoiceDate: inv.InvoiceDate.Time.Format(time.DateOnly),
		Reference:   inv.Reference,
		Notes:       inv.Notes,
		Lines:       make([]NewSalesInvoiceLine, 0, len(lineRows)),
	}
	dueStr := inv.DueDate.Time.Format(time.DateOnly)
	reinput.DueDate = &dueStr
	for _, lr := range lineRows {
		reinput.Lines = append(reinput.Lines, NewSalesInvoiceLine{
			Description: lr.Description,
			Quantity:    lr.Quantity,
			UnitPrice:   lr.UnitPrice,
			AccountID:   lr.AccountID,
			TaxRateID:   lr.TaxRateID,
		})
	}
	prep, err := s.prepareInvoiceDraft(ctx, tx, q, companyID, reinput, true)
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	arMapping, err := s.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable")
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, fieldProblem("validation_failed", "Configure the accounts receivable mapping before posting sales invoices", "accounts_receivable")
	}

	seq, err := s.accounting.NextNumber(ctx, tx, companyID, "sales_invoice")
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	invNumber := fmt.Sprintf("INV-%06d", seq)

	journalLines := buildInvoiceJournalLines(arMapping.AccountID, cust.ID, invNumber, prep)
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	je, err := (accounting.Poster{}).Post(audit.WithActor(ctx, actor), tx, accounting.NewEntry{
		CompanyID:  companyID,
		SourceType: "sales_invoice",
		SourceID:   &inv.ID,
		BatchID:    batchID,
		NewJournalDraft: accounting.NewJournalDraft{
			EntryDate:   inv.InvoiceDate.Time.Format(time.DateOnly),
			Description: fmt.Sprintf("Sales invoice %s — %s", invNumber, cust.Name),
			Lines:       journalLines,
		},
	})
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, mapAccountingError(err)
	}

	updated, err := q.MarkSalesInvoicePosted(ctx, partnerssql.MarkSalesInvoicePostedParams{
		CompanyID: companyID, ID: id, InvoiceNumber: invNumber, NumberSeq: seq,
		Subtotal: prep.subtotalNum, VATTotal: prep.vatNum, Total: prep.totalNum,
		JournalEntryID: je.ID, PostedBy: userID,
	})
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	if updated != 1 {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, errInvoiceNotDraft
	}

	warnings, err := creditLimitWarnings(ctx, q, companyID, cust.ID, cust.CreditLimit)
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}

	afterRow, err := q.GetSalesInvoice(ctx, companyID, id)
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	afterLines, err := q.ListSalesInvoiceLines(ctx, companyID, id)
	if err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	before := salesInvoiceFrom(inv, lineRows, nil)
	result := salesInvoiceFrom(afterRow, afterLines, warnings)
	if err := recordInvoiceAudit(ctx, tx, companyID, userID, role, "sales_invoice_posted", id, invoiceSnapshot(before), invoiceSnapshot(result)); err != nil {
		return SalesInvoice{}, accounting.JournalEntryDetail{}, err
	}
	return result, je, nil
}

func (s *Service) VoidSalesInvoice(ctx context.Context, identity auth.Identity, id uuid.UUID, input VoidSalesInvoiceInput) (SalesInvoice, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return SalesInvoice{}, fieldProblem("validation_failed", "Provide a valid void reason", "reason")
	}
	voidDate := time.Now().UTC().Format(time.DateOnly)
	if input.VoidDate != nil {
		voidDate = *input.VoidDate
		if _, err := parseDate(voidDate, "void_date"); err != nil {
			return SalesInvoice{}, err
		}
	}

	var result SalesInvoice
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		snapshotRow, err := q.GetSalesInvoice(ctx, identity.CompanyID, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvoiceNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockCustomer(ctx, identity.CompanyID, snapshotRow.CustomerID); err != nil {
			return err
		}
		inv, err := q.LockSalesInvoice(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		if inv.Status != "posted" || inv.JournalEntryID == nil {
			if inv.IsOpening {
				return problem("conflict", "Opening balance invoices cannot be voided")
			}
			return problem("conflict", "Only posted sales invoices can be voided")
		}
		hasAlloc := false
		if s.allocChecker != nil {
			hasAlloc, err = s.allocChecker(ctx, tx, identity.CompanyID, id)
		} else {
			hasAlloc, err = q.HasActiveInvoiceAllocations(ctx, identity.CompanyID, id)
		}
		if err != nil {
			return err
		}
		if hasAlloc {
			return problem("conflict", "Voiding is refused while this invoice has active allocations")
		}

		actor := audit.ActorFrom(ctx)
		actor.UserID, actor.Role = identity.UserID, company.Admin
		revEntry, err := (accounting.Poster{}).ReverseDocument(audit.WithActor(ctx, actor), tx, identity.CompanyID, *inv.JournalEntryID, voidDate, reason)
		if err != nil {
			return mapAccountingError(err)
		}

		updated, err := q.MarkSalesInvoiceVoid(ctx, partnerssql.MarkSalesInvoiceVoidParams{
			CompanyID: identity.CompanyID, ID: id, VoidedBy: identity.UserID, VoidReason: reason, VoidEntryID: revEntry.ID,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return problem("conflict", "Only posted sales invoices can be voided")
		}

		lineRows, err := q.ListSalesInvoiceLines(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		afterRow, err := q.GetSalesInvoice(ctx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		before := salesInvoiceFrom(inv, lineRows, nil)
		result = salesInvoiceFrom(afterRow, lineRows, nil)
		return recordInvoiceAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, "sales_invoice_voided", id, invoiceSnapshot(before), invoiceSnapshot(result))
	})
	return result, err
}

type preparedLine struct {
	lineNumber   int32
	description  string
	qtyNum       pgtype.Numeric
	priceNum     pgtype.Numeric
	netNum       pgtype.Numeric
	vatNum       pgtype.Numeric
	totalNum     pgtype.Numeric
	netCents     int64
	vatCents     int64
	accountID    uuid.UUID
	taxRateID    *uuid.UUID
	vatAccountID *uuid.UUID
}

type preparedInvoice struct {
	invoiceDate pgtype.Date
	dueDate     pgtype.Date
	reference   string
	notes       string
	subtotalNum pgtype.Numeric
	vatNum      pgtype.Numeric
	totalNum    pgtype.Numeric
	totalCents  int64
	lines       []preparedLine
}

func (s *Service) prepareInvoiceDraft(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, input NewSalesInvoice, forPosting bool) (preparedInvoice, error) {
	if input.CustomerID == uuid.Nil {
		return preparedInvoice{}, fieldProblem("validation_failed", "Provide a valid customer_id", "customer_id")
	}
	cust, err := getCustomerRow(ctx, q, companyID, input.CustomerID)
	if err != nil {
		if errors.Is(err, errCustomerNotFound) {
			return preparedInvoice{}, fieldProblem("validation_failed", "Select a customer in this company", "customer_id")
		}
		return preparedInvoice{}, err
	}
	if forPosting && !cust.IsActive {
		return preparedInvoice{}, problem("conflict", "Inactive customers cannot receive new posted invoices")
	}
	invDate, err := parseDate(input.InvoiceDate, "invoice_date")
	if err != nil {
		return preparedInvoice{}, err
	}
	dueDate := invDate.AddDate(0, 0, int(cust.PaymentTermsDays))
	if input.DueDate != nil && *input.DueDate != "" {
		dueDate, err = parseDate(*input.DueDate, "due_date")
		if err != nil {
			return preparedInvoice{}, err
		}
	}
	if dueDate.Before(invDate) {
		return preparedInvoice{}, fieldProblem("validation_failed", "Due date cannot be earlier than invoice date", "due_date")
	}

	ref := strings.TrimSpace(input.Reference)
	notes := strings.TrimSpace(input.Notes)
	if utf8.RuneCountInString(ref) > 100 || strings.ContainsRune(ref, 0) {
		return preparedInvoice{}, fieldProblem("validation_failed", "Reference must be up to 100 characters", "reference")
	}
	if utf8.RuneCountInString(notes) > 2000 || strings.ContainsRune(notes, 0) {
		return preparedInvoice{}, fieldProblem("validation_failed", "Notes must be up to 2000 characters", "notes")
	}
	if len(input.Lines) == 0 || len(input.Lines) > 200 {
		return preparedInvoice{}, fieldProblem("validation_failed", "Provide between 1 and 200 invoice lines", "lines")
	}

	var subtotalCents, vatTotalCents int64
	lines := make([]preparedLine, 0, len(input.Lines))
	for i, line := range input.Lines {
		fieldPrefix := fmt.Sprintf("lines[%d]", i)
		desc := strings.TrimSpace(line.Description)
		if utf8.RuneCountInString(desc) > 500 || strings.ContainsRune(desc, 0) {
			return preparedInvoice{}, fieldProblem("validation_failed", "Line description must be up to 500 characters", fieldPrefix+".description")
		}
		qtyRat, qtyNum, err := parsePositiveDecimal(line.Quantity, fieldPrefix+".quantity", false)
		if err != nil {
			return preparedInvoice{}, err
		}
		priceRat, priceNum, err := parsePositiveDecimal(line.UnitPrice, fieldPrefix+".unit_price", true)
		if err != nil {
			return preparedInvoice{}, err
		}
		if line.AccountID == uuid.Nil {
			return preparedInvoice{}, fieldProblem("validation_failed", "Provide a valid revenue account ID", fieldPrefix+".account_id")
		}
		acct, err := s.accounting.GetAccountInTx(ctx, tx, companyID, line.AccountID)
		if err != nil || !acct.IsActive || !acct.IsPostable || acct.Type != "revenue" {
			return preparedInvoice{}, fieldProblem("validation_failed", "Select an active postable revenue account in this company", fieldPrefix+".account_id")
		}

		netRat := new(big.Rat).Mul(qtyRat, priceRat)
		netCents := roundHalfUpCents(netRat)

		var vatCents int64
		var vatAcctID *uuid.UUID
		if line.TaxRateID != nil {
			tr, err := s.accounting.GetTaxRateInTx(ctx, tx, companyID, *line.TaxRateID)
			if err != nil || !tr.IsActive || tr.Kind != "vat" || (tr.AppliesTo != "sales" && tr.AppliesTo != "both") {
				return preparedInvoice{}, fieldProblem("validation_failed", "Select an active sales VAT rate", fieldPrefix+".tax_rate_id")
			}
			rateRat, ok := new(big.Rat).SetString(tr.Rate)
			if !ok {
				return preparedInvoice{}, fieldProblem("validation_failed", "Invalid tax rate value", fieldPrefix+".tax_rate_id")
			}
			if rateRat.Sign() > 0 {
				if tr.AccountID == nil {
					return preparedInvoice{}, fieldProblem("validation_failed", "Tax rate must have an output VAT account configured", fieldPrefix+".tax_rate_id")
				}
				vatAcctID = tr.AccountID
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
		return preparedInvoice{}, fieldProblem("validation_failed", "Invoice total must be greater than zero", "total")
	}

	return preparedInvoice{
		invoiceDate: pgtype.Date{Time: invDate, Valid: true},
		dueDate:     pgtype.Date{Time: dueDate, Valid: true},
		reference:   ref,
		notes:       notes,
		subtotalNum: centsToNumeric(subtotalCents),
		vatNum:      centsToNumeric(vatTotalCents),
		totalNum:    centsToNumeric(totalCents),
		totalCents:  totalCents,
		lines:       lines,
	}, nil
}

func buildInvoiceJournalLines(arAccountID, customerID uuid.UUID, invNumber string, prep preparedInvoice) []accounting.NewJournalLine {
	totalStr := formatCents(prep.totalCents)
	zeroStr := "0.00"
	lines := []accounting.NewJournalLine{
		{AccountID: arAccountID, Debit: &totalStr, Credit: &zeroStr, Memo: invNumber, PartnerID: &customerID},
	}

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

	for _, acctID := range revOrder {
		amt := formatCents(revSums[acctID])
		lines = append(lines, accounting.NewJournalLine{AccountID: acctID, Debit: &zeroStr, Credit: &amt, Memo: invNumber})
	}
	for _, acctID := range vatOrder {
		amt := formatCents(vatSums[acctID])
		lines = append(lines, accounting.NewJournalLine{AccountID: acctID, Debit: &zeroStr, Credit: &amt, Memo: invNumber})
	}
	return lines
}

func mapAccountingError(err error) error {
	var acctErr accounting.Error
	if errors.As(err, &acctErr) {
		issue := Error{Code: acctErr.Code, Message: acctErr.Message, Field: acctErr.Field}
		if details := accounting.ErrorDetails(err); len(details) > 0 {
			return detailedError{issue: issue, details: details}
		}
		return issue
	}
	return err
}

func parseDate(value, field string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return time.Time{}, fieldProblem("validation_failed", "Provide a Gregorian date in YYYY-MM-DD format", field)
	}
	return t, nil
}

func parsePositiveDecimal(raw, field string, allowZero bool) (*big.Rat, pgtype.Numeric, error) {
	trimmed := strings.TrimSpace(raw)
	if !qtyPricePattern.MatchString(trimmed) {
		return nil, pgtype.Numeric{}, fieldProblem("validation_failed", "Provide a valid decimal amount", field)
	}
	r, ok := new(big.Rat).SetString(trimmed)
	if !ok || (!allowZero && r.Sign() <= 0) || (allowZero && r.Sign() < 0) {
		return nil, pgtype.Numeric{}, fieldProblem("validation_failed", "Provide a valid positive amount", field)
	}
	var num pgtype.Numeric
	if err := num.Scan(trimmed); err != nil {
		return nil, pgtype.Numeric{}, fieldProblem("validation_failed", "Provide a valid decimal amount", field)
	}
	return r, num, nil
}

func roundHalfUpCents(r *big.Rat) int64 {
	scaled := new(big.Rat).Mul(r, big.NewRat(100, 1))
	num := scaled.Num()
	den := scaled.Denom()
	twoNum := new(big.Int).Mul(num, big.NewInt(2))
	if num.Sign() < 0 {
		twoNum.Sub(twoNum, den)
	} else {
		twoNum.Add(twoNum, den)
	}
	twoDen := new(big.Int).Mul(den, big.NewInt(2))
	res := new(big.Int).Quo(twoNum, twoDen)
	return res.Int64()
}

func formatCents(cents int64) string {
	if cents < 0 {
		abs := uint64(-cents)
		return fmt.Sprintf("-%d.%02d", abs/100, abs%100)
	}
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

func centsToNumeric(cents int64) pgtype.Numeric {
	var num pgtype.Numeric
	_ = num.Scan(formatCents(cents))
	return num
}

func salesInvoiceFrom(row partnerssql.SalesInvoiceRow, lineRows []partnerssql.SalesInvoiceLineRow, warnings []string) SalesInvoice {
	if warnings == nil {
		warnings = []string{}
	}
	allocated := row.AmountAllocated
	if allocated == "" {
		allocated = "0.00"
	}
	balanceDue := subtractDecimals(row.Total, allocated)
	if row.Status == "void" {
		balanceDue = "0.00"
	}
	inv := SalesInvoice{
		ID:              row.ID,
		CompanyID:       row.CompanyID,
		CustomerID:      row.CustomerID,
		InvoiceNumber:   row.InvoiceNumber,
		NumberSeq:       row.NumberSeq,
		InvoiceDate:     row.InvoiceDate.Time.Format(time.DateOnly),
		DueDate:         row.DueDate.Time.Format(time.DateOnly),
		Status:          row.Status,
		Reference:       row.Reference,
		Notes:           row.Notes,
		Subtotal:        row.Subtotal,
		VATTotal:        row.VATTotal,
		Total:           row.Total,
		JournalEntryID:  row.JournalEntryID,
		IsOpening:       row.IsOpening,
		ExternalNumber:  row.ExternalNumber,
		Version:         row.Version,
		CreatedBy:       row.CreatedBy,
		CreatedAt:       row.CreatedAt.Time,
		UpdatedAt:       row.UpdatedAt.Time,
		PostedBy:        row.PostedBy,
		VoidedBy:        row.VoidedBy,
		VoidReason:      row.VoidReason,
		VoidEntryID:     row.VoidEntryID,
		AmountAllocated: allocated,
		BalanceDue:      balanceDue,
		PaymentStatus:   derivePaymentStatus(row.Status, row.DueDate.Time, allocated, balanceDue),
		Warnings:        warnings,
	}
	if row.PostedAt.Valid {
		t := row.PostedAt.Time
		inv.PostedAt = &t
	}
	if row.VoidedAt.Valid {
		t := row.VoidedAt.Time
		inv.VoidedAt = &t
	}
	if lineRows != nil {
		inv.Lines = make([]SalesInvoiceLine, 0, len(lineRows))
		for _, lr := range lineRows {
			inv.Lines = append(inv.Lines, SalesInvoiceLine{
				ID: lr.ID, LineNumber: lr.LineNumber, Description: lr.Description,
				Quantity: lr.Quantity, UnitPrice: lr.UnitPrice, LineNet: lr.LineNet,
				AccountID: lr.AccountID, TaxRateID: lr.TaxRateID, VATAmount: lr.VATAmount, LineTotal: lr.LineTotal,
			})
		}
	}
	return inv
}

func derivePaymentStatus(status string, dueDate time.Time, allocated, balanceDue string) string {
	if status != "posted" {
		return "unpaid"
	}
	balRat, ok := new(big.Rat).SetString(balanceDue)
	if ok && balRat.Sign() <= 0 {
		return "paid"
	}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if dueDate.Before(today) {
		return "overdue"
	}
	allocRat, ok := new(big.Rat).SetString(allocated)
	if ok && allocRat.Sign() > 0 {
		return "partially_paid"
	}
	return "unpaid"
}

func subtractDecimals(a, b string) string {
	ra, okA := new(big.Rat).SetString(a)
	rb, okB := new(big.Rat).SetString(b)
	if !okA || !okB {
		return "0.00"
	}
	return new(big.Rat).Sub(ra, rb).FloatString(2)
}

func invoiceSnapshot(inv SalesInvoice) audit.Snapshot {
	return audit.Snapshot{
		"customer_id":      inv.CustomerID,
		"invoice_number":   inv.InvoiceNumber,
		"invoice_date":     inv.InvoiceDate,
		"due_date":         inv.DueDate,
		"status":           inv.Status,
		"reference":        inv.Reference,
		"subtotal":         inv.Subtotal,
		"vat_total":        inv.VATTotal,
		"total":            inv.Total,
		"journal_entry_id": inv.JournalEntryID,
		"void_reason":      inv.VoidReason,
		"void_entry_id":    inv.VoidEntryID,
	}
}

func recordInvoiceAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, action string, entityID uuid.UUID, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, EntityType: "sales_invoice", EntityID: entityID, Action: action, Before: before, After: after,
	})
}

func creditLimitWarnings(ctx context.Context, q *partnerssql.Queries, companyID, customerID uuid.UUID, creditLimit *string) ([]string, error) {
	if creditLimit == nil {
		return nil, nil
	}
	outstandingStr, err := q.GetCustomerPostedInvoicesTotal(ctx, companyID, customerID)
	if err != nil {
		return nil, err
	}
	outRat, ok1 := new(big.Rat).SetString(outstandingStr)
	limRat, ok2 := new(big.Rat).SetString(*creditLimit)
	if ok1 && ok2 && outRat.Cmp(limRat) > 0 {
		return []string{"credit_limit_exceeded"}, nil
	}
	return nil, nil
}
