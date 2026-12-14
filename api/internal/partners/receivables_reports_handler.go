package partners

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

func (h *Handler) getReceivablesAging(w http.ResponseWriter, r *http.Request) {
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

	var customerID *uuid.UUID
	if raw := query.Get("customer_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "Provide a valid customer_id", "customer_id"))
			return
		}
		customerID = &id
	}

	basis := query.Get("basis")
	if basis == "" {
		basis = "due_date"
	}

	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ReceivablesAging(r.Context(), identity, asOf, customerID, basis)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getCustomerStatement(w http.ResponseWriter, r *http.Request) {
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
	result, err := h.service.CustomerStatement(r.Context(), identity, id, from, to)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getReceivablesReconciliation(w http.ResponseWriter, r *http.Request) {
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
	result, err := h.service.ReceivablesReconciliation(r.Context(), identity, asOf)
	h.respond(w, r, http.StatusOK, result, err)
}

func todayUTC() time.Time {
	y, m, d := time.Now().UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
