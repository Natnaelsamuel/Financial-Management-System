package accounting

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) listTaxRates(w http.ResponseWriter, r *http.Request) {
	page, size, err := httpapi.Pagination(r.URL.Query())
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListTaxRates(r.Context(), identity, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createTaxRate(w http.ResponseWriter, r *http.Request) {
	var input NewTaxRate
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid tax rate fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateTaxRate(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) createDefaultTaxRates(w http.ResponseWriter, r *http.Request) {
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateDefaultTaxRates(r.Context(), identity)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) updateTaxRate(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid tax rate ID", "id"))
		return
	}
	var input UpdateTaxRateInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid tax rate fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateTaxRate(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deactivateTaxRate(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid tax rate ID", "id"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.DeactivateTaxRate(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) listAccountMappings(w http.ResponseWriter, r *http.Request) {
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListAccountMappings(r.Context(), identity)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) putAccountMapping(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	var input PutAccountMappingInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide a valid account mapping"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PutAccountMapping(r.Context(), identity, key, input)
	h.respond(w, r, http.StatusOK, result, err)
}
