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

const batchesPath = "/api/v1/journal-batches"

type batchPreviewLineResponse struct {
	AccountID   uuid.UUID  `json:"account_id"`
	AccountCode string     `json:"account_code"`
	AccountName string     `json:"account_name"`
	Debit       string     `json:"debit"`
	Credit      string     `json:"credit"`
	Description string     `json:"description"`
	PartnerID   *uuid.UUID `json:"partner_id,omitempty"`
}

type batchItemResponse struct {
	ItemType         string                     `json:"item_type"`
	ItemID           uuid.UUID                  `json:"item_id"`
	DocumentNumber   *string                    `json:"document_number"`
	Date             string                     `json:"date"`
	Reference        string                     `json:"reference"`
	Status           string                     `json:"status"`
	DebitTotal       string                     `json:"debit_total"`
	CreditTotal      string                     `json:"credit_total"`
	JournalEntryID   *uuid.UUID                 `json:"journal_entry_id,omitempty"`
	PreviewLines     []batchPreviewLineResponse `json:"preview_lines"`
	ValidationIssues []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Field   string `json:"field,omitempty"`
	} `json:"validation_issues"`
}

type journalBatchDetailResponse struct {
	ID           uuid.UUID           `json:"id"`
	BatchNumber  string              `json:"batch_number"`
	Name         string              `json:"name"`
	Status       string              `json:"status"`
	ControlTotal *string             `json:"control_total"`
	Version      int32               `json:"version"`
	EntryCount   int                 `json:"entry_count"`
	TotalDebit   string              `json:"total_debit"`
	TotalCredit  string              `json:"total_credit"`
	Items        []batchItemResponse `json:"items"`
}

