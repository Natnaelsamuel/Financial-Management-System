package accounting

import (
	"errors"
	"log/slog"
	"net/http"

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
	router.Route("/api/v1/accounts", func(r chi.Router) {
		r.Use(authenticate, requireTenantUser, companies.LoadMembership, companies.RequireUsableCompany)
		read := r.With(companies.RequireRole(company.Admin, company.Finance))
		read.Get("/", h.list)
		read.Get("/{id}", h.get)
		read.Get("/{id}/ledger", h.getAccountLedger)
		read.Get("/export", h.exportCSV)
		write := r.With(companies.RequireRole(company.Admin), auth.RequireCSRF)
		write.Post("/", h.create)
		write.Patch("/{id}", h.update)
		write.Post("/{id}/deactivate", h.setActive(false))
		write.Post("/{id}/reactivate", h.setActive(true))
		write.Delete("/{id}", h.delete)
		write.Post("/apply-template", h.applyTemplate)
		write.Post("/import", h.importCSV(false))
		write.Post("/import/preview", h.importCSV(true))
	})
	router.With(authenticate, requireTenantUser, companies.LoadMembership, companies.RequireUsableCompany, companies.RequireRole(company.Admin)).
		Route("/api/v1/account-templates", func(r chi.Router) {
			r.Get("/", h.templates)
			r.With(auth.RequireCSRF).Post("/{key}/apply", h.applyLegacyTemplate)
		})
	tenant := router.With(authenticate, requireTenantUser, companies.LoadMembership, companies.RequireUsableCompany)
	members := tenant.With(companies.RequireRole(company.Admin, company.Finance))
	members.Get("/api/v1/fiscal-years", h.listFiscalYears)
	members.Get("/api/v1/fiscal-years/{id}", h.getFiscalYear)
	members.Get("/api/v1/fiscal-periods", h.listFiscalPeriods)
	admins := tenant.With(companies.RequireRole(company.Admin))
	admins.Get("/api/v1/opening-balances", h.getOpeningBalance)
	adminWrites := admins.With(auth.RequireCSRF)
	adminWrites.Post("/api/v1/opening-balances", h.createOpeningBalance)
	adminWrites.Post("/api/v1/opening-balances/import", h.importOpeningBalances)
	adminWrites.Post("/api/v1/fiscal-years", h.createFiscalYear)
	adminWrites.Post("/api/v1/fiscal-years/{id}/close", h.setFiscalYearStatus(fiscalClosed))
	adminWrites.Post("/api/v1/fiscal-years/{id}/reopen", h.setFiscalYearStatus(fiscalOpen))
	adminWrites.Post("/api/v1/fiscal-periods/{id}/close", h.setFiscalPeriodStatus(fiscalClosed))
	adminWrites.Post("/api/v1/fiscal-periods/{id}/reopen", h.setFiscalPeriodStatus(fiscalOpen))

	members.Get("/api/v1/journal-entries", h.listJournalEntries)
	members.Get("/api/v1/journal-entries/{id}", h.getJournalEntry)
	journalWrites := members.With(auth.RequireCSRF)
	journalWrites.Post("/api/v1/journal-entries", h.createJournalEntry)
	journalWrites.Put("/api/v1/journal-entries/{id}", h.replaceJournalDraft)
	journalWrites.Delete("/api/v1/journal-entries/{id}", h.deleteJournalDraft)
	journalWrites.Post("/api/v1/journal-entries/{id}/post", h.postJournalEntry)
	journalWrites.Post("/api/v1/journal-entries/{id}/copy", h.copyJournalEntry)
	adminWrites.Post("/api/v1/journal-entries/{id}/reverse", h.reverseJournalEntry)
	members.Get("/api/v1/journal-batches", h.listJournalBatches)
	members.Get("/api/v1/journal-batches/{id}", h.getJournalBatch)
	members.Get("/api/v1/reports/trial-balance", h.getTrialBalance)
	journalWrites.Post("/api/v1/journal-batches", h.createJournalBatch)
	journalWrites.Patch("/api/v1/journal-batches/{id}", h.updateJournalBatch)
	journalWrites.Delete("/api/v1/journal-batches/{id}", h.deleteJournalBatch)
	journalWrites.Post("/api/v1/journal-batches/{id}/entries", h.addJournalBatchEntries)
	journalWrites.Delete("/api/v1/journal-batches/{id}/entries/{entry_id}", h.removeJournalBatchEntry)
	journalWrites.Post("/api/v1/journal-batches/{id}/items", h.addJournalBatchItem)
	journalWrites.Delete("/api/v1/journal-batches/{id}/items/{item_type}/{item_id}", h.removeJournalBatchItem)
	journalWrites.Post("/api/v1/journal-batches/{id}/post", h.postJournalBatch)

	members.Get("/api/v1/tax-rates", h.listTaxRates)
	adminWrites.Post("/api/v1/tax-rates", h.createTaxRate)
	adminWrites.Post("/api/v1/tax-rates/defaults", h.createDefaultTaxRates)
	adminWrites.Patch("/api/v1/tax-rates/{id}", h.updateTaxRate)
	adminWrites.Post("/api/v1/tax-rates/{id}/deactivate", h.deactivateTaxRate)
	members.Get("/api/v1/account-mappings", h.listAccountMappings)
	adminWrites.Put("/api/v1/account-mappings/{key}", h.putAccountMapping)
}

func requireTenantUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if audit.ActorFrom(r.Context()).IsPlatform {
			httpapi.WriteError(w, r, http.StatusForbidden, "forbidden", "Company accounting data is unavailable to platform admins")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	tree := query.Get("tree")
	if err != nil || (tree != "" && tree != "true" && tree != "false") {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination and tree parameters"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if tree == "true" {
		result, err := h.service.Tree(r.Context(), identity, page, size)
		h.respond(w, r, http.StatusOK, result, err)
		return
	}
	result, err := h.service.List(r.Context(), identity, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.Get(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input NewAccount
	if !h.decode(w, r, &input) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.Create(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	var input Changes
	if !ok || !h.decode(w, r, &input) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.Update(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) setActive(active bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := h.id(w, r)
		if !ok {
			return
		}
		identity, _ := auth.IdentityFrom(r.Context())
		result, err := h.service.SetActive(r.Context(), identity, id, active)
		h.respond(w, r, http.StatusOK, result, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.Delete(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, result any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, status, result)
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, problem("validation_failed", "Provide a valid account ID"))
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if httpapi.DecodeJSON(w, r, dst) != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid account fields"))
		return false
	}
	return true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var issue Error
	if errors.As(err, &issue) {
		status := http.StatusBadRequest
		switch issue.Code {
		case "conflict", "version_conflict", "period_closed", "batch_mode_requires_batch", "control_account_manual_entry", "managed_by_document", "before_reconciliation_start", "has_cleared_bank_lines":
			status = http.StatusConflict
		case "not_found":
			status = http.StatusNotFound
		case "same_user_cannot_post":
			status = http.StatusForbidden
		case "batch_validation_failed", "control_total_mismatch":
			status = http.StatusUnprocessableEntity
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
	h.logger.ErrorContext(r.Context(), "accounting request failed", "request_id", w.Header().Get("X-Request-ID"))
	httpapi.WriteError(w, r, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
}
