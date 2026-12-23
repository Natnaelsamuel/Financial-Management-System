package partners

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

func (h *Handler) getPayablesAging(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	asOf := todayUTC()
	if raw := query.Get("as_of"); raw != "" {
		d, err := parseDate(raw, "as_of")
		if err != nil {
			h.fail(w, r, err)
			return
		}
		asOf = d
	}

	var vendorID *uuid.UUID
	if raw := query.Get("vendor_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			h.fail(w, r, fieldProblem("validation_failed", "Provide a valid vendor_id", "vendor_id"))
			return
		}
		vendorID = &id
	}

	basis := query.Get("basis")
	if basis == "" {
		basis = "due_date"
	}

	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PayablesAging(r.Context(), identity, asOf, vendorID, basis)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getVendorStatement(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	var from, to *time.Time
	if raw := query.Get("from"); raw != "" {
		d, err := parseDate(raw, "from")
		if err != nil {
			h.fail(w, r, err)
			return
		}
		from = &d
	}
	if raw := query.Get("to"); raw != "" {
		d, err := parseDate(raw, "to")
		if err != nil {
			h.fail(w, r, err)
			return
		}
		to = &d
	}

	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.VendorStatement(r.Context(), identity, id, from, to)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getPayablesReconciliation(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	asOf := todayUTC()
	if raw := query.Get("as_of"); raw != "" {
		d, err := parseDate(raw, "as_of")
		if err != nil {
			h.fail(w, r, err)
			return
		}
		asOf = d
	}

	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PayablesReconciliation(r.Context(), identity, asOf)
	h.respond(w, r, http.StatusOK, result, err)
}
