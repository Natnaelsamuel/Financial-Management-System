package accounting_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

const accountsPath = "/api/v1/accounts"

func TestChartOfAccounts(t *testing.T) {
	fixture := newFixture(t)
	admin, firstCompany := fixture.admin(t, "first@example.test")
	other, secondCompany := fixture.admin(t, "other@example.test")
	finance, financeUser := fixture.user(t, "finance@example.test")
	require.NoError(t, fixture.pool.WithTx(t.Context(), db.TxOptions{CompanyID: firstCompany.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, firstCompany, financeUser)
		return err
	}))
	finance.selectCompany(t, firstCompany)
	platform, platformUser := fixture.user(t, "platform@example.test")
	_, err := fixture.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformUser)
	require.NoError(t, err)
	platformCompany := platform.registerCompany(t)
	platform.selectCompany(t, platformCompany)

	root := admin.create(t, accountPayload("100", "asset", nil, false))
	foreign := other.create(t, accountPayload("100", "asset", nil, false))
	require.NotEqual(t, root.ID, foreign.ID)
	require.Equal(t, firstCompany, root.CompanyID)
	require.Equal(t, secondCompany, foreign.CompanyID)
	rootPath := accountsPath + "/" + root.ID.String()
	foreignPath := accountsPath + "/" + foreign.ID.String()
	guest := newClient(t, fixture.router)

	t.Run("roles, validation, and tenant scope", func(t *testing.T) {
		for _, endpoint := range []struct{ method, suffix string }{
			{"GET", ""}, {"GET", "/" + root.ID.String()}, {"GET", "/export"}, {"POST", ""},
			{"PATCH", "/" + root.ID.String()}, {"POST", "/" + root.ID.String() + "/deactivate"},
			{"POST", "/" + root.ID.String() + "/reactivate"}, {"DELETE", "/" + root.ID.String()},
			{"POST", "/import"}, {"POST", "/import?dry_run=true"}, {"POST", "/import/preview"}, {"POST", "/apply-template"},
		} {
			path := accountsPath + endpoint.suffix
			guest.request(t, endpoint.method, path, nil, 401)
			platform.failure(t, endpoint.method, path, nil, 403, "forbidden")
			if endpoint.method == "GET" {
				finance.request(t, endpoint.method, path, nil, 200)
			} else {
				finance.failure(t, endpoint.method, path, nil, 403, "forbidden")
			}
		}
		for _, endpoint := range []struct{ method, path string }{
			{"GET", "/api/v1/account-templates"}, {"POST", "/api/v1/account-templates/standard/apply"},
		} {
			guest.request(t, endpoint.method, endpoint.path, nil, 401)
			finance.failure(t, endpoint.method, endpoint.path, nil, 403, "forbidden")
			platform.failure(t, endpoint.method, endpoint.path, nil, 403, "forbidden")
		}
		for _, endpoint := range []struct{ method, suffix string }{
			{"GET", ""}, {"PATCH", ""}, {"POST", "/deactivate"}, {"POST", "/reactivate"}, {"DELETE", ""},
		} {
			admin.failure(t, endpoint.method, foreignPath+endpoint.suffix, map[string]string{"name": "Foreign"}, 404, "not_found")
			admin.failure(t, endpoint.method, accountsPath+"/bad-id"+endpoint.suffix, nil, 400, "validation_failed")
		}
		for _, query := range []string{"", "&tree=true"} {
			res := admin.request(t, "GET", accountsPath+"?company_id="+secondCompany.String()+query, nil, 200)
			require.NotContains(t, res.Body.String(), foreign.ID.String())
			require.Contains(t, res.Body.String(), root.ID.String())
		}
		for _, query := range []string{"?page_size=101", "?page=0", "?tree=yes"} {
			admin.failure(t, "GET", accountsPath+query, nil, 400, "validation_failed")
		}
		for _, payload := range []map[string]any{
			{"code": "BAD CODE", "name": "Bad", "type": "asset"},
			{"code": strings.Repeat("X", 21), "name": "Bad", "type": "asset"},
			{"code": "É10", "name": "Bad", "type": "asset"},
			{"code": "NEW", "name": "   ", "type": "asset"},
			{"code": "NEW", "name": "Bad", "type": "invalid"},
			{"code": "NEW", "name": "Bad", "type": "asset", "normal_balance": "credit"},
			{"code": "NEW", "name": "Bad", "type": "asset", "is_system": true},
			{"code": "NEW", "name": "Bad", "type": "asset", "company_id": secondCompany},
			{"code": "NEW", "name": "Bad", "type": "asset", "subtype": "BAD-TYPE"},
			accountPayload("NEW", "asset", &foreign.ID, true),
		} {
			admin.failure(t, "POST", accountsPath, payload, 400, "validation_failed")
		}
		admin.failure(t, "PATCH", rootPath, map[string]any{"parent_id": foreign.ID}, 400, "validation_failed")
		admin.failure(t, "PATCH", rootPath, map[string]any{"is_active": false}, 400, "validation_failed")
		admin.failure(t, "PATCH", rootPath, map[string]any{}, 400, "validation_failed")
		admin.failure(t, "POST", accountsPath, accountPayload(root.Code, "expense", nil, true), 409, "conflict")
		payload, _ := json.Marshal(accountPayload("CSRF", "asset", nil, true))
		require.Equal(t, 403, admin.send(t.Context(), "POST", accountsPath, payload, false).Code)
	})

	t.Run("normal balances, hierarchy, and tree pagination", func(t *testing.T) {
		for _, tc := range []struct{ accountType, balance string }{
			{"asset", "debit"}, {"expense", "debit"}, {"liability", "credit"}, {"equity", "credit"}, {"revenue", "credit"},
		} {
			a := admin.create(t, map[string]any{"code": tc.accountType, "name": tc.accountType, "type": tc.accountType})
			require.Equal(t, tc.balance, a.NormalBalance)
			require.True(t, a.IsPostable)
			require.True(t, a.IsActive)
		}
		child := admin.create(t, accountPayload("110", "asset", &root.ID, false))
		third := admin.create(t, accountPayload("120", "asset", &child.ID, false))
		fourth := admin.create(t, accountPayload("130", "asset", &third.ID, false))
		fifth := admin.create(t, accountPayload("140", "asset", &fourth.ID, false))
		postable := admin.create(t, accountPayload("150", "asset", &fourth.ID, true))
		admin.failure(t, "POST", accountsPath, accountPayload("160", "asset", &fifth.ID, true), 409, "conflict")
		admin.failure(t, "POST", accountsPath, accountPayload("160", "asset", &postable.ID, true), 409, "conflict")
		admin.failure(t, "POST", accountsPath, accountPayload("160", "expense", &root.ID, true), 409, "conflict")
		for _, parent := range []uuid.UUID{root.ID, fifth.ID} {
			admin.failure(t, "PATCH", rootPath, map[string]any{"parent_id": parent}, 409, "conflict")
		}
		admin.failure(t, "PATCH", rootPath, map[string]any{"is_postable": true}, 409, "conflict")
		admin.failure(t, "PATCH", rootPath, map[string]any{"type": "expense"}, 409, "conflict")
		admin.failure(t, "PATCH", accountsPath+"/"+postable.ID.String(), map[string]any{"type": "expense"}, 409, "conflict")
		otherRoot := admin.create(t, accountPayload("200", "asset", nil, false))
		admin.failure(t, "PATCH", rootPath, map[string]any{"parent_id": otherRoot.ID}, 409, "conflict")
		admin.failure(t, "PATCH", accountsPath+"/"+postable.ID.String(), map[string]any{"code": root.Code}, 409, "conflict")

		firstPage := decode[accounting.Page[*accounting.AccountNode]](t, finance.request(t, "GET", accountsPath+"?tree=true&page_size=1", nil, 200))
		require.Len(t, firstPage.Items, 1)
		firstRoot := firstPage.Items[0]
		require.Equal(t, root.ID, firstRoot.ID)
		branch := firstRoot.Children[0].Children[0].Children[0]
		require.Len(t, branch.Children, 2)
		require.Equal(t, fifth.ID, branch.Children[0].ID)
		require.Equal(t, postable.ID, branch.Children[1].ID)
		require.Empty(t, branch.Children[0].Children)
		next := decode[accounting.Page[*accounting.AccountNode]](t, finance.request(t, "GET", accountsPath+"?tree=true&page_size=1&page=2", nil, 200))
		require.Len(t, next.Items, 1)
		require.Equal(t, otherRoot.ID, next.Items[0].ID)
		flat := finance.request(t, "GET", accountsPath+"?page_size=1&page=2", nil, 200)
		require.NotContains(t, flat.Body.String(), "children")
		require.Equal(t, child.ID, decode[accounting.Page[accounting.Account]](t, flat).Items[0].ID)

		path := accountsPath + "/" + postable.ID.String()
		moved := decode[accounting.Account](t, admin.request(t, "PATCH", path, map[string]any{"parent_id": otherRoot.ID, "subtype": "cash"}, 200))
		require.Equal(t, &otherRoot.ID, moved.ParentID)
		require.Equal(t, "cash", *moved.Subtype)
		retyped := decode[accounting.Account](t, admin.request(t, "PATCH", path, map[string]any{"parent_id": nil, "subtype": nil, "type": "liability", "code": "L150"}, 200))
		require.Nil(t, retyped.ParentID)
		require.Nil(t, retyped.Subtype)
		require.Equal(t, "credit", retyped.NormalBalance)
		require.Equal(t, "L150", retyped.Code)
	})

	t.Run("account lifecycle, posting checks, and audit", func(t *testing.T) {
		created := admin.request(t, "POST", accountsPath, accountPayload("LIFE", "asset", nil, true), 201)
		a := decode[accounting.Account](t, created)
		path := accountsPath + "/" + a.ID.String()
		entry := fixture.audit(t, firstCompany, created)
		require.Equal(t, "account_created", entry.Action)
		require.Nil(t, entry.Before)
		require.Equal(t, "LIFE", entry.After["code"])
		require.Equal(t, a.ID, entry.EntityID)
		updated := admin.request(t, "PATCH", path, map[string]string{"name": "Updated"}, 200)
		entry = fixture.audit(t, firstCompany, updated)
		require.Equal(t, "account_updated", entry.Action)
		require.Equal(t, a.Name, entry.Before["name"])
		require.Equal(t, "Updated", entry.After["name"])
		inactive := admin.request(t, "POST", path+"/deactivate", nil, 200)
		require.False(t, decode[accounting.Account](t, inactive).IsActive)
		entry = fixture.audit(t, firstCompany, inactive)
		require.Equal(t, "account_deactivated", entry.Action)
		require.Equal(t, true, entry.Before["is_active"])
		require.Equal(t, false, entry.After["is_active"])
		reactivated := admin.request(t, "POST", path+"/reactivate", nil, 200)
		require.True(t, decode[accounting.Account](t, reactivated).IsActive)
		require.Equal(t, "account_reactivated", fixture.audit(t, firstCompany, reactivated).Action)
		fixture.postings.used[a.ID] = true
		admin.failure(t, "PATCH", path, map[string]any{"code": "POSTED"}, 409, "conflict")
		admin.failure(t, "PATCH", path, map[string]any{"type": "equity"}, 409, "conflict")
		admin.request(t, "PATCH", path, map[string]string{"name": "Posted"}, 200)
		deactivated := admin.request(t, "DELETE", path, nil, 204)
		require.Equal(t, "account_deactivated", fixture.audit(t, firstCompany, deactivated).Action)
		require.False(t, decode[accounting.Account](t, admin.request(t, "GET", path, nil, 200)).IsActive)
		deactivated = admin.request(t, "DELETE", rootPath, nil, 204)
		require.Equal(t, "account_deactivated", fixture.audit(t, firstCompany, deactivated).Action)
		require.False(t, decode[accounting.Account](t, admin.request(t, "GET", rootPath, nil, 200)).IsActive)
		unused := admin.create(t, accountPayload("UNUSED", "expense", nil, true))
		unusedPath := accountsPath + "/" + unused.ID.String()
		deleted := admin.request(t, "DELETE", unusedPath, nil, 204)
		entry = fixture.audit(t, firstCompany, deleted)
		require.Equal(t, "account_deleted", entry.Action)
		require.Equal(t, "UNUSED", entry.Before["code"])
		require.Nil(t, entry.After)
		admin.failure(t, "GET", unusedPath, nil, 404, "not_found")

		var systemID uuid.UUID
		require.NoError(t, pgx.BeginFunc(t.Context(), fixture.owner, func(tx pgx.Tx) error {
			if _, err := tx.Exec(t.Context(), `SELECT set_config('app.company_id', $1, true)`, firstCompany.String()); err != nil {
				return err
			}
			return tx.QueryRow(t.Context(), `INSERT INTO accounting.accounts (company_id, code, name, type, is_system)
				VALUES ($1, 'SYS', 'System', 'asset', true) RETURNING id`, firstCompany).Scan(&systemID)
		}))
		systemPath := accountsPath + "/" + systemID.String()
		renamed := decode[accounting.Account](t, admin.request(t, "PATCH", systemPath, map[string]string{"name": "Renamed"}, 200))
		require.True(t, renamed.IsSystem)
		require.Equal(t, "Renamed", renamed.Name)
		admin.failure(t, "PATCH", systemPath, map[string]string{"type": "liability"}, 409, "conflict")
		admin.failure(t, "POST", systemPath+"/deactivate", nil, 409, "conflict")
		admin.failure(t, "DELETE", systemPath, nil, 409, "conflict")
	})

	t.Run("simultaneous moves cannot create a cycle", func(t *testing.T) {
		left := admin.create(t, accountPayload("RACE1", "asset", nil, false))
		right := admin.create(t, accountPayload("RACE2", "asset", nil, false))
		start := make(chan struct{})
		statuses := make(chan int, 2)
		for _, pair := range [][2]uuid.UUID{{left.ID, right.ID}, {right.ID, left.ID}} {
			go func() {
				<-start
				payload, _ := json.Marshal(map[string]uuid.UUID{"parent_id": pair[1]})
				statuses <- admin.send(t.Context(), "PATCH", accountsPath+"/"+pair[0].String(), payload, true).Code
			}()
		}
		close(start)
		require.ElementsMatch(t, []int{200, 409}, []int{<-statuses, <-statuses})
	})

	t.Run("PostgreSQL denies access without the expected tenant", func(t *testing.T) {
		for _, scope := range []db.TxOptions{{}, {CompanyID: secondCompany.String(), UserID: financeUser.String()}} {
			require.NoError(t, fixture.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
				var n int
				err := tx.QueryRow(t.Context(), `SELECT count(*) FROM accounting.accounts WHERE id = $1`, root.ID).Scan(&n)
				require.Zero(t, n)
				if err != nil {
					return err
				}
				tag, err := tx.Exec(t.Context(), `DELETE FROM accounting.accounts WHERE id = $1`, root.ID)
				require.Zero(t, tag.RowsAffected())
				return err
			}))
		}
		var pgErr *pgconn.PgError
		err := fixture.pool.WithTx(t.Context(), db.TxOptions{CompanyID: secondCompany.String()}, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `INSERT INTO accounting.accounts (company_id, code, name, type) VALUES ($1, 'RLS', 'RLS', 'asset')`, firstCompany)
			return err
		})
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "42501", pgErr.Code)
	})

	t.Run("audit failure rolls back account write", func(t *testing.T) {
		_, err := fixture.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs ADD CONSTRAINT reject_account_audit CHECK (entity_type <> 'account') NOT VALID`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := fixture.owner.Exec(context.Background(), `ALTER TABLE audit.audit_logs DROP CONSTRAINT reject_account_audit`)
			require.NoError(t, err)
		})
		admin.failure(t, "POST", accountsPath, accountPayload("ROLLBACK", "asset", nil, true), 500, "internal_error")
		require.NoError(t, fixture.pool.WithTx(t.Context(), db.TxOptions{CompanyID: firstCompany.String()}, func(tx pgx.Tx) error {
			var n int
			err := tx.QueryRow(t.Context(), `SELECT count(*) FROM accounting.accounts WHERE code = 'ROLLBACK'`).Scan(&n)
			require.Zero(t, n)
			return err
		}))
	})
}

type postingFixture struct{ used map[uuid.UUID]bool }

func (p postingFixture) HasPostings(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID) (bool, error) {
	var scoped bool
	if err := tx.QueryRow(ctx, `SELECT current_setting('app.company_id', true) = $1`, companyID.String()).Scan(&scoped); err != nil {
		return false, err
	}
	if !scoped {
		return false, errors.New("posting check used the wrong company scope")
	}
	return p.used[accountID], nil
}

type mailInbox chan email.Message

func (m mailInbox) Send(_ context.Context, message email.Message) error {
	m <- message
	return nil
}

type fixture struct {
	pool     *db.Pool
	owner    *pgx.Conn
	router   http.Handler
	mail     mailInbox
	postings postingFixture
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
	postings := postingFixture{used: make(map[uuid.UUID]bool)}
	logger := slog.New(slog.DiscardHandler)
	companies := company.NewService(pool, false)
	users := auth.NewService(pool, []byte("chart-test-signing-key-for-test-users"), true, mail, companies, "https://example.test")
	router := httpapi.New(logger, pool.Ping)
	sessions := auth.NewHandler(users, logger)
	sessions.Register(router)
	companyHandler := company.NewHandler(companies, sessions, users, mail, logger)
	companyHandler.Register(router)
	companyHandler.RegisterAudit(router, audit.NewHandler(pool, logger))
	accounting.NewHandler(accounting.NewService(pool, companies, postings), logger).Register(router, sessions.Authenticate, companyHandler)
	return fixture{pool: pool, owner: owner, router: router, mail: mail, postings: postings}
}

func (f fixture) user(t *testing.T, address string) (*client, uuid.UUID) {
	t.Helper()
	const password = "Test account password 123"
	client := newClient(t, f.router)
	user := decode[auth.User](t, client.request(t, "POST", "/api/v1/auth/signup", map[string]string{
		"email": address, "name": "Test User", "password": password,
	}, 201))
	fields := strings.Fields((<-f.mail).Body)
	client.request(t, "POST", "/api/v1/auth/verify-email", map[string]string{"token": fields[len(fields)-1]}, 204)
	client.request(t, "POST", "/api/v1/auth/login", map[string]string{"email": address, "password": password}, 200)
	return client, user.ID
}

func (f fixture) admin(t *testing.T, address string) (*client, uuid.UUID) {
	t.Helper()
	c, _ := f.user(t, address)
	id := c.registerCompany(t)
	c.selectCompany(t, id)
	return c, id
}

type recordedAudit struct {
	Action   string
	EntityID uuid.UUID
	Before   map[string]any
	After    map[string]any
}

func (f fixture) audit(t *testing.T, companyID uuid.UUID, response *httptest.ResponseRecorder) recordedAudit {
	t.Helper()
	result := f.accountAudits(t, companyID, response)
	require.Len(t, result, 1)
	return result[0]
}

func (f fixture) accountAudits(t *testing.T, companyID uuid.UUID, response *httptest.ResponseRecorder) []recordedAudit {
	t.Helper()
	var result []recordedAudit
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		rows, err := tx.Query(t.Context(), `SELECT action, entity_id, before, after FROM audit.audit_logs
			WHERE request_id = $1 AND entity_type = 'account' AND actor_role = 'admin' AND actor_user_id IS NOT NULL`, response.Header().Get("X-Request-ID"))
		if err != nil {
			return err
		}
		result, err = pgx.CollectRows(rows, pgx.RowToStructByPos[recordedAudit])
		return err
	}))
	return result
}

type client struct {
	router http.Handler
	jar    *cookiejar.Jar
}

func newClient(t *testing.T, router http.Handler) *client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &client{router: router, jar: jar}
}

func (c *client) send(ctx context.Context, method, path string, body []byte, csrf bool) *httptest.ResponseRecorder {
	return c.sendBody(ctx, method, path, bytes.NewReader(body), "application/json", csrf)
}

func (c *client) sendBody(ctx context.Context, method, path string, body io.Reader, contentType string, csrf bool) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, method, "https://example.test"+path, body)
	req.Header.Set("Content-Type", contentType)
	if csrf {
		req.Header.Set("X-CSRF-Protection", "1")
	}
	for _, cookie := range c.jar.Cookies(req.URL) {
		req.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	c.router.ServeHTTP(response, req)
	c.jar.SetCookies(req.URL, response.Result().Cookies())
	return response
}

func (c *client) request(t *testing.T, method, path string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	require.NoError(t, err)
	response := c.send(t.Context(), method, path, data, true)
	require.Equal(t, status, response.Code, response.Body.String())
	require.NotEmpty(t, response.Header().Get("X-Request-ID"))
	return response
}

func (c *client) failure(t *testing.T, method, path string, body any, status int, code string) {
	t.Helper()
	response := c.request(t, method, path, body, status)
	require.Contains(t, response.Body.String(), `"code":"`+code+`"`)
}

func (c *client) create(t *testing.T, body any) accounting.Account {
	t.Helper()
	return decode[accounting.Account](t, c.request(t, "POST", accountsPath, body, 201))
}

func (c *client) registerCompany(t *testing.T) uuid.UUID {
	t.Helper()
	return decode[company.Company](t, c.request(t, "POST", "/api/v1/companies", map[string]string{"name": "Test Company"}, 201)).ID
}

func (c *client) selectCompany(t *testing.T, id uuid.UUID) {
	t.Helper()
	c.request(t, "POST", "/api/v1/me/active-company", map[string]uuid.UUID{"company_id": id}, 200)
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	return result
}

func accountPayload(code, accountType string, parent *uuid.UUID, postable bool) map[string]any {
	return map[string]any{"code": code, "name": code, "type": accountType, "parent_id": parent, "is_postable": postable}
}
