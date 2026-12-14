package partners

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) listCreditNotes(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	filters, err := parseCreditNoteFilters(query)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListCreditNotes(r.Context(), identity, filters, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getCreditNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.creditNoteID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetCreditNote(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createCreditNote(w http.ResponseWriter, r *http.Request) {
	var input NewCreditNote
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid credit note fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateCreditNote(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateCreditNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.creditNoteID(w, r)
	if !ok {
		return
	}
	var input UpdateCreditNoteInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid credit note fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateCreditNote(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deleteCreditNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.creditNoteID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.DeleteCreditNote(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) postCreditNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.creditNoteID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PostCreditNote(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) voidCreditNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.creditNoteID(w, r)
	if !ok {
		return
	}
	var input VoidCreditNoteInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid void fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.VoidCreditNote(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) allocateCreditNote(w http.ResponseWriter, r *http.Request) {
	id, ok := h.creditNoteID(w, r)
	if !ok {
		return
	}
	var input ProposedAllocation
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid allocation fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.AllocateCreditNote(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) creditNoteID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid credit note ID", "id"))
		return uuid.Nil, false
	}
	return id, true
}
