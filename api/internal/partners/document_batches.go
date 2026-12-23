package partners

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
)

// RegisterBatchItemTypes registers sales and payables document types with accounting's batch registry.
func RegisterBatchItemTypes(acct *accounting.Service, svc *Service) {
	if acct == nil || svc == nil {
		return
	}
	acct.RegisterBatchItemType("sales_invoice", &salesInvoiceBatchProvider{svc: svc})
	acct.RegisterBatchItemType("receipt", &receiptBatchProvider{svc: svc})
	acct.RegisterBatchItemType("credit_note", &creditNoteBatchProvider{svc: svc})
	acct.RegisterBatchItemType("purchase_bill", &purchaseBillBatchProvider{svc: svc})
	acct.RegisterBatchItemType("vendor_payment", &vendorPaymentBatchProvider{svc: svc})
	acct.RegisterBatchItemType("debit_note", &debitNoteBatchProvider{svc: svc})
	acct.RegisterBatchItemType("refund", &refundBatchProvider{svc: svc})
}

func toAccountingErr(err error) error {
	var pErr Error
	if errors.As(err, &pErr) {
		return accounting.Error{Code: pErr.Code, Message: pErr.Message, Field: pErr.Field}
	}
	return err
}

func toAccountingIssue(err error) (accounting.Error, bool) {
	var pErr Error
	if errors.As(err, &pErr) {
		return accounting.Error{Code: pErr.Code, Message: pErr.Message, Field: pErr.Field}, true
	}
	return accounting.Error{}, false
}

func (s *Service) previewJournalLines(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, lines []accounting.NewJournalLine) ([]accounting.BatchItemPreviewLine, string, string, error) {
	preview := make([]accounting.BatchItemPreviewLine, 0, len(lines))
	var debitCents, creditCents int64
	acctCache := make(map[uuid.UUID]accounting.Account, len(lines))
	for _, l := range lines {
		acct, ok := acctCache[l.AccountID]
		if !ok {
			var err error
			acct, err = s.accounting.GetAccountInTx(ctx, tx, companyID, l.AccountID)
			if err == nil {
				acctCache[l.AccountID] = acct
			}
		}
		dStr, cStr := "0.00", "0.00"
		if l.Debit != nil && *l.Debit != "" {
			dStr = *l.Debit
		}
		if l.Credit != nil && *l.Credit != "" {
			cStr = *l.Credit
		}
		debitCents += parseCentsString(dStr)
		creditCents += parseCentsString(cStr)
		preview = append(preview, accounting.BatchItemPreviewLine{
			AccountID:   l.AccountID,
			AccountCode: acct.Code,
			AccountName: acct.Name,
			Debit:       dStr,
			Credit:      cStr,
			Description: l.Memo,
			PartnerID:   l.PartnerID,
		})
	}
	return preview, formatCents(debitCents), formatCents(creditCents), nil
}

