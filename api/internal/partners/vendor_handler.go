package partners

import (
	"net/http"
	"strings"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) listVendors(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	var isActive *bool
	switch query.Get("is_active") {
	case "":
	case "true":
		v := true
		isActive = &v
	case "false":
		v := false
		isActive = &v
	default:
		h.fail(w, r, fieldProblem("validation_failed", "is_active must be true or false", "is_active"))
		return
	}
	search := strings.TrimSpace(query.Get("q"))
	if strings.ContainsRune(search, 0) {
		h.fail(w, r, fieldProblem("validation_failed", "Search must be valid text", "q"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListVendors(r.Context(), identity, isActive, search, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getVendor(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetVendor(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createVendor(w http.ResponseWriter, r *http.Request) {
	var input NewVendor
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid vendor fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateVendor(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateVendor(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input UpdateVendorInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid vendor fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateVendor(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) setVendorActive(active bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := h.id(w, r)
		if !ok {
			return
		}
		identity, _ := auth.IdentityFrom(r.Context())
		result, err := h.service.SetVendorActive(r.Context(), identity, id, active)
		h.respond(w, r, http.StatusOK, result, err)
	}
}

func (h *Handler) getVendorBalance(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetVendorBalance(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}
