package partners

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
)

func listBatchDocIDs(ctx context.Context, tx pgx.Tx, table string, companyID, batchID uuid.UUID, forUpdate bool) ([]uuid.UUID, error) {
	query := `SELECT id FROM ` + table + ` WHERE company_id = $1 AND batch_id = $2 ORDER BY created_at, id`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := tx.Query(ctx, query, companyID, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// --- Purchase Bill Batch Provider ---

type purchaseBillBatchProvider struct{ svc *Service }

func (p *purchaseBillBatchProvider) ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]accounting.BatchItemSummary, error) {
	ids, err := listBatchDocIDs(ctx, tx, "partners.purchase_bills", companyID, batchID, forUpdate)
	if err != nil {
		return nil, err
	}
	q := partnerssql.New(tx)
	items := make([]accounting.BatchItemSummary, 0, len(ids))
	for _, id := range ids {
		bill, err := q.GetPurchaseBill(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		lines, err := q.ListPurchaseBillLines(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		jLines := p.projectedLines(ctx, tx, q, companyID, bill, lines)
		preview, dTot, cTot, err := p.svc.previewJournalLines(ctx, tx, companyID, jLines)
		if err != nil {
			return nil, err
		}
		items = append(items, accounting.BatchItemSummary{
			ItemType:       "purchase_bill",
			ItemID:         bill.ID,
			DocumentNumber: bill.BillNumber,
			Date:           bill.BillDate.Time.Format(time.DateOnly),
			Reference:      bill.VendorInvoiceNumber,
			Status:         bill.Status,
			CreatedAt:      bill.CreatedAt.Time.UTC(),
			DebitTotal:     dTot,
			CreditTotal:    cTot,
			JournalEntryID: bill.JournalEntryID,
			PreviewLines:   preview,
		})
	}
	return items, nil
}

func (p *purchaseBillBatchProvider) projectedLines(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, bill partnerssql.PurchaseBillRow, lineRows []partnerssql.PurchaseBillLineRow) []accounting.NewJournalLine {
	reinput := billDraftInputFrom(bill, lineRows)
	prep, err := p.svc.prepareBillDraft(ctx, tx, q, companyID, reinput, false)
	if err != nil {
		return nil
	}
	apMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_payable")
	if err != nil {
		return nil
	}
	num := "DRAFT"
	if bill.BillNumber != nil {
		num = *bill.BillNumber
	}
	return buildBillJournalLines(apMapping.AccountID, bill.VendorID, num, prep)
}

func billDraftInputFrom(bill partnerssql.PurchaseBillRow, lineRows []partnerssql.PurchaseBillLineRow) NewPurchaseBill {
	dueStr := bill.DueDate.Time.Format(time.DateOnly)
	in := NewPurchaseBill{
		VendorID:            bill.VendorID,
		VendorInvoiceNumber: bill.VendorInvoiceNumber,
		BillDate:            bill.BillDate.Time.Format(time.DateOnly),
		DueDate:             &dueStr,
		Notes:               bill.Notes,
		Lines:               make([]NewPurchaseBillLine, 0, len(lineRows)),
	}
	for _, lr := range lineRows {
		in.Lines = append(in.Lines, NewPurchaseBillLine{
			Description: lr.Description,
			Quantity:    lr.Quantity,
			UnitPrice:   lr.UnitPrice,
			AccountID:   lr.AccountID,
			TaxRateID:   lr.TaxRateID,
		})
	}
	return in
}

func (p *purchaseBillBatchProvider) AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return setDocumentBatch(ctx, tx, "partners.purchase_bills", "purchase_bill", "purchase_bill_batch_changed", companyID, userID, itemID, &batchID)
}

func (p *purchaseBillBatchProvider) DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return detachDocumentBatch(ctx, tx, "partners.purchase_bills", "purchase_bill", "purchase_bill_batch_changed", companyID, userID, batchID, itemID)
}

