package partners

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) listVendorPayments(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	filters, err := parseVendorPaymentFilters(query)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListVendorPayments(r.Context(), identity, filters, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getVendorPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.vendorPaymentID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetVendorPayment(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createVendorPayment(w http.ResponseWriter, r *http.Request) {
	var input NewVendorPayment
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid vendor payment fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateVendorPayment(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateVendorPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.vendorPaymentID(w, r)
	if !ok {
		return
	}
	var input UpdateVendorPaymentInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid vendor payment fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateVendorPayment(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deleteVendorPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.vendorPaymentID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.DeleteVendorPayment(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) postVendorPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.vendorPaymentID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PostVendorPayment(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) voidVendorPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.vendorPaymentID(w, r)
	if !ok {
		return
	}
	var input VoidVendorPaymentInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid void fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.VoidVendorPayment(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) allocateVendorPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.vendorPaymentID(w, r)
	if !ok {
		return
	}
	var input ProposedBillAllocation
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid allocation fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.AllocateVendorPayment(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) reversePayableAllocation(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid payable allocation ID", "id"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ReversePayableAllocation(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) vendorPaymentID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid vendor payment ID", "id"))
		return uuid.Nil, false
	}
	return id, true
}
