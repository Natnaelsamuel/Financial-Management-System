package partners

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) listSalesInvoices(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	filters, err := parseInvoiceFilters(query)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListSalesInvoices(r.Context(), identity, filters, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getSalesInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.invoiceID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetSalesInvoice(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createSalesInvoice(w http.ResponseWriter, r *http.Request) {
	var input NewSalesInvoice
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid sales invoice fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateSalesInvoice(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateSalesInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.invoiceID(w, r)
	if !ok {
		return
	}
	var input UpdateSalesInvoiceInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid sales invoice fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateSalesInvoice(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deleteSalesInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.invoiceID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.DeleteSalesInvoice(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) postSalesInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.invoiceID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PostSalesInvoice(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) voidSalesInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.invoiceID(w, r)
	if !ok {
		return
	}
	var input VoidSalesInvoiceInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid void fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.VoidSalesInvoice(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) invoiceID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid sales invoice ID", "id"))
		return uuid.Nil, false
	}
	return id, true
}
