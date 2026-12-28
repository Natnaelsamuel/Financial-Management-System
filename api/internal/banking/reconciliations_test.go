package banking_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/banking"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

type recCandidate struct {
	Type            string     `json:"type"`
	ID              uuid.UUID  `json:"id"`
	Date            string     `json:"date"`
	Number          string     `json:"number"`
	Description     string     `json:"description"`
	Source          string     `json:"source"`
	SignedAmount    string     `json:"signed_amount"`
	Ticked          bool       `json:"ticked"`
	StatementLineID *uuid.UUID `json:"statement_line_id"`
}

type recDetail struct {
	ID                     uuid.UUID      `json:"id"`
	CompanyID              uuid.UUID      `json:"company_id"`
	BankAccountID          uuid.UUID      `json:"bank_account_id"`
	ReconciliationNumber   *string        `json:"reconciliation_number"`
	StatementID            *uuid.UUID     `json:"statement_id"`
	StatementDate          string         `json:"statement_date"`
	StatementEndingBalance string         `json:"statement_ending_balance"`
	BeginningBalance       string         `json:"beginning_balance"`
	Status                 string         `json:"status"`
	Version                int32          `json:"version"`
	UndoReason             string         `json:"undo_reason"`
	ClearedTotal           string         `json:"cleared_total"`
	ClearedBalance         string         `json:"cleared_balance"`
	Difference             string         `json:"difference"`
	TickedCount            int            `json:"ticked_count"`
	UntickedCount          int            `json:"unticked_count"`
	Candidates             []recCandidate `json:"candidates"`
}

type errorEnvelope struct {
	Error struct {
		Code    string           `json:"code"`
		Message string           `json:"message"`
		Details []map[string]any `json:"details"`
	} `json:"error"`
}

func newFullFixture(t *testing.T) fixture {
	t.Helper()
	raw, ownerURL := dbtest.OpenWithOwner(t, 4)
	pool, err := db.Open(t.Context(), raw.Config().ConnString())
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	owner, err := pgx.Connect(t.Context(), ownerURL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = owner.Close(context.Background()) })

	mail := make(mailInbox, 1)
	logger := slog.New(slog.DiscardHandler)
	companies := company.NewService(pool, false)
	users := auth.NewService(pool, []byte("banking-rec-test-signing-key-for-users"), true, mail, companies, "https://example.test")
	router := httpapi.New(logger, pool.Ping)
	sessions := auth.NewHandler(users, logger)
	sessions.Register(router)
	companyHandler := company.NewHandler(companies, sessions, users, mail, logger)
	companyHandler.Register(router)
	companyHandler.RegisterAudit(router, audit.NewHandler(pool, logger))

	acctSvc := accounting.NewService(pool, companies,
		accounting.WithTaxRateUsageChecker(partners.IsTaxRateUsed),
		accounting.WithLinkedAccountChecker(banking.IsAccountLinked),
		accounting.WithClearedLineChecker(banking.FindClearedReconciliations),
		accounting.WithBankPostingGuard(banking.CheckBankPostingDate),
	)
	accounting.NewHandler(acctSvc, logger).Register(router, sessions.Authenticate, companyHandler)

	partnerSvc := partners.NewService(pool, companies, acctSvc)
	partners.RegisterBatchItemTypes(acctSvc, partnerSvc)
	partners.NewHandler(partnerSvc, logger).Register(router, sessions.Authenticate, companyHandler)

	bankSvc := banking.NewService(pool, companies, acctSvc)
	banking.RegisterBatchItemTypes(acctSvc, bankSvc)
	banking.NewHandler(bankSvc, logger).Register(router, sessions.Authenticate, companyHandler)

	return fixture{pool: pool, owner: owner, router: router, mail: mail, acctSvc: acctSvc, bankSvc: bankSvc}
}

func (c *client) failureWithDetails(t *testing.T, method, path string, body any, wantStatus int, wantCode string) errorEnvelope {
	t.Helper()
	res := c.request(t, method, path, body, wantStatus)
	var env errorEnvelope
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &env))
	require.Equal(t, wantCode, env.Error.Code, "body: %s", res.Body.String())
	return env
}

