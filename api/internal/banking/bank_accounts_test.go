package banking_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/banking"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

const bankAccountsPath = "/api/v1/bank-accounts"

type mailInbox chan email.Message

func (m mailInbox) Send(_ context.Context, message email.Message) error {
	m <- message
	return nil
}

type fixture struct {
	pool    *db.Pool
	owner   *pgx.Conn
	router  http.Handler
	mail    mailInbox
	acctSvc *accounting.Service
	bankSvc *banking.Service
}

func newFixture(t *testing.T, bankOpts ...banking.ServiceOption) fixture {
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
	users := auth.NewService(pool, []byte("banking-test-signing-key-for-test-users"), true, mail, companies, "https://example.test")
	router := httpapi.New(logger, pool.Ping)
	sessions := auth.NewHandler(users, logger)
	sessions.Register(router)
	companyHandler := company.NewHandler(companies, sessions, users, mail, logger)
	companyHandler.Register(router)
	companyHandler.RegisterAudit(router, audit.NewHandler(pool, logger))

	acctSvc := accounting.NewService(pool, companies,
		accounting.WithLinkedAccountChecker(banking.IsAccountLinked),
		accounting.WithBankPostingGuard(banking.CheckBankPostingDate),
	)
	accounting.NewHandler(acctSvc, logger).Register(router, sessions.Authenticate, companyHandler)

	bankSvc := banking.NewService(pool, companies, acctSvc, bankOpts...)
	banking.RegisterBatchItemTypes(acctSvc, bankSvc)
	banking.NewHandler(bankSvc, logger).Register(router, sessions.Authenticate, companyHandler)

	return fixture{pool: pool, owner: owner, router: router, mail: mail, acctSvc: acctSvc, bankSvc: bankSvc}
}

type client struct {
	router http.Handler
	jar    http.CookieJar
}

func newClient(t *testing.T, router http.Handler) *client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &client{router: router, jar: jar}
}

func (f fixture) user(t *testing.T, address string) (*client, uuid.UUID) {
	t.Helper()
	const password = "Test account password 123"
	c := newClient(t, f.router)
	user := decode[auth.User](t, c.request(t, "POST", "/api/v1/auth/signup", map[string]string{
		"email": address, "name": "Test User", "password": password,
	}, 201))
	fields := strings.Fields((<-f.mail).Body)
	c.request(t, "POST", "/api/v1/auth/verify-email", map[string]string{"token": fields[len(fields)-1]}, 204)
	c.request(t, "POST", "/api/v1/auth/login", map[string]string{"email": address, "password": password}, 200)
	return c, user.ID
}

func (f fixture) admin(t *testing.T, address string) (*client, uuid.UUID) {
	t.Helper()
	c, _ := f.user(t, address)
	id := c.registerCompany(t)
	c.selectCompany(t, id)
	return c, id
}

