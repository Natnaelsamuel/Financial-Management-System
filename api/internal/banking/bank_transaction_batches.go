package banking

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
)

// RegisterBatchItemTypes registers bank_transaction with accounting's journal batch registry.
func RegisterBatchItemTypes(acct *accounting.Service, svc *Service) {
	if acct == nil || svc == nil {
		return
	}
	acct.RegisterBatchItemType("bank_transaction", &bankTransactionBatchProvider{svc: svc})
}

type bankTransactionBatchProvider struct{ svc *Service }

func (p *bankTransactionBatchProvider) ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]accounting.BatchItemSummary, error) {
	query := `SELECT ` + bankTxnColumns + ` FROM banking.bank_transactions WHERE company_id = $1 AND batch_id = $2 ORDER BY created_at, id`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := tx.Query(ctx, query, companyID, batchID)
	if err != nil {
		return nil, err
	}
	var txns []BankTransaction
	for rows.Next() {
		t, err := scanBankTxn(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		txns = append(txns, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	items := make([]accounting.BatchItemSummary, 0, len(txns))
	for _, txn := range txns {
		srcBank, err := getBankAccount(ctx, tx, companyID, txn.BankAccountID)
		if err != nil {
			return nil, err
		}
		var dstLedgerID uuid.UUID
		if txn.Kind == "transfer" && txn.ToBankAccountID != nil {
			dstBank, err := getBankAccount(ctx, tx, companyID, *txn.ToBankAccountID)
			if err != nil {
				return nil, err
			}
			dstLedgerID = dstBank.AccountID
		}
		num := "DRAFT"
		if txn.Number != nil {
			num = *txn.Number
		}
		jLines := buildBankTxnJournalLines(txn, srcBank.AccountID, dstLedgerID, num)
		preview := p.previewLines(ctx, tx, companyID, jLines)
		items = append(items, accounting.BatchItemSummary{
			ItemType:       "bank_transaction",
			ItemID:         txn.ID,
			DocumentNumber: txn.Number,
			Date:           txn.TxnDate,
			Reference:      txn.Reference,
			Status:         txn.Status,
			CreatedAt:      txn.CreatedAt.UTC(),
			DebitTotal:     txn.Amount,
			CreditTotal:    txn.Amount,
			JournalEntryID: txn.JournalEntryID,
			PreviewLines:   preview,
		})
	}
	return items, nil
}

func (p *bankTransactionBatchProvider) previewLines(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, lines []accounting.NewJournalLine) []accounting.BatchItemPreviewLine {
	preview := make([]accounting.BatchItemPreviewLine, 0, len(lines))
	acctCache := make(map[uuid.UUID]accounting.Account, len(lines))
	for _, l := range lines {
		acct, ok := acctCache[l.AccountID]
		if !ok {
			if a, err := p.svc.accounting.GetAccountInTx(ctx, tx, companyID, l.AccountID); err == nil {
				acct = a
				acctCache[l.AccountID] = a
			}
		}
		dStr, cStr := "0.00", "0.00"
		if l.Debit != nil && *l.Debit != "" {
			dStr = *l.Debit
		}
		if l.Credit != nil && *l.Credit != "" {
			cStr = *l.Credit
		}
		preview = append(preview, accounting.BatchItemPreviewLine{
			AccountID:   l.AccountID,
			AccountCode: acct.Code,
			AccountName: acct.Name,
			Debit:       dStr,
			Credit:      cStr,
			Description: l.Memo,
		})
	}
	return preview
}

func (p *bankTransactionBatchProvider) AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	before, err := getBankTxnForUpdate(ctx, tx, companyID, itemID)
	if err != nil {
		return toAccountingErr(err)
	}
	if before.Status != "draft" {
		return accounting.Error{Code: "conflict", Message: "Only draft bank transactions can be added to a batch"}
	}
	if before.BatchID != nil && *before.BatchID == batchID {
		return nil
	}
	if before.BatchID != nil {
		return accounting.Error{Code: "conflict", Message: "Bank transaction already belongs to another batch"}
	}
	row := tx.QueryRow(ctx, `UPDATE banking.bank_transactions SET batch_id = $3, updated_at = now() WHERE company_id = $1 AND id = $2 RETURNING `+bankTxnColumns, companyID, itemID, batchID)
	after, err := scanBankTxn(row)
	if err != nil {
		return err
	}
	return recordBankTxnAudit(ctx, tx, companyID, userID, audit.ActorFrom(ctx).Role, itemID, "bank_transaction_batch_changed", bankTxnSnapshot(before), bankTxnSnapshot(after))
}

func (p *bankTransactionBatchProvider) DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	before, err := getBankTxnForUpdate(ctx, tx, companyID, itemID)
	if err != nil {
		return toAccountingErr(err)
	}
	if before.BatchID == nil || *before.BatchID != batchID {
		return accounting.Error{Code: "not_found", Message: "Bank transaction is not in this batch"}
	}
	if before.Status != "draft" {
		return accounting.Error{Code: "conflict", Message: "Only draft bank transactions can be removed from a batch"}
	}
	row := tx.QueryRow(ctx, `UPDATE banking.bank_transactions SET batch_id = NULL, updated_at = now() WHERE company_id = $1 AND id = $2 RETURNING `+bankTxnColumns, companyID, itemID)
	after, err := scanBankTxn(row)
	if err != nil {
		return err
	}
	return recordBankTxnAudit(ctx, tx, companyID, userID, audit.ActorFrom(ctx).Role, itemID, "bank_transaction_batch_changed", bankTxnSnapshot(before), bankTxnSnapshot(after))
}

func (p *bankTransactionBatchProvider) ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]accounting.Error, error) {
	txn, err := getBankTxn(ctx, tx, companyID, itemID)
	if err != nil {
		return nil, toAccountingErr(err)
	}
	if txn.Status != "draft" {
		return []accounting.Error{{Code: "conflict", Message: "Only draft bank transactions can be posted"}}, nil
	}
	srcBank, dstBank, err := p.svc.validateBankTxnAccounts(ctx, tx, companyID, txn.Kind, txn.BankAccountID, txn.CounterAcctID, txn.ToBankAccountID, lock)
	if err != nil {
		if issue, ok := toAccountingIssue(err); ok {
			return []accounting.Error{issue}, nil
		}
		return nil, err
	}
	jLines := buildBankTxnJournalLines(txn, srcBank.AccountID, dstBank.AccountID, "DRAFT")
	return p.svc.accounting.ValidateDraftJournalLinesInTx(ctx, tx, companyID, txn.TxnDate, "bank_transaction", jLines, lock)
}

func (p *bankTransactionBatchProvider) PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) (accounting.BatchItemPostResult, error) {
	if role == "" {
		role = audit.ActorFrom(ctx).Role
	}
	doc, je, err := p.svc.postBankTransactionInTx(ctx, tx, companyID, userID, role, itemID, &batchID)
	if err != nil {
		return accounting.BatchItemPostResult{}, toAccountingErr(err)
	}
	return accounting.BatchItemPostResult{DocumentNumber: doc.Number, JournalEntry: je}, nil
}

func toAccountingErr(err error) error {
	var issue Error
	if errors.As(err, &issue) {
		return accounting.Error{Code: issue.Code, Message: issue.Message, Field: issue.Field}
	}
	return err
}

func toAccountingIssue(err error) (accounting.Error, bool) {
	var issue Error
	if errors.As(err, &issue) {
		return accounting.Error{Code: issue.Code, Message: issue.Message, Field: issue.Field}, true
	}
	return accounting.Error{}, false
}
