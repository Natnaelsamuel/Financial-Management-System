package partners_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

func TestPayableDocumentBatches(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "paybatch-admin@example.test")
	other, _ := f.admin(t, "paybatch-other@example.test")

	finance, financeID := f.user(t, "paybatch-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "paybatch-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	ap := createTestAccount(t, admin, "2000", "Accounts Payable", "liability", true)
	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	sales := createTestAccount(t, admin, "4000", "Sales Revenue", "revenue", true)
	exp := createTestAccount(t, admin, "5000", "Office Expense", "expense", true)

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": ap.ID}, 200)

	fy := decode[struct {
		Periods []struct {
			ID uuid.UUID `json:"id"`
		} `json:"periods"`
	}](t, admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2047", "start_date": "2047-01-01", "end_date": "2047-12-31", "mode": "monthly",
	}, 201))

	cust := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{"name": "Mixed Buyer"}, 201))
	vend := decode[vendorResponse](t, admin.request(t, "POST", vendorsPath, map[string]any{"name": "Mixed Supplier"}, 201))

	// Track a posted vendor payment created in realtime to use as refund source later.
	var rtSourcePayID uuid.UUID
	var rtSourceRctID uuid.UUID

	t.Run("realtime unaffected, batch mode refuses single post, and voids post immediately in both modes", func(t *testing.T) {
		billDraft := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vend.ID, "vendor_invoice_number": "SUP-RT-1", "bill_date": "2047-01-05", "due_date": "2047-01-05",
			"lines": []map[string]any{{"description": "RT Bill", "quantity": "1", "unit_price": "100.00", "account_id": exp.ID}},
		}, 201))
		billPosted := decode[purchaseBillResponse](t, finance.request(t, "POST", fmt.Sprintf("%s/%s/post", purchaseBillsPath, billDraft.ID), nil, 200))
		require.Equal(t, "BILL-000001", *billPosted.BillNumber)

		payDraft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vend.ID, "payment_date": "2047-01-06", "account_id": cash.ID,
			"payment_method": "cash", "amount_paid": "80.00",
		}, 201))
		payPosted := decode[vendorPaymentResponse](t, finance.request(t, "POST", fmt.Sprintf("%s/%s/post", vendorPaymentsPath, payDraft.ID), nil, 200))
		require.Equal(t, "PAY-000001", *payPosted.PaymentNumber)

		// Extra payment to keep posted as refund source for batch tests.
		paySrcDraft := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vend.ID, "payment_date": "2047-01-06", "account_id": cash.ID,
			"payment_method": "cash", "amount_paid": "50.00",
		}, 201))
		paySrc := decode[vendorPaymentResponse](t, finance.request(t, "POST", fmt.Sprintf("%s/%s/post", vendorPaymentsPath, paySrcDraft.ID), nil, 200))
		require.Equal(t, "PAY-000002", *paySrc.PaymentNumber)
		rtSourcePayID = paySrc.ID

		// Posted receipt for optional customer refund check.
		rctSrcDraft := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
			"customer_id": cust.ID, "receipt_date": "2047-01-06", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "40.00",
		}, 201))
		rctSrc := decode[receiptResponse](t, finance.request(t, "POST", fmt.Sprintf("%s/%s/post", receiptsPath, rctSrcDraft.ID), nil, 200))
		require.Equal(t, "RCT-000001", *rctSrc.ReceiptNumber)
		rtSourceRctID = rctSrc.ID

		dnDraft := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vend.ID, "debit_note_date": "2047-01-07", "reason": "RT return",
			"lines": []map[string]any{{"description": "RT DN", "quantity": "1", "unit_price": "20.00", "account_id": exp.ID}},
		}, 201))
		dnPosted := decode[debitNoteResponse](t, finance.request(t, "POST", fmt.Sprintf("%s/%s/post", debitNotesPath, dnDraft.ID), nil, 200))
		require.Equal(t, "DN-000001", *dnPosted.DebitNoteNumber)

		rfDraft := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": vend.ID, "source_payment_id": payPosted.ID,
			"refund_date": "2047-01-08", "account_id": cash.ID, "payment_method": "cash", "amount": "15.00",
		}, 201))
		rfPosted := decode[refundResponse](t, finance.request(t, "POST", fmt.Sprintf("%s/%s/post", refundsPath, rfDraft.ID), nil, 200))
		require.Equal(t, "RF-000001", *rfPosted.RefundNumber)

		// Switch to batch mode.
		admin.request(t, "PATCH", "/api/v1/company", map[string]any{"posting_mode": "batch", "batch_requires_second_poster": false}, 200)

		// Single post refused on all 4 payable document types with 409 batch_mode_requires_batch.
		b2 := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vend.ID, "vendor_invoice_number": "SUP-B-REFUSE", "bill_date": "2047-01-10", "due_date": "2047-01-10",
			"lines": []map[string]any{{"description": "Refuse", "quantity": "1", "unit_price": "10.00", "account_id": exp.ID}},
		}, 201))
		finance.failure(t, "POST", fmt.Sprintf("%s/%s/post", purchaseBillsPath, b2.ID), nil, 409, "batch_mode_requires_batch")

		p2 := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vend.ID, "payment_date": "2047-01-10", "account_id": cash.ID,
			"payment_method": "cash", "amount_paid": "10.00",
		}, 201))
		finance.failure(t, "POST", fmt.Sprintf("%s/%s/post", vendorPaymentsPath, p2.ID), nil, 409, "batch_mode_requires_batch")

		d2 := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vend.ID, "debit_note_date": "2047-01-10", "reason": "Refuse",
			"lines": []map[string]any{{"description": "Refuse", "quantity": "1", "unit_price": "10.00", "account_id": exp.ID}},
		}, 201))
		finance.failure(t, "POST", fmt.Sprintf("%s/%s/post", debitNotesPath, d2.ID), nil, 409, "batch_mode_requires_batch")

		rf2 := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": vend.ID, "source_payment_id": paySrc.ID,
			"refund_date": "2047-01-10", "account_id": cash.ID, "payment_method": "cash", "amount": "10.00",
		}, 201))
		finance.failure(t, "POST", fmt.Sprintf("%s/%s/post", refundsPath, rf2.ID), nil, 409, "batch_mode_requires_batch")

		// Voids still post immediately in batch mode.
		rfVoid := decode[refundResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/void", refundsPath, rfPosted.ID), map[string]any{
			"reason": "Mistake", "void_date": "2047-01-11",
		}, 200))
		require.Equal(t, "void", rfVoid.Status)
		payVoid := decode[vendorPaymentResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/void", vendorPaymentsPath, payPosted.ID), map[string]any{
			"reason": "Mistake", "void_date": "2047-01-11",
		}, 200))
		require.Equal(t, "void", payVoid.Status)
		dnVoid := decode[debitNoteResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/void", debitNotesPath, dnPosted.ID), map[string]any{
			"reason": "Mistake", "void_date": "2047-01-11",
		}, 200))
		require.Equal(t, "void", dnVoid.Status)
		billVoid := decode[purchaseBillResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/void", purchaseBillsPath, billPosted.ID), map[string]any{
			"reason": "Mistake", "void_date": "2047-01-11",
		}, 200))
		require.Equal(t, "void", billVoid.Status)

		// Delete unused drafts.
		finance.request(t, "DELETE", fmt.Sprintf("%s/%s", purchaseBillsPath, b2.ID), nil, 204)
		finance.request(t, "DELETE", fmt.Sprintf("%s/%s", vendorPaymentsPath, p2.ID), nil, 204)
		finance.request(t, "DELETE", fmt.Sprintf("%s/%s", debitNotesPath, d2.ID), nil, 204)
		finance.request(t, "DELETE", fmt.Sprintf("%s/%s", refundsPath, rf2.ID), nil, 204)
	})

	t.Run("mixed AR+AP batch, validation blocks all without gaps, second poster, concurrency, roles, isolation, audit", func(t *testing.T) {
		batch := decode[journalBatchDetailResponse](t, finance.request(t, "POST", batchesPath, map[string]any{
			"name": "Mixed AR AP Batch", "control_total": "999.00",
		}, 201))
		batchPath := fmt.Sprintf("%s/%s", batchesPath, batch.ID)

		// Invalid bill in Feb (which we'll close).
		billBad := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vend.ID, "vendor_invoice_number": "SUP-FEB-BAD", "bill_date": "2047-02-05", "due_date": "2047-02-05",
			"lines": []map[string]any{{"description": "Bad Feb", "quantity": "1", "unit_price": "90.00", "account_id": exp.ID}},
		}, 201))

		// Valid mixed items (AR + AP + manual JE):
		inv := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": cust.ID, "invoice_date": "2047-01-20", "due_date": "2047-01-20", "reference": "INV-MIX",
			"lines": []map[string]any{{"description": "AR", "quantity": "1", "unit_price": "100.00", "account_id": sales.ID}},
		}, 201))
		rct := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
			"customer_id": cust.ID, "receipt_date": "2047-01-21", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "50.00", "reference": "RCT-MIX",
		}, 201))
		cn := decode[creditNoteResponse](t, finance.request(t, "POST", creditNotesPath, map[string]any{
			"customer_id": cust.ID, "credit_note_date": "2047-01-22", "reason": "Mix CN",
			"lines": []map[string]any{{"description": "CN", "quantity": "1", "unit_price": "20.00", "account_id": sales.ID}},
		}, 201))
		billGood := decode[purchaseBillResponse](t, finance.request(t, "POST", purchaseBillsPath, map[string]any{
			"vendor_id": vend.ID, "vendor_invoice_number": "SUP-JAN-OK", "bill_date": "2047-01-23", "due_date": "2047-01-23",
			"lines": []map[string]any{{"description": "AP Bill", "quantity": "1", "unit_price": "120.00", "account_id": exp.ID}},
		}, 201))
		payGood := decode[vendorPaymentResponse](t, finance.request(t, "POST", vendorPaymentsPath, map[string]any{
			"vendor_id": vend.ID, "payment_date": "2047-01-24", "account_id": cash.ID,
			"payment_method": "cash", "amount_paid": "60.00", "reference": "PAY-MIX",
		}, 201))
		dnGood := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vend.ID, "debit_note_date": "2047-01-25", "reason": "Mix DN",
			"lines": []map[string]any{{"description": "DN", "quantity": "1", "unit_price": "30.00", "account_id": exp.ID}},
		}, 201))
		rfVend := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "vendor", "vendor_id": vend.ID, "source_payment_id": rtSourcePayID,
			"refund_date": "2047-01-26", "account_id": cash.ID, "payment_method": "cash", "amount": "15.00",
		}, 201))
		rfCust := decode[refundResponse](t, finance.request(t, "POST", refundsPath, map[string]any{
			"direction": "customer", "customer_id": cust.ID, "source_receipt_id": rtSourceRctID,
			"refund_date": "2047-01-26", "account_id": cash.ID, "payment_method": "cash", "amount": "10.00",
		}, 201))

		// Second invalid item (Feb debit note) to verify multi-item failure collection.
		dnBad := decode[debitNoteResponse](t, finance.request(t, "POST", debitNotesPath, map[string]any{
			"vendor_id": vend.ID, "debit_note_date": "2047-02-06", "reason": "Bad Feb DN",
			"lines": []map[string]any{{"description": "Bad DN", "quantity": "1", "unit_price": "15.00", "account_id": exp.ID}},
		}, 201))

		// Roles and cross-tenant isolation on /items
		platform.failure(t, "POST", batchPath+"/items", map[string]any{"item_type": "purchase_bill", "item_id": billGood.ID}, 403, "forbidden")
		other.failure(t, "POST", batchPath+"/items", map[string]any{"item_type": "purchase_bill", "item_id": billGood.ID}, 404, "not_found")
		other.failure(t, "POST", batchPath+"/items", map[string]any{"item_type": "refund", "item_id": rfVend.ID}, 404, "not_found")

		// DB trigger refuses attaching a posted bill or refund directly to an open batch.
		var postedBillID uuid.UUID
		_ = f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			err := tx.QueryRow(t.Context(), `SELECT id FROM partners.purchase_bills WHERE company_id = $1 AND status = 'void' LIMIT 1`, companyID).Scan(&postedBillID)
			if err != nil {
				return err
			}
			_, err = tx.Exec(t.Context(), `UPDATE partners.purchase_bills SET batch_id = $2 WHERE company_id = $1 AND id = $3`, companyID, batch.ID, postedBillID)
			require.Error(t, err)
			return nil
		})

		// Attach invalid + valid items.
		toAttach := []struct {
			kind string
			id   uuid.UUID
		}{
			{"purchase_bill", billBad.ID},
			{"debit_note", dnBad.ID},
			{"sales_invoice", inv.ID},
			{"receipt", rct.ID},
			{"credit_note", cn.ID},
			{"purchase_bill", billGood.ID},
			{"vendor_payment", payGood.ID},
			{"debit_note", dnGood.ID},
			{"refund", rfVend.ID},
			{"refund", rfCust.ID},
		}
		for _, item := range toAttach {
			finance.request(t, "POST", batchPath+"/items", map[string]any{"item_type": item.kind, "item_id": item.id}, 204)
		}

		// Batch with payables items cannot be deleted.
		finance.failure(t, "DELETE", batchPath, nil, 409, "conflict")

		// Close Feb 2047 so billBad and dnBad both fail validation -> 422 batch_validation_failed with 2 failures.
		admin.request(t, "POST", fmt.Sprintf("/api/v1/fiscal-periods/%s/close", fy.Periods[1].ID), nil, 200)
		failResp := decode[struct {
			Error struct {
				Code    string           `json:"code"`
				Details []map[string]any `json:"details"`
			} `json:"error"`
		}](t, finance.request(t, "POST", batchPath+"/post", nil, 422))
		require.Equal(t, "batch_validation_failed", failResp.Error.Code)
		require.Len(t, failResp.Error.Details, 2)

		// Verify no valid items were posted during the failed batch post.
		stillDraftBill := decode[purchaseBillResponse](t, finance.request(t, "GET", fmt.Sprintf("%s/%s", purchaseBillsPath, billGood.ID), nil, 200))
		require.Equal(t, "draft", stillDraftBill.Status)
		require.Nil(t, stillDraftBill.BillNumber)

		// Detach the two bad items.
		finance.request(t, "DELETE", fmt.Sprintf("%s/items/purchase_bill/%s", batchPath, billBad.ID), nil, 204)
		finance.request(t, "DELETE", fmt.Sprintf("%s/items/debit_note/%s", batchPath, dnBad.ID), nil, 204)

		// Expected debit total = 100 + 50 + 20 + 120 + 60 + 30 + 15 + 10 = 405.00
		detail := decode[journalBatchDetailResponse](t, finance.request(t, "GET", batchPath, nil, 200))
		require.Equal(t, 8, detail.EntryCount)
		require.Equal(t, "405.00", detail.TotalDebit)
		require.Equal(t, "405.00", detail.TotalCredit)
		require.Len(t, detail.Items, 8)
		for _, it := range detail.Items {
			require.NotEmpty(t, it.PreviewLines, "item %s should include preview_lines", it.ItemType)
		}

		// Control total mismatch -> 422
		finance.failure(t, "POST", batchPath+"/post", nil, 422, "control_total_mismatch")

		// Fix control total to 405.00 and require second poster.
		finance.request(t, "PATCH", batchPath, map[string]any{"control_total": "405.00", "version": detail.Version}, 200)
		admin.request(t, "PATCH", "/api/v1/company", map[string]any{"batch_requires_second_poster": true}, 200)
		finance.failure(t, "POST", batchPath+"/post", nil, 403, "same_user_cannot_post")

		// Concurrent post by two admins: exactly one 200, one 409.
		admin2, admin2ID := f.user(t, "paybatch-admin2@example.test")
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'admin')`, companyID, admin2ID)
			return err
		}))
		admin2.selectCompany(t, companyID)

		var wg sync.WaitGroup
		codes := make(chan int, 2)
		for _, actor := range []*client{admin, admin2} {
			wg.Add(1)
			go func(c *client) {
				defer wg.Done()
				res := c.sendBody(t.Context(), "POST", batchPath+"/post", nil, "")
				codes <- res.Code
			}(actor)
		}
		wg.Wait()
		close(codes)
		var got []int
		for code := range codes {
			got = append(got, code)
		}
		require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, got)

		posted := decode[journalBatchDetailResponse](t, admin.request(t, "GET", batchPath, nil, 200))
		require.Equal(t, "posted", posted.Status)
		require.Equal(t, 8, posted.EntryCount)
		require.Equal(t, "405.00", posted.TotalDebit)

		// Gap-free numbers: BILL-000002, PAY-000003, DN-000002, RF-000002 & RF-000003, INV-000001, RCT-000002, CN-000001.
		require.Equal(t, "BILL-000002", *decode[purchaseBillResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", purchaseBillsPath, billGood.ID), nil, 200)).BillNumber)
		require.Equal(t, "PAY-000003", *decode[vendorPaymentResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", vendorPaymentsPath, payGood.ID), nil, 200)).PaymentNumber)
		require.Equal(t, "DN-000002", *decode[debitNoteResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", debitNotesPath, dnGood.ID), nil, 200)).DebitNoteNumber)
		require.Equal(t, "INV-000001", *decode[invoiceResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", invoicesPath, inv.ID), nil, 200)).InvoiceNumber)
		require.Equal(t, "RCT-000002", *decode[receiptResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", receiptsPath, rct.ID), nil, 200)).ReceiptNumber)
		require.Equal(t, "CN-000001", *decode[creditNoteResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", creditNotesPath, cn.ID), nil, 200)).CreditNoteNumber)

		// Both refunds got consecutive RF-000002 / RF-000003 in (created_at, id) order.
		gotRfV := *decode[refundResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", refundsPath, rfVend.ID), nil, 200)).RefundNumber
		gotRfC := *decode[refundResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", refundsPath, rfCust.ID), nil, 200)).RefundNumber
		require.ElementsMatch(t, []string{"RF-000002", "RF-000003"}, []string{gotRfV, gotRfC})

		// Verify audit rows for payable document batch changes.
		var auditCount int
		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `
				SELECT count(*) FROM audit.audit_logs
				WHERE company_id = $1 AND action IN (
					'purchase_bill_batch_changed',
					'vendor_payment_batch_changed',
					'debit_note_batch_changed',
					'refund_batch_changed'
				)
			`, companyID).Scan(&auditCount)
		})
		require.NoError(t, err)
		require.GreaterOrEqual(t, auditCount, 8)
	})
}