func (p *purchaseBillBatchProvider) ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]accounting.Error, error) {
	q := partnerssql.New(tx)
	bill, err := q.GetPurchaseBill(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if bill.Status != "draft" {
		return []accounting.Error{{Code: "conflict", Message: "Only draft purchase bills can be posted"}}, nil
	}
	vend, err := q.GetVendor(ctx, partnerssql.GetVendorParams{CompanyID: companyID, ID: bill.VendorID})
	if err != nil {
		return nil, err
	}
	if !vend.IsActive {
		return []accounting.Error{{Code: "conflict", Message: "Inactive vendors cannot receive new posted bills"}}, nil
	}
	apMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_payable")
	if err != nil {
		return []accounting.Error{{Code: "validation_failed", Message: "Configure the accounts payable mapping before posting purchase bills", Field: "accounts_payable"}}, nil
	}
	lineRows, err := q.ListPurchaseBillLines(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	reinput := billDraftInputFrom(bill, lineRows)
	prep, err := p.svc.prepareBillDraft(ctx, tx, q, companyID, reinput, lock)
	if err != nil {
		if issue, ok := toAccountingIssue(err); ok {
			return []accounting.Error{issue}, nil
		}
		return nil, err
	}
	if err := ensureUniqueVendorInvoiceNumber(ctx, q, companyID, bill.VendorID, prep.vendorInvoiceNumber, &itemID); err != nil {
		if issue, ok := toAccountingIssue(err); ok {
			return []accounting.Error{issue}, nil
		}
		return nil, err
	}
	jLines := buildBillJournalLines(apMapping.AccountID, bill.VendorID, "DRAFT", prep)
	return p.svc.accounting.ValidateDraftJournalLinesInTx(ctx, tx, companyID, bill.BillDate.Time.Format(time.DateOnly), "purchase_bill", jLines, lock)
}

func (p *purchaseBillBatchProvider) PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) (accounting.BatchItemPostResult, error) {
	if role == "" {
		role = audit.ActorFrom(ctx).Role
	}
	doc, je, err := p.svc.postPurchaseBillInTx(ctx, tx, companyID, userID, role, itemID, &batchID)
	if err != nil {
		return accounting.BatchItemPostResult{}, toAccountingErr(err)
	}
	return accounting.BatchItemPostResult{DocumentNumber: doc.BillNumber, JournalEntry: je}, nil
}

// --- Vendor Payment Batch Provider ---

type vendorPaymentBatchProvider struct{ svc *Service }

func (p *vendorPaymentBatchProvider) ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]accounting.BatchItemSummary, error) {
	ids, err := listBatchDocIDs(ctx, tx, "partners.vendor_payments", companyID, batchID, forUpdate)
	if err != nil {
		return nil, err
	}
	q := partnerssql.New(tx)
	items := make([]accounting.BatchItemSummary, 0, len(ids))
	for _, id := range ids {
		pay, err := q.GetVendorPayment(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		jLines := p.projectedLines(ctx, tx, companyID, pay)
		preview, dTot, cTot, err := p.svc.previewJournalLines(ctx, tx, companyID, jLines)
		if err != nil {
			return nil, err
		}
		items = append(items, accounting.BatchItemSummary{
			ItemType:       "vendor_payment",
			ItemID:         pay.ID,
			DocumentNumber: pay.PaymentNumber,
			Date:           pay.PaymentDate.Time.Format(time.DateOnly),
			Reference:      pay.Reference,
			Status:         pay.Status,
			CreatedAt:      pay.CreatedAt.Time.UTC(),
			DebitTotal:     dTot,
			CreditTotal:    cTot,
			JournalEntryID: pay.JournalEntryID,
			PreviewLines:   preview,
		})
	}
	return items, nil
}

func (p *vendorPaymentBatchProvider) projectedLines(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, pay partnerssql.VendorPaymentRow) []accounting.NewJournalLine {
	apMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_payable")
	if err != nil {
		return nil
	}
	paidCents := parseCentsString(pay.AmountPaid)
	whtCents := parseCentsString(pay.WithholdingAmount)
	settledCents := parseCentsString(pay.TotalSettled)
	var whtAccountID *uuid.UUID
	if whtCents > 0 {
		whtMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "withholding_payable")
		if err != nil {
			return nil
		}
		whtAccountID = &whtMapping.AccountID
	}
	num := "DRAFT"
	if pay.PaymentNumber != nil {
		num = *pay.PaymentNumber
	}
	return buildVendorPaymentJournalLines(apMapping.AccountID, pay.AccountID, whtAccountID, pay.VendorID, num, paidCents, whtCents, settledCents)
}

