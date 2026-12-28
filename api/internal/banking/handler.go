package banking

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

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
	admins := tenant.With(companies.RequireRole(company.Admin))
	adminWrites := admins.With(auth.RequireCSRF)

	members.Get("/api/v1/bank-accounts", h.listBankAccounts)
	members.Get("/api/v1/bank-accounts/{id}", h.getBankAccount)
	members.Get("/api/v1/bank-accounts/{id}/balance", h.getBankAccountBalance)
	adminWrites.Post("/api/v1/bank-accounts", h.createBankAccount)
	adminWrites.Patch("/api/v1/bank-accounts/{id}", h.updateBankAccount)
	adminWrites.Post("/api/v1/bank-accounts/{id}/deactivate", h.setBankAccountActive(false))
	adminWrites.Post("/api/v1/bank-accounts/{id}/reactivate", h.setBankAccountActive(true))
}

func requireTenantUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := audit.ActorFrom(r.Context())
		if actor.IsPlatform {
			httpapi.WriteError(w, r, http.StatusForbidden, "forbidden", "Platform admins cannot access company banking data")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) listBankAccounts(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	kind := query.Get("kind")
	if kind != "" && kind != "bank" && kind != "cash" {
		h.fail(w, r, fieldProblem("validation_failed", "kind must be bank or cash", "kind"))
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
	result, err := h.service.ListBankAccounts(r.Context(), identity, kind, isActive, search, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getBankAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetBankAccount(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createBankAccount(w http.ResponseWriter, r *http.Request) {
	var input NewBankAccount
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid bank account fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateBankAccount(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateBankAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input UpdateBankAccountInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid bank account fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateBankAccount(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) setBankAccountActive(active bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := h.id(w, r)
		if !ok {
			return
		}
		identity, _ := auth.IdentityFrom(r.Context())
		result, err := h.service.SetBankAccountActive(r.Context(), identity, id, active)
		h.respond(w, r, http.StatusOK, result, err)
	}
}

func (h *Handler) getBankAccountBalance(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	asOf := time.Now().UTC().Truncate(24 * time.Hour)
	if raw := strings.TrimSpace(r.URL.Query().Get("as_of")); raw != "" {
		parsed, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "as_of must be a valid YYYY-MM-DD date", "as_of"))
			return
		}
		asOf = parsed
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetBankAccountBalance(r.Context(), identity, id, asOf)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid ID", "id"))
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, value any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, status, value)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var issue Error
	if errors.As(err, &issue) {
		status := http.StatusInternalServerError
		switch issue.Code {
		case "validation_failed":
			status = http.StatusBadRequest
		case "forbidden":
			status = http.StatusForbidden
		case "not_found":
			status = http.StatusNotFound
		case "conflict", "version_conflict":
			status = http.StatusConflict
		}
		var details []map[string]any
		if issue.Field != "" {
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
	if errors.Is(err, company.ErrForbidden) {
		httpapi.WriteError(w, r, http.StatusForbidden, "forbidden", "Forbidden")
		return
	}
	h.logger.ErrorContext(r.Context(), "banking request failed", "request_id", w.Header().Get("X-Request-ID"), "error", err)
	httpapi.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error")
}
