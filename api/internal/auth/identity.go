package auth

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

// Identity contains the verified access token claims.
type Identity struct {
	UserID    uuid.UUID `json:"user_id"`
	CompanyID uuid.UUID `json:"company_id"`
	Role      string    `json:"role"`
}

func (i Identity) TxOptions() db.TxOptions {
	opts := db.TxOptions{UserID: i.UserID.String()}
	if i.CompanyID != uuid.Nil {
		opts.CompanyID = i.CompanyID.String()
	}
	return opts
}

type identityKey struct{}

func IdentityFrom(ctx context.Context) (Identity, bool) {
	identity, ok := ctx.Value(identityKey{}).(Identity)
	return identity, ok
}

func (h *Handler) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, err := h.service.readIdentity(readCookie(r, accessCookie))
		var user User
		if err == nil {
			user, err = h.service.activeUser(r.Context(), identity.UserID)
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), identityKey{}, identity)
		ctx = audit.WithActor(ctx, audit.Actor{UserID: user.ID, Email: user.Email, Role: identity.Role, IsPlatform: user.IsPlatformAdmin})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handler) AuthenticateIfPresent(next http.Handler) http.Handler {
	authenticated := h.Authenticate(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if readCookie(r, accessCookie) == "" {
			next.ServeHTTP(w, r)
			return
		}
		authenticated.ServeHTTP(w, r)
	})
}

// SwitchCompany rotates the current session and sets cookies for the selected company.
func (h *Handler) SwitchCompany(w http.ResponseWriter, r *http.Request, companyID uuid.UUID) {
	identity, ok := IdentityFrom(r.Context())
	raw := readCookie(r, refreshCookie)
	if !ok || len(raw) != 43 {
		h.fail(w, r, ErrUnauthorized)
		return
	}
	session, err := h.service.rotate(r.Context(), raw, requestClient(r), Identity{
		UserID: identity.UserID, CompanyID: companyID,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	setSessionCookies(w, session)
	httpapi.WriteJSON(w, http.StatusOK, session.Identity)
}