func TestDocumentBatches(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "docbatch-admin@example.test")
	other, _ := f.admin(t, "docbatch-other@example.test")

	finance, financeID := f.user(t, "docbatch-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "docbatch-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	cash := createTestAccount(t, admin, "1010", "Cash", "asset", true)
	sales := createTestAccount(t, admin, "4000", "Sales Revenue", "revenue", true)
	exp := createTestAccount(t, admin, "5000", "Office Expense", "expense", true)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)

	fy := decode[struct {
		Periods []struct {
			ID uuid.UUID `json:"id"`
		} `json:"periods"`
	}](t, admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2047", "start_date": "2047-01-01", "end_date": "2047-12-31", "mode": "monthly",
	}, 201))

	cust := decode[customerResponse](t, admin.request(t, "POST", customersPath, map[string]any{"name": "Batch Buyer"}, 201))

	t.Run("realtime unaffected and voids work in both modes", func(t *testing.T) {
		invDraft := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": cust.ID, "invoice_date": "2047-01-10", "due_date": "2047-01-10",
			"lines": []map[string]any{{"description": "RT", "quantity": "1", "unit_price": "100.00", "account_id": sales.ID}},
		}, 201))
		invPosted := decode[invoiceResponse](t, finance.request(t, "POST", fmt.Sprintf("%s/%s/post", invoicesPath, invDraft.ID), nil, 200))
		require.Equal(t, "INV-000001", *invPosted.InvoiceNumber)

		// Switch to batch mode; single posting is refused 409 batch_mode_requires_batch, while void posts immediately.
		admin.request(t, "PATCH", "/api/v1/company", map[string]any{"posting_mode": "batch", "batch_requires_second_poster": false}, 200)

		inv2 := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": cust.ID, "invoice_date": "2047-01-12", "due_date": "2047-01-12",
			"lines": []map[string]any{{"description": "B", "quantity": "1", "unit_price": "50.00", "account_id": sales.ID}},
		}, 201))
		finance.failure(t, "POST", fmt.Sprintf("%s/%s/post", invoicesPath, inv2.ID), nil, 409, "batch_mode_requires_batch")

		rct := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
			"customer_id": cust.ID, "receipt_date": "2047-01-12", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "25.00",
		}, 201))
		finance.failure(t, "POST", fmt.Sprintf("%s/%s/post", receiptsPath, rct.ID), nil, 409, "batch_mode_requires_batch")

		cn := decode[creditNoteResponse](t, finance.request(t, "POST", creditNotesPath, map[string]any{
			"customer_id": cust.ID, "credit_note_date": "2047-01-12", "reason": "Rebate",
			"lines": []map[string]any{{"description": "CN", "quantity": "1", "unit_price": "10.00", "account_id": sales.ID}},
		}, 201))
		finance.failure(t, "POST", fmt.Sprintf("%s/%s/post", creditNotesPath, cn.ID), nil, 409, "batch_mode_requires_batch")

		// Voiding invPosted succeeds immediately even in batch mode.
		voided := decode[invoiceResponse](t, admin.request(t, "POST", fmt.Sprintf("%s/%s/void", invoicesPath, invPosted.ID), map[string]any{
			"reason": "Cancelled", "void_date": "2047-01-15",
		}, 200))
		require.Equal(t, "void", voided.Status)
		require.NotNil(t, voided.VoidEntryID)

		// Delete unused drafts so later number checks stay exact.
		finance.request(t, "DELETE", fmt.Sprintf("%s/%s", invoicesPath, inv2.ID), nil, 204)
		finance.request(t, "DELETE", fmt.Sprintf("%s/%s", receiptsPath, rct.ID), nil, 204)
		finance.request(t, "DELETE", fmt.Sprintf("%s/%s", creditNotesPath, cn.ID), nil, 204)
	})

	t.Run("mixed batch, invalid item blocks without consuming numbers, control total, second poster, concurrency, audit", func(t *testing.T) {
		// Create a batch with wrong control total first.
		batch := decode[journalBatchDetailResponse](t, finance.request(t, "POST", batchesPath, map[string]any{
			"name": "Mixed January Batch", "control_total": "999.00",
		}, 201))
		batchPath := fmt.Sprintf("%s/%s", batchesPath, batch.ID)

		// 1. Sales invoice (100.00) in Feb (which we'll close to test validation failure).
		invBad := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": cust.ID, "invoice_date": "2047-02-05", "due_date": "2047-02-05", "reference": "INV-FEB",
			"lines": []map[string]any{{"description": "Feb", "quantity": "1", "unit_price": "100.00", "account_id": sales.ID}},
		}, 201))
		// 2. Manual journal entry (40.00) in Jan.
		je := decode[struct {
			ID uuid.UUID `json:"id"`
		}](t, finance.request(t, "POST", "/api/v1/journal-entries", map[string]any{
			"entry_date": "2047-01-20", "description": "Manual adj",
			"lines": []map[string]any{
				{"account_id": exp.ID, "debit": "40.00", "credit": "0.00"},
				{"account_id": cash.ID, "debit": "0.00", "credit": "40.00"},
			},
		}, 201))
		// 3. Receipt (60.00) in Jan.
		rct := decode[receiptResponse](t, finance.request(t, "POST", receiptsPath, map[string]any{
			"customer_id": cust.ID, "receipt_date": "2047-01-21", "account_id": cash.ID,
			"payment_method": "cash", "amount_received": "60.00", "reference": "RCT-JAN",
		}, 201))
		// 4. Credit note (25.00) in Jan.
		cn := decode[creditNoteResponse](t, finance.request(t, "POST", creditNotesPath, map[string]any{
			"customer_id": cust.ID, "credit_note_date": "2047-01-22", "reason": "Credit", "reference": "CN-JAN",
			"lines": []map[string]any{{"description": "Adj", "quantity": "1", "unit_price": "25.00", "account_id": sales.ID}},
		}, 201))

		// Roles and cross-tenant isolation on /items
		platform.failure(t, "POST", batchPath+"/items", map[string]any{"item_type": "sales_invoice", "item_id": invBad.ID}, 403, "forbidden")
		other.failure(t, "POST", batchPath+"/items", map[string]any{"item_type": "sales_invoice", "item_id": invBad.ID}, 404, "not_found")

		// Attach all 4 items via POST /items
		for _, item := range []struct {
			kind string
			id   uuid.UUID
		}{
			{"sales_invoice", invBad.ID},
			{"journal_entry", je.ID},
			{"receipt", rct.ID},
			{"credit_note", cn.ID},
		} {
			finance.request(t, "POST", batchPath+"/items", map[string]any{"item_type": item.kind, "item_id": item.id}, 204)
		}

		// Batch with items cannot be deleted.
		finance.failure(t, "DELETE", batchPath, nil, 409, "conflict")

		// Close Feb 2047 period so invBad fails batch validation; posting must fail 422 and consume NO numbers.
		admin.request(t, "POST", fmt.Sprintf("/api/v1/fiscal-periods/%s/close", fy.Periods[1].ID), nil, 200)
		finance.failure(t, "POST", batchPath+"/post", nil, 422, "batch_validation_failed")

		// Remove invBad from batch, attach a valid Jan invoice (100.00).
		finance.request(t, "DELETE", fmt.Sprintf("%s/items/sales_invoice/%s", batchPath, invBad.ID), nil, 204)
		invGood := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
			"customer_id": cust.ID, "invoice_date": "2047-01-25", "due_date": "2047-01-25", "reference": "INV-JAN",
			"lines": []map[string]any{{"description": "Jan", "quantity": "1", "unit_price": "100.00", "account_id": sales.ID}},
		}, 201))
		finance.request(t, "POST", batchPath+"/items", map[string]any{"item_type": "sales_invoice", "item_id": invGood.ID}, 204)

		// Detail lists all 4 items with preview lines and total debit = 40 + 60 + 25 + 100 = 225.00.
		detail := decode[journalBatchDetailResponse](t, finance.request(t, "GET", batchPath, nil, 200))
		require.Equal(t, 4, detail.EntryCount)
		require.Equal(t, "225.00", detail.TotalDebit)
		require.Equal(t, "225.00", detail.TotalCredit)
		require.Len(t, detail.Items, 4)
		require.NotEmpty(t, detail.Items[0].PreviewLines)

		// Control total mismatch -> 422 control_total_mismatch
		finance.failure(t, "POST", batchPath+"/post", nil, 422, "control_total_mismatch")

		// Fix control total to 225.00.
		updated := decode[journalBatchDetailResponse](t, finance.request(t, "PATCH", batchPath, map[string]any{
			"control_total": "225.00", "version": detail.Version,
		}, 200))
		_ = updated

		// Enable second-poster requirement: finance (creator) gets 403 same_user_cannot_post; admin can post.
		admin.request(t, "PATCH", "/api/v1/company", map[string]any{"batch_requires_second_poster": true}, 200)
		finance.failure(t, "POST", batchPath+"/post", nil, 403, "same_user_cannot_post")

		// Concurrency on one batch: two admins post concurrently; exactly one gets 200, the other gets 409.
		admin2, admin2ID := f.user(t, "docbatch-admin2@example.test")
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
		require.Equal(t, 4, posted.EntryCount)
		require.Equal(t, "225.00", posted.TotalDebit)

		// Verify gap-free invoice number (INV-000002 since INV-000001 was posted in realtime above), RCT-000001, CN-000001.
		gotInv := decode[invoiceResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", invoicesPath, invGood.ID), nil, 200))
		require.Equal(t, "posted", gotInv.Status)
		require.Equal(t, "INV-000002", *gotInv.InvoiceNumber)
		gotRct := decode[receiptResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", receiptsPath, rct.ID), nil, 200))
		require.Equal(t, "posted", gotRct.Status)
		require.Equal(t, "RCT-000001", *gotRct.ReceiptNumber)
		gotCN := decode[creditNoteResponse](t, admin.request(t, "GET", fmt.Sprintf("%s/%s", creditNotesPath, cn.ID), nil, 200))
		require.Equal(t, "posted", gotCN.Status)
		require.Equal(t, "CN-000001", *gotCN.CreditNoteNumber)

		// Verify audit rows for document batch attachment/posting.
		var auditCount int
		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `
				SELECT count(*) FROM audit.audit_logs
				WHERE company_id = $1 AND action IN ('sales_invoice_batch_changed', 'receipt_batch_changed', 'credit_note_batch_changed')
			`, companyID).Scan(&auditCount)
		})
		require.NoError(t, err)
		require.GreaterOrEqual(t, auditCount, 4)
	})
}
