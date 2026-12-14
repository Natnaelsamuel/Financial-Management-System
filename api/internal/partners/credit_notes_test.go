package partners_test

import (
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const creditNotesPath = "/api/v1/credit-notes"

type creditNoteResponse struct {
	ID                uuid.UUID             `json:"id"`
	CompanyID         uuid.UUID             `json:"company_id"`
	CustomerID        uuid.UUID             `json:"customer_id"`
	OriginalInvoiceID *uuid.UUID            `json:"original_invoice_id"`
	CreditNoteNumber  *string               `json:"credit_note_number"`
	NumberSeq         *int64                `json:"number_seq"`
	CreditNoteDate    string                `json:"credit_note_date"`
	Reason            string                `json:"reason"`
	Status            string                `json:"status"`
	Subtotal          string                `json:"subtotal"`
	VATTotal          string                `json:"vat_total"`
	Total             string                `json:"total"`
	JournalEntryID    *uuid.UUID            `json:"journal_entry_id"`
	VoidEntryID       *uuid.UUID            `json:"void_entry_id"`
	Version           int32                 `json:"version"`
	AmountAllocated   string                `json:"amount_allocated"`
	UnappliedAmount   string                `json:"unapplied_amount"`
	Lines             []invoiceLineResponse `json:"lines"`
	Allocations       []allocationResponse  `json:"allocations"`
}

type creditNotePage struct {
	Items    []creditNoteResponse `json:"items"`
	Page     int32                `json:"page"`
	PageSize int32                `json:"page_size"`
}

func TestCreditNotes(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "cn-admin@example.test")
	other, _ := f.admin(t, "cn-other@example.test")

	finance, financeID := f.user(t, "cn-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "cn-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	ar := createTestAccount(t, admin, "1200", "Accounts Receivable", "asset", true)
	vatOut := createTestAccount(t, admin, "2100", "VAT Output", "liability", true)
	rev := createTestAccount(t, admin, "4100", "Sales Revenue", "revenue", true)

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)
	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2045", "start_date": "2045-01-01", "end_date": "2045-12-31", "mode": "monthly",
	}, 201)

	vat15 := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15%", "rate": "15", "kind": "vat", "applies_to": "sales", "account_id": vatOut.ID,
	}, 201))

	cust := decode[customerResponse](t, finance.request(t, "POST", customersPath, map[string]any{
		"name": "Credit Note Buyer",
	}, 201))

	invDraft := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath, map[string]any{
		"customer_id": cust.ID, "invoice_date": "2045-01-10",
		"lines": []map[string]any{{"description": "Goods", "quantity": "2", "unit_price": "100.00", "account_id": rev.ID, "tax_rate_id": vat15.ID}},
	}, 201))
	inv := decode[invoiceResponse](t, finance.request(t, "POST", invoicesPath+"/"+invDraft.ID.String()+"/post", nil, 200))
	require.Equal(t, "230.00", inv.Total)

	t.Run("post, VAT reversal entry, partial allocation, over-credit limit, and void rules", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", creditNotesPath, nil, 401)
		platform.failure(t, "GET", creditNotesPath, nil, 403, "forbidden")

		// Reason required
		finance.failure(t, "POST", creditNotesPath, map[string]any{
			"customer_id": cust.ID, "credit_note_date": "2045-01-15", "reason": "   ",
			"lines": []map[string]any{{"description": "Return", "quantity": "1", "unit_price": "100.00", "account_id": rev.ID, "tax_rate_id": vat15.ID}},
		}, 400, "validation_failed")

		// Create draft credit note linked to inv for 100.00 + 15.00 VAT = 115.00, allocating 80.00 to inv
		createRes := finance.request(t, "POST", creditNotesPath, map[string]any{
			"customer_id":         cust.ID,
			"original_invoice_id": inv.ID,
			"credit_note_date":    "2045-01-15",
			"reason":              "Damaged unit",
			"lines": []map[string]any{
				{"description": "Returned unit", "quantity": "1", "unit_price": "100.00", "account_id": rev.ID, "tax_rate_id": vat15.ID},
			},
			"allocations": []map[string]any{{"invoice_id": inv.ID, "amount": "80.00"}},
		}, 201)
		draft := decode[creditNoteResponse](t, createRes)
		require.Equal(t, "100.00", draft.Subtotal)
		require.Equal(t, "15.00", draft.VATTotal)
		require.Equal(t, "115.00", draft.Total)
		assertCreditNoteAudit(t, f, companyID, createRes, "credit_note_created", draft.ID)

		// Post credit note -> CN-000001
		postRes := finance.request(t, "POST", creditNotesPath+"/"+draft.ID.String()+"/post", nil, 200)
		posted := decode[creditNoteResponse](t, postRes)
		require.Equal(t, "posted", posted.Status)
		require.Equal(t, "CN-000001", *posted.CreditNoteNumber)
		require.Equal(t, "80.00", posted.AmountAllocated)
		require.Equal(t, "35.00", posted.UnappliedAmount)
		assertCreditNoteAudit(t, f, companyID, postRes, "credit_note_posted", draft.ID)

		// Journal entry: debit rev 100, debit vatOut 15, credit AR 115 with partner_id
		je := decode[accounting.JournalEntryDetail](t, finance.request(t, "GET", "/api/v1/journal-entries/"+posted.JournalEntryID.String(), nil, 200))
		require.Equal(t, "credit_note", je.SourceType)
		require.Equal(t, "115.00", je.TotalDebit)
		require.Equal(t, "115.00", je.TotalCredit)
		require.Len(t, je.Lines, 3)
		require.Equal(t, rev.ID, je.Lines[0].AccountID)
		require.Equal(t, "100.00", je.Lines[0].Debit)
		require.Equal(t, vatOut.ID, je.Lines[1].AccountID)
		require.Equal(t, "15.00", je.Lines[1].Debit)
		require.Equal(t, ar.ID, je.Lines[2].AccountID)
		require.Equal(t, "115.00", je.Lines[2].Credit)
		require.Equal(t, &cust.ID, je.Lines[2].PartnerID)

		// Customer balance: invoice 230 - 80 = 150 outstanding, unapplied credit 35, net = 115
		bal := decode[customerBalanceResponse](t, finance.request(t, "GET", customersPath+"/"+cust.ID.String()+"/balance", nil, 200))
		require.Equal(t, "150.00", bal.InvoicesOutstanding)
		require.Equal(t, "35.00", bal.UnappliedCredits)
		require.Equal(t, "115.00", bal.NetBalance)

		// Second credit note linked to inv exceeding remaining (230 - 115 = 115) is rejected
		finance.failure(t, "POST", creditNotesPath, map[string]any{
			"customer_id": cust.ID, "original_invoice_id": inv.ID, "credit_note_date": "2045-01-16", "reason": "Over-credit",
			"lines": []map[string]any{{"description": "Over", "quantity": "1", "unit_price": "100.01", "account_id": rev.ID, "tax_rate_id": vat15.ID}},
		}, 409, "conflict")

		// Void refused while active allocation exists; Finance gets 403
		finance.failure(t, "POST", creditNotesPath+"/"+posted.ID.String()+"/void", map[string]any{
			"reason": "No perm", "void_date": "2045-01-17",
		}, 403, "forbidden")
		admin.failure(t, "POST", creditNotesPath+"/"+posted.ID.String()+"/void", map[string]any{
			"reason": "Has allocation", "void_date": "2045-01-17",
		}, 409, "conflict")

		// Post-posting allocation of remaining 35.00 to inv
		afterAlloc := decode[creditNoteResponse](t, finance.request(t, "POST", creditNotesPath+"/"+posted.ID.String()+"/allocations", map[string]any{
			"invoice_id": inv.ID, "amount": "35.00",
		}, 200))
		require.Equal(t, "115.00", afterAlloc.AmountAllocated)
		require.Equal(t, "0.00", afterAlloc.UnappliedAmount)

		// Reverse both allocations, then void succeeds
		for _, a := range afterAlloc.Allocations {
			finance.request(t, "DELETE", allocationsPath+"/"+a.ID.String(), nil, 200)
		}
		voidRes := admin.request(t, "POST", creditNotesPath+"/"+posted.ID.String()+"/void", map[string]any{
			"reason": "Issued in error", "void_date": "2045-01-18",
		}, 200)
		voided := decode[creditNoteResponse](t, voidRes)
		require.Equal(t, "void", voided.Status)
		require.NotNil(t, voided.VoidEntryID)
		assertCreditNoteAudit(t, f, companyID, voidRes, "credit_note_voided", posted.ID)

		// Cross-tenant isolation
		other.failure(t, "GET", creditNotesPath+"/"+posted.ID.String(), nil, 404, "not_found")
		otherList := decode[creditNotePage](t, other.request(t, "GET", creditNotesPath+"?company_id="+companyID.String(), nil, 200))
		require.Empty(t, otherList.Items)
	})

	t.Run("standalone credit note and concurrent numbering", func(t *testing.T) {
		const n = 10
		drafts := make([]uuid.UUID, n)
		for i := range n {
			d := decode[creditNoteResponse](t, finance.request(t, "POST", creditNotesPath, map[string]any{
				"customer_id": cust.ID, "credit_note_date": "2045-01-20", "reason": "Goodwill",
				"lines": []map[string]any{{"description": "Credit", "quantity": "1", "unit_price": "10.00", "account_id": rev.ID}},
			}, 201))
			drafts[i] = d.ID
		}
		var wg sync.WaitGroup
		seqs := make([]int64, n)
		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				res := finance.send(t.Context(), "POST", creditNotesPath+"/"+drafts[idx].String()+"/post", nil)
				require.Equal(t, 200, res.Code, res.Body.String())
				p := decode[creditNoteResponse](t, res)
				seqs[idx] = *p.NumberSeq
			}(i)
		}
		wg.Wait()
		seen := make(map[int64]bool, n)
		var minSeq, maxSeq int64 = 1<<62 - 1, 0
		for _, s := range seqs {
			require.False(t, seen[s])
			seen[s] = true
			if s < minSeq {
				minSeq = s
			}
			if s > maxSeq {
				maxSeq = s
			}
		}
		require.Equal(t, int64(n-1), maxSeq-minSeq)
	})
}

func assertCreditNoteAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
	t.Helper()
	var count int
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FROM audit.audit_logs
			WHERE company_id = $1 AND request_id = $2 AND action = $3 AND entity_type = 'credit_note' AND entity_id = $4
		`, companyID, response.Header().Get("X-Request-ID"), action, entityID).Scan(&count)
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
