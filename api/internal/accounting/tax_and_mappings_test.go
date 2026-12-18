package accounting_test

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

const (
	taxRatesPath        = "/api/v1/tax-rates"
	accountMappingsPath = "/api/v1/account-mappings"
)

type taxRateResponse struct {
	ID             uuid.UUID  `json:"id"`
	CompanyID      uuid.UUID  `json:"company_id"`
	Name           string     `json:"name"`
	Rate           string     `json:"rate"`
	Kind           string     `json:"kind"`
	AppliesTo      string     `json:"applies_to"`
	AccountID      *uuid.UUID `json:"account_id"`
	InputAccountID *uuid.UUID `json:"input_account_id"`
	IsActive       bool       `json:"is_active"`
}

type accountMappingResponse struct {
	Key            string `json:"key"`
	AccountID      string `json:"account_id"`
	AccountCode    string `json:"account_code"`
	AccountName    string `json:"account_name"`
	AccountType    string `json:"account_type"`
	AccountSubtype string `json:"account_subtype"`
}

type accountMappingsListResponse struct {
	Items       []accountMappingResponse `json:"items"`
	Suggestions map[string]uuid.UUID     `json:"suggestions"`
}

func TestTaxRatesAndAccountMappings(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "tax-admin@example.test")
	other, _ := f.admin(t, "tax-other@example.test")

	finance, financeID := f.user(t, "tax-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "tax-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	assetHeader := admin.create(t, accountPayload("1000", "asset", nil, false))
	cash := admin.create(t, accountPayload("1010", "asset", &assetHeader.ID, true))
	arSub := "accounts_receivable"
	ar := admin.create(t, map[string]any{
		"code": "1200", "name": "Accounts Receivable", "type": "asset", "subtype": arSub, "parent_id": assetHeader.ID, "is_postable": true,
	})
	whtRec := admin.create(t, accountPayload("1300", "asset", &assetHeader.ID, true))
	inactiveAsset := admin.create(t, accountPayload("1400", "asset", &assetHeader.ID, true))
	admin.request(t, "POST", accountsPath+"/"+inactiveAsset.ID.String()+"/deactivate", nil, 200)
	vatOutput := admin.create(t, accountPayload("2100", "liability", nil, true))
	vatInput := admin.create(t, accountPayload("1350", "asset", &assetHeader.ID, true))
	apSub := "accounts_payable"
	ap := admin.create(t, map[string]any{
		"code": "2000", "name": "Accounts Payable", "type": "liability", "subtype": apSub, "is_postable": true,
	})
	whtPay := admin.create(t, accountPayload("2200", "liability", nil, true))
	inactiveLiab := admin.create(t, accountPayload("2300", "liability", nil, true))
	admin.request(t, "POST", accountsPath+"/"+inactiveLiab.ID.String()+"/deactivate", nil, 200)
	liabHeader := admin.create(t, accountPayload("2900", "liability", nil, false))
	revenue := admin.create(t, accountPayload("4100", "revenue", nil, true))
	expense := admin.create(t, accountPayload("5100", "expense", nil, true))
	otherVAT := other.create(t, accountPayload("2100", "liability", nil, true))

	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2042-01-01", "2042-12-31"), 201)

	t.Run("tax rates CRUD, defaults, roles, and isolation", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", taxRatesPath, nil, 401)
		platform.failure(t, "GET", taxRatesPath, nil, 403, "forbidden")
		finance.request(t, "GET", taxRatesPath, nil, 200)
		finance.failure(t, "POST", taxRatesPath+"/defaults", nil, 403, "forbidden")
		finance.failure(t, "POST", taxRatesPath, map[string]any{
			"name": "Standard VAT", "rate": "15", "kind": "vat", "applies_to": "sales",
		}, 403, "forbidden")

		defaults := decode[[]taxRateResponse](t, admin.request(t, "POST", taxRatesPath+"/defaults", nil, 200))
		require.Len(t, defaults, 2)
		require.Equal(t, "VAT 15%", defaults[0].Name)
		require.Equal(t, "15.0000", defaults[0].Rate)
		require.Equal(t, "Zero-rated 0%", defaults[1].Name)
		require.Equal(t, "0.0000", defaults[1].Rate)

		// Idempotent defaults call
		again := decode[[]taxRateResponse](t, admin.request(t, "POST", taxRatesPath+"/defaults", nil, 200))
		require.Len(t, again, 2)

		// Validation checks
		admin.failure(t, "POST", taxRatesPath, map[string]any{
			"name": "Bad Rate", "rate": "101", "kind": "vat", "applies_to": "sales",
		}, 400, "validation_failed")
		admin.failure(t, "POST", taxRatesPath, map[string]any{
			"name": "Wrong Account", "rate": "15", "kind": "vat", "applies_to": "sales", "account_id": cash.ID,
		}, 400, "validation_failed")
		admin.failure(t, "POST", taxRatesPath, map[string]any{
			"name": "Foreign Account", "rate": "15", "kind": "vat", "applies_to": "sales", "account_id": otherVAT.ID,
		}, 400, "validation_failed")

		createdRes := admin.request(t, "POST", taxRatesPath, map[string]any{
			"name": "Withholding 2%", "rate": "2", "kind": "withholding", "applies_to": "both",
		}, 201)
		wht := decode[taxRateResponse](t, createdRes)
		require.Equal(t, "2.0000", wht.Rate)
		require.True(t, wht.IsActive)
		assertTaxAudit(t, f, companyID, createdRes, "tax_rate_created", wht.ID)

		// Duplicate name
		admin.failure(t, "POST", taxRatesPath, map[string]any{
			"name": "Withholding 2%", "rate": "2", "kind": "withholding", "applies_to": "both",
		}, 409, "conflict")

		// Patch VAT 15% with output VAT account
		patchRes := admin.request(t, "PATCH", taxRatesPath+"/"+defaults[0].ID.String(), map[string]any{
			"account_id": vatOutput.ID,
		}, 200)
		updated := decode[taxRateResponse](t, patchRes)
		require.Equal(t, &vatOutput.ID, updated.AccountID)
		assertTaxAudit(t, f, companyID, patchRes, "tax_rate_updated", defaults[0].ID)

		// Cross-tenant isolation
		other.failure(t, "PATCH", taxRatesPath+"/"+defaults[0].ID.String(), map[string]any{"name": "Stolen"}, 404, "not_found")
		other.failure(t, "POST", taxRatesPath+"/"+defaults[0].ID.String()+"/deactivate", nil, 404, "not_found")
		otherList := decode[accounting.Page[taxRateResponse]](t, other.request(t, "GET", taxRatesPath+"?company_id="+companyID.String(), nil, 200))
		require.Empty(t, otherList.Items)

		// Finance can read and cannot write
		list := decode[accounting.Page[taxRateResponse]](t, finance.request(t, "GET", taxRatesPath, nil, 200))
		require.Len(t, list.Items, 3)
		finance.failure(t, "PATCH", taxRatesPath+"/"+wht.ID.String(), map[string]any{"name": "Nope"}, 403, "forbidden")
		finance.failure(t, "POST", taxRatesPath+"/"+wht.ID.String()+"/deactivate", nil, 403, "forbidden")

		deactRes := admin.request(t, "POST", taxRatesPath+"/"+wht.ID.String()+"/deactivate", nil, 200)
		deactivated := decode[taxRateResponse](t, deactRes)
		require.False(t, deactivated.IsActive)
		assertTaxAudit(t, f, companyID, deactRes, "tax_rate_deactivated", wht.ID)

		// Input VAT account on purchase/both VAT rates: nullable on save, must be active postable asset.
		purchaseVAT := decode[taxRateResponse](t, admin.request(t, "POST", taxRatesPath, map[string]any{
			"name": "Purchase VAT 15%", "rate": "15", "kind": "vat", "applies_to": "purchases",
		}, 201))
		require.Nil(t, purchaseVAT.InputAccountID)
		admin.failure(t, "PATCH", taxRatesPath+"/"+purchaseVAT.ID.String(), map[string]any{
			"input_account_id": vatOutput.ID,
		}, 400, "validation_failed")
		admin.failure(t, "PATCH", taxRatesPath+"/"+purchaseVAT.ID.String(), map[string]any{
			"input_account_id": inactiveAsset.ID,
		}, 400, "validation_failed")
		admin.failure(t, "PATCH", taxRatesPath+"/"+purchaseVAT.ID.String(), map[string]any{
			"input_account_id": otherVAT.ID,
		}, 400, "validation_failed")
		purchasePatchRes := admin.request(t, "PATCH", taxRatesPath+"/"+purchaseVAT.ID.String(), map[string]any{
			"input_account_id": vatInput.ID,
		}, 200)
		purchaseUpdated := decode[taxRateResponse](t, purchasePatchRes)
		require.Equal(t, &vatInput.ID, purchaseUpdated.InputAccountID)
		assertTaxAudit(t, f, companyID, purchasePatchRes, "tax_rate_updated", purchaseVAT.ID)
	})

	t.Run("account mappings, subtype suggestion, and mapped account protection", func(t *testing.T) {
		initial := decode[accountMappingsListResponse](t, finance.request(t, "GET", accountMappingsPath, nil, 200))
		require.Empty(t, initial.Items)
		require.Equal(t, ar.ID, initial.Suggestions["accounts_receivable"])
		require.Equal(t, ap.ID, initial.Suggestions["accounts_payable"])

		finance.failure(t, "PUT", accountMappingsPath+"/accounts_receivable", map[string]any{"account_id": ar.ID}, 403, "forbidden")
		finance.failure(t, "PUT", accountMappingsPath+"/accounts_payable", map[string]any{"account_id": ap.ID}, 403, "forbidden")
		admin.failure(t, "PUT", accountMappingsPath+"/unknown_key", map[string]any{"account_id": ar.ID}, 400, "validation_failed")
		admin.failure(t, "PUT", accountMappingsPath+"/accounts_receivable", map[string]any{"account_id": assetHeader.ID}, 400, "validation_failed")
		admin.failure(t, "PUT", accountMappingsPath+"/accounts_receivable", map[string]any{"account_id": inactiveAsset.ID}, 400, "validation_failed")
		admin.failure(t, "PUT", accountMappingsPath+"/accounts_receivable", map[string]any{"account_id": revenue.ID}, 400, "validation_failed")
		admin.failure(t, "PUT", accountMappingsPath+"/accounts_receivable", map[string]any{"account_id": otherVAT.ID}, 400, "validation_failed")

		// Payable mappings require active postable liability accounts.
		admin.failure(t, "PUT", accountMappingsPath+"/accounts_payable", map[string]any{"account_id": ar.ID}, 400, "validation_failed")
		admin.failure(t, "PUT", accountMappingsPath+"/accounts_payable", map[string]any{"account_id": liabHeader.ID}, 400, "validation_failed")
		admin.failure(t, "PUT", accountMappingsPath+"/accounts_payable", map[string]any{"account_id": inactiveLiab.ID}, 400, "validation_failed")
		admin.failure(t, "PUT", accountMappingsPath+"/accounts_payable", map[string]any{"account_id": otherVAT.ID}, 400, "validation_failed")
		admin.failure(t, "PUT", accountMappingsPath+"/withholding_payable", map[string]any{"account_id": cash.ID}, 400, "validation_failed")

		putAR := admin.request(t, "PUT", accountMappingsPath+"/accounts_receivable", map[string]any{"account_id": ar.ID}, 200)
		mappedAR := decode[accountMappingResponse](t, putAR)
		require.Equal(t, "accounts_receivable", mappedAR.Key)
		require.Equal(t, ar.ID.String(), mappedAR.AccountID)
		assertTaxAudit(t, f, companyID, putAR, "account_mapping_updated", ar.ID)

		admin.request(t, "PUT", accountMappingsPath+"/withholding_receivable", map[string]any{"account_id": whtRec.ID}, 200)

		putAP := admin.request(t, "PUT", accountMappingsPath+"/accounts_payable", map[string]any{"account_id": ap.ID}, 200)
		mappedAP := decode[accountMappingResponse](t, putAP)
		require.Equal(t, "accounts_payable", mappedAP.Key)
		require.Equal(t, ap.ID.String(), mappedAP.AccountID)
		assertTaxAudit(t, f, companyID, putAP, "account_mapping_updated", ap.ID)

		putWhtPay := admin.request(t, "PUT", accountMappingsPath+"/withholding_payable", map[string]any{"account_id": whtPay.ID}, 200)
		mappedWhtPay := decode[accountMappingResponse](t, putWhtPay)
		require.Equal(t, "withholding_payable", mappedWhtPay.Key)
		assertTaxAudit(t, f, companyID, putWhtPay, "account_mapping_updated", whtPay.ID)

		afterMap := decode[accountMappingsListResponse](t, finance.request(t, "GET", accountMappingsPath, nil, 200))
		require.Len(t, afterMap.Items, 4)
		require.Empty(t, afterMap.Suggestions)

		// Mapped account cannot be deactivated, deleted, retyped, or made a header.
		admin.failure(t, "POST", accountsPath+"/"+ar.ID.String()+"/deactivate", nil, 409, "conflict")
		admin.failure(t, "DELETE", accountsPath+"/"+ar.ID.String(), nil, 409, "conflict")
		admin.failure(t, "PATCH", accountsPath+"/"+ar.ID.String(), map[string]any{"type": "liability", "parent_id": nil}, 409, "conflict")
		admin.failure(t, "PATCH", accountsPath+"/"+ar.ID.String(), map[string]any{"is_postable": false}, 409, "conflict")
		admin.failure(t, "POST", accountsPath+"/"+ap.ID.String()+"/deactivate", nil, 409, "conflict")
		admin.failure(t, "DELETE", accountsPath+"/"+ap.ID.String(), nil, 409, "conflict")
		admin.failure(t, "PATCH", accountsPath+"/"+ap.ID.String(), map[string]any{"type": "asset"}, 409, "conflict")
		admin.failure(t, "PATCH", accountsPath+"/"+ap.ID.String(), map[string]any{"is_postable": false}, 409, "conflict")
		admin.failure(t, "POST", accountsPath+"/"+whtPay.ID.String()+"/deactivate", nil, 409, "conflict")

		// Other company cannot see our mappings
		otherMappings := decode[accountMappingsListResponse](t, other.request(t, "GET", accountMappingsPath+"?company_id="+companyID.String(), nil, 200))
		require.Empty(t, otherMappings.Items)
	})

	t.Run("control account refuses manual lines and allows opening balances", func(t *testing.T) {
		manualInput := journalPayload("2042-01-15", "Manual AR line",
			journalLinePayload(ar.ID, "100.00", "0.00", "AR"),
			journalLinePayload(revenue.ID, "0.00", "100.00", "Rev"),
		)
		manualInput["save_as_draft"] = false
		admin.failure(t, "POST", journalPath, manualInput, 409, "control_account_manual_entry")
		manualInput["save_as_draft"] = true
		admin.failure(t, "POST", journalPath, manualInput, 409, "control_account_manual_entry")

		manualAP := journalPayload("2042-01-15", "Manual AP line",
			journalLinePayload(expense.ID, "100.00", "0.00", "Exp"),
			journalLinePayload(ap.ID, "0.00", "100.00", "AP"),
		)
		manualAP["save_as_draft"] = false
		admin.failure(t, "POST", journalPath, manualAP, 409, "control_account_manual_entry")
		manualAP["save_as_draft"] = true
		admin.failure(t, "POST", journalPath, manualAP, 409, "control_account_manual_entry")

		// withholding_payable is NOT a control account and accepts manual journal lines.
		manualWhtPay := journalPayload("2042-01-15", "Settle withholding payable",
			journalLinePayload(whtPay.ID, "75.00", "0.00", "WHT"),
			journalLinePayload(cash.ID, "0.00", "75.00", "Bank"),
		)
		manualWhtPay["save_as_draft"] = false
		admin.request(t, "POST", journalPath, manualWhtPay, 201)

		// Opening balance CSV import to both AR and AP control accounts is allowed.
		csvBody := "account_code,debit,credit\n1200,500.00,0\n2000,0,200.00\n1010,0,300.00\n"
		res := uploadOpeningBalances(t, admin, openingImportPath, "2042-01-01", csvBody, 201)
		obDraft := decode[journalResponse](t, res)
		admin.request(t, "POST", journalPostPath(obDraft.ID), nil, 200)
	})

	t.Run("document source types reject manual reverse and copy", func(t *testing.T) {
		var periodID uuid.UUID
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `
				SELECT id FROM accounting.fiscal_periods WHERE company_id = $1 AND start_date = '2042-01-01'
			`, companyID).Scan(&periodID)
		}))

		for i, src := range []string{"sales_invoice", "receipt", "credit_note", "purchase_bill", "vendor_payment", "debit_note", "refund"} {
			var entryID uuid.UUID
			partnerID := uuid.New()
			seq := int64(9000 + i)
			err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
				err := tx.QueryRow(t.Context(), `
					INSERT INTO accounting.journal_entries (company_id, entry_date, description, source_type, created_by, updated_by)
					VALUES ($1, '2042-01-20', $2, $3, $4, $4) RETURNING id
				`, companyID, "Doc "+src, src, financeID).Scan(&entryID)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(t.Context(), `
					INSERT INTO accounting.journal_lines (company_id, entry_id, line_number, account_id, debit, credit, memo, partner_id)
					VALUES ($1, $2, 1, $3, 50.00, 0, '', $5), ($1, $2, 2, $4, 0, 50.00, '', NULL)
				`, companyID, entryID, ar.ID, cash.ID, partnerID); err != nil {
					return err
				}
				_, err = tx.Exec(t.Context(), `
					UPDATE accounting.journal_entries
					SET status = 'posted', fiscal_period_id = $3, entry_number = $4, number_seq = $5, posted_by = $6, posted_at = now()
					WHERE company_id = $1 AND id = $2
				`, companyID, entryID, periodID, "JE-90000"+string(rune('1'+i)), seq, financeID)
				return err
			})
			require.NoError(t, err)

			admin.failure(t, "POST", journalPath+"/"+entryID.String()+"/reverse", map[string]string{
				"reversal_date": "2042-01-21", "reason": "Try reverse doc",
			}, 409, "managed_by_document")
			admin.failure(t, "POST", journalPath+"/"+entryID.String()+"/copy", nil, 409, "managed_by_document")
		}
	})

	t.Run("used VAT rate cannot change rate or account", func(t *testing.T) {
		var usedRateID uuid.UUID
		list := decode[accounting.Page[taxRateResponse]](t, admin.request(t, "GET", taxRatesPath, nil, 200))
		for _, item := range list.Items {
			if item.Name == "VAT 15%" {
				usedRateID = item.ID
			}
		}
		require.NotEqual(t, uuid.Nil, usedRateID)

		// Build a router with a TaxRateUsageChecker stub marking usedRateID as used on a posted document.
		logger := slog.New(slog.DiscardHandler)
		companies := company.NewService(f.pool, false)
		users := auth.NewService(f.pool, []byte("chart-test-signing-key-for-test-users"), true, f.mail, companies, "https://example.test")
		router := httpapi.New(logger, f.pool.Ping)
		sessions := auth.NewHandler(users, logger)
		sessions.Register(router)
		companyHandler := company.NewHandler(companies, sessions, users, f.mail, logger)
		companyHandler.Register(router)
		companyHandler.RegisterAudit(router, audit.NewHandler(f.pool, logger))
		svc := accounting.NewService(f.pool, companies, accounting.WithTaxRateUsageChecker(func(_ context.Context, _ pgx.Tx, cid, tid uuid.UUID) (bool, error) {
			return cid == companyID && tid == usedRateID, nil
		}))
		accounting.NewHandler(svc, logger).Register(router, sessions.Authenticate, companyHandler)

		lockedAdmin := newClient(t, router)
		lockedAdmin.request(t, "POST", "/api/v1/auth/login", map[string]string{
			"email": "tax-admin@example.test", "password": "Test account password 123",
		}, 200)
		lockedAdmin.selectCompany(t, companyID)

		otherLiab := admin.create(t, accountPayload("2110", "liability", nil, true))
		otherAsset := admin.create(t, accountPayload("1360", "asset", &assetHeader.ID, true))
		lockedAdmin.failure(t, "PATCH", taxRatesPath+"/"+usedRateID.String(), map[string]any{"rate": "16"}, 409, "conflict")
		lockedAdmin.failure(t, "PATCH", taxRatesPath+"/"+usedRateID.String(), map[string]any{"account_id": otherLiab.ID}, 409, "conflict")
		lockedAdmin.failure(t, "PATCH", taxRatesPath+"/"+usedRateID.String(), map[string]any{"input_account_id": otherAsset.ID}, 409, "conflict")

		// Renaming without changing rate/account and deactivating remain allowed.
		renamed := decode[taxRateResponse](t, lockedAdmin.request(t, "PATCH", taxRatesPath+"/"+usedRateID.String(), map[string]any{
			"name": "Standard VAT 15%", "rate": "15",
		}, 200))
		require.Equal(t, "Standard VAT 15%", renamed.Name)
		deact := decode[taxRateResponse](t, lockedAdmin.request(t, "POST", taxRatesPath+"/"+usedRateID.String()+"/deactivate", nil, 200))
		require.False(t, deact.IsActive)
	})
}

func assertTaxAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
	t.Helper()
	var count int
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FROM audit.audit_logs
			WHERE company_id = $1 AND request_id = $2 AND action = $3 AND entity_id = $4
		`, companyID, response.Header().Get("X-Request-ID"), action, entityID).Scan(&count)
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
