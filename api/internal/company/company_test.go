package company

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func TestCompanyEndpoints(t *testing.T) {
	raw, ownerURL := dbtest.OpenWithOwner(t, 4)
	ctx := t.Context()
	pool, err := db.Open(ctx, raw.Config().ConnString())
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	owner, err := pgx.Connect(ctx, ownerURL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = owner.Close(context.Background()) })

	mux, authService, mail := testRouter(pool, true)
	creator := newClient(t, mux)
	other := newClient(t, mux)
	account := seedAccount(t, authService, mail, "founder@example.test")
	seedAccount(t, authService, mail, "other@example.test")

	const (
		register      = "/api/v1/companies"
		list          = "/api/v1/me/companies"
		selectCompany = "/api/v1/me/active-company"
		current       = "/api/v1/company"
		refresh       = "/api/v1/auth/refresh"
		logout        = "/api/v1/auth/logout"
	)
	for _, endpoint := range []struct{ method, path string }{
		{"POST", register}, {"GET", list}, {"POST", selectCompany}, {"GET", current}, {"PATCH", current},
	} {
		creator.request(t, endpoint.method, endpoint.path, nil, 401)
	}
	creator.login(t, account.Email)
	other.login(t, "other@example.test")
	creator.error(t, "POST", register, map[string]string{"name": "   "}, 400, ErrValidation)
	creator.error(t, "POST", register, map[string]string{"name": "Invalid", "status": "active"}, 400, ErrValidation)
	creator.error(t, "GET", current, nil, 403, ErrCompanyRequired)

	first := createdCompany(t, creator, "First Company")
	second := createdCompany(t, creator, "Second Company")
	unrelated := createdCompany(t, other, "Other Company")
	require.Equal(t, "pending_approval", first.Status)
	require.Equal(t, "ETB", first.BaseCurrency)
	require.Equal(t, int32(1), first.FiscalYearStartMonth)
	require.Equal(t, "gregorian", first.CalendarType)
	require.Equal(t, "accrual", first.AccountingMethod)
	require.Equal(t, "en", first.Language)
	require.False(t, first.FinanceCanViewAllActivity)

	page := decode[CompanyPage](t, creator.request(t, "GET", list, nil, 200))
	require.ElementsMatch(t, []MemberCompany{
		{ID: first.ID, Name: first.Name, Status: first.Status, Role: Admin},
		{ID: second.ID, Name: second.Name, Status: second.Status, Role: Admin},
	}, page.Items)
	require.Equal(t, int32(25), page.PageSize)
	nextPage := decode[CompanyPage](t, creator.request(t, "GET", list+"?page=2&page_size=1", nil, 200))
	require.Len(t, nextPage.Items, 1)
	require.Equal(t, int32(2), nextPage.Page)
	creator.error(t, "GET", list+"?page_size=101", nil, 400, ErrValidation)

	creator.error(t, "POST", selectCompany, companyID(unrelated.ID), 403, ErrMembership)
	selection := decode[auth.Identity](t, creator.request(t, "POST", selectCompany, companyID(first.ID), 200))
	require.Equal(t, auth.Identity{UserID: account.ID, CompanyID: first.ID, Role: Admin}, selection)
	require.Equal(t, first.ID, decode[Company](t, creator.request(t, "GET", current+"?company_id="+unrelated.ID.String(), nil, 200)).ID)
	creator.request(t, "POST", refresh, nil, 200)
	require.Equal(t, first.ID, decode[Company](t, creator.request(t, "GET", current, nil, 200)).ID)
	creator.request(t, "POST", selectCompany, companyID(second.ID), 200)
	require.Equal(t, second.ID, decode[Company](t, creator.request(t, "GET", current, nil, 200)).ID)
	creator.request(t, "POST", selectCompany, companyID(first.ID), 200)

	for _, tc := range []struct {
		status string
		code   Error
	}{{"pending_approval", ErrPending}, {"rejected", ErrRejected}, {"suspended", ErrSuspended}} {
		updateCompanyFixture(t, owner, first.ID, "UPDATE company.companies SET status = $1 WHERE id = $2", tc.status, first.ID)
		creator.error(t, "PATCH", current, map[string]string{"name": "Blocked"}, 403, tc.code)
		require.Equal(t, tc.status, decode[Company](t, creator.request(t, "GET", current, nil, 200)).Status)
		creator.request(t, "GET", list, nil, 200)
	}
	creator.request(t, "POST", logout, nil, 204)
	creator.request(t, "GET", current, nil, 401)
	creator.login(t, account.Email)
	creator.request(t, "POST", selectCompany, companyID(first.ID), 200)

	updateCompanyFixture(t, owner, first.ID, "UPDATE company.companies SET status = 'active' WHERE id = $1", first.ID)
	creator.error(t, "PATCH", current, map[string]int{"fiscal_year_start_month": 13}, 400, ErrValidation)
	creator.error(t, "PATCH", current, map[string]string{"company_id": unrelated.ID.String()}, 400, ErrValidation)
	updated := decode[Company](t, creator.request(t, "PATCH", current+"?company_id="+unrelated.ID.String(), map[string]any{
		"name": "Updated Company", "fiscal_year_start_month": 7, "finance_can_view_all_activity": true,
	}, 200))
	require.Equal(t, first.ID, updated.ID)
	require.Equal(t, "Updated Company", updated.Name)
	require.Equal(t, int32(7), updated.FiscalYearStartMonth)
	require.True(t, updated.FinanceCanViewAllActivity)
	require.Equal(t, "ETB", updated.BaseCurrency)
	other.request(t, "POST", selectCompany, companyID(unrelated.ID), 200)
	require.Equal(t, unrelated.Name, decode[Company](t, other.request(t, "GET", current, nil, 200)).Name)

	// Changing the role or disabling the membership takes effect with the same JWT.
	updateCompanyFixture(t, owner, first.ID, "UPDATE company.memberships SET role = 'finance' WHERE company_id = $1 AND user_id = $2", first.ID, account.ID)
	creator.error(t, "PATCH", current, map[string]string{"name": "Blocked"}, 403, ErrForbidden)
	creator.request(t, "GET", current, nil, 200)
	updateCompanyFixture(t, owner, first.ID, "UPDATE company.memberships SET status = 'disabled' WHERE company_id = $1 AND user_id = $2", first.ID, account.ID)
	creator.error(t, "GET", current, nil, 403, ErrMembership)
	creator.error(t, "PATCH", current, map[string]string{"name": "Blocked"}, 403, ErrMembership)
	creator.error(t, "POST", refresh, nil, 403, ErrMembership)
	creator.error(t, "POST", selectCompany, companyID(first.ID), 403, ErrMembership)
	require.Equal(t, []MemberCompany{{ID: second.ID, Name: second.Name, Status: second.Status, Role: Admin}},
		decode[CompanyPage](t, creator.request(t, "GET", list, nil, 200)).Items)
	creator.request(t, "POST", selectCompany, companyID(second.ID), 200)

	t.Run("approval disabled creates a usable trial", func(t *testing.T) {
		router, _, _ := testRouter(pool, false)
		client := newClient(t, router)
		client.login(t, account.Email)
		trial := createdCompany(t, client, "Trial Company")
		require.Equal(t, "trial", trial.Status)
		client.request(t, "POST", selectCompany, companyID(trial.ID), 200)
		client.request(t, "PATCH", current, map[string]string{"name": "Edited Trial"}, 200)
	})
}

