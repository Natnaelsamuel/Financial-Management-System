package auth

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

const testPassword = "Initial password 123"
const replacementPassword = "Replacement password 456"

func TestAuthEndpoints(t *testing.T) {
	rawPool := dbtest.Open(t, 4)
	pool, err := db.Open(t.Context(), rawPool.Config().ConnString())
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	t.Run("signup verification and login", func(t *testing.T) {
		f := newAuthFixture(pool)
		address := "signup@example.test"
		input := signupInput{Email: address, Name: "Finance User", Password: testPassword}
		response := f.send(t, "POST", "/signup", input, "")
		requireStatus(t, response, 403)
		requireStatus(t, f.post(t, "/signup", signupInput{Email: address, Name: "User", Password: "password"}), 400)
		requireStatus(t, f.post(t, "/signup", map[string]string{
			"email": address, "name": "User", "password": testPassword, "is_platform_admin": "true",
		}), 400)
		verification := f.signup(t, address)
		var storedPassword string
		var storedToken []byte
		err := rawPool.QueryRow(t.Context(), `
			SELECT u.password_hash, e.token_hash
			FROM auth.users u JOIN auth.email_tokens e ON e.user_id = u.id
			WHERE u.email = $1
		`, address).Scan(&storedPassword, &storedToken)
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(storedPassword, "$argon2id$"))
		require.Equal(t, tokenHash(verification), storedToken)
		requireStatus(t, f.post(t, "/signup", signupInput{Email: "SIGNUP@example.test", Name: "Duplicate", Password: testPassword}), 409)
		requireStatus(t, f.post(t, "/login", loginInput{Email: address, Password: testPassword}), 403)
		requireStatus(t, f.post(t, "/verify-email", tokenInput{Token: verification}), 204)
		requireStatus(t, f.post(t, "/verify-email", tokenInput{Token: verification}), 400)

		session := f.login(t, address, testPassword)
		access := sessionCookie(t, session, accessCookie)
		refresh := sessionCookie(t, session, refreshCookie)
		for _, cookie := range []*http.Cookie{access, refresh} {
			require.True(t, cookie.HttpOnly && cookie.Secure)
			require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
		}
		require.Equal(t, int(accessTTL.Seconds()), access.MaxAge)
		require.Equal(t, int(refreshTTL.Seconds()), refresh.MaxAge)
		var claims accessClaims
		_, err = jwt.ParseWithClaims(access.Value, &claims, func(*jwt.Token) (any, error) {
			return f.service.key, nil
		}, jwt.WithTimeFunc(f.service.now), jwt.WithValidMethods([]string{"HS256"}))
		require.NoError(t, err)
		require.Empty(t, claims.CompanyID)
		require.Empty(t, claims.Role)
		require.True(t, claims.ExpiresAt.Equal(f.now.Add(accessTTL)))
		me := f.send(t, "GET", "/me", nil, "", access)
		requireStatus(t, me, 200)
		require.Contains(t, me.Body.String(), claims.UserID.String())
		require.NotContains(t, me.Body.String(), "password_hash")
		requireStatus(t, f.send(t, "GET", "/me", nil, ""), 401)
		require.ElementsMatch(t, []string{"login_failure", "login_success"}, f.audit.actions)
	})

	t.Run("refresh rotation replay and logout", func(t *testing.T) {
		f := newAuthFixture(pool)
		address := "refresh@example.test"
		f.verifiedUser(t, address)
		first := sessionCookie(t, f.login(t, address, testPassword), refreshCookie)
		rotated := f.send(t, "POST", "/refresh", nil, "1", first)
		requireStatus(t, rotated, 200)
		next := sessionCookie(t, rotated, refreshCookie)
		require.NotEqual(t, first.Value, next.Value)
		var storedHash []byte
		err := rawPool.QueryRow(t.Context(), `
			SELECT newer.token_hash FROM auth.refresh_tokens old
			JOIN auth.refresh_tokens newer ON newer.id = old.replaced_by
			WHERE old.token_hash = $1 AND old.revoked_at IS NOT NULL AND old.family_id = newer.family_id
		`, tokenHash(first.Value)).Scan(&storedHash)
		require.NoError(t, err)
		require.Equal(t, tokenHash(next.Value), storedHash)
		requireStatus(t, f.send(t, "POST", "/refresh", nil, "1", first), 401)
		requireStatus(t, f.send(t, "POST", "/refresh", nil, "1", next), 401)
		another := sessionCookie(t, f.login(t, address, testPassword), refreshCookie)
		logout := f.send(t, "POST", "/logout", nil, "1", another)
		requireStatus(t, logout, 204)
		require.Negative(t, sessionCookie(t, logout, refreshCookie).MaxAge)
		require.Negative(t, sessionCookie(t, logout, accessCookie).MaxAge)
		requireStatus(t, f.send(t, "POST", "/refresh", nil, "1", another), 401)
		require.Contains(t, f.audit.actions, "logout")
	})

	t.Run("concurrent refresh revokes the replacement", func(t *testing.T) {
		f := newAuthFixture(pool)
		address := "concurrent@example.test"
		f.verifiedUser(t, address)
		first := sessionCookie(t, f.login(t, address, testPassword), refreshCookie)
		start := make(chan struct{})
		results := make(chan *httptest.ResponseRecorder, 2)
		for range 2 {
			go func() {
				<-start
				results <- f.send(t, "POST", "/refresh", nil, "1", first)
			}()
		}
		close(start)
		firstResult, secondResult := <-results, <-results
		require.ElementsMatch(t, []int{200, 401}, []int{firstResult.Code, secondResult.Code})
		if firstResult.Code != 200 {
			firstResult = secondResult
		}
		replacement := sessionCookie(t, firstResult, refreshCookie)
		requireStatus(t, f.send(t, "POST", "/refresh", nil, "1", replacement), 401)
	})

	t.Run("five failed logins lock the account for fifteen minutes", func(t *testing.T) {
		f := newAuthFixture(pool)
		address := "lock@example.test"
		f.verifiedUser(t, address)
		for range 5 {
			requireStatus(t, f.post(t, "/login", loginInput{Email: address, Password: "wrong password"}), 401)
		}
		f.now = f.now.Add(lockDuration - time.Second)
		requireStatus(t, f.post(t, "/login", loginInput{Email: address, Password: testPassword}), 423)
		f.now = f.now.Add(time.Second)
		f.login(t, address, testPassword)
	})

	t.Run("reset changes the password and revokes all sessions", func(t *testing.T) {
		f := newAuthFixture(pool)
		address := "reset@example.test"
		f.verifiedUser(t, address)
		first := sessionCookie(t, f.login(t, address, testPassword), refreshCookie)
		second := sessionCookie(t, f.login(t, address, testPassword), refreshCookie)
		known := f.post(t, "/forgot-password", emailInput{Email: address})
		requireStatus(t, known, 202)
		unknown := f.post(t, "/forgot-password", emailInput{Email: "unknown@example.test"})
		requireStatus(t, unknown, 202)
		require.Equal(t, known.Body.String(), unknown.Body.String())
		token := f.mailToken(t, address)
		reset := resetInput{Token: token, Password: replacementPassword}
		requireStatus(t, f.post(t, "/reset-password", reset), 204)
		requireStatus(t, f.post(t, "/reset-password", reset), 400)
		requireStatus(t, f.post(t, "/login", loginInput{Email: address, Password: testPassword}), 401)
		f.login(t, address, replacementPassword)
		requireStatus(t, f.send(t, "POST", "/refresh", nil, "1", first), 401)
		requireStatus(t, f.send(t, "POST", "/refresh", nil, "1", second), 401)
		require.Contains(t, f.audit.actions, "password_reset")
	})

	t.Run("expired email access and refresh tokens", func(t *testing.T) {
		f := newAuthFixture(pool)
		verification := f.signup(t, "expired-verify@example.test")
		f.now = f.now.Add(verifyTTL)
		requireStatus(t, f.post(t, "/verify-email", tokenInput{Token: verification}), 400)

		address := "expired-sessions@example.test"
		f.verifiedUser(t, address)
		session := f.login(t, address, testPassword)
		requireStatus(t, f.post(t, "/forgot-password", emailInput{Email: address}), 202)
		reset := f.mailToken(t, address)
		f.now = f.now.Add(accessTTL)
		requireStatus(t, f.send(t, "GET", "/me", nil, "", sessionCookie(t, session, accessCookie)), 401)
		f.now = f.now.Add(resetTTL - accessTTL)
		requireStatus(t, f.post(t, "/reset-password", resetInput{Token: reset, Password: replacementPassword}), 400)
		f.now = f.now.Add(refreshTTL - resetTTL)
		requireStatus(t, f.send(t, "POST", "/refresh", nil, "1", sessionCookie(t, session, refreshCookie)), 401)
	})

	t.Run("self signup can be disabled", func(t *testing.T) {
		f := newAuthFixture(pool)
		f.verifiedUser(t, "existing@example.test")
		f.service.selfSignup = false
		requireStatus(t, f.post(t, "/signup", signupInput{
			Email: "disabled@example.test", Name: "Finance User", Password: testPassword,
		}), 403)
		f.login(t, "existing@example.test", testPassword)
	})

	for _, tc := range []struct {
		path  string
		limit int
	}{{"/signup", 5}, {"/login", 20}, {"/forgot-password", 5}} {
		t.Run("limits "+tc.path+" by IP", func(t *testing.T) {
			f := newAuthFixture(pool)
			for range tc.limit {
				requireStatus(t, f.post(t, tc.path, nil), 400)
			}
			response := f.post(t, tc.path, nil)
			requireStatus(t, response, 429)
			require.NotEmpty(t, response.Header().Get("Retry-After"))
			request := httptest.NewRequest("POST", authPath+tc.path, nil)
			request.RemoteAddr = "192.0.2.9:1234"
			request.Header.Set(csrfHeader, "1")
			other := httptest.NewRecorder()
			f.router.ServeHTTP(other, request)
			requireStatus(t, other, 400)
			f.now = f.now.Add(rateWindow)
			requireStatus(t, f.post(t, tc.path, nil), 400)
		})
	}
}