func TestReconciliations(t *testing.T) {
	f := newFullFixture(t)
	admin, companyID := f.admin(t, "rec-admin@example.test")
	other, otherCompanyID := f.admin(t, "rec-other@example.test")

	finance, financeID := f.user(t, "rec-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	// Fiscal year 2026
	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2026", "start_date": "2026-01-01", "end_date": "2026-12-31", "mode": "monthly",
	}, 201)

	createAcct := func(code, name, acctType, subtype string) uuid.UUID {
		body := map[string]any{
			"code": code, "name": name, "type": acctType, "is_postable": true,
		}
		if subtype != "" {
			body["subtype"] = subtype
		}
		return decode[idResult](t, admin.request(t, "POST", "/api/v1/accounts", body, 201)).ID
	}
	bankGL := createAcct("1020", "CBE Checking", "asset", "bank")
	arGL := createAcct("1200", "Accounts Receivable", "asset", "accounts_receivable")
	apGL := createAcct("2010", "Accounts Payable", "liability", "accounts_payable")
	equityGL := createAcct("3010", "Owner Equity", "equity", "")
	revGL := createAcct("4010", "Service Revenue", "revenue", "")
	expGL := createAcct("5010", "Bank Fees", "expense", "")

	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": arGL}, 200)
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_payable", map[string]any{"account_id": apGL}, 200)

	cbe := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "CBE Main", "kind": "bank", "account_id": bankGL,
	}, 201)).ID

	// Opening ledger balance on 2026-01-31: 1000.00
	admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
		"entry_date":  "2026-01-31",
		"description": "Opening bank funding",
		"lines": []map[string]any{
			{"account_id": bankGL, "debit": "1000.00"},
			{"account_id": equityGL, "credit": "1000.00"},
		},
	}, 201)

	// Activate reconciliation setup at 2026-01-31 with start balance 1050.00 and outstanding payment 50.00 -> diff 0.00
	admin.request(t, "PUT", bankAccountsPath+"/"+cbe.String()+"/reconciliation-setup", map[string]any{
		"start_date": "2026-01-31", "start_balance": "1050.00",
	}, 200)
	openingItem := decode[openingItemResponse](t, admin.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/opening-items", map[string]any{
		"kind": "outstanding_payment", "item_date": "2026-01-29", "reference": "CHK-9", "description": "Prior check", "amount": "50.00",
	}, 201))
	admin.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliation-setup/activate", nil, 200)

	// Post February transactions:
	// 1. Bank deposit: +300.00 on 2026-02-05
	dep := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
		"kind": "deposit", "bank_account_id": cbe, "counter_account_id": revGL,
		"txn_date": "2026-02-05", "amount": "300.00", "reference": "DEP-REF", "description": "Deposit 1",
	}, 201))
	dep = decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+dep.ID.String()+"/post", nil, 200))

	// 2. Customer receipt: +200.00 on 2026-02-10
	cust := decode[idResult](t, admin.request(t, "POST", "/api/v1/customers", map[string]any{
		"name": "Acme Client", "payment_terms_days": 30,
	}, 201)).ID
	rct := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, finance.request(t, "POST", "/api/v1/receipts", map[string]any{
		"customer_id": cust, "receipt_date": "2026-02-10", "account_id": bankGL,
		"payment_method": "bank_transfer", "amount_received": "200.00", "reference": "RCT-REF",
	}, 201))
	finance.request(t, "POST", "/api/v1/receipts/"+rct.ID.String()+"/post", nil, 200)

	// 3. Vendor payment: -120.00 on 2026-02-12
	vend := decode[idResult](t, admin.request(t, "POST", "/api/v1/vendors", map[string]any{
		"name": "Abay Supply", "payment_terms_days": 30,
	}, 201)).ID
	pay := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, finance.request(t, "POST", "/api/v1/vendor-payments", map[string]any{
		"vendor_id": vend, "payment_date": "2026-02-12", "account_id": bankGL,
		"payment_method": "bank_transfer", "amount_paid": "120.00", "reference": "PAY-REF",
	}, 201))
	finance.request(t, "POST", "/api/v1/vendor-payments/"+pay.ID.String()+"/post", nil, 200)

	// 4. Manual entry + its reversal on 2026-02-15 / 2026-02-16 (reversal pair should be pre-ticked!)
	manualJE := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, finance.request(t, "POST", "/api/v1/journal-entries", map[string]any{
		"entry_date":  "2026-02-15",
		"description": "Erroneous fee",
		"lines": []map[string]any{
			{"account_id": expGL, "debit": "15.00"},
			{"account_id": bankGL, "credit": "15.00"},
		},
	}, 201))
	revJE := decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, admin.request(t, "POST", "/api/v1/journal-entries/"+manualJE.ID.String()+"/reverse", map[string]any{
		"reversal_date": "2026-02-16", "reason": "Entered twice",
	}, 201))

	// Find journal line IDs for our bank transactions / receipt / vendor payment / manual pair
	findLineID := func(entryID uuid.UUID) uuid.UUID {
		var lineID uuid.UUID
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `
				SELECT id FROM accounting.journal_lines
				WHERE company_id = $1 AND entry_id = $2 AND account_id = $3`,
				companyID, entryID, bankGL,
			).Scan(&lineID)
		}))
		return lineID
	}
	depLineID := findLineID(*dep.JournalEntryID)
	manualLineID := findLineID(manualJE.ID)
	revLineID := findLineID(revJE.ID)

	var rctJEID, payJEID uuid.UUID
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		require.NoError(t, tx.QueryRow(t.Context(), `SELECT journal_entry_id FROM partners.receipts WHERE id = $1`, rct.ID).Scan(&rctJEID))
		require.NoError(t, tx.QueryRow(t.Context(), `SELECT journal_entry_id FROM partners.vendor_payments WHERE id = $1`, pay.ID).Scan(&payJEID))
		return nil
	}))
	rctLineID := findLineID(rctJEID)
	payLineID := findLineID(payJEID)

	// 5. Uncleared withdrawal on 2026-02-20: -40.00 (will remain unticked in Feb reconciliation)
	wdl := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
		"kind": "withdrawal", "bank_account_id": cbe, "counter_account_id": expGL,
		"txn_date": "2026-02-20", "amount": "40.00", "description": "Uncleared fee",
	}, 201))
	wdl = decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+wdl.ID.String()+"/post", nil, 200))
	wdlLineID := findLineID(*wdl.JournalEntryID)

	// Create draft reconciliation for Feb 2026.
	// Beginning balance = 1050.00
	// Cleared items we'll tick: openingItem (-50.00), dep (+300.00), rct (+200.00), pay (-120.00), reversal pair (-15.00 + 15.00)
	// Expected ending balance = 1050.00 - 50.00 + 300.00 + 200.00 - 120.00 = 1380.00
	// Proof: ledger balance as of 2026-02-28 = 1000 + 300 + 200 - 120 - 15 + 15 - 40 = 1340.00
	//        statement ending balance (1380.00) + uncleared (-40.00) = 1340.00!

	// Date before start_date refused
	finance.failure(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-01-30", "statement_ending_balance": "1050.00",
	}, 400, "validation_failed")

	rec := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-02-28", "statement_ending_balance": "1380.00",
	}, 201))
	require.Equal(t, "draft", rec.Status)
	require.Equal(t, "1050.00", rec.BeginningBalance)
	require.Equal(t, "1380.00", rec.StatementEndingBalance)
	require.Equal(t, "0.00", rec.ClearedTotal)
	require.Equal(t, "330.00", rec.Difference)
	require.Equal(t, 2, rec.TickedCount, "reversal pair should be pre-ticked")
	require.Equal(t, 5, rec.UntickedCount)

	// Confirm the exact reversal pair is pre-ticked
	tickedIDs := map[uuid.UUID]bool{}
	for _, cand := range rec.Candidates {
		if cand.Ticked {
			tickedIDs[cand.ID] = true
		}
	}
	require.True(t, tickedIDs[manualLineID])
	require.True(t, tickedIDs[revLineID])

	// Second draft on same bank account refused
	finance.failure(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-02-28", "statement_ending_balance": "1380.00",
	}, 409, "conflict")

	// Cross-tenant isolation
	other.failure(t, "GET", "/api/v1/reconciliations/"+rec.ID.String(), nil, 404, "not_found")
	other.failure(t, "PUT", "/api/v1/reconciliations/"+rec.ID.String(), map[string]any{
		"version": rec.Version, "statement_date": "2026-02-28", "statement_ending_balance": "1380.00",
	}, 404, "not_found")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: otherCompanyID.String()}, func(tx pgx.Tx) error {
		var count int
		require.NoError(t, tx.QueryRow(t.Context(), `SELECT count(*) FROM banking.reconciliations WHERE company_id = $1`, companyID).Scan(&count))
		require.Equal(t, 0, count)
		return nil
	}))

	// Update draft header with stale version refused, then valid version succeeds
	finance.failure(t, "PUT", "/api/v1/reconciliations/"+rec.ID.String(), map[string]any{
		"version": rec.Version + 5, "statement_date": "2026-02-28", "statement_ending_balance": "1380.00",
	}, 409, "version_conflict")
	rec = decode[recDetail](t, finance.request(t, "PUT", "/api/v1/reconciliations/"+rec.ID.String(), map[string]any{
		"version": rec.Version, "statement_date": "2026-02-28", "statement_ending_balance": "1380.00",
	}, 200))
	require.Equal(t, int32(2), rec.Version)

	// Cannot complete with nonzero difference
	finance.failure(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/complete", nil, 409, "conflict")

	// Tick opening item + deposit + receipt + vendor payment
	rec = decode[recDetail](t, finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/items", map[string]any{
		"tick": []map[string]any{
			{"type": "opening_item", "id": openingItem.ID},
			{"type": "journal_line", "id": depLineID},
			{"type": "journal_line", "id": rctLineID},
			{"type": "journal_line", "id": payLineID},
		},
	}, 200))
	require.Equal(t, "330.00", rec.ClearedTotal)
	require.Equal(t, "1380.00", rec.ClearedBalance)
	require.Equal(t, "0.00", rec.Difference)
	require.Equal(t, 6, rec.TickedCount)
	require.Equal(t, 1, rec.UntickedCount)

	// Raw SQL trigger backstop: cannot reverse an entry with actively cleared line
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `
			UPDATE accounting.journal_entries SET reversed_by_entry_id = $2 WHERE company_id = $1 AND id = $3`,
			companyID, revJE.ID, *dep.JournalEntryID,
		)
		return err
	})
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "55000", pgErr.Code)

	// Concurrent completion test: two completions race on the same draft -> exactly one wins
	var wg sync.WaitGroup
	var wins, conflicts atomic.Int32
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := finance.send(t.Context(), "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/complete", nil)
			switch res.Code {
			case http.StatusOK:
				wins.Add(1)
			case http.StatusConflict:
				conflicts.Add(1)
			default:
				t.Errorf("unexpected status %d: %s", res.Code, res.Body.String())
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), wins.Load())
	require.Equal(t, int32(1), conflicts.Load())

	rec = decode[recDetail](t, finance.request(t, "GET", "/api/v1/reconciliations/"+rec.ID.String(), nil, 200))
	require.Equal(t, "completed", rec.Status)
	require.NotNil(t, rec.ReconciliationNumber)
	require.Equal(t, "REC-000001", *rec.ReconciliationNumber)

	// Proof: ledger balance as of 2026-02-28 == statement ending balance + uncleared items (-40.00)
	bal := decode[struct {
		Balance string `json:"balance"`
	}](t, finance.request(t, "GET", bankAccountsPath+"/"+cbe.String()+"/balance?as_of=2026-02-28", nil, 200))
	require.Equal(t, "1340.00", bal.Balance)

	// Voids of cleared receipt, vendor payment, and bank transaction are refused with 409 has_cleared_bank_lines and REC-000001 in details
	rctErr := admin.failureWithDetails(t, "POST", "/api/v1/receipts/"+rct.ID.String()+"/void", map[string]any{"reason": "bad", "void_date": "2026-02-20"}, 409, "has_cleared_bank_lines")
	require.NotEmpty(t, rctErr.Error.Details)
	payErr := admin.failureWithDetails(t, "POST", "/api/v1/vendor-payments/"+pay.ID.String()+"/void", map[string]any{"reason": "bad", "void_date": "2026-02-20"}, 409, "has_cleared_bank_lines")
	require.NotEmpty(t, payErr.Error.Details)
	btErr := admin.failureWithDetails(t, "POST", bankTxnsPath+"/"+dep.ID.String()+"/void", map[string]any{"reason": "bad", "void_date": "2026-02-20"}, 409, "has_cleared_bank_lines")
	require.NotEmpty(t, btErr.Error.Details)

	// Raw SQL immutability backstops on completed reconciliation & items
	err = f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `DELETE FROM banking.reconciliations WHERE company_id = $1 AND id = $2`, companyID, rec.ID)
		return err
	})
	require.Error(t, err)
	err = f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `DELETE FROM banking.reconciliation_items WHERE company_id = $1 AND reconciliation_id = $2`, companyID, rec.ID)
		return err
	})
	require.Error(t, err)
	err = f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE banking.reconciliation_items SET is_active = false WHERE company_id = $1 AND reconciliation_id = $2`, companyID, rec.ID)
		return err
	})
	require.Error(t, err)
	err = f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `
			INSERT INTO banking.reconciliation_items (company_id, reconciliation_id, bank_account_id, journal_line_id, signed_amount, is_active)
			VALUES ($1, $2, $3, $4, -40.00, true)`,
			companyID, rec.ID, cbe, wdlLineID,
		)
		return err
	})
	require.Error(t, err)

	// Cannot create second reconciliation on or before 2026-02-28
	finance.failure(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-02-28", "statement_ending_balance": "1380.00",
	}, 400, "validation_failed")

	// Create March draft & verify already-cleared line cannot be ticked (409 already_cleared)
	rec2 := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-03-31", "statement_ending_balance": "1340.00",
	}, 201))
	require.Equal(t, "1380.00", rec2.BeginningBalance)
	finance.failure(t, "POST", "/api/v1/reconciliations/"+rec2.ID.String()+"/items", map[string]any{
		"tick": []map[string]any{{"type": "journal_line", "id": depLineID}},
	}, 409, "already_cleared")

	// Tick uncleared withdrawal (-40.00) and complete REC-000002
	finance.request(t, "POST", "/api/v1/reconciliations/"+rec2.ID.String()+"/items", map[string]any{
		"tick": []map[string]any{{"type": "journal_line", "id": wdlLineID}},
	}, 200)
	rec2 = decode[recDetail](t, finance.request(t, "POST", "/api/v1/reconciliations/"+rec2.ID.String()+"/complete", nil, 200))
	require.Equal(t, "REC-000002", *rec2.ReconciliationNumber)

	// Undo: Finance forbidden (403); Admin cannot undo non-latest REC-000001
	finance.failure(t, "POST", "/api/v1/reconciliations/"+rec2.ID.String()+"/undo", map[string]any{"reason": "fix"}, 403, "forbidden")
	admin.failure(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/undo", map[string]any{"reason": "old"}, 409, "conflict")

	// Undo latest REC-000002, then REC-000001 becomes latest and can be undone
	rec2 = decode[recDetail](t, admin.request(t, "POST", "/api/v1/reconciliations/"+rec2.ID.String()+"/undo", map[string]any{"reason": "Reopen March"}, 200))
	require.Equal(t, "undone", rec2.Status)
	rec = decode[recDetail](t, admin.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/undo", map[string]any{"reason": "Reopen Feb"}, 200))
	require.Equal(t, "undone", rec.Status)

	// After undo, voids of receipt, vendor payment, and bank transaction succeed again!
	admin.request(t, "POST", "/api/v1/receipts/"+rct.ID.String()+"/void", map[string]any{"reason": "ok", "void_date": "2026-02-20"}, 200)
	admin.request(t, "POST", "/api/v1/vendor-payments/"+pay.ID.String()+"/void", map[string]any{"reason": "ok", "void_date": "2026-02-20"}, 200)
	admin.request(t, "POST", bankTxnsPath+"/"+dep.ID.String()+"/void", map[string]any{"reason": "ok", "void_date": "2026-02-20"}, 200)

	// Audit rows exist for reconciliation lifecycle
	auditRes := decode[struct {
		Items []struct {
			Action string `json:"action"`
		} `json:"items"`
	}](t, admin.request(t, "GET", "/api/v1/audit-logs?entity_type=reconciliation&entity_id="+rec.ID.String(), nil, 200))
	actions := make([]string, 0, len(auditRes.Items))
	for _, item := range auditRes.Items {
		actions = append(actions, item.Action)
	}
	require.Contains(t, actions, "reconciliation_created")
	require.Contains(t, actions, "reconciliation_updated")
	require.Contains(t, actions, "reconciliation_items_updated")
	require.Contains(t, actions, "reconciliation_completed")
	require.Contains(t, actions, "reconciliation_undone")

	// Draft deletion & audit
	rec3 := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-02-28", "statement_ending_balance": "1050.00",
	}, 201))
	finance.request(t, "DELETE", "/api/v1/reconciliations/"+rec3.ID.String(), nil, 204)

	// Race completion vs void of a ticked entry: exact single winner & consistent state
	dep2 := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
		"kind": "deposit", "bank_account_id": cbe, "counter_account_id": revGL,
		"txn_date": "2026-03-05", "amount": "500.00", "description": "Race deposit",
	}, 201))
	dep2 = decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+dep2.ID.String()+"/post", nil, 200))
	dep2LineID := findLineID(*dep2.JournalEntryID)

	recRace := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-03-10", "statement_ending_balance": "1550.00",
	}, 201))
	finance.request(t, "POST", "/api/v1/reconciliations/"+recRace.ID.String()+"/items", map[string]any{
		"tick": []map[string]any{{"type": "journal_line", "id": dep2LineID}},
	}, 200)

	var raceWG sync.WaitGroup
	var completeStatus, voidStatus atomic.Int32
	raceWG.Add(2)
	go func() {
		defer raceWG.Done()
		res := finance.send(t.Context(), "POST", "/api/v1/reconciliations/"+recRace.ID.String()+"/complete", nil)
		completeStatus.Store(int32(res.Code))
	}()
	go func() {
		defer raceWG.Done()
		res := admin.send(t.Context(), "POST", bankTxnsPath+"/"+dep2.ID.String()+"/void", map[string]any{
			"reason": "race void", "void_date": "2026-03-10",
		})
		voidStatus.Store(int32(res.Code))
	}()
	raceWG.Wait()
	// Because dep2 is actively ticked, void must be refused with 409 has_cleared_bank_lines and completion wins.
	require.Equal(t, int32(http.StatusOK), completeStatus.Load())
	require.Equal(t, int32(http.StatusConflict), voidStatus.Load())

	// Raw SQL trigger backstop: completing a draft with wrong balance fails with 23514
	err = f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		var badID uuid.UUID
		if err := tx.QueryRow(t.Context(), `
			INSERT INTO banking.reconciliations (company_id, bank_account_id, statement_date, statement_ending_balance, beginning_balance, created_by)
			VALUES ($1, $2, '2026-04-30', 9999.00, 1550.00, $3)
			RETURNING id`, companyID, cbe, financeID,
		).Scan(&badID); err != nil {
			return err
		}
		_, err := tx.Exec(t.Context(), `
			UPDATE banking.reconciliations
			SET status = 'completed', reconciliation_number = 'REC-999999', number_seq = 999999, completed_by = $2, completed_at = now()
			WHERE company_id = $1 AND id = $3`, companyID, financeID, badID,
		)
		return err
	})
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "23514", pgErr.Code)

	// Two sessions/transactions racing to insert the same active line into a draft: unique index guarantees exactly one wins
	recTick := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-03-31", "statement_ending_balance": "1510.00",
	}, 201))
	var tickWG sync.WaitGroup
	var tickWins, tickDups atomic.Int32
	for range 2 {
		tickWG.Add(1)
		go func() {
			defer tickWG.Done()
			err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
				_, err := tx.Exec(t.Context(), `
					INSERT INTO banking.reconciliation_items (company_id, reconciliation_id, bank_account_id, journal_line_id, signed_amount, is_active)
					VALUES ($1, $2, $3, $4, -40.00, true)`,
					companyID, recTick.ID, cbe, wdlLineID,
				)
				return err
			})
			if err == nil {
				tickWins.Add(1)
			} else {
				tickDups.Add(1)
			}
		}()
	}
	tickWG.Wait()
	require.Equal(t, int32(1), tickWins.Load())
	require.Equal(t, int32(1), tickDups.Load())
	finance.request(t, "DELETE", "/api/v1/reconciliations/"+recTick.ID.String(), nil, 204)
}
