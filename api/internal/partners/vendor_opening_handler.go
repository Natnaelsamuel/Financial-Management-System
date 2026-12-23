package partners

import (
	"net/http"
	"net/url"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) checkVendorOpeningBalances(w http.ResponseWriter, r *http.Request) {
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CheckVendorOpeningBalances(r.Context(), identity)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) importVendorOpeningBalances(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid query parameters"))
		return
	}
	dryRun := false
	if values, ok := query["dry_run"]; ok {
		if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
			h.fail(w, r, fieldProblem("validation_failed", "dry_run must be true or false", "dry_run"))
			return
		}
		dryRun = values[0] == "true"
	}

	date, content, err := readCustomerOpeningUpload(w, r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	preview, imported, err := h.service.ImportVendorOpeningBalances(r.Context(), identity, date, content, dryRun)
	if err != nil {
		h.failWithDetails(w, r, err)
		return
	}
	if dryRun {
		httpapi.WriteJSON(w, http.StatusOK, preview)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, imported)
}