func (p *vendorPaymentBatchProvider) AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return setDocumentBatch(ctx, tx, "partners.vendor_payments", "vendor_payment", "vendor_payment_batch_changed", companyID, userID, itemID, &batchID)
}

func (p *vendorPaymentBatchProvider) DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return detachDocumentBatch(ctx, tx, "partners.vendor_payments", "vendor_payment", "vendor_payment_batch_changed", companyID, userID, batchID, itemID)
}

func (p *vendorPaymentBatchProvider) ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]accounting.Error, error) {
	q := partnerssql.New(tx)
	pay, err := q.GetVendorPayment(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if pay.Status != "draft" {
		return []accounting.Error{{Code: "conflict", Message: "Only draft vendor payments can be posted"}}, nil
	}
	vend, err := q.GetVendor(ctx, partnerssql.GetVendorParams{CompanyID: companyID, ID: pay.VendorID})
	if err != nil {
		return nil, err
	}
	role := audit.ActorFrom(ctx).Role
	if !vend.IsActive && role != company.Admin {
		return []accounting.Error{{Code: "forbidden", Message: "Only company admins can post payments for inactive vendors"}}, nil
	}
	if err := p.svc.validateCashOrBankAccount(ctx, tx, companyID, pay.AccountID); err != nil {
		if issue, ok := toAccountingIssue(err); ok {
			return []accounting.Error{issue}, nil
		}
		return nil, err
	}
	paidCents := parseCentsString(pay.AmountPaid)
	whtCents := parseCentsString(pay.WithholdingAmount)
	settledCents := parseCentsString(pay.TotalSettled)
	apMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_payable")
	if err != nil {
		return []accounting.Error{{Code: "validation_failed", Message: "Configure the accounts payable mapping before posting vendor payments", Field: "accounts_payable"}}, nil
	}
	var whtAccountID *uuid.UUID
	if whtCents > 0 {
		whtMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "withholding_payable")
		if err != nil {
			return []accounting.Error{{Code: "validation_failed", Message: "Configure the withholding payable mapping before posting payments with withholding", Field: "withholding_payable"}}, nil
		}
		whtAccountID = &whtMapping.AccountID
	}
	if lock {
		allocRows, err := q.ListPaymentAllocations(ctx, companyID, itemID)
		if err != nil {
			return nil, err
		}
		pendingAllocs := make([]preparedBillAlloc, 0, len(allocRows))
		for _, a := range allocRows {
			if a.Status == "pending" {
				pendingAllocs = append(pendingAllocs, preparedBillAlloc{
					billID: a.BillID,
					cents:  parseCentsString(a.Amount),
				})
			}
		}
		if err := lockAndCheckBillsForAllocations(ctx, q, companyID, vend.ID, pendingAllocs); err != nil {
			if issue, ok := toAccountingIssue(err); ok {
				return []accounting.Error{issue}, nil
			}
			return nil, err
		}
	}
	jLines := buildVendorPaymentJournalLines(apMapping.AccountID, pay.AccountID, whtAccountID, pay.VendorID, "DRAFT", paidCents, whtCents, settledCents)
	return p.svc.accounting.ValidateDraftJournalLinesInTx(ctx, tx, companyID, pay.PaymentDate.Time.Format(time.DateOnly), "vendor_payment", jLines, lock)
}

func (p *vendorPaymentBatchProvider) PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) (accounting.BatchItemPostResult, error) {
	if role == "" {
		role = audit.ActorFrom(ctx).Role
	}
	doc, je, err := p.svc.postVendorPaymentInTx(ctx, tx, companyID, userID, role, itemID, &batchID)
	if err != nil {
		return accounting.BatchItemPostResult{}, toAccountingErr(err)
	}
	return accounting.BatchItemPostResult{DocumentNumber: doc.PaymentNumber, JournalEntry: je}, nil
}

// --- Debit Note Batch Provider ---

type debitNoteBatchProvider struct{ svc *Service }

