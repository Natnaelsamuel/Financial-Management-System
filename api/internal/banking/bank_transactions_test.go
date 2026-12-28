package banking_test

import (
	"fmt"
	"sort"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const bankTxnsPath = "/api/v1/bank-transactions"

type bankTxnResponse struct {
	ID              uuid.UUID  `json:"id"`
	CompanyID       uuid.UUID  `json:"company_id"`
	Kind            string     `json:"kind"`
	BankAccountID   uuid.UUID  `json:"bank_account_id"`
	CounterAcctID   *uuid.UUID `json:"counter_account_id"`
	ToBankAccountID *uuid.UUID `json:"to_bank_account_id"`
	TxnDate         string     `json:"txn_date"`
	Amount          string     `json:"amount"`
	Reference       string     `json:"reference"`
	Description     string     `json:"description"`
	Number          *string    `json:"number"`
	NumberSeq       *int64     `json:"number_seq"`
	Status          string     `json:"status"`
	JournalEntryID  *uuid.UUID `json:"journal_entry_id"`
	BatchID         *uuid.UUID `json:"batch_id"`
	Version         int32      `json:"version"`
	VoidReason      *string    `json:"void_reason"`
	VoidEntryID     *uuid.UUID `json:"void_entry_id"`
}

type bankTxnPage struct {
	Items    []bankTxnResponse `json:"items"`
	Page     int32             `json:"page"`
	PageSize int32             `json:"page_size"`
}

type jeResponse struct {
	ID         uuid.UUID `json:"id"`
	SourceType string    `json:"source_type"`
	Status     string    `json:"status"`
	Lines      []struct {
		AccountID uuid.UUID `json:"account_id"`
		Debit     string    `json:"debit"`
		Credit    string    `json:"credit"`
	} `json:"lines"`
}

func TestBankTransactions(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "btxn-admin@example.test")
	other, otherCompanyID := f.admin(t, "btxn-other@example.test")

	finance, financeID := f.user(t, "btxn-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	createAcct := func(c *client, code, name, typ, subtype string, postable bool) uuid.UUID {
		body := map[string]any{"code": code, "name": name, "type": typ, "is_postable": postable}
		if subtype != "" {
			body["subtype"] = subtype
		}
		return decode[idResult](t, c.request(t, "POST", "/api/v1/accounts", body, 201)).ID
	}
	createBank := func(c *client, name, kind string, acctID uuid.UUID) uuid.UUID {
		return decode[bankAccountResponse](t, c.request(t, "POST", bankAccountsPath, map[string]any{
			"name": name, "kind": kind, "account_id": acctID,
		}, 201)).ID
	}

	bankGL1 := createAcct(admin, "1020", "CBE Checking", "asset", "bank", true)
	bankGL2 := createAcct(admin, "1021", "Awash Checking", "asset", "bank", true)
	cashGL := createAcct(admin, "1010", "Petty Cash", "asset", "cash", true)
	arGL := createAcct(admin, "1200", "Accounts Receivable", "asset", "accounts_receivable", true)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": arGL}, 200)
	interestGL := createAcct(admin, "4200", "Interest Income", "revenue", "", true)
	feeGL := createAcct(admin, "5100", "Bank Fees", "expense", "", true)
	equityGL := createAcct(admin, "3010", "Owner Equity", "equity", "", true)
	headerGL := createAcct(admin, "5000", "Expenses", "expense", "", false)

	cbe := createBank(admin, "CBE Main", "bank", bankGL1)
	awash := createBank(admin, "Awash Main", "bank", bankGL2)
	petty := createBank(admin, "Petty Cash", "cash", cashGL)

	// FY 2026 monthly, close January to test period_closed
	fy := decode[struct {
		Periods []struct {
			ID     uuid.UUID `json:"id"`
			Number int       `json:"number"`
		} `json:"periods"`
	}](t, admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2026", "start_date": "2026-01-01", "end_date": "2026-12-31", "mode": "monthly",
	}, 201))
	janPeriodID := fy.Periods[0].ID
	admin.request(t, "POST", "/api/v1/fiscal-periods/"+janPeriodID.String()+"/close", nil, 200)

	t.Run("create, edit, delete draft, deactivation block, and audit", func(t *testing.T) {
		draft := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
			"kind":               "deposit",
			"bank_account_id":    cbe,
			"counter_account_id": interestGL,
			"txn_date":           "2026-02-05",
			"amount":             "250.50",
			"reference":          "INT-01",
			"description":        "February interest",
		}, 201))
		require.Equal(t, "draft", draft.Status)
		require.Equal(t, "250.50", draft.Amount)
		require.Nil(t, draft.Number)

		// Deactivation of bank account blocked while draft exists
		admin.failure(t, "POST", bankAccountsPath+"/"+cbe.String()+"/deactivate", nil, 409, "conflict")

		// Edit draft
		updated := decode[bankTxnResponse](t, finance.request(t, "PUT", bankTxnsPath+"/"+draft.ID.String(), map[string]any{
			"version":            1,
			"kind":               "deposit",
			"bank_account_id":    cbe,
			"counter_account_id": interestGL,
			"txn_date":           "2026-02-06",
			"amount":             "300.00",
			"reference":          "INT-02",
			"description":        "Updated interest",
		}, 200))
		require.Equal(t, int32(2), updated.Version)
		require.Equal(t, "300.00", updated.Amount)

		// Stale version fails
		finance.failure(t, "PUT", bankTxnsPath+"/"+draft.ID.String(), map[string]any{
			"version":            1,
			"kind":               "deposit",
			"bank_account_id":    cbe,
			"counter_account_id": interestGL,
			"txn_date":           "2026-02-06",
			"amount":             "300.00",
		}, 409, "version_conflict")

		// Delete draft
		finance.request(t, "DELETE", bankTxnsPath+"/"+draft.ID.String(), nil, 204)
		finance.failure(t, "GET", bankTxnsPath+"/"+draft.ID.String(), nil, 404, "not_found")

		// Audit rows exist for create, update, delete
		auditRes := decode[struct {
			Items []struct {
				Action string `json:"action"`
			} `json:"items"`
		}](t, admin.request(t, "GET", "/api/v1/audit-logs?entity_type=bank_transaction&entity_id="+draft.ID.String(), nil, 200))
		actions := make([]string, 0, len(auditRes.Items))
		for _, item := range auditRes.Items {
			actions = append(actions, item.Action)
		}
		require.Contains(t, actions, "bank_transaction_created")
		require.Contains(t, actions, "bank_transaction_updated")
		require.Contains(t, actions, "bank_transaction_deleted")
	})

	t.Run("validation rejects invalid counter accounts, same-account transfer, and bad amounts", func(t *testing.T) {
		// Control account refused as counter
		finance.failure(t, "POST", bankTxnsPath, map[string]any{
			"kind": "deposit", "bank_account_id": cbe, "counter_account_id": arGL,
			"txn_date": "2026-02-10", "amount": "100.00",
		}, 400, "validation_failed")
		// Bank-linked account refused as counter
		finance.failure(t, "POST", bankTxnsPath, map[string]any{
			"kind": "withdrawal", "bank_account_id": cbe, "counter_account_id": bankGL2,
			"txn_date": "2026-02-10", "amount": "100.00",
		}, 400, "validation_failed")
		// Header account refused
		finance.failure(t, "POST", bankTxnsPath, map[string]any{
			"kind": "withdrawal", "bank_account_id": cbe, "counter_account_id": headerGL,
			"txn_date": "2026-02-10", "amount": "100.00",
		}, 400, "validation_failed")
		// Same-account transfer refused
		finance.failure(t, "POST", bankTxnsPath, map[string]any{
			"kind": "transfer", "bank_account_id": cbe, "to_bank_account_id": cbe,
			"txn_date": "2026-02-10", "amount": "100.00",
		}, 400, "validation_failed")
		// Zero/negative amounts refused
		finance.failure(t, "POST", bankTxnsPath, map[string]any{
			"kind": "deposit", "bank_account_id": cbe, "counter_account_id": interestGL,
			"txn_date": "2026-02-10", "amount": "0.00",
		}, 400, "validation_failed")
		finance.failure(t, "POST", bankTxnsPath, map[string]any{
			"kind": "deposit", "bank_account_id": cbe, "counter_account_id": interestGL,
			"txn_date": "2026-02-10", "amount": "-10.00",
		}, 400, "validation_failed")
	})

	t.Run("post deposit, withdrawal, transfer, reverse/copy refused, closed period consumes no number, void keeps number", func(t *testing.T) {
		// Closed period draft fails on post and consumes no number
		closedDraft := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
			"kind": "deposit", "bank_account_id": cbe, "counter_account_id": interestGL,
			"txn_date": "2026-01-15", "amount": "50.00",
		}, 201))
		finance.failure(t, "POST", bankTxnsPath+"/"+closedDraft.ID.String()+"/post", nil, 409, "period_closed")
		finance.request(t, "DELETE", bankTxnsPath+"/"+closedDraft.ID.String(), nil, 204)

		// Deposit gets DEP-000001 (no gap from failed post!)
		depDraft := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
			"kind": "deposit", "bank_account_id": cbe, "counter_account_id": interestGL,
			"txn_date": "2026-02-10", "amount": "1000.00", "reference": "DEP-REF",
		}, 201))
		dep := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+depDraft.ID.String()+"/post", nil, 200))
		require.Equal(t, "posted", dep.Status)
		require.NotNil(t, dep.Number)
		require.Equal(t, "DEP-000001", *dep.Number)
		require.NotNil(t, dep.JournalEntryID)

		depJE := decode[jeResponse](t, finance.request(t, "GET", "/api/v1/journal-entries/"+dep.JournalEntryID.String(), nil, 200))
		require.Equal(t, "bank_transaction", depJE.SourceType)
		require.Len(t, depJE.Lines, 2)
		for _, l := range depJE.Lines {
			if l.AccountID == bankGL1 {
				require.Equal(t, "1000.00", l.Debit)
			} else {
				require.Equal(t, interestGL, l.AccountID)
				require.Equal(t, "1000.00", l.Credit)
			}
		}

		// Reverse & copy on journal entry refused with managed_by_document
		admin.failure(t, "POST", "/api/v1/journal-entries/"+dep.JournalEntryID.String()+"/reverse", map[string]any{
			"reason": "Direct reverse should fail",
		}, 409, "managed_by_document")
		admin.failure(t, "POST", "/api/v1/journal-entries/"+dep.JournalEntryID.String()+"/copy", nil, 409, "managed_by_document")

		// Withdrawal gets WDL-000001
		wdlDraft := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
			"kind": "withdrawal", "bank_account_id": cbe, "counter_account_id": feeGL,
			"txn_date": "2026-02-11", "amount": "75.25",
		}, 201))
		wdl := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+wdlDraft.ID.String()+"/post", nil, 200))
		require.Equal(t, "WDL-000001", *wdl.Number)
		wdlJE := decode[jeResponse](t, finance.request(t, "GET", "/api/v1/journal-entries/"+wdl.JournalEntryID.String(), nil, 200))
		for _, l := range wdlJE.Lines {
			if l.AccountID == feeGL {
				require.Equal(t, "75.25", l.Debit)
			} else {
				require.Equal(t, bankGL1, l.AccountID)
				require.Equal(t, "75.25", l.Credit)
			}
		}

		// Transfer gets TRF-000001 (bank -> cash allowed!)
		trfDraft := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
			"kind": "transfer", "bank_account_id": cbe, "to_bank_account_id": petty,
			"txn_date": "2026-02-12", "amount": "200.00",
		}, 201))
		trf := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+trfDraft.ID.String()+"/post", nil, 200))
		require.Equal(t, "TRF-000001", *trf.Number)
		trfJE := decode[jeResponse](t, finance.request(t, "GET", "/api/v1/journal-entries/"+trf.JournalEntryID.String(), nil, 200))
		for _, l := range trfJE.Lines {
			if l.AccountID == cashGL {
				require.Equal(t, "200.00", l.Debit)
			} else {
				require.Equal(t, bankGL1, l.AccountID)
				require.Equal(t, "200.00", l.Credit)
			}
		}

		// Filters
		onlyTrf := decode[bankTxnPage](t, finance.request(t, "GET", bankTxnsPath+"?kind=transfer&bank_account_id="+petty.String(), nil, 200))
		require.Len(t, onlyTrf.Items, 1)
		require.Equal(t, trf.ID, onlyTrf.Items[0].ID)

		// Finance cannot void
		finance.failure(t, "POST", bankTxnsPath+"/"+dep.ID.String()+"/void", map[string]any{
			"reason": "Finance attempt",
		}, 403, "forbidden")

		// Admin voids deposit, keeps DEP-000001
		voided := decode[bankTxnResponse](t, admin.request(t, "POST", bankTxnsPath+"/"+dep.ID.String()+"/void", map[string]any{
			"reason": "Entered in error", "void_date": "2026-02-15",
		}, 200))
		require.Equal(t, "void", voided.Status)
		require.Equal(t, "DEP-000001", *voided.Number)
		require.NotNil(t, voided.VoidEntryID)
		admin.failure(t, "POST", bankTxnsPath+"/"+dep.ID.String()+"/void", map[string]any{
			"reason": "Double void",
		}, 409, "conflict")

		// Cross-tenant isolation
		other.failure(t, "GET", bankTxnsPath+"/"+dep.ID.String(), nil, 404, "not_found")
		other.failure(t, "POST", bankTxnsPath+"/"+wdl.ID.String()+"/void", map[string]any{"reason": "Hack"}, 404, "not_found")
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: otherCompanyID.String()}, func(tx pgx.Tx) error {
			var count int
			require.NoError(t, tx.QueryRow(t.Context(), `SELECT count(*) FROM banking.bank_transactions WHERE company_id = $1`, companyID).Scan(&count))
			require.Equal(t, 0, count)
			return nil
		}))
	})

	t.Run("20 concurrent posts produce gap-free numbers", func(t *testing.T) {
		const n = 20
		ids := make([]uuid.UUID, n)
		for i := range n {
			ids[i] = decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
				"kind": "deposit", "bank_account_id": awash, "counter_account_id": equityGL,
				"txn_date": "2026-03-01", "amount": "10.00", "reference": fmt.Sprintf("CONC-%02d", i+1),
			}, 201)).ID
		}
		var wg sync.WaitGroup
		seqs := make([]int64, n)
		errs := make([]error, n)
		for i, id := range ids {
			wg.Add(1)
			go func(idx int, txnID uuid.UUID) {
				defer wg.Done()
				res := finance.send(t.Context(), "POST", bankTxnsPath+"/"+txnID.String()+"/post", nil)
				if res.Code != 200 {
					errs[idx] = fmt.Errorf("status %d: %s", res.Code, res.Body.String())
					return
				}
				var out bankTxnResponse
				if err := decodeJSON(res.Body.Bytes(), &out); err != nil {
					errs[idx] = err
					return
				}
				seqs[idx] = *out.NumberSeq
			}(i, id)
		}
		wg.Wait()
		for _, err := range errs {
			require.NoError(t, err)
		}
		sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
		// DEP-000001 was already used above, so concurrent posts must be 2..21 with zero gaps!
		for i := range n {
			require.Equal(t, int64(2+i), seqs[i])
		}
	})

	t.Run("batch mode refuses single post and mixed batch posts atomically", func(t *testing.T) {
		admin.request(t, "PATCH", "/api/v1/company", map[string]any{"posting_mode": "batch"}, 200)
		defer admin.request(t, "PATCH", "/api/v1/company", map[string]any{"posting_mode": "realtime"}, 200)

		draft := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
			"kind": "withdrawal", "bank_account_id": awash, "counter_account_id": feeGL,
			"txn_date": "2026-04-01", "amount": "25.00", "description": "Batch fee",
		}, 201))
		finance.failure(t, "POST", bankTxnsPath+"/"+draft.ID.String()+"/post", nil, 409, "batch_mode_requires_batch")

		batch := decode[idResult](t, finance.request(t, "POST", "/api/v1/journal-batches", map[string]any{
			"name": "Mixed Bank Batch",
		}, 201))
		je := decode[idResult](t, finance.request(t, "POST", "/api/v1/journal-entries", map[string]any{
			"entry_date":    "2026-04-01",
			"description":   "Manual JE in batch",
			"save_as_draft": true,
			"batch_id":      batch.ID,
			"lines": []map[string]any{
				{"account_id": feeGL, "debit": "15.00"},
				{"account_id": equityGL, "credit": "15.00"},
			},
		}, 201))
		_ = je

		finance.request(t, "POST", "/api/v1/journal-batches/"+batch.ID.String()+"/items", map[string]any{
			"item_type": "bank_transaction", "item_id": draft.ID,
		}, 204)
		finance.request(t, "POST", "/api/v1/journal-batches/"+batch.ID.String()+"/post", nil, 200)

		posted := decode[bankTxnResponse](t, finance.request(t, "GET", bankTxnsPath+"/"+draft.ID.String(), nil, 200))
		require.Equal(t, "posted", posted.Status)
		require.Equal(t, "WDL-000002", *posted.Number)

		// Void still works immediately in batch mode
		voided := decode[bankTxnResponse](t, admin.request(t, "POST", bankTxnsPath+"/"+draft.ID.String()+"/void", map[string]any{
			"reason": "Void in batch mode", "void_date": "2026-04-02",
		}, 200))
		require.Equal(t, "void", voided.Status)
	})
}