type testMail chan email.Message

func (m testMail) Send(_ context.Context, message email.Message) error {
	m <- message
	return nil
}

type testAudit struct{ actions []string }

func (a *testAudit) Record(_ context.Context, _ pgx.Tx, event AuditEvent) error {
	a.actions = append(a.actions, event.Action)
	return nil
}

type authFixture struct {
	router  http.Handler
	service *Service
	audit   *testAudit
	mail    testMail
	now     time.Time
}

func newAuthFixture(pool *db.Pool) *authFixture {
	f := &authFixture{now: time.Now().UTC().Truncate(time.Second), mail: make(testMail, 8), audit: &testAudit{}}
	logger := slog.New(slog.DiscardHandler)
	f.service = NewService(pool, []byte("test-signing-key-for-auth-endpoints-only"), true, f.mail, f.audit, nil)
	f.service.now = func() time.Time { return f.now }
	router := httpapi.New(logger, pool.Ping)
	NewHandler(f.service, logger).Register(router)
	f.router = router
	return f
}

func (f *authFixture) send(t *testing.T, method, path string, input any, csrf string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	value, err := json.Marshal(input)
	require.NoError(t, err)
	request := httptest.NewRequestWithContext(t.Context(), method, authPath+path, strings.NewReader(string(value)))
	request.Header.Set(csrfHeader, csrf)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)
	return response
}

