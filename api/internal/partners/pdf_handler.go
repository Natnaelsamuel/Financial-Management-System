package partners

import (
	"fmt"
	"net/http"
	"time"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

func (h *Handler) getSalesInvoicePDF(w http.ResponseWriter, r *http.Request) {
	id, ok := h.invoiceID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	data, filename, err := h.service.SalesInvoicePDF(r.Context(), identity, id)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) getCreditNotePDF(w http.ResponseWriter, r *http.Request) {
	id, ok := h.creditNoteID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	data, filename, err := h.service.CreditNotePDF(r.Context(), identity, id)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) getReceiptPDF(w http.ResponseWriter, r *http.Request) {
	id, ok := h.receiptID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	data, filename, err := h.service.ReceiptPDF(r.Context(), identity, id)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) getCustomerStatementPDF(w http.ResponseWriter, r *http.Request) {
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
	data, filename, err := h.service.CustomerStatementPDF(r.Context(), identity, id, from, to)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) getVendorPaymentPDF(w http.ResponseWriter, r *http.Request) {
	id, ok := h.vendorPaymentID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	data, filename, err := h.service.VendorPaymentPDF(r.Context(), identity, id)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) getDebitNotePDF(w http.ResponseWriter, r *http.Request) {
	id, ok := h.debitNoteID(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	data, filename, err := h.service.DebitNotePDF(r.Context(), identity, id)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) getVendorStatementPDF(w http.ResponseWriter, r *http.Request) {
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
	data, filename, err := h.service.VendorStatementPDF(r.Context(), identity, id, from, to)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) respondPDF(w http.ResponseWriter, r *http.Request, data []byte, filename string, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
