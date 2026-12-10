package company

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

type Sessions interface {
	Authenticate(http.Handler) http.Handler
	AuthenticateIfPresent(http.Handler) http.Handler
	SwitchCompany(http.ResponseWriter, *http.Request, uuid.UUID)
}

type Handler struct {
	service  *Service
	sessions Sessions
	accounts Accounts
	mailer   email.Sender
	logger   *slog.Logger
	validate *validator.Validate
}

func NewHandler(service *Service, sessions Sessions, accounts Accounts, mailer email.Sender, logger *slog.Logger) *Handler {
	return &Handler{service: service, sessions: sessions, accounts: accounts, mailer: mailer, logger: logger, validate: validator.New()}
}

func (h *Handler) Register(router chi.Router) {
	router.Group(func(r chi.Router) {
		r.Use(h.sessions.Authenticate)
		r.With(auth.RequireCSRF).Post("/api/v1/companies", h.register)
		r.Get("/api/v1/me/companies", h.list)
		r.With(auth.RequireCSRF).Post("/api/v1/me/active-company", h.switchCompany)
		r.With(h.LoadMembership).Get("/api/v1/company", h.get)
		r.With(h.LoadMembership, h.RequireUsableCompany, h.RequireRole(Admin), auth.RequireCSRF).Patch("/api/v1/company", h.update)
		r.Group(func(r chi.Router) {
			r.Use(h.LoadMembership, h.RequireUsableCompany, h.RequireRole(Admin))
			r.Get("/api/v1/company/users", h.users)
			r.Get("/api/v1/company/setup-status", h.setupStatus)
			r.Get("/api/v1/company/invitations", h.invitations)
			r.With(auth.RequireCSRF).Post("/api/v1/company/invitations", h.invite)
			r.With(auth.RequireCSRF).Delete("/api/v1/company/invitations/{id}", h.revoke)
			r.With(auth.RequireCSRF).Patch("/api/v1/company/users/{id}", h.updateUser)
		})
	})
	router.With(auth.RequireCSRF, h.sessions.AuthenticateIfPresent).Post("/api/v1/invitations/{token}/accept", h.accept)
}

func (h *Handler) RegisterAudit(router chi.Router, logs *audit.Handler) {
	router.With(h.sessions.Authenticate, h.LoadMembership, h.RequireUsableCompany, h.RequireRole(Admin, Finance)).
		Get("/api/v1/audit-logs", func(w http.ResponseWriter, r *http.Request) {
			identity, _ := auth.IdentityFrom(r.Context())
			membership, _ := MembershipFrom(r.Context())
			logs.List(w, r, audit.Access{
				CompanyID: identity.CompanyID, UserID: identity.UserID,
				OwnOnly: membership.Role == Finance && !membership.Company.FinanceCanViewAllActivity,
			})
		})
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var fields RegistrationFields
	if httpapi.DecodeJSON(w, r, &fields) != nil || h.validate.Struct(fields) != nil {
		h.fail(w, r, ErrValidation)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.Register(r.Context(), identity.UserID, fields)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, result)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, size, err := httpapi.Pagination(r.URL.Query())
	if err != nil {
		h.fail(w, r, ErrValidation)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.List(r.Context(), identity.UserID, page, size)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) switchCompany(w http.ResponseWriter, r *http.Request) {
	var input struct {
		CompanyID uuid.UUID `json:"company_id"`
	}
	if httpapi.DecodeJSON(w, r, &input) != nil || input.CompanyID == uuid.Nil {
		h.fail(w, r, ErrValidation)
		return
	}
	h.sessions.SwitchCompany(w, r, input.CompanyID)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	membership, _ := MembershipFrom(r.Context())
	httpapi.WriteJSON(w, http.StatusOK, membership.Company)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var fields Fields
	if !h.decode(w, r, &fields) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.Update(r.Context(), identity, fields)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, fields *Fields) bool {
	if httpapi.DecodeJSON(w, r, fields) != nil || h.validate.Struct(fields) != nil {
		h.fail(w, r, ErrValidation)
		return false
	}
	return true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var code Error
	if errors.As(err, &code) {
		var message string
		status := http.StatusForbidden
		switch code {
		case ErrValidation:
			status, message = http.StatusBadRequest, "Provide valid company fields"
		case ErrCompanyRequired:
			message = "Select an active company for this request"
		case ErrMembership:
			message = "An active company membership is required"
		case ErrForbidden:
			message = "Your role does not allow this operation"
		case ErrPending:
			message = "Company is awaiting platform approval"
		case ErrRejected:
			message = "Company registration was rejected"
		case ErrSuspended:
			message = "Company access is suspended"
		case ErrNotFound:
			status, message = http.StatusNotFound, "Resource not found"
		case ErrLastAdmin:
			status, message = http.StatusConflict, "The company must retain an active admin"
		case ErrInviteUnavailable:
			status, message = http.StatusGone, "Invitation has expired, was revoked, or has already been accepted"
		case ErrInviteEmail:
			message = "Sign in with the email address that received the invitation"
		case ErrInviteSignIn:
			status, message = http.StatusConflict, "Sign in with the invited account to accept this invitation"
		case ErrDuplicateMember:
			status, message = http.StatusConflict, "This account already has a company membership"
		case ErrCompanyMail:
			status, message = http.StatusServiceUnavailable, "Company email delivery is unavailable"
		case ErrStatusConflict:
			status, message = http.StatusConflict, "The company's current status does not allow this action"
		case ErrOpenBatches:
			status, message = http.StatusConflict, "Post or delete the open journal batches before switching to real-time posting"
		}
		if message != "" {
			httpapi.WriteError(w, r, status, string(code), message)
			return
		}
	}
	h.logger.ErrorContext(r.Context(), "company request failed", "request_id", w.Header().Get("X-Request-ID"))
	httpapi.WriteError(w, r, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
}
