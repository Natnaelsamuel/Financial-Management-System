package company

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
)

const logsPath = "/api/v1/audit-logs"

type auditRow struct {
	CompanyID       *uuid.UUID     `json:"company_id"`
	ActorUserID     *uuid.UUID     `json:"actor_user_id"`
	ActorEmail      string         `json:"actor_email"`
	ActorRole       string         `json:"actor_role"`
	ActorIsPlatform bool           `json:"actor_is_platform"`
	Action          string         `json:"action"`
	EntityType      string         `json:"entity_type"`
	EntityID        *uuid.UUID     `json:"entity_id"`
	Before          map[string]any `json:"before"`
	After           map[string]any `json:"after"`
	IP              string         `json:"ip"`
	UserAgent       string         `json:"user_agent"`
}

func TestAuditEndpoints(t *testing.T) {
	rawPool, ownerURL := dbtest.OpenWithOwner(t, 4)
	ctx := t.Context()
	pool, err := db.Open(ctx, rawPool.Config().ConnString())
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	owner, err := pgx.Connect(ctx, ownerURL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = owner.Close(context.Background()) })

	router, authService, mail := testRouter(pool, false)
	admin := newClient(t, router)
	admin.request(t, "GET", logsPath, nil, 401)
	const address = "audit-admin@example.test"
	const newPassword = "New audit password 567"
	const authPath = "/api/v1/auth/"
	type event struct {
		id     string
		action string
	}
	var events []event
	remember := func(response *httptest.ResponseRecorder, action string) {
		t.Helper()
		events = append(events, event{response.Header().Get("X-Request-ID"), action})
	}
	login := func(value string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return admin.request(t, "POST", authPath+"login", map[string]string{"email": address, "password": value}, status)
	}
	tokenFromMail := func() string {
		t.Helper()
		select {
		case message := <-mail:
			fields := strings.Fields(message.Body)
			return fields[len(fields)-1]
		case <-time.After(5 * time.Second):
			t.Fatal("expected an email token")
			return ""
		}
	}

	signup := admin.request(t, "POST", authPath+"signup", map[string]string{
		"name": "Audit Admin", "email": address, "password": password,
	}, 201)
	user := decode[auth.User](t, signup)
	remember(signup, "signup")
	verifyToken := tokenFromMail()
	remember(admin.request(t, "POST", authPath+"verify-email", map[string]string{"token": verifyToken}, 204), "email_verified")
	_, err = owner.Exec(ctx, "UPDATE auth.users SET is_platform_admin = true WHERE id = $1", user.ID)
	require.NoError(t, err)
	remember(login("incorrect password", 401), "login_failure")
	firstLogin := login(password, 200)
	remember(firstLogin, "login_success")
	admin.error(t, "GET", logsPath, nil, 403, ErrCompanyRequired)
	oldRefresh := cookieValue(t, firstLogin, "refresh_token")
	access := cookieValue(t, firstLogin, "access_token")
	var passwordHash string
	var tokenDigest string
	require.NoError(t, rawPool.QueryRow(ctx, "SELECT password_hash FROM auth.users WHERE id = $1", user.ID).Scan(&passwordHash))
	require.NoError(t, rawPool.QueryRow(ctx, "SELECT encode(token_hash, 'hex') FROM auth.refresh_tokens WHERE user_id = $1", user.ID).Scan(&tokenDigest))

	registered := admin.request(t, "POST", "/api/v1/companies", map[string]string{"name": "Audited Company"}, 201)
	company := decode[Company](t, registered)
	remember(registered, "company_registered")
	selectPath := "/api/v1/me/active-company"
	remember(admin.request(t, "POST", selectPath, companyID(company.ID), 200), "company_switched")
	remember(admin.request(t, "PATCH", "/api/v1/company", map[string]int{"fiscal_year_start_month": 7}, 200), "company_updated")
	remember(admin.request(t, "POST", authPath+"refresh", nil, 200), "session_refreshed")

	replay := httptest.NewRequestWithContext(ctx, "POST", authPath+"refresh", nil)
	replay.Header.Set("X-CSRF-Protection", "1")
	replay.Header.Set("User-Agent", "company-test-client")
	replay.RemoteAddr = "192.0.2.42:4321"
	replay.AddCookie(&http.Cookie{Name: "refresh_token", Value: oldRefresh})
	replayed := httptest.NewRecorder()
	router.ServeHTTP(replayed, replay)
	require.Equal(t, 401, replayed.Code)
	remember(replayed, "refresh_reused")

	remember(admin.request(t, "POST", authPath+"forgot-password", map[string]string{"email": address}, 202), "password_reset_requested")
	resetToken := tokenFromMail()
	remember(admin.request(t, "POST", authPath+"reset-password", map[string]string{"token": resetToken, "password": newPassword}, 204), "password_reset")
	remember(login(newPassword, 200), "login_success")
	remember(admin.request(t, "POST", authPath+"logout", nil, 204), "logout")
	missing := admin.request(t, "POST", authPath+"forgot-password", map[string]string{"email": "missing@example.test"}, 202)

	ids := make([]string, 0, len(events)+1)
	for _, event := range events {
		ids = append(ids, event.id)
	}
	ids = append(ids, missing.Header().Get("X-Request-ID"))
	rows := inspectAuditRows(t, owner, ids)
	require.Len(t, rows, len(events))
	for i, event := range events {
		row, ok := rows[event.id]
		require.True(t, ok, "missing audit row for %s", event.action)
		require.Equal(t, event.action, row.Action)
		require.Equal(t, &user.ID, row.ActorUserID)
		require.Equal(t, address, row.ActorEmail)
		require.Equal(t, "192.0.2.42", row.IP)
		require.Equal(t, "company-test-client", row.UserAgent)
		require.Equal(t, i > 1, row.ActorIsPlatform)
		require.NotNil(t, row.EntityID)
		switch row.Action {
		case "signup":
			require.Nil(t, row.Before)
			require.Equal(t, user.ID.String(), row.After["id"])
		case "email_verified":
			require.Nil(t, row.Before["email_verified_at"])
			require.NotEmpty(t, row.After["email_verified_at"])
		case "login_failure":
			require.Equal(t, float64(0), row.Before["failed_login_count"])
			require.Equal(t, float64(1), row.After["failed_login_count"])
		case "login_success":
			require.Equal(t, float64(0), row.After["failed_login_count"])
		case "company_registered":
			require.Equal(t, &company.ID, row.CompanyID)
			require.Equal(t, Admin, row.ActorRole)
			require.Nil(t, row.Before)
			require.Equal(t, "Audited Company", row.After["name"])
		case "company_updated":
			require.Equal(t, &company.ID, row.CompanyID)
			require.Equal(t, Admin, row.ActorRole)
			require.Equal(t, float64(1), row.Before["fiscal_year_start_month"])
			require.Equal(t, float64(7), row.After["fiscal_year_start_month"])
		case "company_switched":
			require.Nil(t, row.CompanyID)
			require.Nil(t, row.Before["active_company_id"])
			require.Equal(t, company.ID.String(), row.After["active_company_id"])
		case "session_refreshed":
			require.Equal(t, company.ID.String(), row.Before["active_company_id"])
			require.Equal(t, row.Before["active_company_id"], row.After["active_company_id"])
		case "refresh_reused", "logout":
			require.Equal(t, false, row.Before["revoked"])
			require.Equal(t, true, row.After["revoked"])
		case "password_reset_requested":
			require.Nil(t, row.Before)
			require.Equal(t, "reset_password", row.After["purpose"])
		case "password_reset":
			require.Equal(t, false, row.Before["password_changed"])
			require.Equal(t, true, row.After["password_changed"])
		}
		data, err := json.Marshal(row)
		require.NoError(t, err)
		for _, secret := range []string{password, newPassword, verifyToken, resetToken, oldRefresh, access, passwordHash, tokenDigest} {
			require.False(t, strings.Contains(string(data), secret), "sensitive value in %s", row.Action)
		}
	}

	financeUser := seedAccount(t, authService, mail, "audit-finance@example.test")
	finance := newClient(t, router)
	updateCompanyFixture(t, owner, company.ID,
		"INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')", company.ID, financeUser.ID)
	login(newPassword, 200)
	admin.request(t, "POST", selectPath, companyID(company.ID), 200)
	finance.login(t, financeUser.Email)
	finance.request(t, "POST", selectPath, companyID(company.ID), 200)

	t.Run("audit list is tenant scoped and follows live finance visibility", func(t *testing.T) {
		otherCompany := createdCompany(t, admin, "Other Audit Company")
		financeRows := listAudit(t, finance, "")
		require.Empty(t, financeRows)
		require.NoError(t, pool.WithTx(t.Context(), db.TxOptions{CompanyID: company.ID.String(), UserID: financeUser.ID.String()}, func(tx pgx.Tx) error {
			return audit.Record(audit.WithActor(t.Context(), audit.Actor{UserID: financeUser.ID, Email: financeUser.Email, Role: Finance}), tx, audit.Entry{
				CompanyID: company.ID, Action: "finance_activity", EntityType: "company", EntityID: company.ID,
			})
		}))
		require.Len(t, listAudit(t, finance, ""), 1)
		require.Empty(t, listAudit(t, finance, "?user_id="+user.ID.String()))
		adminRows := listAudit(t, admin, "?company_id="+otherCompany.ID.String())
		require.Len(t, adminRows, 3)
		for _, row := range adminRows {
			require.Equal(t, &company.ID, row.CompanyID)
		}
		require.Empty(t, listAudit(t, admin, "?entity_id="+otherCompany.ID.String()))
		filtered := listAudit(t, admin, "?user_id="+user.ID.String()+"&action=company_updated&entity_type=company&entity_id="+company.ID.String())
		require.Len(t, filtered, 1)
		require.Len(t, listAudit(t, admin, "?page=2&page_size=1"), 1)
		require.Empty(t, listAudit(t, admin, "?from=2000-01-01&to=2000-01-01"))
		for _, invalid := range []string{"?user_id=invalid", "?entity_id=invalid", "?from=yesterday", "?from=2026-01-02&to=2025-01-01", "?page_size=101"} {
			admin.error(t, "GET", logsPath+invalid, nil, 400, ErrValidation)
		}
		admin.request(t, "PATCH", "/api/v1/company", map[string]bool{"finance_can_view_all_activity": true}, 200)
		require.Len(t, listAudit(t, finance, ""), 4)
		updateCompanyFixture(t, owner, company.ID, "UPDATE company.memberships SET status = 'disabled' WHERE company_id = $1 AND user_id = $2",
			company.ID, financeUser.ID)
		finance.error(t, "GET", logsPath, nil, 403, ErrMembership)
	})

	t.Run("PostgreSQL rejects log mutations and cross-tenant writes", func(t *testing.T) {
		for _, query := range []string{
			"UPDATE audit.audit_logs SET action = 'changed'",
			"DELETE FROM audit.audit_logs",
			"TRUNCATE audit.audit_logs",
		} {
			_, err := rawPool.Exec(t.Context(), query)
			assertPGCode(t, err, "42501")
			_, err = owner.Exec(t.Context(), query)
			assertPGCode(t, err, "55000")
		}
		err := pool.WithTx(t.Context(), db.TxOptions{CompanyID: uuid.NewString(), UserID: user.ID.String()}, func(tx pgx.Tx) error {
			var count int
			if err := tx.QueryRow(t.Context(), "SELECT count(*) FROM audit.audit_logs").Scan(&count); err != nil {
				return err
			}
			require.Zero(t, count)
			return audit.Record(t.Context(), tx, audit.Entry{
				CompanyID: company.ID, Action: "cross_tenant", EntityType: "company",
			})
		})
		assertPGCode(t, err, "42501")
	})

	t.Run("an audit insert failure rolls back the company write", func(t *testing.T) {
		// This privilege change is limited to the disposable test database.
		_, err := owner.Exec(t.Context(), "REVOKE INSERT ON audit.audit_logs FROM fin_app")
		require.NoError(t, err)
		admin.request(t, "PATCH", "/api/v1/company", map[string]string{"name": "Must Roll Back"}, 500)
		unchanged := decode[Company](t, admin.request(t, "GET", "/api/v1/company", nil, 200))
		require.Equal(t, "Audited Company", unchanged.Name)
	})
}

func assertPGCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgError *pgconn.PgError
	require.ErrorAs(t, err, &pgError)
	require.Equal(t, code, pgError.Code)
}

func listAudit(t *testing.T, client *testClient, filters string) []auditRow {
	t.Helper()
	return decode[struct {
		Items []auditRow `json:"items"`
	}](t, client.request(t, "GET", logsPath+filters, nil, 200)).Items
}

func cookieValue(t *testing.T, response *httptest.ResponseRecorder, name string) string {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == name && cookie.Value != "" {
			return cookie.Value
		}
	}
	t.Fatalf("missing cookie %s", name)
	return ""
}

func inspectAuditRows(t *testing.T, owner *pgx.Conn, requestIDs []string) map[string]auditRow {
	t.Helper()
	ctx := t.Context()
	tx, err := owner.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	// Inspect global rows as the owner in this disposable transaction only.
	_, err = tx.Exec(ctx, "ALTER TABLE audit.audit_logs NO FORCE ROW LEVEL SECURITY")
	require.NoError(t, err)
	rows, err := tx.Query(ctx, `
		SELECT request_id, to_jsonb(l) || jsonb_build_object('ip', host(ip))
		FROM audit.audit_logs l WHERE request_id = ANY($1::text[])
	`, requestIDs)
	require.NoError(t, err)
	defer rows.Close()
	result := make(map[string]auditRow)
	for rows.Next() {
		var id string
		var data []byte
		require.NoError(t, rows.Scan(&id, &data))
		require.NotContains(t, result, id, "duplicate audit row")
		var row auditRow
		require.NoError(t, json.Unmarshal(data, &row))
		result[id] = row
	}
	require.NoError(t, rows.Err())
	return result
}