func (p *debitNoteBatchProvider) ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]accounting.BatchItemSummary, error) {
	ids, err := listBatchDocIDs(ctx, tx, "partners.debit_notes", companyID, batchID, forUpdate)
	if err != nil {
		return nil, err
	}
	q := partnerssql.New(tx)
	items := make([]accounting.BatchItemSummary, 0, len(ids))
	for _, id := range ids {
		dn, err := q.GetDebitNote(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		lines, err := q.ListDebitNoteLines(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		allocs, err := q.ListDebitNoteAllocations(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		jLines := p.projectedLines(ctx, tx, q, companyID, dn, lines, allocs)
		preview, dTot, cTot, err := p.svc.previewJournalLines(ctx, tx, companyID, jLines)
		if err != nil {
			return nil, err
		}
		items = append(items, accounting.BatchItemSummary{
			ItemType:       "debit_note",
			ItemID:         dn.ID,
			DocumentNumber: dn.DebitNoteNumber,
			Date:           dn.DebitNoteDate.Time.Format(time.DateOnly),
			Reference:      dn.VendorReference,
			Status:         dn.Status,
			CreatedAt:      dn.CreatedAt.Time.UTC(),
			DebitTotal:     dTot,
			CreditTotal:    cTot,
			JournalEntryID: dn.JournalEntryID,
			PreviewLines:   preview,
		})
	}
	return items, nil
}

func (p *debitNoteBatchProvider) projectedLines(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, dn partnerssql.DebitNoteRow, lineRows []partnerssql.DebitNoteLineRow, allocRows []partnerssql.PayableAllocationRow) []accounting.NewJournalLine {
	apMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_payable")
	if err != nil {
		return nil
	}
	num := "DRAFT"
	if dn.DebitNoteNumber != nil {
		num = *dn.DebitNoteNumber
	}
	if dn.Status == "draft" {
		prep, err := p.svc.prepareDebitNoteDraft(ctx, tx, q, companyID, debitNoteDraftInputFrom(dn, lineRows, allocRows), false)
		if err != nil {
			return nil
		}
		return buildDebitNoteJournalLines(apMapping.AccountID, dn.VendorID, num, prep)
	}
	// Already posted or void: reconstruct lines directly without re-running cumulative bill checks against self.
	prep := preparedDebitNote{
		totalCents: parseCentsString(dn.Total),
		lines:      make([]preparedLine, 0, len(lineRows)),
	}
	for _, lr := range lineRows {
		var vatAcctID *uuid.UUID
		if lr.TaxRateID != nil {
			if tr, err := p.svc.accounting.GetTaxRateInTx(ctx, tx, companyID, *lr.TaxRateID); err == nil {
				vatAcctID = tr.InputAccountID
			}
		}
		prep.lines = append(prep.lines, preparedLine{
			accountID:    lr.AccountID,
			netCents:     parseCentsString(lr.LineNet),
			vatCents:     parseCentsString(lr.VatAmount),
			vatAccountID: vatAcctID,
		})
	}
	return buildDebitNoteJournalLines(apMapping.AccountID, dn.VendorID, num, prep)
}

func debitNoteDraftInputFrom(dn partnerssql.DebitNoteRow, lineRows []partnerssql.DebitNoteLineRow, allocRows []partnerssql.PayableAllocationRow) NewDebitNote {
	in := NewDebitNote{
		VendorID:        dn.VendorID,
		OriginalBillID:  dn.OriginalBillID,
		DebitNoteDate:   dn.DebitNoteDate.Time.Format(time.DateOnly),
		Reason:          dn.Reason,
		VendorReference: dn.VendorReference,
		Notes:           dn.Notes,
		Lines:           make([]NewPurchaseBillLine, 0, len(lineRows)),
	}
	for _, lr := range lineRows {
		in.Lines = append(in.Lines, NewPurchaseBillLine{
			Description: lr.Description,
			Quantity:    lr.Quantity,
			UnitPrice:   lr.UnitPrice,
			AccountID:   lr.AccountID,
			TaxRateID:   lr.TaxRateID,
		})
	}
	for _, a := range allocRows {
		if a.Status == "pending" {
			in.Allocations = append(in.Allocations, ProposedBillAllocation{
				BillID: a.BillID,
				Amount: a.Amount,
			})
		}
	}
	return in
}

func lockDebitNoteBills(ctx context.Context, q *partnerssql.Queries, companyID, vendorID uuid.UUID, origID *uuid.UUID, allocs []partnerssql.PayableAllocationRow) error {
	seen := make(map[uuid.UUID]struct{}, len(allocs)+1)
	billIDs := make([]uuid.UUID, 0, len(allocs)+1)
	if origID != nil {
		seen[*origID] = struct{}{}
		billIDs = append(billIDs, *origID)
	}
	for _, a := range allocs {
		if a.Status == "pending" {
			if _, ok := seen[a.BillID]; !ok {
				seen[a.BillID] = struct{}{}
				billIDs = append(billIDs, a.BillID)
			}
		}
	}
	if len(billIDs) == 0 {
		return nil
	}
	sort.Slice(billIDs, func(i, j int) bool { return billIDs[i].String() < billIDs[j].String() })
	bills, err := q.LockPurchaseBillsByIDs(ctx, companyID, billIDs)
	if err != nil {
		return err
	}
	if len(bills) != len(billIDs) {
		return problem("conflict", "Referenced purchase bills must exist in this company")
	}
	for _, bill := range bills {
		if bill.VendorID != vendorID || bill.Status != "posted" {
			return problem("conflict", "Referenced purchase bills must be posted for the same vendor")
		}
	}
	return nil
}

func (p *debitNoteBatchProvider) AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return setDocumentBatch(ctx, tx, "partners.debit_notes", "debit_note", "debit_note_batch_changed", companyID, userID, itemID, &batchID)
}

func (p *debitNoteBatchProvider) DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return detachDocumentBatch(ctx, tx, "partners.debit_notes", "debit_note", "debit_note_batch_changed", companyID, userID, batchID, itemID)
}

func (p *debitNoteBatchProvider) ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]accounting.Error, error) {
	q := partnerssql.New(tx)
	dn, err := q.GetDebitNote(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if dn.Status != "draft" {
		return []accounting.Error{{Code: "conflict", Message: "Only draft debit notes can be posted"}}, nil
	}
	lineRows, err := q.ListDebitNoteLines(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	allocRows, err := q.ListDebitNoteAllocations(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if lock {
		if err := lockDebitNoteBills(ctx, q, companyID, dn.VendorID, dn.OriginalBillID, allocRows); err != nil {
			if issue, ok := toAccountingIssue(err); ok {
				return []accounting.Error{issue}, nil
			}
			return nil, err
		}
	}
	prep, err := p.svc.prepareDebitNoteDraft(ctx, tx, q, companyID, debitNoteDraftInputFrom(dn, lineRows, allocRows), lock)
	if err != nil {
		if issue, ok := toAccountingIssue(err); ok {
			return []accounting.Error{issue}, nil
		}
		return nil, err
	}
	apMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_payable")
	if err != nil {
		return []accounting.Error{{Code: "validation_failed", Message: "Configure the accounts payable mapping before posting debit notes", Field: "accounts_payable"}}, nil
	}
	jLines := buildDebitNoteJournalLines(apMapping.AccountID, dn.VendorID, "DRAFT", prep)
	return p.svc.accounting.ValidateDraftJournalLinesInTx(ctx, tx, companyID, dn.DebitNoteDate.Time.Format(time.DateOnly), "debit_note", jLines, lock)
}

func (p *debitNoteBatchProvider) PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) (accounting.BatchItemPostResult, error) {
	if role == "" {
		role = audit.ActorFrom(ctx).Role
	}
	doc, je, err := p.svc.postDebitNoteInTx(ctx, tx, companyID, userID, role, itemID, &batchID)
	if err != nil {
		return accounting.BatchItemPostResult{}, toAccountingErr(err)
	}
	return accounting.BatchItemPostResult{DocumentNumber: doc.DebitNoteNumber, JournalEntry: je}, nil
}

// --- Refund Batch Provider ---

type refundBatchProvider struct{ svc *Service }

func (p *refundBatchProvider) ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]accounting.BatchItemSummary, error) {
	ids, err := listBatchDocIDs(ctx, tx, "partners.refunds", companyID, batchID, forUpdate)
	if err != nil {
		return nil, err
	}
	q := partnerssql.New(tx)
	items := make([]accounting.BatchItemSummary, 0, len(ids))
	for _, id := range ids {
		rf, err := q.GetRefund(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		jLines := p.projectedLines(ctx, tx, companyID, rf)
		preview, dTot, cTot, err := p.svc.previewJournalLines(ctx, tx, companyID, jLines)
		if err != nil {
			return nil, err
		}
		items = append(items, accounting.BatchItemSummary{
			ItemType:       "refund",
			ItemID:         rf.ID,
			DocumentNumber: rf.RefundNumber,
			Date:           rf.RefundDate.Time.Format(time.DateOnly),
			Reference:      rf.Reference,
			Status:         rf.Status,
			CreatedAt:      rf.CreatedAt.Time.UTC(),
			DebitTotal:     dTot,
			CreditTotal:    cTot,
			JournalEntryID: rf.JournalEntryID,
			PreviewLines:   preview,
		})
	}
	return items, nil
}

func (p *refundBatchProvider) projectedLines(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, rf partnerssql.RefundRow) []accounting.NewJournalLine {
	var mappingKey string
	var partnerID uuid.UUID
	if rf.Direction == "customer" && rf.CustomerID != nil {
		mappingKey = "accounts_receivable"
		partnerID = *rf.CustomerID
	} else if rf.Direction == "vendor" && rf.VendorID != nil {
		mappingKey = "accounts_payable"
		partnerID = *rf.VendorID
	} else {
		return nil
	}
	mapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, mappingKey)
	if err != nil {
		return nil
	}
	num := "DRAFT"
	if rf.RefundNumber != nil {
		num = *rf.RefundNumber
	}
	return buildRefundJournalLines(rf.Direction, mapping.AccountID, rf.AccountID, partnerID, num, rf.Amount)
}