func updateCompanyFixture(t *testing.T, owner *pgx.Conn, companyID uuid.UUID, query string, args ...any) {
	t.Helper()
	ctx := t.Context()
	require.NoError(t, pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.company_id', $1, true)", companyID.String()); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, query, args...)
		if err != nil {
			return err
		}
		require.EqualValues(t, 1, tag.RowsAffected())
		return nil
	}))
}

type captureMail chan email.Message

func (m captureMail) Send(_ context.Context, message email.Message) error {
	m <- message
	return nil
}

func testRouter(pool *db.Pool, approvalRequired bool) (http.Handler, *auth.Service, captureMail) {
	return testRouterWithSignup(pool, approvalRequired, true)
}

func testRouterWithSignup(pool *db.Pool, approvalRequired, signupEnabled bool) (http.Handler, *auth.Service, captureMail) {
	mail := make(captureMail, 4)
	router, service := testRouterWithMail(pool, approvalRequired, signupEnabled, mail)
	return router, service, mail
}

func testRouterWithMail(pool *db.Pool, approvalRequired, signupEnabled bool, mail email.Sender) (http.Handler, *auth.Service) {
	logger := slog.New(slog.DiscardHandler)
	companies := NewService(pool, approvalRequired)
	service := auth.NewService(pool, []byte("test-signing-key-for-company-endpoints"), signupEnabled, mail, companies, "https://example.test")
	sessions := auth.NewHandler(service, logger)
	router := httpapi.New(logger, pool.Ping)
	sessions.Register(router)
	handler := NewHandler(companies, sessions, service, mail, logger)
	handler.Register(router)
	logs := audit.NewHandler(pool, logger)
	handler.RegisterAudit(router, logs)
	handler.RegisterPlatform(router, logs)
	return router, service
}

