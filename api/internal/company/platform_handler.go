package company

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) RegisterPlatform(router chi.Router, logs *audit.Handler) {
	router.Route("/api/v1/platform", func(r chi.Router) {
		r.Use(h.sessions.Authenticate, requirePlatformAdmin)
		r.Get("/companies", h.platformCompanies)
		r.Get("/companies/{id}", h.platformCompany)
		r.Get("/audit-logs", logs.ListPlatform)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireCSRF)
			r.Post("/companies/{id}/approve", h.platformStatus(approveCompany))
			r.Post("/companies/{id}/reject", h.platformStatus(rejectCompany))
			r.Post("/companies/{id}/suspend", h.platformStatus(suspendCompany))
			r.Post("/companies/{id}/reactivate", h.platformStatus(reactivateCompany))
		})
	})
}

func requirePlatformAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := audit.ActorFrom(r.Context())
		if !actor.IsPlatform || actor.UserID == uuid.Nil {
			httpapi.WriteError(w, r, http.StatusForbidden, "forbidden", "Platform admin access is required")
			return
		}
		actor.Role = audit.PlatformAdminRole
		next.ServeHTTP(w, r.WithContext(audit.WithActor(r.Context(), actor)))
	})
}

func (h *Handler) platformCompanies(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, ErrValidation)
		return
	}
	result, err := h.service.listPlatformCompanies(r.Context(), query.Get("status"), page, size)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) platformCompany(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, ErrValidation)
		return
	}
	result, err := h.service.getPlatformCompany(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) platformStatus(action statusAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil || id == uuid.Nil {
			h.fail(w, r, ErrValidation)
			return
		}
		change := statusChange{Action: action}
		switch action {
		case approveCompany:
			var body struct {
				Status string `json:"status"`
			}
			if httpapi.DecodeJSON(w, r, &body) != nil {
				h.fail(w, r, ErrValidation)
				return
			}
			change.Status = body.Status
		case rejectCompany:
			var body struct {
				Reason string `json:"reason"`
			}
			if httpapi.DecodeJSON(w, r, &body) != nil {
				h.fail(w, r, ErrValidation)
				return
			}
			change.Reason = body.Reason
		}
		result, err := h.service.changePlatformStatus(r.Context(), id, change, h.accounts, h.mailer)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, result)
	}
}
