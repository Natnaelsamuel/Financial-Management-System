package accounting

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) listFiscalYears(w http.ResponseWriter, r *http.Request) {
	page, size, err := httpapi.Pagination(r.URL.Query())
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListFiscalYears(r.Context(), identity, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getFiscalYear(w http.ResponseWriter, r *http.Request) {
	id, err := parseFiscalYearID(chi.URLParam(r, "id"), "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetFiscalYear(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) listFiscalPeriods(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	id, err := parseFiscalYearID(query.Get("fiscal_year_id"), "fiscal_year_id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListFiscalPeriods(r.Context(), identity, id, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

// Allow a custom period for every day of a 13-month year, with full-length names.
const maxFiscalYearRequestSize = 1 << 20

func (h *Handler) createFiscalYear(w http.ResponseWriter, r *http.Request) {
	var input NewFiscalYear
	if err := httpapi.DecodeJSONLimit(w, r, &input, maxFiscalYearRequestSize); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid fiscal year fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateFiscalYear(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func parseFiscalYearID(value, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fieldProblem("validation_failed", "Provide a valid fiscal year ID", field)
	}
	return id, nil
}
