package company

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
)

func TestPlatformAdmin(t *testing.T) {
	raw, ownerURL := dbtest.OpenWithOwner(t, 4)
	ctx := t.Context()
	pool, err := db.Open(ctx, raw.Config().ConnString())
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	owner, err := pgx.Connect(ctx, ownerURL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = owner.Close(context.Background()) })

	const (
		companies     = "/api/v1/platform/companies"
		platformLogs  = "/api/v1/platform/audit-logs"
		selectCompany = "/api/v1/me/active-company"
		current       = "/api/v1/company"
		setup         = current + "/setup-status"
	)
	queue := companies + "?status=pending_approval"
	router, accounts, mail := testRouter(pool, true)
	applicant := seedAccount(t, accounts, mail, "applicant@example.test")
	outsider := seedAccount(t, accounts, mail, "outsider@example.test")
	promotedUser := seedAccount(t, accounts, mail, "staff-existing@example.test")
	promoted := newClient(t, router)
	promoted.login(t, promotedUser.Email)
	promoted.error(t, "GET", companies, nil, 403, ErrForbidden)
	result, err := auth.ProvisionPlatformAdmin(ctx, owner, "STAFF-EXISTING@example.test", "", "")
	require.NoError(t, err)
	require.Equal(t, "promoted", result.Action)
	require.Equal(t, promotedUser.ID, result.User.ID)
	promoted.request(t, "GET", companies, nil, 200)
	promoted.login(t, promotedUser.Email)

	result, err = auth.ProvisionPlatformAdmin(ctx, owner, "new-staff@example.test", "New Staff", password)
	require.NoError(t, err)
	require.Equal(t, "created", result.Action)
	staff := result.User
	require.True(t, staff.IsPlatformAdmin)
	require.NotNil(t, staff.EmailVerifiedAt)
	result, err = auth.ProvisionPlatformAdmin(ctx, owner, staff.Email, "", "")
	require.NoError(t, err)
	require.Equal(t, "already a platform admin", result.Action)
	_, err = auth.ProvisionPlatformAdmin(ctx, owner, "missing@example.test", "", "")
	require.ErrorIs(t, err, auth.ErrProvisionNewUser)
	_, err = accounts.Signup(ctx, "unverified@example.test", password, "Unverified")
	require.NoError(t, err)
	<-mail
	_, err = auth.ProvisionPlatformAdmin(ctx, owner, "unverified@example.test", "", "")
	require.ErrorIs(t, err, auth.ErrProvisionInactive)
	appConn, err := pgx.ConnectConfig(ctx, raw.Config().ConnConfig)
	require.NoError(t, err)
	t.Cleanup(func() { _ = appConn.Close(context.Background()) })
	_, err = auth.ProvisionPlatformAdmin(ctx, appConn, "restricted@example.test", "Restricted", password)
	require.ErrorIs(t, err, auth.ErrProvisionRole)

	platform, normal, guest := newClient(t, router), newClient(t, router), newClient(t, router)
	platform.login(t, staff.Email)
	normal.login(t, applicant.Email)
	register := func(name string) Company {
		t.Helper()
		return decode[Company](t, normal.request(t, "POST", "/api/v1/companies", RegistrationFields{
			Name: name, TIN: "1234567890", Address: "Addis Ababa", ContactPhone: "+251911234567", RegistrationNotes: "Pilot registration",
		}, 201))
	}
	first, second := register("Trial applicant"), register("Rejected applicant")
	firstPath, secondPath := companies+"/"+first.ID.String(), companies+"/"+second.ID.String()
	normal.request(t, "POST", selectCompany, companyID(first.ID), 200)

	for _, route := range []struct{ method, path string }{
		{"GET", companies}, {"GET", firstPath}, {"GET", platformLogs},
		{"POST", firstPath + "/approve"}, {"POST", firstPath + "/reject"},
		{"POST", firstPath + "/suspend"}, {"POST", firstPath + "/reactivate"},
	} {
		guest.request(t, route.method, route.path, nil, 401)
		normal.error(t, route.method, route.path, nil, 403, ErrForbidden)
	}
	blocked := func(code Error, status string) {
		t.Helper()
		normal.error(t, "GET", setup, nil, 403, code)
		normal.error(t, "GET", logsPath, nil, 403, code)
		normal.error(t, "PATCH", current, map[string]string{"name": "Blocked"}, 403, code)
		require.Equal(t, status, decode[Company](t, normal.request(t, "GET", current, nil, 200)).Status)
	}
	blocked(ErrPending, "pending_approval")

	platform.error(t, "GET", companies+"?status=invalid", nil, 400, ErrValidation)
	platform.error(t, "GET", companies+"?page_size=101", nil, 400, ErrValidation)
	platform.error(t, "GET", companies+"/bad-id", nil, 400, ErrValidation)
	platform.error(t, "GET", companies+"/"+uuid.NewString(), nil, 404, ErrNotFound)
	platform.error(t, "GET", platformLogs+"?company_id=bad-id", nil, 400, ErrValidation)
	platform.error(t, "GET", platformLogs+"?from=invalid", nil, 400, ErrValidation)
	platform.error(t, "POST", firstPath+"/approve", map[string]string{"status": "suspended"}, 400, ErrValidation)
	platform.error(t, "POST", firstPath+"/suspend", nil, 409, ErrStatusConflict)
	platform.error(t, "POST", secondPath+"/reject", map[string]string{"reason": "  "}, 400, ErrValidation)
	platform.error(t, "POST", companies+"/bad-id/reactivate", nil, 400, ErrValidation)
	platform.error(t, "POST", companies+"/"+uuid.NewString()+"/suspend", nil, 404, ErrNotFound)
	noCSRF := httptest.NewRequestWithContext(t.Context(), "POST", "https://example.test"+firstPath+"/approve", nil)
	for _, cookie := range platform.jar.Cookies(noCSRF.URL) {
		noCSRF.AddCookie(cookie)
	}
	csrfResult := httptest.NewRecorder()
	router.ServeHTTP(csrfResult, noCSRF)
	require.Equal(t, http.StatusForbidden, csrfResult.Code)
	require.Contains(t, csrfResult.Body.String(), "csrf")

	assertAudit := func(response *httptest.ResponseRecorder, action string, companyID uuid.UUID) auditRow {
		t.Helper()
		var rows []auditRow
		require.NoError(t, pool.WithTx(ctx, db.TxOptions{UserID: staff.ID.String(), Platform: true}, func(tx pgx.Tx) error {
			query, err := tx.Query(ctx, `SELECT company_id, actor_user_id, actor_email, actor_role, actor_is_platform,
				action, entity_type, entity_id, before, after, COALESCE(host(ip), '') AS ip, user_agent
				FROM audit.audit_logs WHERE request_id = $1`, response.Header().Get("X-Request-ID"))
			if err != nil {
				return err
			}
			rows, err = pgx.CollectRows(query, pgx.RowToStructByPos[auditRow])
			return err
		}))
		require.Len(t, rows, 1)
		entry := rows[0]
		require.Equal(t, action, entry.Action)
		require.Equal(t, &staff.ID, entry.ActorUserID)
		require.Equal(t, staff.Email, entry.ActorEmail)
		require.Equal(t, "platform_admin", entry.ActorRole)
		require.True(t, entry.ActorIsPlatform)
		if companyID == uuid.Nil {
			require.Nil(t, entry.CompanyID)
		} else {
			require.Equal(t, &companyID, entry.CompanyID)
			require.Equal(t, &companyID, entry.EntityID)
		}
		return entry
	}
	listed := platform.request(t, "GET", queue+"&page_size=1", nil, 200)
	page := decode[PlatformCompanyPage](t, listed)
	require.Equal(t, []Company{first}, page.Items)
	require.Equal(t, []Company{second}, decode[PlatformCompanyPage](t, platform.request(t, "GET", queue+"&page_size=1&page=2", nil, 200)).Items)
	assertAudit(listed, "platform_companies_listed", uuid.Nil)
	detail := platform.request(t, "GET", firstPath, nil, 200)
	metadata := decode[PlatformCompany](t, detail)
	require.Equal(t, first, metadata.Company)
	require.EqualValues(t, 1, metadata.MemberCount)
	require.EqualValues(t, 1, metadata.ActiveMemberCount)
	assertAudit(detail, "platform_company_viewed", first.ID)

	failingRouter, _ := testRouterWithMail(pool, true, true, unavailableReviewMail{})
	failing := &testClient{router: failingRouter, jar: platform.jar}
	failing.error(t, "POST", firstPath+"/approve", map[string]string{"status": "trial"}, 503, ErrCompanyMail)
	require.Equal(t, "pending_approval", decode[PlatformCompany](t, platform.request(t, "GET", firstPath, nil, 200)).Status)

	response := platform.request(t, "POST", firstPath+"/approve", map[string]string{"status": "trial"}, 200)
	approved := decode[Company](t, response)
	require.Equal(t, "trial", approved.Status)
	require.Equal(t, &staff.ID, approved.ReviewedBy)
	require.NotNil(t, approved.ReviewedAt)
	message := nextReviewMail(t, mail)
	require.Equal(t, applicant.Email, message.To)
	require.Contains(t, message.Subject, "approved")
	require.Contains(t, message.Body, first.Name)
	normal.request(t, "GET", setup, nil, 200)
	entry := assertAudit(response, "company_approved", first.ID)
	require.Equal(t, "pending_approval", entry.Before["status"])
	require.Equal(t, "trial", entry.After["status"])
	platform.error(t, "POST", firstPath+"/approve", map[string]string{"status": "active"}, 409, ErrStatusConflict)

	response = platform.request(t, "POST", firstPath+"/suspend", nil, 200)
	require.Equal(t, "suspended", decode[Company](t, response).Status)
	assertAudit(response, "company_suspended", first.ID)
	blocked(ErrSuspended, "suspended")
	require.Equal(t, "suspended", decode[PlatformCompany](t, platform.request(t, "GET", firstPath, nil, 200)).Status)
	response = platform.request(t, "POST", firstPath+"/reactivate", nil, 200)
	resumed := decode[Company](t, response)
	require.Equal(t, "trial", resumed.Status)
	require.Equal(t, approved.ReviewedAt, resumed.ReviewedAt)
	assertAudit(response, "company_reactivated", first.ID)
	normal.request(t, "GET", setup, nil, 200)
	platform.error(t, "POST", firstPath+"/reactivate", nil, 409, ErrStatusConflict)

	normal.request(t, "POST", selectCompany, companyID(second.ID), 200)
	const reason = "Provide a current TIN certificate"
	response = platform.request(t, "POST", secondPath+"/reject", map[string]string{"reason": "  " + reason + "  "}, 200)
	rejected := decode[Company](t, response)
	require.Equal(t, "rejected", rejected.Status)
	require.NotNil(t, rejected.RejectionReason)
	require.Equal(t, reason, *rejected.RejectionReason)
	require.Equal(t, &staff.ID, rejected.ReviewedBy)
	require.NotNil(t, rejected.ReviewedAt)
	message = nextReviewMail(t, mail)
	require.Equal(t, applicant.Email, message.To)
	require.Contains(t, message.Body, reason)
	entry = assertAudit(response, "company_rejected", second.ID)
	require.Nil(t, entry.Before["rejection_reason"])
	require.Equal(t, reason, entry.After["rejection_reason"])
	blocked(ErrRejected, "rejected")
	replacement := register("Reapplication")
	require.NotEqual(t, second.ID, replacement.ID)
	require.Equal(t, "rejected", decode[PlatformCompany](t, platform.request(t, "GET", secondPath, nil, 200)).Status)
	response = platform.request(t, "POST", companies+"/"+replacement.ID.String()+"/approve", map[string]string{"status": "active"}, 200)
	require.Equal(t, "active", decode[Company](t, response).Status)
	nextReviewMail(t, mail)

	logs := platform.request(t, "GET", platformLogs+"?entity_type=company", nil, 200)
	require.Contains(t, logs.Body.String(), first.ID.String())
	require.Contains(t, logs.Body.String(), second.ID.String())
	assertAudit(logs, "platform_audit_logs_viewed", uuid.Nil)
	filtered := platform.request(t, "GET", platformLogs+"?company_id="+first.ID.String()+"&action=company_approved", nil, 200)
	items := decode[struct{ Items []auditRow }](t, filtered).Items
	require.Len(t, items, 1)
	require.Equal(t, &first.ID, items[0].CompanyID)
	provisioning := platform.request(t, "GET", platformLogs+"?action=platform_admin_created", nil, 200)
	items = decode[struct{ Items []auditRow }](t, provisioning).Items
	require.Len(t, items, 1)
	require.True(t, items[0].ActorIsPlatform)
	require.Equal(t, "platform_cli", items[0].ActorRole)
	require.Nil(t, items[0].ActorUserID)
	require.Equal(t, &staff.ID, items[0].EntityID)
	require.NotContains(t, provisioning.Body.String(), "password_hash")
	items = decode[struct{ Items []auditRow }](t, platform.request(t, "GET", platformLogs+"?action=platform_admin_promoted", nil, 200)).Items
	require.Len(t, items, 1)
	require.Equal(t, false, items[0].Before["is_platform_admin"])
	require.Equal(t, true, items[0].After["is_platform_admin"])

	trialRouter, _, _ := testRouter(pool, false)
	trialClient := newClient(t, trialRouter)
	trialClient.login(t, applicant.Email)
	require.Equal(t, "trial", createdCompany(t, trialClient, "Automatic trial").Status)
	require.Empty(t, decode[PlatformCompanyPage](t, platform.request(t, "GET", queue, nil, 200)).Items)

	require.NoError(t, pool.WithTx(ctx, db.TxOptions{CompanyID: first.ID.String(), UserID: applicant.ID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO accounting.accounts (company_id, code, name, type) VALUES ($1, '1000', 'Cash', 'asset')`, first.ID)
		return err
	}))
	for _, tc := range []struct {
		name         string
		opts         db.TxOptions
		companyCount int
	}{
		{"normal account using platform scope", db.TxOptions{UserID: outsider.ID.String(), Platform: true}, 0},
		{"staff outside platform scope", db.TxOptions{UserID: staff.ID.String()}, 0},
		{"staff in platform scope", db.TxOptions{UserID: staff.ID.String(), Platform: true}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, pool.WithTx(t.Context(), tc.opts, func(tx pgx.Tx) error {
				var companies, accountRows int
				err := tx.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM company.companies WHERE id = $1),
					(SELECT count(*) FROM accounting.accounts)`, first.ID).Scan(&companies, &accountRows)
				require.Equal(t, tc.companyCount, companies)
				require.Zero(t, accountRows)
				return err
			}))
		})
	}
	var permission *pgconn.PgError
	err = pool.WithTx(ctx, db.TxOptions{CompanyID: first.ID.String(), UserID: applicant.ID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE company.companies SET status = 'active' WHERE id = $1`, first.ID)
		return err
	})
	require.ErrorAs(t, err, &permission)
	require.Equal(t, "42501", permission.Code)

	t.Run("concurrent provisioning creates one account", func(t *testing.T) {
		secondOwner, err := pgx.Connect(t.Context(), ownerURL)
		require.NoError(t, err)
		t.Cleanup(func() { _ = secondOwner.Close(context.Background()) })
		type attempt struct {
			result auth.ProvisionResult
			err    error
		}
		start := make(chan struct{})
		outcomes := make(chan attempt, 2)
		for _, conn := range []*pgx.Conn{owner, secondOwner} {
			go func() {
				<-start
				result, err := auth.ProvisionPlatformAdmin(t.Context(), conn, "concurrent@example.test", "Test Staff", password)
				outcomes <- attempt{result, err}
			}()
		}
		close(start)
		first, second := <-outcomes, <-outcomes
		require.NoError(t, first.err)
		require.NoError(t, second.err)
		require.ElementsMatch(t, []string{"created", "already a platform admin"}, []string{first.result.Action, second.result.Action})
		require.Equal(t, first.result.User.ID, second.result.User.ID)
	})
}

func nextReviewMail(t *testing.T, mail captureMail) email.Message {
	t.Helper()
	select {
	case message := <-mail:
		return message
	case <-time.After(5 * time.Second):
		t.Fatal("expected a company review email")
		return email.Message{}
	}
}

type unavailableReviewMail struct{}

func (unavailableReviewMail) Send(context.Context, email.Message) error {
	return errors.New("SMTP unavailable in test")
}
