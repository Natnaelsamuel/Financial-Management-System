package company

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) invitations(w http.ResponseWriter, r *http.Request) {
	page, size, err := httpapi.Pagination(r.URL.Query())
	if err != nil {
		h.fail(w, r, ErrValidation)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.Invitations(r.Context(), identity, page, size)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) users(w http.ResponseWriter, r *http.Request) {
	page, size, err := httpapi.Pagination(r.URL.Query())
	if err != nil {
		h.fail(w, r, ErrValidation)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.Users(r.Context(), identity, h.accounts, page, size)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) setupStatus(w http.ResponseWriter, r *http.Request) {
	membership, _ := MembershipFrom(r.Context())
	httpapi.WriteJSON(w, http.StatusOK, companySetup(membership.Company))
}

func (h *Handler) invite(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email" validate:"required,max=254,email,ascii"`
		Role  string `json:"role" validate:"required,oneof=admin finance"`
	}
	if httpapi.DecodeJSON(w, r, &input) != nil || h.validate.Struct(input) != nil {
		h.fail(w, r, ErrValidation)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	invite, err := h.service.Invite(r.Context(), identity, h.mailer, input.Email, input.Role)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, invite)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, ErrValidation)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.RevokeInvitation(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) accept(w http.ResponseWriter, r *http.Request) {
	var details AccountDetails
	if r.ContentLength != 0 && (httpapi.DecodeJSON(w, r, &details) != nil || h.validate.Struct(details) != nil) {
		h.fail(w, r, ErrValidation)
		return
	}
	member, err := h.service.AcceptInvitation(r.Context(), h.accounts, chi.URLParam(r, "token"), details)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, member)
}

func (h *Handler) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	var changes MemberChanges
	if err != nil || id == uuid.Nil || httpapi.DecodeJSON(w, r, &changes) != nil || h.validate.Struct(changes) != nil {
		h.fail(w, r, ErrValidation)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	member, err := h.service.UpdateUser(r.Context(), identity, h.accounts, id, changes)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, member)
}
