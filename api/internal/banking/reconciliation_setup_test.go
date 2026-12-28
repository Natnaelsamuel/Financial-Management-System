package banking_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

type openingItemResponse struct {
	ID            uuid.UUID `json:"id"`
	CompanyID     uuid.UUID `json:"company_id"`
	BankAccountID uuid.UUID `json:"bank_account_id"`
	Kind          string    `json:"kind"`
	ItemDate      string    `json:"item_date"`
	Reference     string    `json:"reference"`
	Description   string    `json:"description"`
	Amount        string    `json:"amount"`
}

type reconSetupResponse struct {
	BankAccountID         uuid.UUID             `json:"bank_account_id"`
	IsActivated           bool                  `json:"is_activated"`
	ReconcileStartDate    *string               `json:"reconcile_start_date"`
	ReconcileStartBalance *string               `json:"reconcile_start_balance"`
	LedgerBalance         string                `json:"ledger_balance"`
	OpeningItemsTotal     string                `json:"opening_items_total"`
	Difference            string                `json:"difference"`
	Items                 []openingItemResponse `json:"items"`
}

func TestReconciliationSetup(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "recsetup-admin@example.test")
	other, otherCompanyID := f.admin(t, "recsetup-other@example.test")

	finance, financeID := f.user(t, "recsetup-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	createAcct := func(code, name, typ, subtype string) uuid.UUID {
		body := map[string]any{"code": code, "name": name, "type": typ, "is_postable": true}
		if subtype != "" {
			body["subtype"] = subtype
		}
		return decode[idResult](t, admin.request(t, "POST", "/api/v1/accounts", body, 201)).ID
	}
	bankGL := createAcct("1020", "CBE Checking", "asset", "bank")
	cashGL := createAcct("1010", "Petty Cash", "asset", "cash")
	equityGL := createAcct("3010", "Owner Equity", "equity", "")
	feeGL := createAcct("5100", "Bank Fees", "expense", "")

	cbe := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "CBE Main", "kind": "bank", "account_id": bankGL,
	}, 201)).ID
	petty := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "Petty Cash", "kind": "cash", "account_id": cashGL,
	}, 201)).ID

	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2026", "start_date": "2026-01-01", "end_date": "2026-12-31", "mode": "monthly",
	}, 201)

	// Ledger balance on 2026-01-31 is 1000.00
	admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
		"entry_date":  "2026-01-20",
		"description": "Opening bank balance",
		"lines": []map[string]any{
			{"account_id": bankGL, "debit": "1000.00"},
			{"account_id": equityGL, "credit": "1000.00"},
		},
	}, 201)

	setupPath := bankAccountsPath + "/" + cbe.String() + "/reconciliation-setup"
	itemsPath := bankAccountsPath + "/" + cbe.String() + "/opening-items"
	activatePath := setupPath + "/activate"

	t.Run("roles and cash account refusal", func(t *testing.T) {
		finance.failure(t, "GET", setupPath, nil, 403, "forbidden")
		finance.failure(t, "PUT", setupPath, map[string]any{"start_date": "2026-01-31", "start_balance": "1000.00"}, 403, "forbidden")
		finance.failure(t, "POST", itemsPath, map[string]any{"kind": "deposit_in_transit", "item_date": "2026-01-30", "amount": "10.00"}, 403, "forbidden")
		finance.failure(t, "POST", activatePath, nil, 403, "forbidden")

		admin.failure(t, "GET", bankAccountsPath+"/"+petty.String()+"/reconciliation-setup", nil, 400, "validation_failed")
		admin.failure(t, "PUT", bankAccountsPath+"/"+petty.String()+"/reconciliation-setup", map[string]any{"start_date": "2026-01-31", "start_balance": "0.00"}, 400, "validation_failed")
	})

	t.Run("setup, difference math, item validation, back-dating guard, activation lock, audit, and isolation", func(t *testing.T) {
		// Cannot add opening item or activate before setting start_date
		admin.failure(t, "POST", itemsPath, map[string]any{
			"kind": "deposit_in_transit", "item_date": "2026-01-30", "amount": "100.00",
		}, 400, "validation_failed")
		admin.failure(t, "POST", activatePath, nil, 409, "conflict")

		// Set start point: statement balance 1150.00 vs ledger 1000.00 -> diff 150.00
		setup := decode[reconSetupResponse](t, admin.request(t, "PUT", setupPath, map[string]any{
			"start_date":    "2026-01-31",
			"start_balance": "1150.00",
		}, 200))
		require.False(t, setup.IsActivated)
		require.Equal(t, "1000.00", setup.LedgerBalance)
		require.Equal(t, "0.00", setup.OpeningItemsTotal)
		require.Equal(t, "150.00", setup.Difference)

		// Activation refused while diff != 0
		admin.failure(t, "POST", activatePath, nil, 409, "conflict")

		// Invalid opening items refused
		admin.failure(t, "POST", itemsPath, map[string]any{
			"kind": "deposit_in_transit", "item_date": "2026-02-01", "amount": "100.00",
		}, 400, "validation_failed")
		admin.failure(t, "POST", itemsPath, map[string]any{
			"kind": "deposit_in_transit", "item_date": "2026-01-30", "amount": "0.00",
		}, 400, "validation_failed")
		admin.failure(t, "POST", itemsPath, map[string]any{
			"kind": "invalid", "item_date": "2026-01-30", "amount": "10.00",
		}, 400, "validation_failed")

		// Add deposit in transit +50.00 and outstanding payment -200.00 -> signed total = -150.00 -> diff = 0.00!
		depItem := decode[openingItemResponse](t, admin.request(t, "POST", itemsPath, map[string]any{
			"kind": "deposit_in_transit", "item_date": "2026-01-30", "reference": "DIT-1", "amount": "50.00",
		}, 201))
		_ = decode[openingItemResponse](t, admin.request(t, "POST", itemsPath, map[string]any{
			"kind": "outstanding_payment", "item_date": "2026-01-29", "reference": "CHK-1", "amount": "200.00",
		}, 201))
		tempItem := decode[openingItemResponse](t, admin.request(t, "POST", itemsPath, map[string]any{
			"kind": "outstanding_payment", "item_date": "2026-01-28", "reference": "TMP", "amount": "25.00",
		}, 201))
		admin.request(t, "DELETE", "/api/v1/opening-items/"+tempItem.ID.String(), nil, 204)

		// Verify diff == 0.00
		ready := decode[reconSetupResponse](t, admin.request(t, "GET", setupPath, nil, 200))
		require.Equal(t, "1000.00", ready.LedgerBalance)
		require.Equal(t, "-150.00", ready.OpeningItemsTotal)
		require.Equal(t, "0.00", ready.Difference)
		require.Len(t, ready.Items, 2)

		// Posting on/before start_date is still ALLOWED before activation
		admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
			"entry_date":  "2026-01-25",
			"description": "Pre-activation backdated adjustment",
			"lines": []map[string]any{
				{"account_id": feeGL, "debit": "10.00"},
				{"account_id": bankGL, "credit": "10.00"},
			},
		}, 201)
		// Balance is now 990.00 so diff is +10.00 -> adjust start_balance to 1140.00 to prove again
		admin.failure(t, "POST", activatePath, nil, 409, "conflict")
		admin.request(t, "PUT", setupPath, map[string]any{
			"start_date":    "2026-01-31",
			"start_balance": "1140.00",
		}, 200)

		// Activate!
		activated := decode[reconSetupResponse](t, admin.request(t, "POST", activatePath, nil, 200))
		require.True(t, activated.IsActivated)
		require.Equal(t, "0.00", activated.Difference)

		// Locked after activation
		admin.failure(t, "PUT", setupPath, map[string]any{"start_date": "2026-01-31", "start_balance": "1000.00"}, 409, "conflict")
		admin.failure(t, "POST", itemsPath, map[string]any{"kind": "deposit_in_transit", "item_date": "2026-01-30", "amount": "10.00"}, 409, "conflict")
		admin.failure(t, "DELETE", "/api/v1/opening-items/"+depItem.ID.String(), nil, 409, "conflict")
		admin.failure(t, "POST", activatePath, nil, 409, "conflict")

		// DB trigger also refuses changing activated setup directly
		err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `UPDATE banking.bank_accounts SET reconcile_start_balance = 999.00 WHERE id = $1`, cbe)
			return err
		})
		require.Error(t, err)

		// Back-dated posting ON or BEFORE start_date refused after activation with 409 before_reconciliation_start
		admin.failure(t, "POST", "/api/v1/journal-entries", map[string]any{
			"entry_date":  "2026-01-31",
			"description": "Blocked on start date",
			"lines": []map[string]any{
				{"account_id": feeGL, "debit": "5.00"},
				{"account_id": bankGL, "credit": "5.00"},
			},
		}, 409, "before_reconciliation_start")
		admin.failure(t, "POST", "/api/v1/journal-entries", map[string]any{
			"entry_date":  "2026-01-15",
			"description": "Blocked before start date",
			"lines": []map[string]any{
				{"account_id": feeGL, "debit": "5.00"},
				{"account_id": bankGL, "credit": "5.00"},
			},
		}, 409, "before_reconciliation_start")

		// Posting AFTER start_date succeeds
		admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
			"entry_date":  "2026-02-01",
			"description": "Allowed after start date",
			"lines": []map[string]any{
				{"account_id": feeGL, "debit": "5.00"},
				{"account_id": bankGL, "credit": "5.00"},
			},
		}, 201)

		// Cross-tenant isolation & RLS
		other.failure(t, "GET", setupPath, nil, 404, "not_found")
		other.failure(t, "DELETE", "/api/v1/opening-items/"+depItem.ID.String(), nil, 404, "not_found")
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: otherCompanyID.String()}, func(tx pgx.Tx) error {
			var count int
			require.NoError(t, tx.QueryRow(t.Context(), `SELECT count(*) FROM banking.opening_items WHERE company_id = $1`, companyID).Scan(&count))
			require.Equal(t, 0, count)
			return nil
		}))

		// Activation audit contains proof figures
		auditRes := decode[struct {
			Items []struct {
				Action string         `json:"action"`
				After  map[string]any `json:"after"`
			} `json:"items"`
		}](t, admin.request(t, "GET", "/api/v1/audit-logs?entity_type=bank_account&entity_id="+cbe.String(), nil, 200))
		var foundActivation bool
		for _, item := range auditRes.Items {
			if item.Action == "reconciliation_setup_activated" {
				foundActivation = true
				require.Equal(t, "0.00", item.After["difference"])
				require.Equal(t, "990.00", item.After["ledger_balance"])
				require.Equal(t, "-150.00", item.After["opening_items_total"])
			}
		}
		require.True(t, foundActivation)
	})
}
