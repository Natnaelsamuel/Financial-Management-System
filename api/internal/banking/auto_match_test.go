package banking_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

type suggestionResponse struct {
	Items []struct {
		Score         string           `json:"score"`
		DateDiffDays  int              `json:"date_diff_days"`
		StatementLine stmtLineResponse `json:"statement_line"`
		Item          recCandidate     `json:"item"`
	} `json:"items"`
}

type createTxnFromLineResponse struct {
	Transaction               bankTxnResponse `json:"transaction"`
	SuggestedCounterAccountID *uuid.UUID      `json:"suggested_counter_account_id"`
}

func TestAutoMatchAndStatementShortcuts(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "match-admin@example.test")
	other, _ := f.admin(t, "match-other@example.test")

	finance, financeID := f.user(t, "match-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2026", "start_date": "2026-01-01", "end_date": "2026-12-31", "mode": "monthly",
	}, 201)

	createAcct := func(code, name, acctType, subtype string) uuid.UUID {
		body := map[string]any{"code": code, "name": name, "type": acctType, "is_postable": true}
		if subtype != "" {
			body["subtype"] = subtype
		}
		return decode[idResult](t, admin.request(t, "POST", "/api/v1/accounts", body, 201)).ID
	}
	bankGL := createAcct("1020", "CBE Checking", "asset", "bank")
	equityGL := createAcct("3010", "Owner Equity", "equity", "")
	revGL := createAcct("4010", "Service Revenue", "revenue", "")
	intGL := createAcct("4020", "Interest Income", "revenue", "")
	feeGL := createAcct("5010", "Bank Fees", "expense", "")
	miscGL := createAcct("5020", "Office Expense", "expense", "")

	cbe := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "CBE Main", "kind": "bank", "account_id": bankGL,
		"default_fee_account_id": feeGL, "default_interest_account_id": intGL,
	}, 201)).ID

	// Opening ledger balance on 2026-01-31: 1000.00
	admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
		"entry_date":  "2026-01-31",
		"description": "Opening funding",
		"lines": []map[string]any{
			{"account_id": bankGL, "debit": "1000.00"},
			{"account_id": equityGL, "credit": "1000.00"},
		},
	}, 201)
	admin.request(t, "PUT", bankAccountsPath+"/"+cbe.String()+"/reconciliation-setup", map[string]any{
		"start_date": "2026-01-31", "start_balance": "1000.00",
	}, 200)
	admin.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliation-setup/activate", nil, 200)

	postBankTxn := func(kind string, counter uuid.UUID, date, amt, ref, desc string) (bankTxnResponse, uuid.UUID) {
		bt := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath, map[string]any{
			"kind": kind, "bank_account_id": cbe, "counter_account_id": counter,
			"txn_date": date, "amount": amt, "reference": ref, "description": desc,
		}, 201))
		bt = decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+bt.ID.String()+"/post", nil, 200))
		var lineID uuid.UUID
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `
				SELECT id FROM accounting.journal_lines
				WHERE company_id = $1 AND entry_id = $2 AND account_id = $3`,
				companyID, *bt.JournalEntryID, bankGL,
			).Scan(&lineID)
		}))
		return bt, lineID
	}

	// Ledger items for scoring & exclusivity & manual matching:
	// 1. High score match: exact amount + reference INV-777 in description (date 12 days apart!)
	_, highLineID := postBankTxn("deposit", revGL, "2026-02-02", "200.00", "INV-777", "Payment for INV-777")
	// 2. Medium score match: exact amount + date within 3 days (2 days apart), no ref
	_, medLineID := postBankTxn("deposit", revGL, "2026-02-08", "300.00", "", "Customer deposit")
	// 3. Low score match: exact amount + date within 10 days (7 days apart), no ref
	_, lowLineID := postBankTxn("withdrawal", miscGL, "2026-02-10", "50.00", "", "Supplies")
	// 4. Too far away (> 10 days, no ref) -> should NOT be suggested
	_, _ = postBankTxn("deposit", revGL, "2026-02-01", "75.00", "", "Old deposit")
	// 5. Exclusivity test: two identical 40.00 deposits (Feb 5 and Feb 15); stmt line Feb 14 should pick Feb 15 (1 day diff) over Feb 5 (9 days diff)
	_, _ = postBankTxn("deposit", revGL, "2026-02-05", "40.00", "", "Early forty")
	_, nearFortyLineID := postBankTxn("deposit", revGL, "2026-02-15", "40.00", "", "Near forty")
	// 6. Manual many-to-one pair: +100.00 and +50.00 matching one +150.00 statement line
	_, m1LineID := postBankTxn("deposit", revGL, "2026-02-20", "100.00", "", "Batch part 1")
	_, m2LineID := postBankTxn("deposit", revGL, "2026-02-21", "50.00", "", "Batch part 2")

	// Import bank statement CSV for Feb 2026
	csv := "Date,Description,Ref,Amount\n" +
		"2026-02-14,Transfer INV-777,INV-777,200.00\n" + // high match to highLineID
		"2026-02-10,Deposit,,300.00\n" + // medium match to medLineID (2d)
		"2026-02-17,Card payment,,-50.00\n" + // low match to lowLineID (7d)
		"2026-02-25,Far deposit,,75.00\n" + // >10d away, no suggestion
		"2026-02-14,Forty deposit,,40.00\n" + // exclusivity -> nearFortyLineID (1d)
		"2026-02-22,Combined deposit,,150.00\n" + // manual many-to-one
		"2026-02-26,Monthly service charge fee,,-25.00\n" + // create-transaction fee shortcut
		"2026-02-27,Interest earned,,12.50\n" + // create-transaction interest shortcut
		"2026-02-28,Mystery transfer,,-9.00\n" + // needs explicit counter_account_id
		"2026-02-28,Ignored memo,,11.00\n" // ignored line
	mapping := map[string]any{
		"date_column": "Date", "date_format": "YYYY-MM-DD",
		"description_column": "Description", "reference_column": "Ref", "amount_column": "Amount",
	}
	impRes := finance.uploadStatement(t, bankAccountsPath+"/"+cbe.String()+"/statements/import", "feb.csv", csv, mapping, false, "", "")
	require.Equal(t, 201, impRes.Code, impRes.Body.String())
	imp := decode[stmtImportResponse](t, impRes)
	detail := decode[stmtDetailResponse](t, finance.request(t, "GET", "/api/v1/bank-statements/"+imp.Statement.ID.String(), nil, 200))

	stmtByDesc := map[string]stmtLineResponse{}
	for _, l := range detail.Items {
		stmtByDesc[l.Description] = l
	}
	ignoredLine := stmtByDesc["Ignored memo"]
	finance.request(t, "PATCH", "/api/v1/bank-statement-lines/"+ignoredLine.ID.String(), map[string]any{"status": "ignored"}, 200)

	// Create draft reconciliation (ending balance will match after our matches: 1000 + 200 + 300 - 50 + 40 + 150 = 1640.00)
	rec := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-02-28", "statement_ending_balance": "1640.00", "statement_id": imp.Statement.ID,
	}, 201))

	// Cross-tenant isolation on all Step 5.6 endpoints
	other.failure(t, "GET", "/api/v1/reconciliations/"+rec.ID.String()+"/suggestions", nil, 404, "not_found")
	other.failure(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/suggestions/accept", map[string]any{
		"pairs": []map[string]any{{"statement_line_id": stmtByDesc["Transfer INV-777"].ID, "item": map[string]any{"type": "journal_line", "id": highLineID}}},
	}, 404, "not_found")
	other.failure(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/match", map[string]any{
		"statement_line_id": stmtByDesc["Combined deposit"].ID, "items": []map[string]any{{"type": "journal_line", "id": m1LineID}},
	}, 404, "not_found")
	other.failure(t, "POST", "/api/v1/bank-statement-lines/"+stmtByDesc["Monthly service charge fee"].ID.String()+"/create-transaction", map[string]any{}, 404, "not_found")

	// 1. Suggestions scoring, ordering, exclusivity, read-only behavior
	sugg := decode[suggestionResponse](t, finance.request(t, "GET", "/api/v1/reconciliations/"+rec.ID.String()+"/suggestions", nil, 200))
	require.Len(t, sugg.Items, 4, "expected high, medium, exclusivity(medium), low suggestions")
	// Ordered best score first, then smallest date_diff_days
	require.Equal(t, "high", sugg.Items[0].Score)
	require.Equal(t, highLineID, sugg.Items[0].Item.ID)
	require.Equal(t, stmtByDesc["Transfer INV-777"].ID, sugg.Items[0].StatementLine.ID)

	require.Equal(t, "medium", sugg.Items[1].Score)
	require.Equal(t, nearFortyLineID, sugg.Items[1].Item.ID)
	require.Equal(t, 1, sugg.Items[1].DateDiffDays)

	require.Equal(t, "medium", sugg.Items[2].Score)
	require.Equal(t, medLineID, sugg.Items[2].Item.ID)
	require.Equal(t, 2, sugg.Items[2].DateDiffDays)

	require.Equal(t, "low", sugg.Items[3].Score)
	require.Equal(t, lowLineID, sugg.Items[3].Item.ID)
	require.Equal(t, 7, sugg.Items[3].DateDiffDays)

	// Confirm nothing was mutated by GET suggestions
	recAfterGet := decode[recDetail](t, finance.request(t, "GET", "/api/v1/reconciliations/"+rec.ID.String(), nil, 200))
	require.Equal(t, 0, recAfterGet.TickedCount)
	lineCheck := decode[stmtDetailResponse](t, finance.request(t, "GET", "/api/v1/bank-statements/"+imp.Statement.ID.String(), nil, 200))
	for _, l := range lineCheck.Items {
		if l.ID != ignoredLine.ID {
			require.Equal(t, "unmatched", l.Status)
		}
	}

	// 2. Accept suggestions (unequal refused first, then valid accept)
	finance.failure(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/suggestions/accept", map[string]any{
		"pairs": []map[string]any{{
			"statement_line_id": stmtByDesc["Transfer INV-777"].ID,
			"item":              map[string]any{"type": "journal_line", "id": medLineID},
		}},
	}, 400, "validation_failed")

	rec = decode[recDetail](t, finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/suggestions/accept", map[string]any{
		"pairs": []map[string]any{
			{"statement_line_id": sugg.Items[0].StatementLine.ID, "item": map[string]any{"type": "journal_line", "id": highLineID}},
			{"statement_line_id": sugg.Items[1].StatementLine.ID, "item": map[string]any{"type": "journal_line", "id": nearFortyLineID}},
			{"statement_line_id": sugg.Items[2].StatementLine.ID, "item": map[string]any{"type": "journal_line", "id": medLineID}},
			{"statement_line_id": sugg.Items[3].StatementLine.ID, "item": map[string]any{"type": "journal_line", "id": lowLineID}},
		},
	}, 200))
	require.Equal(t, 4, rec.TickedCount)

	// Confirm statement line status is now matched
	getLineStatus := func(lineID uuid.UUID) string {
		d := decode[stmtDetailResponse](t, finance.request(t, "GET", "/api/v1/bank-statements/"+imp.Statement.ID.String(), nil, 200))
		for _, l := range d.Items {
			if l.ID == lineID {
				return l.Status
			}
		}
		t.Fatalf("statement line %s not found", lineID)
		return ""
	}
	require.Equal(t, "matched", getLineStatus(stmtByDesc["Transfer INV-777"].ID))

	// Untick clears link and reverts statement line to unmatched, then re-accept it
	rec = decode[recDetail](t, finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/items", map[string]any{
		"untick": []map[string]any{{"type": "journal_line", "id": highLineID}},
	}, 200))
	require.Equal(t, "unmatched", getLineStatus(stmtByDesc["Transfer INV-777"].ID))
	rec = decode[recDetail](t, finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/suggestions/accept", map[string]any{
		"pairs": []map[string]any{{"statement_line_id": stmtByDesc["Transfer INV-777"].ID, "item": map[string]any{"type": "journal_line", "id": highLineID}}},
	}, 200))
	require.Equal(t, "matched", getLineStatus(stmtByDesc["Transfer INV-777"].ID))

	// 3. Manual many-to-one match: unequal refused, equal succeeds
	finance.failure(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/match", map[string]any{
		"statement_line_id": stmtByDesc["Combined deposit"].ID,
		"items":             []map[string]any{{"type": "journal_line", "id": m1LineID}},
	}, 400, "validation_failed")
	rec = decode[recDetail](t, finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/match", map[string]any{
		"statement_line_id": stmtByDesc["Combined deposit"].ID,
		"items": []map[string]any{
			{"type": "journal_line", "id": m1LineID},
			{"type": "journal_line", "id": m2LineID},
		},
	}, 200))
	require.Equal(t, "matched", getLineStatus(stmtByDesc["Combined deposit"].ID))
	require.Equal(t, "0.00", rec.Difference)

	// Unticking only ONE of the two linked items keeps statement line matched
	finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/items", map[string]any{
		"untick": []map[string]any{{"type": "journal_line", "id": m1LineID}},
	}, 200)
	require.Equal(t, "matched", getLineStatus(stmtByDesc["Combined deposit"].ID))
	// Unticking the second reverts it to unmatched
	finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/items", map[string]any{
		"untick": []map[string]any{{"type": "journal_line", "id": m2LineID}},
	}, 200)
	require.Equal(t, "unmatched", getLineStatus(stmtByDesc["Combined deposit"].ID))
	// Re-match both to complete
	finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/match", map[string]any{
		"statement_line_id": stmtByDesc["Combined deposit"].ID,
		"items": []map[string]any{
			{"type": "journal_line", "id": m1LineID},
			{"type": "journal_line", "id": m2LineID},
		},
	}, 200)

	// 4. Complete keeps lines matched; Admin undo reverts them to unmatched
	rec = decode[recDetail](t, finance.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/complete", nil, 200))
	require.Equal(t, "completed", rec.Status)
	require.Equal(t, "matched", getLineStatus(stmtByDesc["Transfer INV-777"].ID))
	require.Equal(t, "matched", getLineStatus(stmtByDesc["Combined deposit"].ID))

	rec = decode[recDetail](t, admin.request(t, "POST", "/api/v1/reconciliations/"+rec.ID.String()+"/undo", map[string]any{"reason": "Undo test"}, 200))
	require.Equal(t, "undone", rec.Status)
	require.Equal(t, "unmatched", getLineStatus(stmtByDesc["Transfer INV-777"].ID))
	require.Equal(t, "unmatched", getLineStatus(stmtByDesc["Combined deposit"].ID))

	// Deleting a draft with linked matched line reverts it to unmatched
	recDraft := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-02-28", "statement_ending_balance": "1200.00",
	}, 201))
	finance.request(t, "POST", "/api/v1/reconciliations/"+recDraft.ID.String()+"/suggestions/accept", map[string]any{
		"pairs": []map[string]any{{"statement_line_id": stmtByDesc["Transfer INV-777"].ID, "item": map[string]any{"type": "journal_line", "id": highLineID}}},
	}, 200)
	require.Equal(t, "matched", getLineStatus(stmtByDesc["Transfer INV-777"].ID))
	finance.request(t, "DELETE", "/api/v1/reconciliations/"+recDraft.ID.String(), nil, 204)
	require.Equal(t, "unmatched", getLineStatus(stmtByDesc["Transfer INV-777"].ID))

	// 5. create-transaction shortcuts: fee, interest, explicit counter, missing counter, ignored refused
	feeRes := decode[createTxnFromLineResponse](t, finance.request(t, "POST",
		"/api/v1/bank-statement-lines/"+stmtByDesc["Monthly service charge fee"].ID.String()+"/create-transaction",
		map[string]any{}, 201))
	require.Equal(t, "draft", feeRes.Transaction.Status)
	require.Equal(t, "withdrawal", feeRes.Transaction.Kind)
	require.Equal(t, "25.00", feeRes.Transaction.Amount)
	require.Equal(t, "2026-02-26", feeRes.Transaction.TxnDate)
	require.NotNil(t, feeRes.SuggestedCounterAccountID)
	require.Equal(t, feeGL, *feeRes.SuggestedCounterAccountID)
	require.Equal(t, feeGL, *feeRes.Transaction.CounterAcctID)

	intRes := decode[createTxnFromLineResponse](t, finance.request(t, "POST",
		"/api/v1/bank-statement-lines/"+stmtByDesc["Interest earned"].ID.String()+"/create-transaction",
		map[string]any{}, 201))
	require.Equal(t, "draft", intRes.Transaction.Status)
	require.Equal(t, "deposit", intRes.Transaction.Kind)
	require.Equal(t, "12.50", intRes.Transaction.Amount)
	require.Equal(t, "2026-02-27", intRes.Transaction.TxnDate)
	require.NotNil(t, intRes.SuggestedCounterAccountID)
	require.Equal(t, intGL, *intRes.SuggestedCounterAccountID)
	require.Equal(t, intGL, *intRes.Transaction.CounterAcctID)

	// Mystery line without counter_account_id -> 400; with explicit counter_account_id -> 201
	finance.failure(t, "POST",
		"/api/v1/bank-statement-lines/"+stmtByDesc["Mystery transfer"].ID.String()+"/create-transaction",
		map[string]any{}, 400, "validation_failed")
	mysRes := decode[createTxnFromLineResponse](t, finance.request(t, "POST",
		"/api/v1/bank-statement-lines/"+stmtByDesc["Mystery transfer"].ID.String()+"/create-transaction",
		map[string]any{"counter_account_id": miscGL, "description": "Custom mystery memo"}, 201))
	require.Equal(t, miscGL, *mysRes.Transaction.CounterAcctID)
	require.Equal(t, "Custom mystery memo", mysRes.Transaction.Description)

	// Ignored line refused
	finance.failure(t, "POST",
		"/api/v1/bank-statement-lines/"+ignoredLine.ID.String()+"/create-transaction",
		map[string]any{"counter_account_id": miscGL}, 409, "conflict")

	// Posting the created fee draft makes it appear as a candidate item
	postedFee := decode[bankTxnResponse](t, finance.request(t, "POST", bankTxnsPath+"/"+feeRes.Transaction.ID.String()+"/post", nil, 200))
	require.Equal(t, "posted", postedFee.Status)
	recAfterFee := decode[recDetail](t, finance.request(t, "POST", bankAccountsPath+"/"+cbe.String()+"/reconciliations", map[string]any{
		"statement_date": "2026-02-28", "statement_ending_balance": "1000.00",
	}, 201))
	suggAfterFee := decode[suggestionResponse](t, finance.request(t, "GET", "/api/v1/reconciliations/"+recAfterFee.ID.String()+"/suggestions", nil, 200))
	foundFee := false
	for _, item := range suggAfterFee.Items {
		if item.StatementLine.ID == stmtByDesc["Monthly service charge fee"].ID {
			foundFee = true
			require.Equal(t, "medium", item.Score)
			require.Equal(t, 0, item.DateDiffDays)
		}
	}
	require.True(t, foundFee)

	// Verify audit rows for accept and manual match
	auditRes := decode[struct {
		Items []struct {
			Action string `json:"action"`
		} `json:"items"`
	}](t, admin.request(t, "GET", "/api/v1/audit-logs?entity_type=reconciliation&entity_id="+rec.ID.String(), nil, 200))
	actions := make([]string, 0, len(auditRes.Items))
	for _, item := range auditRes.Items {
		actions = append(actions, item.Action)
	}
	require.Contains(t, actions, "reconciliation_suggestions_accepted")
	require.Contains(t, actions, "reconciliation_manual_matched")
}