func (f *authFixture) post(t *testing.T, path string, input any) *httptest.ResponseRecorder {
	t.Helper()
	return f.send(t, "POST", path, input, "1")
}

func (f *authFixture) signup(t *testing.T, address string) string {
	t.Helper()
	requireStatus(t, f.post(t, "/signup", signupInput{Email: address, Name: "Finance User", Password: testPassword}), 201)
	return f.mailToken(t, address)
}

func (f *authFixture) verifiedUser(t *testing.T, address string) {
	t.Helper()
	requireStatus(t, f.post(t, "/verify-email", tokenInput{Token: f.signup(t, address)}), 204)
}

func (f *authFixture) login(t *testing.T, address, password string) *httptest.ResponseRecorder {
	t.Helper()
	response := f.post(t, "/login", loginInput{Email: address, Password: password})
	requireStatus(t, response, 200)
	return response
}

func (f *authFixture) mailToken(t *testing.T, address string) string {
	t.Helper()
	select {
	case message := <-f.mail:
		require.Equal(t, address, message.To)
		fields := strings.Fields(message.Body)
		token := fields[len(fields)-1]
		require.Len(t, token, 43)
		return token
	case <-time.After(5 * time.Second):
		t.Fatal("expected email was never sent")
		return ""
	}
}

func requireStatus(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()
	require.Equal(t, status, response.Code, response.Body.String())
	require.NotEmpty(t, response.Header().Get("X-Request-ID"))
}

func sessionCookie(t *testing.T, response *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("missing %s cookie", name)
	return nil
}
