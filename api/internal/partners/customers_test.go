package partners_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

const customersPath = "/api/v1/customers"

type customerResponse struct {
	ID                    uuid.UUID `json:"id"`
	CompanyID             uuid.UUID `json:"company_id"`
	Code                  string    `json:"code"`
	Name                  string    `json:"name"`
	TIN                   string    `json:"tin"`
	VATRegistrationNumber string    `json:"vat_registration_number"`
	ContactName           string    `json:"contact_name"`
	Phone                 string    `json:"phone"`
	Email                 string    `json:"email"`
	Address               string    `json:"address"`
	PaymentTermsDays      int32     `json:"payment_terms_days"`
	CreditLimit           *string   `json:"credit_limit"`
	IsWithholdingAgent    bool      `json:"is_withholding_agent"`
	IsActive              bool      `json:"is_active"`
	Notes                 string    `json:"notes"`
	Warnings              []string  `json:"warnings"`
}

type customerPage struct {
	Items    []customerResponse `json:"items"`
	Page     int32              `json:"page"`
	PageSize int32              `json:"page_size"`
}

type customerBalanceResponse struct {
	CustomerID          uuid.UUID `json:"customer_id"`
	InvoicesOutstanding string    `json:"invoices_outstanding"`
	UnappliedCredits    string    `json:"unapplied_credits"`
	NetBalance          string    `json:"net_balance"`
}

