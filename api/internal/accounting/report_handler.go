package accounting

import (
	"net/http"
	"net/url"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) getAccountLedger(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	dates, err := parseDateRange(query)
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
	result, err := h.service.accountLedger(r.Context(), identity, id, dates, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getTrialBalance(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	dates, err := parseDateRange(query)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	includeZero, err := parseReportFlag(query, "include_zero")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	rollup, err := parseReportFlag(query, "rollup")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.trialBalance(r.Context(), identity, dates, includeZero, rollup)
	h.respond(w, r, http.StatusOK, result, err)
}

func parseReportFlag(query url.Values, field string) (bool, error) {
	switch query.Get(field) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, fieldProblem("validation_failed", "Provide true or false", field)
	}
}
