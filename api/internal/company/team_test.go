package company

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
)

func TestCompanySetupAndInvitations(t *testing.T) {
	raw, ownerURL := dbtest.OpenWithOwner(t, 4)
	pool, err := db.Open(t.Context(), raw.Config().ConnString())
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	owner, err := pgx.Connect(t.Context(), ownerURL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = owner.Close(context.Background()) })

	_, accounts, seedMail := testRouter(pool, true)
	founder := seedAccount(t, accounts, seedMail, "founder@example.test")
	existing := seedAccount(t, accounts, seedMail, "existing@example.test")
	router, _, mail := testRouterWithSignup(pool, true, false)
	admin, other, guest := newClient(t, router), newClient(t, router), newClient(t, router)
	admin.login(t, founder.Email)
	other.login(t, existing.Email)

	const (
		companies     = "/api/v1/companies"
		selectCompany = "/api/v1/me/active-company"
		settings      = "/api/v1/company"
		setup         = "/api/v1/company/setup-status"
		users         = "/api/v1/company/users"
		invitations   = "/api/v1/company/invitations"
	)
	accept := func(token string) string { return "/api/v1/invitations/" + token + "/accept" }
	newAccount := map[string]string{"name": "Invited User", "password": password}
	guest.error(t, "POST", "/api/v1/auth/signup", map[string]string{
		"email": "new@example.test", "name": "Invited User", "password": password,
	}, 403, "signup_disabled")
	admin.error(t, "POST", companies, map[string]string{"name": "First Company", "base_currency": "USD"}, 400, ErrValidation)
	first := decode[Company](t, admin.request(t, "POST", companies, map[string]string{
		"name": "First Company", "tin": "1234567890", "address": "Addis Ababa",
	}, 201))
	second := createdCompany(t, other, "Second Company")
	admin.request(t, "POST", selectCompany, companyID(first.ID), 200)
	other.request(t, "POST", selectCompany, companyID(second.ID), 200)

	protected := []struct{ method, path string }{
		{"GET", users}, {"GET", setup}, {"GET", invitations}, {"POST", invitations},
		{"DELETE", invitations + "/" + uuid.NewString()}, {"PATCH", users + "/" + uuid.NewString()},
	}
	for _, route := range protected {
		guest.request(t, route.method, route.path, nil, 401)
		admin.error(t, route.method, route.path, nil, 403, ErrPending)
	}
	for _, company := range []Company{first, second} {
		updateCompanyFixture(t, owner, company.ID, "UPDATE company.companies SET status = 'active' WHERE id = $1", company.ID)
	}
	status := func() SetupStatus { return decode[SetupStatus](t, admin.request(t, "GET", setup, nil, 200)) }
	require.Equal(t, SetupStatus{Steps: SetupSteps{CompanyDetails: true}}, status())
	admin.request(t, "PATCH", settings, map[string]any{"fiscal_year_start_month": 1, "calendar_type": "gregorian"}, 200)
	require.False(t, status().Complete)
	admin.request(t, "PATCH", settings, map[string]string{"accounting_method": "accrual", "base_currency": "ETB"}, 200)
	require.Equal(t, SetupStatus{Complete: true, Steps: SetupSteps{CompanyDetails: true, AccountingSettings: true}}, status())

	admin.error(t, "GET", users+"?page_size=101", nil, 400, ErrValidation)
	admin.error(t, "GET", invitations+"?page_size=101", nil, 400, ErrValidation)
	admin.error(t, "POST", invitations, map[string]string{"email": "invalid", "role": Admin}, 400, ErrValidation)
	admin.error(t, "DELETE", invitations+"/invalid", nil, 400, ErrValidation)
	admin.error(t, "PATCH", users+"/invalid", newAccount, 400, ErrValidation)
	guest.error(t, "POST", accept("invalid"), nil, 404, ErrNotFound)
	firstAdmin := decode[UsersPage](t, admin.request(t, "GET", users+"?company_id="+second.ID.String(), nil, 200)).Items[0]
	secondAdmin := decode[UsersPage](t, other.request(t, "GET", users, nil, 200)).Items[0]
	require.Equal(t, founder.ID, firstAdmin.UserID)
	require.Equal(t, existing.ID, secondAdmin.UserID)
	admin.error(t, "PATCH", users+"/"+secondAdmin.ID.String(), map[string]string{"role": Finance}, 404, ErrNotFound)
	admin.error(t, "PATCH", users+"/"+firstAdmin.ID.String(), map[string]string{}, 400, ErrValidation)
	admin.error(t, "PATCH", users+"/"+firstAdmin.ID.String(), map[string]string{"role": Finance}, 409, ErrLastAdmin)
	admin.error(t, "PATCH", users+"/"+firstAdmin.ID.String(), map[string]string{"status": "disabled"}, 409, ErrLastAdmin)

	assertAudit := func(response *httptest.ResponseRecorder, action string, entityID uuid.UUID) auditRow {
		t.Helper()
		rows := listAudit(t, admin, "?action="+action+"&entity_id="+entityID.String())
		require.Len(t, rows, 1)
		result := rows[0]
		require.Equal(t, &first.ID, result.CompanyID)
		require.Equal(t, &entityID, result.EntityID)
		require.Equal(t, action, result.Action)
		var count int
		require.NoError(t, pool.WithTx(t.Context(), db.TxOptions{CompanyID: first.ID.String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), "SELECT count(*) FROM audit.audit_logs WHERE request_id = $1", response.Header().Get("X-Request-ID")).Scan(&count)
		}))
		require.Equal(t, 1, count)
		return result
	}
	invite := func(address, role string) (Invitation, string) {
		t.Helper()
		res := admin.request(t, "POST", invitations, map[string]string{"email": address, "role": role}, 201)
		invitation := decode[Invitation](t, res)
		message := <-mail
		fields := strings.Fields(message.Body)
		token := fields[len(fields)-1]
		digest := sha256.Sum256([]byte(token))
		require.Equal(t, address, message.To)
		require.Equal(t, first.ID, invitation.CompanyID)
		require.Equal(t, founder.ID, invitation.InvitedBy)
		require.WithinDuration(t, time.Now().Add(7*24*time.Hour), invitation.ExpiresAt, 10*time.Second)
		require.NotContains(t, res.Body.String(), token)
		require.NotContains(t, res.Body.String(), "token_hash")
		log := assertAudit(res, "invitation_created", invitation.ID)
		require.Nil(t, log.Before)
		require.Equal(t, address, log.After["email"])
		require.Equal(t, role, log.After["role"])
		require.NotContains(t, log.After, "token_hash")
		require.NoError(t, pool.WithTx(t.Context(), db.TxOptions{CompanyID: first.ID.String()}, func(tx pgx.Tx) error {
			var stored []byte
			err := tx.QueryRow(t.Context(), "SELECT token_hash FROM company.invitations WHERE id = $1", invitation.ID).Scan(&stored)
			require.Equal(t, digest[:], stored)
			return err
		}))
		return invitation, token
	}

	invitation, token := invite("new@example.test", Finance)
	listed := admin.request(t, "GET", invitations, nil, 200)
	items := decode[InvitationPage](t, listed).Items
	require.Len(t, items, 1)
	require.Equal(t, invitation.ID, items[0].ID)
	require.NotContains(t, listed.Body.String(), token)
	require.NotContains(t, listed.Body.String(), "token_hash")
	require.Empty(t, decode[InvitationPage](t, other.request(t, "GET", invitations, nil, 200)).Items)
	other.error(t, "DELETE", invitations+"/"+invitation.ID.String(), nil, 404, ErrNotFound)
	other.error(t, "POST", accept(token), nil, 403, ErrInviteEmail)
	digest := sha256.Sum256([]byte(token))
	require.NoError(t, pool.WithTx(t.Context(), db.TxOptions{CompanyID: second.ID.String(), UserID: existing.ID.String()}, func(tx pgx.Tx) error {
		var count int
		err := tx.QueryRow(t.Context(), "SELECT count(*) FROM company.invitations WHERE id = $1", invitation.ID).Scan(&count)
		require.Zero(t, count)
		return err
	}))
	require.ErrorContains(t, pool.WithTx(t.Context(), db.TxOptions{UserID: existing.ID.String()}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "SELECT set_config('app.invitation_hash', $1, true)", hex.EncodeToString(digest[:])); err != nil {
			return err
		}
		_, err := tx.Exec(t.Context(), "INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')", first.ID, existing.ID)
		return err
	}), "row-level security")
	guest.error(t, "POST", accept(token), map[string]string{"name": "New User", "password": "short"}, 400, ErrValidation)
	res := guest.request(t, "POST", accept(token), newAccount, 200)
	member := decode[CompanyUser](t, res)
	require.Empty(t, decode[InvitationPage](t, admin.request(t, "GET", invitations, nil, 200)).Items)
	require.Equal(t, first.ID, member.CompanyID)
	require.Equal(t, "new@example.test", member.Email)
	require.Equal(t, Finance, member.Role)
	require.Equal(t, "active", member.Status)
	log := assertAudit(res, "invitation_accepted", invitation.ID)
	require.Equal(t, &member.UserID, log.ActorUserID)
	require.Equal(t, Finance, log.ActorRole)
	require.Nil(t, log.Before["accepted_at"])
	require.NotEmpty(t, log.After["accepted_at"])
	require.Equal(t, member.ID.String(), log.After["membership_id"])
	require.Equal(t, true, log.After["account_created"])
	require.NotContains(t, log.Before, "token_hash")
	require.NotContains(t, log.After, "token_hash")
	require.NotContains(t, log.After, "password_hash")
	guest.error(t, "POST", accept(token), newAccount, 410, ErrInviteUnavailable)
	guest.login(t, member.Email)
	guest.request(t, "POST", selectCompany, companyID(first.ID), 200)
	for _, route := range protected {
		guest.error(t, route.method, route.path, nil, 403, ErrForbidden)
	}

	_, duplicate := invite(member.Email, Admin)
	guest.error(t, "POST", accept(duplicate), nil, 409, ErrDuplicateMember)
	_, existingToken := invite(strings.ToUpper(existing.Email), Finance)
	newClient(t, router).error(t, "POST", accept(existingToken), newAccount, 409, ErrInviteSignIn)
	joined := decode[CompanyUser](t, other.request(t, "POST", accept(existingToken), nil, 200))
	require.Equal(t, existing.ID, joined.UserID)
	require.Equal(t, first.ID, joined.CompanyID)
	require.Equal(t, second.ID, decode[Company](t, other.request(t, "GET", settings, nil, 200)).ID)

	revoked, revokedToken := invite("revoked@example.test", Finance)
	res = admin.request(t, "DELETE", invitations+"/"+revoked.ID.String(), nil, 204)
	require.NotContains(t, admin.request(t, "GET", invitations, nil, 200).Body.String(), revoked.ID.String())
	log = assertAudit(res, "invitation_revoked", revoked.ID)
	require.Nil(t, log.Before["revoked_at"])
	require.NotEmpty(t, log.After["revoked_at"])
	newClient(t, router).error(t, "POST", accept(revokedToken), newAccount, 410, ErrInviteUnavailable)
	expired, expiredToken := invite("expired@example.test", Finance)
	updateCompanyFixture(t, owner, first.ID, "UPDATE company.invitations SET expires_at = clock_timestamp() - interval '1 second' WHERE id = $1", expired.ID)
	newClient(t, router).error(t, "POST", accept(expiredToken), newAccount, 410, ErrInviteUnavailable)

	res = admin.request(t, "PATCH", users+"/"+member.ID.String(), map[string]string{"role": Admin}, 200)
	log = assertAudit(res, "membership_updated", member.ID)
	require.Equal(t, Finance, log.Before["role"])
	require.Equal(t, Admin, log.After["role"])
	guest.request(t, "GET", users, nil, 200)
	res = admin.request(t, "PATCH", users+"/"+joined.ID.String(), map[string]string{"status": "disabled"}, 200)
	log = assertAudit(res, "membership_updated", joined.ID)
	require.Equal(t, "active", log.Before["status"])
	require.Equal(t, "disabled", log.After["status"])
	other.error(t, "POST", selectCompany, companyID(first.ID), 403, ErrMembership)

	t.Run("concurrent demotions preserve one admin", func(t *testing.T) {
		start := make(chan struct{})
		statuses := make(chan int, 2)
		for _, target := range []struct {
			client *testClient
			id     uuid.UUID
		}{{admin, firstAdmin.ID}, {guest, member.ID}} {
			go func() {
				<-start
				res := target.client.send(t.Context(), "PATCH", users+"/"+target.id.String(), []byte(`{"role":"finance"}`))
				statuses <- res.Code
			}()
		}
		close(start)
		require.ElementsMatch(t, []int{200, 409}, []int{<-statuses, <-statuses})
	})

	t.Run("concurrent acceptance consumes the token once", func(t *testing.T) {
		var activeAdmin *testClient
		for _, client := range []*testClient{admin, guest} {
			if client.send(t.Context(), "GET", users, nil).Code == 200 {
				activeAdmin = client
			}
		}
		require.NotNil(t, activeAdmin)
		activeAdmin.request(t, "POST", invitations, map[string]string{"email": "race@example.test", "role": Finance}, 201)
		fields := strings.Fields((<-mail).Body)
		path := accept(fields[len(fields)-1])
		payload, err := json.Marshal(newAccount)
		require.NoError(t, err)
		start := make(chan struct{})
		statuses := make(chan int, 2)
		for range 2 {
			client := newClient(t, router)
			go func() {
				<-start
				statuses <- client.send(t.Context(), "POST", path, payload).Code
			}()
		}
		close(start)
		require.ElementsMatch(t, []int{200, 410}, []int{<-statuses, <-statuses})
	})
}
