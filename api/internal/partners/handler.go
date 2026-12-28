package partners

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

type CompanyMiddleware interface {
	LoadMembership(http.Handler) http.Handler
	RequireUsableCompany(http.Handler) http.Handler
	RequireRole(...string) func(http.Handler) http.Handler
}

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) Register(router chi.Router, authenticate func(http.Handler) http.Handler, companies CompanyMiddleware) {
	tenant := router.With(authenticate, requireTenantUser, companies.LoadMembership, companies.RequireUsableCompany)
	members := tenant.With(companies.RequireRole(company.Admin, company.Finance))
	memberWrites := members.With(auth.RequireCSRF)
	admins := tenant.With(companies.RequireRole(company.Admin))
	adminWrites := admins.With(auth.RequireCSRF)

	admins.Get("/api/v1/customers/opening-balances/check", h.checkCustomerOpeningBalances)
	adminWrites.Post("/api/v1/customers/opening-balances/import", h.importCustomerOpeningBalances)
	admins.Get("/api/v1/vendors/opening-balances/check", h.checkVendorOpeningBalances)
	adminWrites.Post("/api/v1/vendors/opening-balances/import", h.importVendorOpeningBalances)

	members.Get("/api/v1/customers", h.listCustomers)
	members.Get("/api/v1/customers/{id}", h.getCustomer)
	members.Get("/api/v1/customers/{id}/balance", h.getCustomerBalance)
	members.Get("/api/v1/customers/{id}/statement", h.getCustomerStatement)
	members.Get("/api/v1/customers/{id}/statement/pdf", h.getCustomerStatementPDF)
	members.Get("/api/v1/reports/receivables-aging", h.getReceivablesAging)
	members.Get("/api/v1/reports/receivables-reconciliation", h.getReceivablesReconciliation)
	memberWrites.Post("/api/v1/customers", h.createCustomer)
	memberWrites.Patch("/api/v1/customers/{id}", h.updateCustomer)
	adminWrites.Post("/api/v1/customers/{id}/deactivate", h.setCustomerActive(false))
	adminWrites.Post("/api/v1/customers/{id}/reactivate", h.setCustomerActive(true))

	members.Get("/api/v1/vendors", h.listVendors)
	members.Get("/api/v1/vendors/{id}", h.getVendor)
	members.Get("/api/v1/vendors/{id}/balance", h.getVendorBalance)
	members.Get("/api/v1/vendors/{id}/statement", h.getVendorStatement)
	members.Get("/api/v1/vendors/{id}/statement/pdf", h.getVendorStatementPDF)
	members.Get("/api/v1/reports/payables-aging", h.getPayablesAging)
	members.Get("/api/v1/reports/payables-reconciliation", h.getPayablesReconciliation)
	memberWrites.Post("/api/v1/vendors", h.createVendor)
	memberWrites.Patch("/api/v1/vendors/{id}", h.updateVendor)
	adminWrites.Post("/api/v1/vendors/{id}/deactivate", h.setVendorActive(false))
	adminWrites.Post("/api/v1/vendors/{id}/reactivate", h.setVendorActive(true))

	members.Get("/api/v1/purchase-bills", h.listPurchaseBills)
	members.Get("/api/v1/purchase-bills/{id}", h.getPurchaseBill)
	memberWrites.Post("/api/v1/purchase-bills", h.createPurchaseBill)
	memberWrites.Put("/api/v1/purchase-bills/{id}", h.updatePurchaseBill)
	memberWrites.Delete("/api/v1/purchase-bills/{id}", h.deletePurchaseBill)
	memberWrites.Post("/api/v1/purchase-bills/{id}/post", h.postPurchaseBill)
	adminWrites.Post("/api/v1/purchase-bills/{id}/void", h.voidPurchaseBill)

	members.Get("/api/v1/vendor-payments", h.listVendorPayments)
	members.Get("/api/v1/vendor-payments/{id}", h.getVendorPayment)
	members.Get("/api/v1/vendor-payments/{id}/pdf", h.getVendorPaymentPDF)
	memberWrites.Post("/api/v1/vendor-payments", h.createVendorPayment)
	memberWrites.Put("/api/v1/vendor-payments/{id}", h.updateVendorPayment)
	memberWrites.Delete("/api/v1/vendor-payments/{id}", h.deleteVendorPayment)
	memberWrites.Post("/api/v1/vendor-payments/{id}/post", h.postVendorPayment)
	adminWrites.Post("/api/v1/vendor-payments/{id}/void", h.voidVendorPayment)
	memberWrites.Post("/api/v1/vendor-payments/{id}/allocations", h.allocateVendorPayment)
	memberWrites.Delete("/api/v1/payable-allocations/{id}", h.reversePayableAllocation)

	members.Get("/api/v1/debit-notes", h.listDebitNotes)
	members.Get("/api/v1/debit-notes/{id}", h.getDebitNote)
	members.Get("/api/v1/debit-notes/{id}/pdf", h.getDebitNotePDF)
	memberWrites.Post("/api/v1/debit-notes", h.createDebitNote)
	memberWrites.Put("/api/v1/debit-notes/{id}", h.updateDebitNote)
	memberWrites.Delete("/api/v1/debit-notes/{id}", h.deleteDebitNote)
	memberWrites.Post("/api/v1/debit-notes/{id}/post", h.postDebitNote)
	adminWrites.Post("/api/v1/debit-notes/{id}/void", h.voidDebitNote)
	memberWrites.Post("/api/v1/debit-notes/{id}/allocations", h.allocateDebitNote)

	members.Get("/api/v1/refunds", h.listRefunds)
	members.Get("/api/v1/refunds/{id}", h.getRefund)
	memberWrites.Post("/api/v1/refunds", h.createRefund)
	memberWrites.Put("/api/v1/refunds/{id}", h.updateRefund)
	memberWrites.Delete("/api/v1/refunds/{id}", h.deleteRefund)
	memberWrites.Post("/api/v1/refunds/{id}/post", h.postRefund)
	adminWrites.Post("/api/v1/refunds/{id}/void", h.voidRefund)

	members.Get("/api/v1/sales-invoices", h.listSalesInvoices)
	members.Get("/api/v1/sales-invoices/{id}", h.getSalesInvoice)
	members.Get("/api/v1/sales-invoices/{id}/pdf", h.getSalesInvoicePDF)
	memberWrites.Post("/api/v1/sales-invoices", h.createSalesInvoice)
	memberWrites.Put("/api/v1/sales-invoices/{id}", h.updateSalesInvoice)
	memberWrites.Delete("/api/v1/sales-invoices/{id}", h.deleteSalesInvoice)
	memberWrites.Post("/api/v1/sales-invoices/{id}/post", h.postSalesInvoice)
	adminWrites.Post("/api/v1/sales-invoices/{id}/void", h.voidSalesInvoice)

	members.Get("/api/v1/receipts", h.listReceipts)
	members.Get("/api/v1/receipts/{id}", h.getReceipt)
	members.Get("/api/v1/receipts/{id}/pdf", h.getReceiptPDF)
	memberWrites.Post("/api/v1/receipts", h.createReceipt)
	memberWrites.Put("/api/v1/receipts/{id}", h.updateReceipt)
	memberWrites.Delete("/api/v1/receipts/{id}", h.deleteReceipt)
	memberWrites.Post("/api/v1/receipts/{id}/post", h.postReceipt)
	adminWrites.Post("/api/v1/receipts/{id}/void", h.voidReceipt)
	memberWrites.Post("/api/v1/receipts/{id}/allocations", h.allocateReceipt)
	memberWrites.Delete("/api/v1/allocations/{id}", h.reverseAllocation)

	members.Get("/api/v1/credit-notes", h.listCreditNotes)
	members.Get("/api/v1/credit-notes/{id}", h.getCreditNote)
	members.Get("/api/v1/credit-notes/{id}/pdf", h.getCreditNotePDF)
	memberWrites.Post("/api/v1/credit-notes", h.createCreditNote)
	memberWrites.Put("/api/v1/credit-notes/{id}", h.updateCreditNote)
	memberWrites.Delete("/api/v1/credit-notes/{id}", h.deleteCreditNote)
	memberWrites.Post("/api/v1/credit-notes/{id}/post", h.postCreditNote)
	adminWrites.Post("/api/v1/credit-notes/{id}/void", h.voidCreditNote)
	memberWrites.Post("/api/v1/credit-notes/{id}/allocations", h.allocateCreditNote)
}

func requireTenantUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if audit.ActorFrom(r.Context()).IsPlatform {
			httpapi.WriteError(w, r, http.StatusForbidden, "forbidden", "Company partner data is unavailable to platform admins")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) listCustomers(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	var isActive *bool
	switch query.Get("is_active") {
	case "":
	case "true":
		v := true
		isActive = &v
	case "false":
		v := false
		isActive = &v
	default:
		h.fail(w, r, fieldProblem("validation_failed", "is_active must be true or false", "is_active"))
		return
	}
	search := strings.TrimSpace(query.Get("q"))
	if strings.ContainsRune(search, 0) {
		h.fail(w, r, fieldProblem("validation_failed", "Search must be valid text", "q"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListCustomers(r.Context(), identity, isActive, search, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getCustomer(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetCustomer(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createCustomer(w http.ResponseWriter, r *http.Request) {
	var input NewCustomer
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid customer fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateCustomer(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateCustomer(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input UpdateCustomerInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid customer fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateCustomer(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) setCustomerActive(active bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := h.id(w, r)
		if !ok {
			return
		}
		identity, _ := auth.IdentityFrom(r.Context())
		result, err := h.service.SetCustomerActive(r.Context(), identity, id, active)
		h.respond(w, r, http.StatusOK, result, err)
	}
}

func (h *Handler) getCustomerBalance(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetCustomerBalance(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid customer ID", "id"))
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, result any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, status, result)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var issue Error
	if errors.As(err, &issue) {
		status := http.StatusBadRequest
		switch issue.Code {
		case "conflict", "version_conflict", "period_closed", "batch_mode_requires_batch", "duplicate_vendor_invoice", "has_refunds", "before_reconciliation_start", "has_cleared_bank_lines":
			status = http.StatusConflict
		case "not_found":
			status = http.StatusNotFound
		case "forbidden":
			status = http.StatusForbidden
		}
		var details []map[string]any
		var detailed detailedError
		if errors.As(err, &detailed) {
			details = detailed.details
		} else if issue.Field != "" {
			details = []map[string]any{{"field": issue.Field, "message": issue.Message}}
		}
		httpapi.WriteErrorDetails(w, r, status, issue.Code, issue.Message, details)
		return
	}
	var access company.Error
	if errors.As(err, &access) {
		httpapi.WriteError(w, r, http.StatusForbidden, string(access), "Company access is unavailable")
		return
	}
	h.logger.ErrorContext(r.Context(), "partners request failed", "request_id", w.Header().Get("X-Request-ID"))
	httpapi.WriteError(w, r, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
}