func TestCustomers(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "cust-admin@example.test")
	other, _ := f.admin(t, "cust-other@example.test")

	finance, financeID := f.user(t, "cust-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "cust-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	t.Run("CRUD, code sequencing, duplicate TIN warning, and audit", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", customersPath, nil, 401)
		platform.failure(t, "GET", customersPath, nil, 403, "forbidden")

		// Validation checks
		admin.failure(t, "POST", customersPath, map[string]any{"name": "   "}, 400, "validation_failed")
		admin.failure(t, "POST", customersPath, map[string]any{"name": "Bad Terms", "payment_terms_days": -1}, 400, "validation_failed")
		admin.failure(t, "POST", customersPath, map[string]any{"name": "Bad Limit", "credit_limit": "-10.00"}, 400, "validation_failed")
		admin.failure(t, "POST", customersPath, map[string]any{"name": "Bad Email", "email": "not-an-email"}, 400, "validation_failed")

		firstRes := admin.request(t, "POST", customersPath, map[string]any{
			"name":                    "Addis Trading PLC",
			"tin":                     "0012345678",
			"vat_registration_number": "VAT-001",
			"contact_name":            "Abebe",
			"phone":                   "+251911000001",
			"email":                   "billing@addis.test",
			"address":                 "Bole, Addis Ababa",
			"payment_terms_days":      30,
			"credit_limit":            "50000.00",
			"is_withholding_agent":    true,
			"notes":                   "VIP customer",
		}, 201)
		first := decode[customerResponse](t, firstRes)
		require.Equal(t, "C-000001", first.Code)
		require.Equal(t, "Addis Trading PLC", first.Name)
		require.NotNil(t, first.CreditLimit)
		require.Equal(t, "50000.00", *first.CreditLimit)
		require.True(t, first.IsWithholdingAgent)
		require.True(t, first.IsActive)
		require.Empty(t, first.Warnings)
		assertCustomerAudit(t, f, companyID, firstRes, "customer_created", first.ID)

		// Finance can create and edit customers; duplicate TIN returns a warning, not an error.
		secondRes := finance.request(t, "POST", customersPath, map[string]any{
			"name": "Duplicate TIN Co",
			"tin":  "0012345678",
		}, 201)
		second := decode[customerResponse](t, secondRes)
		require.Equal(t, "C-000002", second.Code)
		require.Len(t, second.Warnings, 1)
		assertCustomerAudit(t, f, companyID, secondRes, "customer_created", second.ID)

		// Finance can update and clear credit_limit via explicit null.
		patchRes := finance.request(t, "PATCH", customersPath+"/"+first.ID.String(), map[string]any{
			"name":         "Addis Trading Updated",
			"credit_limit": nil,
		}, 200)
		updated := decode[customerResponse](t, patchRes)
		require.Equal(t, "Addis Trading Updated", updated.Name)
		require.Nil(t, updated.CreditLimit)
		require.Len(t, updated.Warnings, 1)
		assertCustomerAudit(t, f, companyID, patchRes, "customer_updated", first.ID)

		// Clearing second's TIN removes the warning on subsequent update.
		cleared := decode[customerResponse](t, finance.request(t, "PATCH", customersPath+"/"+second.ID.String(), map[string]any{
			"tin": "",
		}, 200))
		require.Empty(t, cleared.Warnings)

		// Read single customer
		fetched := decode[customerResponse](t, finance.request(t, "GET", customersPath+"/"+first.ID.String(), nil, 200))
		require.Equal(t, "Addis Trading Updated", fetched.Name)
	})

	t.Run("search, active filter, deactivation roles, and cross-tenant isolation", func(t *testing.T) {
		list := decode[customerPage](t, finance.request(t, "GET", customersPath, nil, 200))
		require.Len(t, list.Items, 2)
		firstID := list.Items[0].ID

		// Search by name, code, TIN
		byName := decode[customerPage](t, finance.request(t, "GET", customersPath+"?q=updated", nil, 200))
		require.Len(t, byName.Items, 1)
		require.Equal(t, firstID, byName.Items[0].ID)

		byCode := decode[customerPage](t, finance.request(t, "GET", customersPath+"?q=C-000002", nil, 200))
		require.Len(t, byCode.Items, 1)
		require.Equal(t, "C-000002", byCode.Items[0].Code)

		byTIN := decode[customerPage](t, finance.request(t, "GET", customersPath+"?q=0012345678", nil, 200))
		require.Len(t, byTIN.Items, 1)

		// Finance cannot deactivate or reactivate
		finance.failure(t, "POST", customersPath+"/"+firstID.String()+"/deactivate", nil, 403, "forbidden")
		finance.failure(t, "POST", customersPath+"/"+firstID.String()+"/reactivate", nil, 403, "forbidden")

		// Admin deactivates and reactivates
		deactRes := admin.request(t, "POST", customersPath+"/"+firstID.String()+"/deactivate", nil, 200)
		deactivated := decode[customerResponse](t, deactRes)
		require.False(t, deactivated.IsActive)
		assertCustomerAudit(t, f, companyID, deactRes, "customer_deactivated", firstID)

		activeOnly := decode[customerPage](t, finance.request(t, "GET", customersPath+"?is_active=true", nil, 200))
		require.Len(t, activeOnly.Items, 1)
		inactiveOnly := decode[customerPage](t, finance.request(t, "GET", customersPath+"?is_active=false", nil, 200))
		require.Len(t, inactiveOnly.Items, 1)

		reactRes := admin.request(t, "POST", customersPath+"/"+firstID.String()+"/reactivate", nil, 200)
		reactivated := decode[customerResponse](t, reactRes)
		require.True(t, reactivated.IsActive)
		assertCustomerAudit(t, f, companyID, reactRes, "customer_reactivated", firstID)

		// Cross-tenant isolation: other company starts its own C-000001 sequence and cannot access companyID's customers.
		otherFirst := decode[customerResponse](t, other.request(t, "POST", customersPath, map[string]any{"name": "Other Customer"}, 201))
		require.Equal(t, "C-000001", otherFirst.Code)
		other.failure(t, "GET", customersPath+"/"+firstID.String(), nil, 404, "not_found")
		other.failure(t, "PATCH", customersPath+"/"+firstID.String(), map[string]any{"name": "Hack"}, 404, "not_found")
		other.failure(t, "POST", customersPath+"/"+firstID.String()+"/deactivate", nil, 404, "not_found")
		other.failure(t, "GET", customersPath+"/"+firstID.String()+"/balance", nil, 404, "not_found")
		otherList := decode[customerPage](t, other.request(t, "GET", customersPath+"?company_id="+companyID.String(), nil, 200))
		require.Len(t, otherList.Items, 1)
	})

	t.Run("balance endpoint returns zero default and supports stubbed computation", func(t *testing.T) {
		list := decode[customerPage](t, finance.request(t, "GET", customersPath, nil, 200))
		custID := list.Items[0].ID

		zeroBal := decode[customerBalanceResponse](t, finance.request(t, "GET", customersPath+"/"+custID.String()+"/balance", nil, 200))
		require.Equal(t, custID, zeroBal.CustomerID)
		require.Equal(t, "0.00", zeroBal.InvoicesOutstanding)
		require.Equal(t, "0.00", zeroBal.UnappliedCredits)
		require.Equal(t, "0.00", zeroBal.NetBalance)

		// Wire router with a stubbed BalanceCalculator
		logger := slog.New(slog.DiscardHandler)
		companies := company.NewService(f.pool, false)
		users := auth.NewService(f.pool, []byte("partners-test-signing-key-for-test-users"), true, f.mail, companies, "https://example.test")
		router := httpapi.New(logger, f.pool.Ping)
		sessions := auth.NewHandler(users, logger)
		sessions.Register(router)
		companyHandler := company.NewHandler(companies, sessions, users, f.mail, logger)
		companyHandler.Register(router)
		acctSvc := accounting.NewService(f.pool, companies)
		partnerSvc := partners.NewService(f.pool, companies, acctSvc, partners.WithBalanceCalculator(func(_ context.Context, _ pgx.Tx, cid, id uuid.UUID) (partners.CustomerBalance, error) {
			return partners.CustomerBalance{
				CustomerID:          id,
				InvoicesOutstanding: "1500.00",
				UnappliedCredits:    "250.00",
				NetBalance:          "1250.00",
			}, nil
		}))
		partners.NewHandler(partnerSvc, logger).Register(router, sessions.Authenticate, companyHandler)

		stubClient := newClient(t, router)
		stubClient.request(t, "POST", "/api/v1/auth/login", map[string]string{
			"email": "cust-finance@example.test", "password": "Test account password 123",
		}, 200)
		stubClient.selectCompany(t, companyID)
		stubBal := decode[customerBalanceResponse](t, stubClient.request(t, "GET", customersPath+"/"+custID.String()+"/balance", nil, 200))
		require.Equal(t, "1500.00", stubBal.InvoicesOutstanding)
		require.Equal(t, "250.00", stubBal.UnappliedCredits)
		require.Equal(t, "1250.00", stubBal.NetBalance)
	})
}

func assertCustomerAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
	t.Helper()
	var count int
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FROM audit.audit_logs
			WHERE company_id = $1 AND request_id = $2 AND action = $3 AND entity_type = 'customer' AND entity_id = $4
		`, companyID, response.Header().Get("X-Request-ID"), action, entityID).Scan(&count)
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

type mailInbox chan email.Message

func (m mailInbox) Send(_ context.Context, msg email.Message) error {
	select {
	case m <- msg:
	default:
	}
	return nil
}

type fixture struct {
	pool   *db.Pool
	owner  *pgx.Conn
	router http.Handler
	mail   mailInbox
}

func newFixture(t *testing.T) fixture {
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
	users := auth.NewService(pool, []byte("partners-test-signing-key-for-test-users"), true, mail, companies, "https://example.test")
	router := httpapi.New(logger, pool.Ping)
	sessions := auth.NewHandler(users, logger)
	sessions.Register(router)
	companyHandler := company.NewHandler(companies, sessions, users, mail, logger)
	companyHandler.Register(router)
	companyHandler.RegisterAudit(router, audit.NewHandler(pool, logger))
	acctSvc := accounting.NewService(pool, companies)
	accounting.NewHandler(acctSvc, logger).Register(router, sessions.Authenticate, companyHandler)
	partnerSvc := partners.NewService(pool, companies, acctSvc)
	partners.RegisterBatchItemTypes(acctSvc, partnerSvc)
	partners.NewHandler(partnerSvc, logger).Register(router, sessions.Authenticate, companyHandler)
	return fixture{pool: pool, owner: owner, router: router, mail: mail}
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
	res := c.request(t, "POST", "/api/v1/companies", map[string]string{"name": "Test Company " + uuid.NewString()[:8]}, 201)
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

func (c *client) request(t *testing.T, method, path string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	res := c.send(t.Context(), method, path, body)
	require.Equal(t, want, res.Code, "%s %s -> %s", method, path, res.Body.String())
	return res
}

func (c *client) failure(t *testing.T, method, path string, body any, want int, code string) {
	t.Helper()
	res := c.request(t, method, path, body, want)
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &payload))
	require.Equal(t, code, payload.Error.Code)
}

func (c *client) send(ctx context.Context, method, path string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	contentType := ""
	if body != nil {
		contentType = "application/json"
	}
	return c.sendBody(ctx, method, path, &buf, contentType)
}

func (c *client) sendBody(ctx context.Context, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, method, "https://example.test"+path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method != "GET" && method != "HEAD" {
		req.Header.Set("X-CSRF-Protection", "1")
	}
	for _, cookie := range c.jar.Cookies(req.URL) {
		req.AddCookie(cookie)
	}
	res := httptest.NewRecorder()
	c.router.ServeHTTP(res, req)
	c.jar.SetCookies(req.URL, res.Result().Cookies())
	return res
}

func decode[T any](t *testing.T, res *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &out), res.Body.String())
	return out
}
