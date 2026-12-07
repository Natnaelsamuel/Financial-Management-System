package accounting

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) importCSV(confirm bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			CSV string `json:"csv"`
		}
		if err := httpapi.DecodeJSONLimit(w, r, &body, 2<<20); err != nil {
			h.fail(w, r, problem("validation_failed", "Provide a valid CSV request"))
			return
		}
		entries, err := readCSV(body.CSV)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		identity, _ := auth.IdentityFrom(r.Context())
		report, err := h.service.importChart(r.Context(), identity, entries, confirm)
		h.respond(w, r, http.StatusOK, report, err)
	}
}

func (h *Handler) templates(w http.ResponseWriter, _ *http.Request) {
	result := make([]templateOverview, 0, len(templates))
	for _, item := range templates {
		result = append(result, templateOverview{Key: item.key, Name: item.name, AccountCount: len(item.accounts)})
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) applyTemplate(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	for _, item := range templates {
		if item.key != key {
			continue
		}
		entries := make([]chartEntry, 0, len(item.accounts))
		for i, a := range item.accounts {
			entries = append(entries, chartEntryFrom(i+1, a.code, a.name, a.kind, a.parent, a.postable))
		}
		identity, _ := auth.IdentityFrom(r.Context())
		report, err := h.service.importChart(r.Context(), identity, entries, true)
		h.respond(w, r, http.StatusOK, report, err)
		return
	}
	h.fail(w, r, problem("not_found", "Chart template not found"))
}
