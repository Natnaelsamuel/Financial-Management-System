package partners

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) listDebitNotes(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	filters, err := parseDebitNoteFilters(query)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListDebitNotes(r.Context(), identity, filters, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getDebitNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.debitNoteID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetDebitNote(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createDebitNote(w http.ResponseWriter, r *http.Request) {
	var input NewDebitNote
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid debit note fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateDebitNote(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateDebitNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.debitNoteID(w, r)
	if !ok {
		return
	}
	var input UpdateDebitNoteInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid debit note fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateDebitNote(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deleteDebitNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.debitNoteID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.DeleteDebitNote(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) postDebitNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.debitNoteID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PostDebitNote(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) voidDebitNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.debitNoteID(w, r)
	if !ok {
		return
	}
	var input VoidDebitNoteInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid void fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.VoidDebitNote(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) allocateDebitNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.debitNoteID(w, r)
	if !ok {
		return
	}
	var input ProposedBillAllocation
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid allocation fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.AllocateDebitNote(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) debitNoteID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid debit note ID", "id"))
		return uuid.Nil, false
	}
	return id, true
}