func setDocumentBatch(ctx context.Context, tx pgx.Tx, table, entityType, action string, companyID, userID, docID uuid.UUID, batchID *uuid.UUID) error {
	var oldBatchID *uuid.UUID
	var status string
	row := tx.QueryRow(ctx, `SELECT status, batch_id FROM `+table+` WHERE company_id = $1 AND id = $2 FOR UPDATE`, companyID, docID)
	if err := row.Scan(&status, &oldBatchID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return accounting.Error{Code: "not_found", Message: entityType + " not found"}
		}
		return err
	}
	if batchID == nil && oldBatchID == nil {
		return accounting.Error{Code: "not_found", Message: entityType + " is not in this batch"}
	}
	if status != "draft" {
		return accounting.Error{Code: "conflict", Message: "Only draft documents can be changed"}
	}
	if batchID != nil {
		if oldBatchID != nil && *oldBatchID == *batchID {
			return nil
		}
		if oldBatchID != nil {
			return accounting.Error{Code: "conflict", Message: "Document already belongs to another batch"}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE `+table+` SET batch_id = $3, updated_at = now() WHERE company_id = $1 AND id = $2`, companyID, docID, batchID); err != nil {
		return err
	}
	actor := audit.ActorFrom(ctx)
	if actor.UserID == uuid.Nil {
		actor.UserID = userID
	}
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID:  companyID,
		EntityType: entityType,
		EntityID:   docID,
		Action:     action,
		Before:     audit.Snapshot{"batch_id": oldBatchID},
		After:      audit.Snapshot{"batch_id": batchID},
	})
}

func detachDocumentBatch(ctx context.Context, tx pgx.Tx, table, entityType, action string, companyID, userID, batchID, docID uuid.UUID) error {
	var oldBatchID *uuid.UUID
	var status string
	row := tx.QueryRow(ctx, `SELECT status, batch_id FROM `+table+` WHERE company_id = $1 AND id = $2 FOR UPDATE`, companyID, docID)
	if err := row.Scan(&status, &oldBatchID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return accounting.Error{Code: "not_found", Message: entityType + " not found"}
		}
		return err
	}
	if oldBatchID == nil || *oldBatchID != batchID {
		return accounting.Error{Code: "not_found", Message: entityType + " is not in this batch"}
	}
	if status != "draft" {
		return accounting.Error{Code: "conflict", Message: "Only draft documents can be removed from a batch"}
	}
	if _, err := tx.Exec(ctx, `UPDATE `+table+` SET batch_id = NULL, updated_at = now() WHERE company_id = $1 AND id = $2`, companyID, docID); err != nil {
		return err
	}
	actor := audit.ActorFrom(ctx)
	if actor.UserID == uuid.Nil {
		actor.UserID = userID
	}
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID:  companyID,
		EntityType: entityType,
		EntityID:   docID,
		Action:     action,
		Before:     audit.Snapshot{"batch_id": oldBatchID},
		After:      audit.Snapshot{"batch_id": nil},
	})
}

// --- Sales Invoice Batch Provider ---

type salesInvoiceBatchProvider struct{ svc *Service }

func (p *salesInvoiceBatchProvider) ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]accounting.BatchItemSummary, error) {
	query := `SELECT id FROM partners.sales_invoices WHERE company_id = $1 AND batch_id = $2 ORDER BY created_at, id`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := tx.Query(ctx, query, companyID, batchID)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	q := partnerssql.New(tx)
	items := make([]accounting.BatchItemSummary, 0, len(ids))
	for _, id := range ids {
		inv, err := q.GetSalesInvoice(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		lines, err := q.ListSalesInvoiceLines(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		jLines, err := p.projectedLines(ctx, tx, q, companyID, inv, lines)
		if err != nil {
			return nil, err
		}
		preview, dTot, cTot, err := p.svc.previewJournalLines(ctx, tx, companyID, jLines)
		if err != nil {
			return nil, err
		}
		items = append(items, accounting.BatchItemSummary{
			ItemType:       "sales_invoice",
			ItemID:         inv.ID,
			DocumentNumber: inv.InvoiceNumber,
			Date:           inv.InvoiceDate.Time.Format(time.DateOnly),
			Reference:      inv.Reference,
			Status:         inv.Status,
			CreatedAt:      inv.CreatedAt.Time.UTC(),
			DebitTotal:     dTot,
			CreditTotal:    cTot,
			JournalEntryID: inv.JournalEntryID,
			PreviewLines:   preview,
		})
	}
	return items, nil
}

func (p *salesInvoiceBatchProvider) projectedLines(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, inv partnerssql.SalesInvoiceRow, lineRows []partnerssql.SalesInvoiceLineRow) ([]accounting.NewJournalLine, error) {
	reinput := NewSalesInvoice{
		CustomerID: inv.CustomerID, InvoiceDate: inv.InvoiceDate.Time.Format(time.DateOnly),
		Reference: inv.Reference, Notes: inv.Notes, Lines: make([]NewSalesInvoiceLine, 0, len(lineRows)),
	}
	dueStr := inv.DueDate.Time.Format(time.DateOnly)
	reinput.DueDate = &dueStr
	for _, lr := range lineRows {
		reinput.Lines = append(reinput.Lines, NewSalesInvoiceLine{
			Description: lr.Description, Quantity: lr.Quantity, UnitPrice: lr.UnitPrice,
			AccountID: lr.AccountID, TaxRateID: lr.TaxRateID,
		})
	}
	prep, err := p.svc.prepareInvoiceDraft(ctx, tx, q, companyID, reinput, false)
	if err != nil {
		return nil, toAccountingErr(err)
	}
	arMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable")
	if err != nil {
		return nil, nil
	}
	num := "DRAFT"
	if inv.InvoiceNumber != nil {
		num = *inv.InvoiceNumber
	}
	return buildInvoiceJournalLines(arMapping.AccountID, inv.CustomerID, num, prep), nil
}

func (p *salesInvoiceBatchProvider) AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return setDocumentBatch(ctx, tx, "partners.sales_invoices", "sales_invoice", "sales_invoice_batch_changed", companyID, userID, itemID, &batchID)
}

func (p *salesInvoiceBatchProvider) DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return detachDocumentBatch(ctx, tx, "partners.sales_invoices", "sales_invoice", "sales_invoice_batch_changed", companyID, userID, batchID, itemID)
}

func (p *salesInvoiceBatchProvider) ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]accounting.Error, error) {
	q := partnerssql.New(tx)
	inv, err := q.GetSalesInvoice(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if inv.Status != "draft" {
		return []accounting.Error{{Code: "conflict", Message: "Only draft sales invoices can be posted"}}, nil
	}
	cust, err := q.GetCustomer(ctx, partnerssql.GetCustomerParams{CompanyID: companyID, ID: inv.CustomerID})
	if err != nil {
		return nil, err
	}
	if !cust.IsActive {
		return []accounting.Error{{Code: "conflict", Message: "Inactive customers cannot receive new posted invoices"}}, nil
	}
	arMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable")
	if err != nil {
		return []accounting.Error{{Code: "validation_failed", Message: "Configure the accounts receivable mapping before posting sales invoices", Field: "accounts_receivable"}}, nil
	}
	lineRows, err := q.ListSalesInvoiceLines(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	reinput := NewSalesInvoice{
		CustomerID: inv.CustomerID, InvoiceDate: inv.InvoiceDate.Time.Format(time.DateOnly),
		Reference: inv.Reference, Notes: inv.Notes, Lines: make([]NewSalesInvoiceLine, 0, len(lineRows)),
	}
	dueStr := inv.DueDate.Time.Format(time.DateOnly)
	reinput.DueDate = &dueStr
	for _, lr := range lineRows {
		reinput.Lines = append(reinput.Lines, NewSalesInvoiceLine{
			Description: lr.Description, Quantity: lr.Quantity, UnitPrice: lr.UnitPrice,
			AccountID: lr.AccountID, TaxRateID: lr.TaxRateID,
		})
	}
	prep, err := p.svc.prepareInvoiceDraft(ctx, tx, q, companyID, reinput, lock)
	if err != nil {
		if issue, ok := toAccountingIssue(err); ok {
			return []accounting.Error{issue}, nil
		}
		return nil, err
	}
	jLines := buildInvoiceJournalLines(arMapping.AccountID, inv.CustomerID, "DRAFT", prep)
	return p.svc.accounting.ValidateDraftJournalLinesInTx(ctx, tx, companyID, inv.InvoiceDate.Time.Format(time.DateOnly), "sales_invoice", jLines, lock)
}

func (p *salesInvoiceBatchProvider) PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) (accounting.BatchItemPostResult, error) {
	if role == "" {
		role = audit.ActorFrom(ctx).Role
	}
	doc, je, err := p.svc.postSalesInvoiceInTx(ctx, tx, companyID, userID, role, itemID, &batchID)
	if err != nil {
		return accounting.BatchItemPostResult{}, toAccountingErr(err)
	}
	return accounting.BatchItemPostResult{DocumentNumber: doc.InvoiceNumber, JournalEntry: je}, nil
}

// --- Receipt Batch Provider ---

type receiptBatchProvider struct{ svc *Service }

func (p *receiptBatchProvider) ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]accounting.BatchItemSummary, error) {
	query := `SELECT id FROM partners.receipts WHERE company_id = $1 AND batch_id = $2 ORDER BY created_at, id`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := tx.Query(ctx, query, companyID, batchID)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	q := partnerssql.New(tx)
	items := make([]accounting.BatchItemSummary, 0, len(ids))
	for _, id := range ids {
		rct, err := q.GetReceipt(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		jLines, err := p.projectedLines(ctx, tx, companyID, rct)
		if err != nil {
			return nil, err
		}
		preview, dTot, cTot, err := p.svc.previewJournalLines(ctx, tx, companyID, jLines)
		if err != nil {
			return nil, err
		}
		items = append(items, accounting.BatchItemSummary{
			ItemType:       "receipt",
			ItemID:         rct.ID,
			DocumentNumber: rct.ReceiptNumber,
			Date:           rct.ReceiptDate.Time.Format(time.DateOnly),
			Reference:      rct.Reference,
			Status:         rct.Status,
			CreatedAt:      rct.CreatedAt.Time.UTC(),
			DebitTotal:     dTot,
			CreditTotal:    cTot,
			JournalEntryID: rct.JournalEntryID,
			PreviewLines:   preview,
		})
	}
	return items, nil
}

func (p *receiptBatchProvider) projectedLines(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, rct partnerssql.ReceiptRow) ([]accounting.NewJournalLine, error) {
	arMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable")
	if err != nil {
		return nil, nil
	}
	receivedCents := parseCentsString(rct.AmountReceived)
	whtCents := parseCentsString(rct.WithholdingAmount)
	settledCents := parseCentsString(rct.TotalSettled)
	var whtAccountID *uuid.UUID
	if whtCents > 0 {
		whtMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "withholding_receivable")
		if err != nil {
			return nil, nil
		}
		whtAccountID = &whtMapping.AccountID
	}
	num := "DRAFT"
	if rct.ReceiptNumber != nil {
		num = *rct.ReceiptNumber
	}
	return buildReceiptJournalLines(rct.AccountID, arMapping.AccountID, whtAccountID, rct.CustomerID, num, receivedCents, whtCents, settledCents), nil
}

func (p *receiptBatchProvider) AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return setDocumentBatch(ctx, tx, "partners.receipts", "receipt", "receipt_batch_changed", companyID, userID, itemID, &batchID)
}

func (p *receiptBatchProvider) DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return detachDocumentBatch(ctx, tx, "partners.receipts", "receipt", "receipt_batch_changed", companyID, userID, batchID, itemID)
}

func (p *receiptBatchProvider) ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]accounting.Error, error) {
	q := partnerssql.New(tx)
	rct, err := q.GetReceipt(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if rct.Status != "draft" {
		return []accounting.Error{{Code: "conflict", Message: "Only draft receipts can be posted"}}, nil
	}
	cust, err := q.GetCustomer(ctx, partnerssql.GetCustomerParams{CompanyID: companyID, ID: rct.CustomerID})
	if err != nil {
		return nil, err
	}
	role := audit.ActorFrom(ctx).Role
	if !cust.IsActive && role != company.Admin {
		return []accounting.Error{{Code: "forbidden", Message: "Only company admins can post receipts for inactive customers"}}, nil
	}
	if err := p.svc.validateCashOrBankAccount(ctx, tx, companyID, rct.AccountID); err != nil {
		if issue, ok := toAccountingIssue(err); ok {
			return []accounting.Error{issue}, nil
		}
		return nil, err
	}
	receivedCents := parseCentsString(rct.AmountReceived)
	whtCents := parseCentsString(rct.WithholdingAmount)
	settledCents := parseCentsString(rct.TotalSettled)
	if !canApplyWithholding(whtCents, cust.IsWithholdingAgent, rct.ForceWithholding, role) {
		return []accounting.Error{{Code: "forbidden", Message: "Withholding tax requires a withholding agent customer or admin override"}}, nil
	}
	arMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable")
	if err != nil {
		return []accounting.Error{{Code: "validation_failed", Message: "Configure the accounts receivable mapping before posting receipts", Field: "accounts_receivable"}}, nil
	}
	var whtAccountID *uuid.UUID
	if whtCents > 0 {
		whtMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "withholding_receivable")
		if err != nil {
			return []accounting.Error{{Code: "validation_failed", Message: "Configure the withholding receivable mapping before posting receipts with withholding", Field: "withholding_receivable"}}, nil
		}
		whtAccountID = &whtMapping.AccountID
	}
	pendingAllocs, err := q.ListReceiptAllocations(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if lock {
		if err := lockAndCheckInvoicesForAllocations(ctx, q, companyID, cust.ID, pendingAllocs); err != nil {
			if issue, ok := toAccountingIssue(err); ok {
				return []accounting.Error{issue}, nil
			}
			return nil, err
		}
	}
	jLines := buildReceiptJournalLines(rct.AccountID, arMapping.AccountID, whtAccountID, rct.CustomerID, "DRAFT", receivedCents, whtCents, settledCents)
	return p.svc.accounting.ValidateDraftJournalLinesInTx(ctx, tx, companyID, rct.ReceiptDate.Time.Format(time.DateOnly), "receipt", jLines, lock)
}

func (p *receiptBatchProvider) PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) (accounting.BatchItemPostResult, error) {
	if role == "" {
		role = audit.ActorFrom(ctx).Role
	}
	doc, je, err := p.svc.postReceiptInTx(ctx, tx, companyID, userID, role, itemID, &batchID)
	if err != nil {
		return accounting.BatchItemPostResult{}, toAccountingErr(err)
	}
	return accounting.BatchItemPostResult{DocumentNumber: doc.ReceiptNumber, JournalEntry: je}, nil
}

// --- Credit Note Batch Provider ---

type creditNoteBatchProvider struct{ svc *Service }

func (p *creditNoteBatchProvider) ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]accounting.BatchItemSummary, error) {
	query := `SELECT id FROM partners.credit_notes WHERE company_id = $1 AND batch_id = $2 ORDER BY created_at, id`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := tx.Query(ctx, query, companyID, batchID)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	q := partnerssql.New(tx)
	items := make([]accounting.BatchItemSummary, 0, len(ids))
	for _, id := range ids {
		cn, err := q.GetCreditNote(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		lines, err := q.ListCreditNoteLines(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		pendingAllocs, err := q.ListCreditNoteAllocations(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		jLines, err := p.projectedLines(ctx, tx, q, companyID, cn, lines, pendingAllocs)
		if err != nil {
			return nil, err
		}
		preview, dTot, cTot, err := p.svc.previewJournalLines(ctx, tx, companyID, jLines)
		if err != nil {
			return nil, err
		}
		items = append(items, accounting.BatchItemSummary{
			ItemType:       "credit_note",
			ItemID:         cn.ID,
			DocumentNumber: cn.CreditNoteNumber,
			Date:           cn.CreditNoteDate.Time.Format(time.DateOnly),
			Reference:      cn.Reference,
			Status:         cn.Status,
			CreatedAt:      cn.CreatedAt.Time.UTC(),
			DebitTotal:     dTot,
			CreditTotal:    cTot,
			JournalEntryID: cn.JournalEntryID,
			PreviewLines:   preview,
		})
	}
	return items, nil
}

func (p *creditNoteBatchProvider) projectedLines(ctx context.Context, tx pgx.Tx, q *partnerssql.Queries, companyID uuid.UUID, cn partnerssql.CreditNoteRow, lineRows []partnerssql.CreditNoteLineRow, allocRows []partnerssql.AllocationRow) ([]accounting.NewJournalLine, error) {
	reinput := NewCreditNote{
		CustomerID: cn.CustomerID, OriginalInvoiceID: cn.OriginalInvoiceID,
		CreditNoteDate: cn.CreditNoteDate.Time.Format(time.DateOnly), Reason: cn.Reason,
		Reference: cn.Reference, Notes: cn.Notes,
		Lines:       make([]NewSalesInvoiceLine, 0, len(lineRows)),
		Allocations: make([]ProposedAllocation, 0, len(allocRows)),
	}
	for _, lr := range lineRows {
		reinput.Lines = append(reinput.Lines, NewSalesInvoiceLine{
			Description: lr.Description, Quantity: lr.Quantity, UnitPrice: lr.UnitPrice,
			AccountID: lr.AccountID, TaxRateID: lr.TaxRateID,
		})
	}
	for _, ar := range allocRows {
		reinput.Allocations = append(reinput.Allocations, ProposedAllocation{InvoiceID: ar.InvoiceID, Amount: ar.Amount})
	}
	prep, err := p.svc.prepareCreditNoteDraft(ctx, tx, q, companyID, reinput, false)
	if err != nil {
		return nil, toAccountingErr(err)
	}
	arMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable")
	if err != nil {
		return nil, nil
	}
	num := "DRAFT"
	if cn.CreditNoteNumber != nil {
		num = *cn.CreditNoteNumber
	}
	return buildCreditNoteJournalLines(arMapping.AccountID, cn.CustomerID, num, prep.preparedInvoice), nil
}

func (p *creditNoteBatchProvider) AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return setDocumentBatch(ctx, tx, "partners.credit_notes", "credit_note", "credit_note_batch_changed", companyID, userID, itemID, &batchID)
}

func (p *creditNoteBatchProvider) DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	return detachDocumentBatch(ctx, tx, "partners.credit_notes", "credit_note", "credit_note_batch_changed", companyID, userID, batchID, itemID)
}

func (p *creditNoteBatchProvider) ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]accounting.Error, error) {
	q := partnerssql.New(tx)
	cn, err := q.GetCreditNote(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if cn.Status != "draft" {
		return []accounting.Error{{Code: "conflict", Message: "Only draft credit notes can be posted"}}, nil
	}
	lineRows, err := q.ListCreditNoteLines(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	pendingAllocs, err := q.ListCreditNoteAllocations(ctx, companyID, itemID)
	if err != nil {
		return nil, err
	}
	if lock {
		if err := lockCreditNoteInvoices(ctx, q, companyID, cn.CustomerID, cn.OriginalInvoiceID, pendingAllocs); err != nil {
			if issue, ok := toAccountingIssue(err); ok {
				return []accounting.Error{issue}, nil
			}
			return nil, err
		}
	}
	reinput := NewCreditNote{
		CustomerID: cn.CustomerID, OriginalInvoiceID: cn.OriginalInvoiceID,
		CreditNoteDate: cn.CreditNoteDate.Time.Format(time.DateOnly), Reason: cn.Reason,
		Reference: cn.Reference, Notes: cn.Notes,
		Lines:       make([]NewSalesInvoiceLine, 0, len(lineRows)),
		Allocations: make([]ProposedAllocation, 0, len(pendingAllocs)),
	}
	for _, lr := range lineRows {
		reinput.Lines = append(reinput.Lines, NewSalesInvoiceLine{
			Description: lr.Description, Quantity: lr.Quantity, UnitPrice: lr.UnitPrice,
			AccountID: lr.AccountID, TaxRateID: lr.TaxRateID,
		})
	}
	for _, ar := range pendingAllocs {
		reinput.Allocations = append(reinput.Allocations, ProposedAllocation{InvoiceID: ar.InvoiceID, Amount: ar.Amount})
	}
	prep, err := p.svc.prepareCreditNoteDraft(ctx, tx, q, companyID, reinput, lock)
	if err != nil {
		if issue, ok := toAccountingIssue(err); ok {
			return []accounting.Error{issue}, nil
		}
		return nil, err
	}
	arMapping, err := p.svc.accounting.GetAccountMappingInTx(ctx, tx, companyID, "accounts_receivable")
	if err != nil {
		return []accounting.Error{{Code: "validation_failed", Message: "Configure the accounts receivable mapping before posting credit notes", Field: "accounts_receivable"}}, nil
	}
	jLines := buildCreditNoteJournalLines(arMapping.AccountID, cn.CustomerID, "DRAFT", prep.preparedInvoice)
	return p.svc.accounting.ValidateDraftJournalLinesInTx(ctx, tx, companyID, cn.CreditNoteDate.Time.Format(time.DateOnly), "credit_note", jLines, lock)
}

func (p *creditNoteBatchProvider) PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) (accounting.BatchItemPostResult, error) {
	if role == "" {
		role = audit.ActorFrom(ctx).Role
	}
	doc, je, err := p.svc.postCreditNoteInTx(ctx, tx, companyID, userID, role, itemID, &batchID)
	if err != nil {
		return accounting.BatchItemPostResult{}, toAccountingErr(err)
	}
	return accounting.BatchItemPostResult{DocumentNumber: doc.CreditNoteNumber, JournalEntry: je}, nil
}

var _ pgtype.Date
