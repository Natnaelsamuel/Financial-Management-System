package accounting

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) listJournalBatches(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	status, search := query.Get("status"), strings.TrimSpace(query.Get("q"))
	if status != "" && status != "open" && status != "posted" {
		h.fail(w, r, fieldProblem("validation_failed", "Status must be open or posted", "status"))
		return
	}
	if strings.ContainsRune(search, 0) {
		h.fail(w, r, fieldProblem("validation_failed", "Search must be valid text", "q"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.listJournalBatches(r.Context(), identity, status, search, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getJournalBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalBatchID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetJournalBatch(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createJournalBatch(w http.ResponseWriter, r *http.Request) {
	var input NewJournalBatch
	if !h.decodeJournalBatch(w, r, &input) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateJournalBatch(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateJournalBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalBatchID(w, r)
	var input ChangeJournalBatch
	if !ok || !h.decodeJournalBatch(w, r, &input) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateJournalBatch(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deleteJournalBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalBatchID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	h.batchWriteResult(w, r, h.service.DeleteJournalBatch(r.Context(), identity, id))
}

func (h *Handler) postJournalBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalBatchID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PostJournalBatch(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) addJournalBatchEntries(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalBatchID(w, r)
	var input struct {
		EntryIDs []uuid.UUID `json:"entry_ids"`
	}
	if !ok || !h.decodeJournalBatch(w, r, &input) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	h.batchWriteResult(w, r, h.service.AddJournalBatchEntries(r.Context(), identity, id, input.EntryIDs))
}

func (h *Handler) removeJournalBatchEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalBatchID(w, r)
	if !ok {
		return
	}
	entryID, err := uuid.Parse(chi.URLParam(r, "entry_id"))
	if err != nil || entryID == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid journal entry ID", "entry_id"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	h.batchWriteResult(w, r, h.service.RemoveJournalBatchEntry(r.Context(), identity, id, entryID))
}

func (h *Handler) addJournalBatchItem(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalBatchID(w, r)
	var input struct {
		ItemType string    `json:"item_type"`
		ItemID   uuid.UUID `json:"item_id"`
	}
	if !ok || !h.decodeJournalBatch(w, r, &input) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	h.batchWriteResult(w, r, h.service.AddJournalBatchItem(r.Context(), identity, id, input.ItemType, input.ItemID))
}

func (h *Handler) removeJournalBatchItem(w http.ResponseWriter, r *http.Request) {
	id, ok := h.journalBatchID(w, r)
	if !ok {
		return
	}
	itemType := chi.URLParam(r, "item_type")
	itemID, err := uuid.Parse(chi.URLParam(r, "item_id"))
	if err != nil || itemID == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid item ID", "item_id"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	h.batchWriteResult(w, r, h.service.RemoveJournalBatchItem(r.Context(), identity, id, itemType, itemID))
}

func (h *Handler) journalBatchID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid journal batch ID", "id"))
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) decodeJournalBatch(w http.ResponseWriter, r *http.Request, target any) bool {
	if httpapi.DecodeJSONLimit(w, r, target, maxJournalRequestSize) != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid journal batch fields"))
		return false
	}
	return true
}

func (h *Handler) batchWriteResult(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