func (p *refundBatchProvider) AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return setDocumentBatch(ctx, tx, "partners.refunds", "refund", "refund_batch_changed", companyID, userID, itemID, &batchID)
}

func (p *refundBatchProvider) DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return detachDocumentBatch(ctx, tx, "partners.refunds", "refund", "refund_batch_changed", companyID, userID, batchID, itemID)
}

func (p *refundBatchProvider) ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]accounting.Error, error) {
	q := partnerssql.New(tx)
	rf, err := q.GetRefund(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if rf.Status != "draft" {
		return []accounting.Error{{Code: "conflict", Message: "Only draft refunds can be posted"}}, nil
	}
	if lock {
		if _, err := lockRefundPartnerAndSource(ctx, q, companyID, rf); err != nil {
			if issue, ok := toAccountingIssue(err); ok {
				return []accounting.Error{issue}, nil
			}
			return nil, err
		}
	}
	prep, err := p.svc.prepareRefundDraft(ctx, tx, q, companyID, NewRefund{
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
	}, lock)
	if err != nil {
		if issue, ok := toAccountingIssue(err); ok {
			return []accounting.Error{issue}, nil
		}
		return nil, err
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
	mapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, mappingKey)
	if err != nil {
		return []accounting.Error{{Code: "validation_failed", Message: "Configure the " + mappingKey + " mapping before posting refunds", Field: mappingKey}}, nil
	}
	jLines := buildRefundJournalLines(rf.Direction, mapping.AccountID, rf.AccountID, partnerID, "DRAFT", formatCents(prep.amountCents))
	return p.svc.accounting.ValidateDraftJournalLinesInTx(ctx, tx, companyID, rf.RefundDate.Time.Format(time.DateOnly), "refund", jLines, lock)
}

func (p *refundBatchProvider) PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) (accounting.BatchItemPostResult, error) {
	if role == "" {
		role = audit.ActorFrom(ctx).Role
	}
	doc, je, err := p.svc.postRefundInTx(ctx, tx, companyID, userID, role, itemID, &batchID)
	if err != nil {
		return accounting.BatchItemPostResult{}, toAccountingErr(err)
	}
	return accounting.BatchItemPostResult{DocumentNumber: doc.RefundNumber, JournalEntry: je}, nil
}