func (c *client) registerCompany(t *testing.T) uuid.UUID {
	t.Helper()
	res := c.request(t, "POST", "/api/v1/companies", map[string]string{"name": "Bank Test Co " + uuid.NewString()[:8]}, 201)
	var body struct {
		ID uuid.UUID `json:"id"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
	return body.ID
}

func (c *client) selectCompany(t *testing.T, companyID uuid.UUID) {
	t.Helper()
	c.request(t, "POST", "/api/v1/me/active-company", map[string]uuid.UUID{"company_id": companyID}, 200)
}

func (c *client) send(ctx context.Context, method, path string, body any) *httptest.ResponseRecorder {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			panic(err)
		}
	}
	req := httptest.NewRequest(method, "https://example.test"+path, bytes.NewReader(payload))
	req = req.WithContext(ctx)
	target, _ := url.Parse("https://example.test" + path)
	for _, cookie := range c.jar.Cookies(target) {
		req.AddCookie(cookie)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != "GET" {
		req.Header.Set("X-CSRF-Protection", "1")
	}
	res := httptest.NewRecorder()
	c.router.ServeHTTP(res, req)
	c.jar.SetCookies(target, res.Result().Cookies())
	return res
}

func (c *client) request(t *testing.T, method, path string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	res := c.send(t.Context(), method, path, body)
	require.Equal(t, want, res.Code, "%s %s -> %s", method, path, res.Body.String())
	return res
}

func (c *client) failure(t *testing.T, method, path string, body any, wantStatus int, wantCode string) {
	t.Helper()
	res := c.request(t, method, path, body, wantStatus)
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &envelope))
	require.Equal(t, wantCode, envelope.Error.Code, "body: %s", res.Body.String())
}

func decodeJSON(data []byte, out any) error {
	return json.Unmarshal(data, out)
}

func decode[T any](t *testing.T, res *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &out), "body: %s", res.Body.String())
	return out
}

type idResult struct {
	ID uuid.UUID `json:"id"`
}

type bankAccountResponse struct {
	ID                       uuid.UUID  `json:"id"`
	CompanyID                uuid.UUID  `json:"company_id"`
	Name                     string     `json:"name"`
	Kind                     string     `json:"kind"`
	AccountID                uuid.UUID  `json:"account_id"`
	BankName                 string     `json:"bank_name"`
	AccountNumber            string     `json:"account_number"`
	DefaultFeeAccountID      *uuid.UUID `json:"default_fee_account_id"`
	DefaultInterestAccountID *uuid.UUID `json:"default_interest_account_id"`
	IsActive                 bool       `json:"is_active"`
	Notes                    string     `json:"notes"`
	Version                  int32      `json:"version"`
}

type bankAccountPage struct {
	Items    []bankAccountResponse `json:"items"`
	Page     int32                 `json:"page"`
	PageSize int32                 `json:"page_size"`
}

type balanceResponse struct {
	BankAccountID uuid.UUID `json:"bank_account_id"`
	AsOf          string    `json:"as_of"`
	Balance       string    `json:"balance"`
}

func TestBankAccounts(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "bank-admin@example.test")
	other, otherCompanyID := f.admin(t, "bank-other@example.test")

	finance, financeID := f.user(t, "bank-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "bank-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	createAcct := func(c *client, code, name, typ, subtype string, postable bool) uuid.UUID {
		body := map[string]any{
			"code": code, "name": name, "type": typ, "is_postable": postable,
		}
		if subtype != "" {
			body["subtype"] = subtype
		}
		return decode[idResult](t, c.request(t, "POST", "/api/v1/accounts", body, 201)).ID
	}

	bankGL := createAcct(admin, "1020", "CBE Checking", "asset", "bank", true)
	bankGL2 := createAcct(admin, "1021", "Awash Checking", "asset", "bank", true)
	cashGL := createAcct(admin, "1010", "Petty Cash", "asset", "cash", true)
	arGL := createAcct(admin, "1200", "Accounts Receivable", "asset", "accounts_receivable", true)
	inactiveGL := createAcct(admin, "1090", "Old Bank", "asset", "bank", true)
	admin.request(t, "POST", "/api/v1/accounts/"+inactiveGL.String()+"/deactivate", nil, 200)
	headerGL := createAcct(admin, "1000", "Cash & Bank", "asset", "", false)
	feeGL := createAcct(admin, "5100", "Bank Charges", "expense", "", true)
	interestGL := createAcct(admin, "4200", "Interest Income", "revenue", "", true)
	equityGL := createAcct(admin, "3010", "Owner Equity", "equity", "", true)

	otherBankGL := createAcct(other, "1020", "Other Bank", "asset", "bank", true)

	// Map AR as control account
	admin.request(t, "PUT", "/api/v1/account-mappings/accounts_receivable", map[string]any{"account_id": arGL}, 200)

	// Create fiscal year for balance / posting tests
	admin.request(t, "POST", "/api/v1/fiscal-years", map[string]any{
		"name": "FY 2026", "start_date": "2026-01-01", "end_date": "2026-12-31", "mode": "monthly",
	}, 201)

	t.Run("CRUD, roles, version conflict, duplicates, filters, and audit", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", bankAccountsPath, nil, 401)
		platform.failure(t, "GET", bankAccountsPath, nil, 403, "forbidden")

		// Finance cannot write
		finance.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "Unauthorized", "kind": "bank", "account_id": bankGL2,
		}, 403, "forbidden")

		// Admin creates bank and cash accounts
		bank := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
			"name":                        "  CBE Main  ",
			"kind":                        "bank",
			"account_id":                  bankGL,
			"bank_name":                   "Commercial Bank of Ethiopia",
			"account_number":              "1000123456",
			"default_fee_account_id":      feeGL,
			"default_interest_account_id": interestGL,
			"notes":                       "Primary operating account",
		}, 201))
		require.Equal(t, companyID, bank.CompanyID)
		require.Equal(t, "CBE Main", bank.Name)
		require.Equal(t, "bank", bank.Kind)
		require.Equal(t, bankGL, bank.AccountID)
		require.Equal(t, int32(1), bank.Version)
		require.True(t, bank.IsActive)
		require.NotNil(t, bank.DefaultFeeAccountID)
		require.Equal(t, feeGL, *bank.DefaultFeeAccountID)
		require.NotNil(t, bank.DefaultInterestAccountID)
		require.Equal(t, interestGL, *bank.DefaultInterestAccountID)

		cash := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
			"name":       "Main Petty Cash",
			"kind":       "cash",
			"account_id": cashGL,
		}, 201))
		require.Equal(t, "cash", cash.Kind)

		// Finance can read
		got := decode[bankAccountResponse](t, finance.request(t, "GET", bankAccountsPath+"/"+bank.ID.String(), nil, 200))
		require.Equal(t, bank.ID, got.ID)
		list := decode[bankAccountPage](t, finance.request(t, "GET", bankAccountsPath, nil, 200))
		require.Len(t, list.Items, 2)

		// Filters
		onlyCash := decode[bankAccountPage](t, admin.request(t, "GET", bankAccountsPath+"?kind=cash", nil, 200))
		require.Len(t, onlyCash.Items, 1)
		require.Equal(t, cash.ID, onlyCash.Items[0].ID)
		searched := decode[bankAccountPage](t, admin.request(t, "GET", bankAccountsPath+"?q=cbe", nil, 200))
		require.Len(t, searched.Items, 1)

		// Duplicate name and duplicate account_id refused
		admin.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "CBE Main", "kind": "bank", "account_id": bankGL2,
		}, 409, "conflict")
		admin.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "Duplicate GL", "kind": "bank", "account_id": bankGL,
		}, 409, "conflict")

		// Finance cannot update, deactivate, or reactivate
		finance.failure(t, "PATCH", bankAccountsPath+"/"+bank.ID.String(), map[string]any{
			"version": 1, "name": "Hacked",
		}, 403, "forbidden")
		finance.failure(t, "POST", bankAccountsPath+"/"+bank.ID.String()+"/deactivate", nil, 403, "forbidden")
		finance.failure(t, "POST", bankAccountsPath+"/"+bank.ID.String()+"/reactivate", nil, 403, "forbidden")

		// Patch updates and clears optional account with null; stale version rejected
		updated := decode[bankAccountResponse](t, admin.request(t, "PATCH", bankAccountsPath+"/"+bank.ID.String(), map[string]any{
			"version":                1,
			"name":                   "CBE Operating",
			"default_fee_account_id": nil,
			"notes":                  "Updated notes",
		}, 200))
		require.Equal(t, int32(2), updated.Version)
		require.Equal(t, "CBE Operating", updated.Name)
		require.Nil(t, updated.DefaultFeeAccountID)
		require.NotNil(t, updated.DefaultInterestAccountID)
		require.Equal(t, "Updated notes", updated.Notes)

		admin.failure(t, "PATCH", bankAccountsPath+"/"+bank.ID.String(), map[string]any{
			"version": 1, "name": "Stale",
		}, 409, "version_conflict")

		// Audit records exist for create and update (queried via audit-logs API under tenant RLS)
		auditRes := decode[struct {
			Items []struct {
				Action     string `json:"action"`
				EntityType string `json:"entity_type"`
				EntityID   string `json:"entity_id"`
			} `json:"items"`
		}](t, admin.request(t, "GET", "/api/v1/audit-logs?entity_type=bank_account&entity_id="+bank.ID.String(), nil, 200))
		actions := make([]string, 0, len(auditRes.Items))
		for _, item := range auditRes.Items {
			require.Equal(t, "bank_account", item.EntityType)
			require.Equal(t, bank.ID.String(), item.EntityID)
			actions = append(actions, item.Action)
		}
		require.Contains(t, actions, "bank_account_created")
		require.Contains(t, actions, "bank_account_updated")
	})

	t.Run("account type, status, control account, and default fee/interest validation", func(t *testing.T) {
		// Inactive account
		admin.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "Inactive", "kind": "bank", "account_id": inactiveGL,
		}, 400, "validation_failed")
		// Header account
		admin.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "Header", "kind": "bank", "account_id": headerGL,
		}, 400, "validation_failed")
		// Non-asset account
		admin.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "Wrong Type", "kind": "bank", "account_id": equityGL,
		}, 400, "validation_failed")
		// Control account
		admin.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "Control AR", "kind": "bank", "account_id": arGL,
		}, 400, "validation_failed")
		// Cross-company account
		admin.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "Cross Co", "kind": "bank", "account_id": otherBankGL,
		}, 400, "validation_failed")
		// Invalid default fee account (must be expense)
		admin.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "Bad Fee", "kind": "bank", "account_id": bankGL2, "default_fee_account_id": interestGL,
		}, 400, "validation_failed")
		// Invalid default interest account (must be revenue)
		admin.failure(t, "POST", bankAccountsPath, map[string]any{
			"name": "Bad Interest", "kind": "bank", "account_id": bankGL2, "default_interest_account_id": feeGL,
		}, 400, "validation_failed")
	})

	t.Run("linked ledger account guard blocks deactivate, delete, retype, and header", func(t *testing.T) {
		admin.failure(t, "POST", "/api/v1/accounts/"+bankGL.String()+"/deactivate", nil, 409, "conflict")
		admin.failure(t, "DELETE", "/api/v1/accounts/"+bankGL.String(), nil, 409, "conflict")
		admin.failure(t, "PATCH", "/api/v1/accounts/"+bankGL.String(), map[string]any{"type": "liability"}, 409, "conflict")
		admin.failure(t, "PATCH", "/api/v1/accounts/"+bankGL.String(), map[string]any{"is_postable": false}, 409, "conflict")
		// Renaming the linked ledger account is still allowed
		admin.request(t, "PATCH", "/api/v1/accounts/"+bankGL.String(), map[string]any{"name": "CBE Main Checking"}, 200)
	})

	t.Run("balance as of date and deactivation/reactivation rules", func(t *testing.T) {
		awash := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
			"name": "Awash Savings", "kind": "bank", "account_id": bankGL2,
		}, 201))

		// Draft entry should not affect balance
		admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
			"entry_date":    "2026-01-10",
			"description":   "Draft deposit",
			"save_as_draft": true,
			"lines": []map[string]any{
				{"account_id": bankGL2, "debit": "500.00"},
				{"account_id": equityGL, "credit": "500.00"},
			},
		}, 201)

		balZero := decode[balanceResponse](t, admin.request(t, "GET", bankAccountsPath+"/"+awash.ID.String()+"/balance?as_of=2026-01-15", nil, 200))
		require.Equal(t, "0.00", balZero.Balance)

		// Posted entry updates balance on/after its date
		je := decode[idResult](t, admin.request(t, "POST", "/api/v1/journal-entries", map[string]any{
			"entry_date":  "2026-01-15",
			"description": "Initial deposit",
			"lines": []map[string]any{
				{"account_id": bankGL2, "debit": "1250.75"},
				{"account_id": equityGL, "credit": "1250.75"},
			},
		}, 201))

		balBefore := decode[balanceResponse](t, admin.request(t, "GET", bankAccountsPath+"/"+awash.ID.String()+"/balance?as_of=2026-01-14", nil, 200))
		require.Equal(t, "0.00", balBefore.Balance)
		balOn := decode[balanceResponse](t, admin.request(t, "GET", bankAccountsPath+"/"+awash.ID.String()+"/balance?as_of=2026-01-15", nil, 200))
		require.Equal(t, "1250.75", balOn.Balance)

		// Deactivation blocked while balance is non-zero
		admin.failure(t, "POST", bankAccountsPath+"/"+awash.ID.String()+"/deactivate", nil, 409, "conflict")

		// Reverse entry to bring balance back to zero
		admin.request(t, "POST", "/api/v1/journal-entries/"+je.ID.String()+"/reverse", map[string]any{
			"reversal_date": "2026-01-20", "reason": "Close account",
		}, 201)

		balAfter := decode[balanceResponse](t, admin.request(t, "GET", bankAccountsPath+"/"+awash.ID.String()+"/balance?as_of=2026-01-20", nil, 200))
		require.Equal(t, "0.00", balAfter.Balance)

		deactivated := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath+"/"+awash.ID.String()+"/deactivate", nil, 200))
		require.False(t, deactivated.IsActive)
		reactivated := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath+"/"+awash.ID.String()+"/reactivate", nil, 200))
		require.True(t, reactivated.IsActive)

		auditRes := decode[struct {
			Items []struct {
				Action string `json:"action"`
			} `json:"items"`
		}](t, admin.request(t, "GET", "/api/v1/audit-logs?entity_type=bank_account&entity_id="+awash.ID.String(), nil, 200))
		actions := make([]string, 0, len(auditRes.Items))
		for _, item := range auditRes.Items {
			actions = append(actions, item.Action)
		}
		require.Contains(t, actions, "bank_account_deactivated")
		require.Contains(t, actions, "bank_account_reactivated")
	})

	t.Run("cross-tenant isolation and RLS guard", func(t *testing.T) {
		list := decode[bankAccountPage](t, admin.request(t, "GET", bankAccountsPath, nil, 200))
		require.NotEmpty(t, list.Items)
		targetID := list.Items[0].ID

		other.failure(t, "GET", bankAccountsPath+"/"+targetID.String(), nil, 404, "not_found")
		other.failure(t, "PATCH", bankAccountsPath+"/"+targetID.String(), map[string]any{"version": 1, "name": "Steal"}, 404, "not_found")
		other.failure(t, "POST", bankAccountsPath+"/"+targetID.String()+"/deactivate", nil, 404, "not_found")
		other.failure(t, "POST", bankAccountsPath+"/"+targetID.String()+"/reactivate", nil, 404, "not_found")
		other.failure(t, "GET", bankAccountsPath+"/"+targetID.String()+"/balance", nil, 404, "not_found")

		// RLS check as fin_app scoped to other company sees 0 rows of companyID
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: otherCompanyID.String()}, func(tx pgx.Tx) error {
			var count int
			if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM banking.bank_accounts WHERE company_id = $1`, companyID).Scan(&count); err != nil {
				return err
			}
			require.Equal(t, 0, count)
			return nil
		}))

		// Composite FK refuses cross-company ledger account even as owner
		_, err := f.owner.Exec(t.Context(),
			`INSERT INTO banking.bank_accounts (company_id, name, kind, account_id, created_by) VALUES ($1, 'Cross FK', 'bank', $2, $3)`,
			otherCompanyID, bankGL, platformID,
		)
		require.Error(t, err)
	})
}

func TestBankAccountDeactivationBlockedByDraftTransactions(t *testing.T) {
	f := newFixture(t, banking.WithDraftTransactionChecker(func(context.Context, pgx.Tx, uuid.UUID, uuid.UUID) (bool, error) {
		return true, nil
	}))
	admin, _ := f.admin(t, "bank-draft-guard@example.test")
	bankGL := decode[idResult](t, admin.request(t, "POST", "/api/v1/accounts", map[string]any{
		"code": "1020", "name": "Main Bank", "type": "asset", "subtype": "bank", "is_postable": true,
	}, 201)).ID
	bank := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "Main Bank", "kind": "bank", "account_id": bankGL,
	}, 201))

	admin.failure(t, "POST", bankAccountsPath+"/"+bank.ID.String()+"/deactivate", nil, 409, "conflict")
}
