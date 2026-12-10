package accounting

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) listJournalEntries(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	filters, err := parseJournalFilters(query)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.listJournalEntries(r.Context(), identity, filters, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getJournalEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetJournalEntry(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

// Allow 200 full-length memos, including JSON-escaped Unicode.
const maxJournalRequestSize = 2 << 20

func (h *Handler) createJournalEntry(w http.ResponseWriter, r *http.Request) {
	var input CreateJournalEntryInput
	if !h.decodeJournal(w, r, &input) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateJournalEntry(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) replaceJournalDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalID(w, r)
	var input ReplaceJournalDraft
	if !ok || !h.decodeJournal(w, r, &input) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ReplaceJournalDraft(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deleteJournalDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.DeleteJournalDraft(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) postJournalEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PostJournalEntry(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) reverseJournalEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalID(w, r)
	if !ok {
		return
	}
	var input ReverseJournalEntryInput
	if err := httpapi.DecodeJSONLimit(w, r, &input, maxJournalRequestSize); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid journal reversal fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ReverseJournalEntry(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) copyJournalEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CopyJournalEntry(r.Context(), identity, id)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) journalID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid journal entry ID", "id"))
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) decodeJournal(w http.ResponseWriter, r *http.Request, dst any) bool {
	if httpapi.DecodeJSONLimit(w, r, dst, maxJournalRequestSize) != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid journal draft fields"))
		return false
	}
	return true
}