const password = "Initial password 123"

func seedAccount(t *testing.T, service *auth.Service, mail captureMail, address string) auth.User {
	t.Helper()
	created, err := service.Signup(t.Context(), address, password, "Test User")
	require.NoError(t, err)
	message := <-mail
	fields := strings.Fields(message.Body)
	require.NoError(t, service.VerifyEmail(t.Context(), fields[len(fields)-1]))
	return created
}

type testClient struct {
	router http.Handler
	jar    *cookiejar.Jar
}

func newClient(t *testing.T, handler http.Handler) *testClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &testClient{router: handler, jar: jar}
}

func (c *testClient) request(t *testing.T, method, path string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	require.NoError(t, err)
	result := c.send(t.Context(), method, path, payload)
	require.Equal(t, status, result.Code, result.Body.String())
	require.NotEmpty(t, result.Header().Get("X-Request-ID"))
	return result
}

func (c *testClient) send(ctx context.Context, method, path string, payload []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, method, "https://example.test"+path, bytes.NewReader(payload))
	req.Header.Set("X-CSRF-Protection", "1")
	req.Header.Set("User-Agent", "company-test-client")
	req.RemoteAddr = "192.0.2.42:4321"
	for _, cookie := range c.jar.Cookies(req.URL) {
		req.AddCookie(cookie)
	}
	result := httptest.NewRecorder()
	c.router.ServeHTTP(result, req)
	c.jar.SetCookies(req.URL, result.Result().Cookies())
	return result
}

func (c *testClient) error(t *testing.T, method, path string, body any, status int, code Error) {
	t.Helper()
	result := decode[struct {
		Error struct {
			Code Error `json:"code"`
		} `json:"error"`
	}](t, c.request(t, method, path, body, status))
	require.Equal(t, code, result.Error.Code)
}

func (c *testClient) login(t *testing.T, address string) {
	t.Helper()
	c.request(t, "POST", "/api/v1/auth/login", map[string]string{"email": address, "password": password}, 200)
}

func createdCompany(t *testing.T, c *testClient, name string) Company {
	t.Helper()
	return decode[Company](t, c.request(t, "POST", "/api/v1/companies", map[string]string{"name": name}, 201))
}

func companyID(id uuid.UUID) map[string]string {
	return map[string]string{"company_id": id.String()}
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	return result
}
