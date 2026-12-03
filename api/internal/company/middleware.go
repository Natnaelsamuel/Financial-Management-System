package company

import (
	"context"
	"net/http"
	"slices"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

type membershipKey struct{}

func MembershipFrom(ctx context.Context) (Membership, bool) {
	membership, ok := ctx.Value(membershipKey{}).(Membership)
	return membership, ok
}

func (h *Handler) LoadMembership(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := auth.IdentityFrom(r.Context())
		if !ok {
			h.fail(w, r, ErrCompanyRequired)
			return
		}
		membership, err := h.service.Membership(r.Context(), identity)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), membershipKey{}, membership)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handler) RequireUsableCompany(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		membership, ok := MembershipFrom(r.Context())
		if !ok {
			h.fail(w, r, ErrCompanyRequired)
			return
		}
		if err := usableCompany(membership.Company.Status); err != nil {
			h.fail(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			membership, ok := MembershipFrom(r.Context())
			if !ok || !slices.Contains(roles, membership.Role) {
				h.fail(w, r, ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
