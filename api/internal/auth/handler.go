package auth

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

const (
	authPath      = "/api/v1/auth"
	accessCookie  = "access_token"
	refreshCookie = "refresh_token"
	csrfHeader    = "X-CSRF-Protection"
)

type Handler struct {
	service    *Service
	logger     *slog.Logger
	validate   *validator.Validate
	resetSlots chan struct{}
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger, validate: validator.New(), resetSlots: make(chan struct{}, 16)}
}

func (h *Handler) Register(router chi.Router) {
	router.Route(authPath, func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Get("/me", h.me)
		r.Group(func(r chi.Router) {
			r.Use(RequireCSRF)
			r.With(h.rateLimit(5)).Post("/signup", h.signup)
			r.With(h.rateLimit(20)).Post("/login", h.login)
			r.With(h.rateLimit(5)).Post("/forgot-password", h.forgotPassword)
			r.Post("/logout", h.logout)
			r.Post("/refresh", h.refresh)
			r.Post("/reset-password", h.resetPassword)
			r.Post("/verify-email", h.verifyEmail)
		})
	})
}

type signupInput struct {
	Email    string `json:"email" validate:"required,max=254,email,ascii"`
	Password string `json:"password" validate:"required"`
	Name     string `json:"name" validate:"required,max=120"`
}

type loginInput struct {
	Email    string `json:"email" validate:"required,max=254,email,ascii"`
	Password string `json:"password" validate:"required,max=128"`
}

type emailInput struct {
	Email string `json:"email" validate:"required,max=254,email,ascii"`
}

type tokenInput struct {
	Token string `json:"token" validate:"len=43"`
}

type resetInput struct {
	Token    string `json:"token" validate:"len=43"`
	Password string `json:"password" validate:"required"`
}

func (h *Handler) signup(w http.ResponseWriter, r *http.Request) {
	var input signupInput
	if !h.decode(w, r, &input) {
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		invalidInput(w, r)
		return
	}
	user, err := h.service.Signup(r.Context(), input.Email, input.Password, name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, user)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var input loginInput
	if !h.decode(w, r, &input) {
		return
	}
	session, err := h.service.Login(r.Context(), input.Email, input.Password, requestClient(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeSession(w, session)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	raw := readCookie(r, refreshCookie)
	if len(raw) != 43 {
		h.fail(w, r, ErrUnauthorized)
		return
	}
	session, err := h.service.Refresh(r.Context(), raw, requestClient(r))
	if err != nil {
		if errors.Is(err, ErrUnauthorized) {
			clearSession(w)
		}
		h.fail(w, r, err)
		return
	}
	writeSession(w, session)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Logout(r.Context(), readCookie(r, refreshCookie)); err != nil {
		h.fail(w, r, err)
		return
	}
	clearSession(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var input emailInput
	if !h.decode(w, r, &input) {
		return
	}
	message, err := h.service.PreparePasswordReset(r.Context(), input.Email)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "prepare password reset failed")
	}
	if err == nil && message != nil {
		// Deliver outside the request so SMTP latency does not reveal account existence.
		select {
		case h.resetSlots <- struct{}{}:
			deliveryContext := context.WithoutCancel(r.Context())
			go func() {
				defer func() { <-h.resetSlots }()
				ctx, cancel := context.WithTimeout(deliveryContext, 10*time.Second)
				defer cancel()
				if err := h.service.mail.Send(ctx, *message); err != nil {
					h.logger.ErrorContext(ctx, "password reset email delivery failed")
				}
			}()
		default:
			h.logger.WarnContext(r.Context(), "password reset email capacity reached")
		}
	}
	httpapi.WriteJSON(w, http.StatusAccepted, map[string]string{
		"message": "If the address is eligible, a password reset email will be sent.",
	})
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var input resetInput
	if !h.decode(w, r, &input) {
		return
	}
	if err := h.service.ResetPassword(r.Context(), input.Token, input.Password); err != nil {
		h.fail(w, r, err)
		return
	}
	clearSession(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var input tokenInput
	if !h.decode(w, r, &input) {
		return
	}
	if err := h.service.VerifyEmail(r.Context(), input.Token); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	user, err := h.service.Me(r.Context(), readCookie(r, accessCookie))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, user)
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, value any) bool {
	if httpapi.DecodeJSON(w, r, value) != nil || h.validate.Struct(value) != nil {
		invalidInput(w, r)
		return false
	}
	return true
}

func invalidInput(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteError(w, r, http.StatusBadRequest, "validation_failed", "Provide valid request fields")
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var code Error
	var status int
	var message string
	if errors.As(err, &code) {
		switch code {
		case ErrSignupDisabled:
			status, message = http.StatusForbidden, "Self-signup is disabled"
		case ErrEmailInUse:
			status, message = http.StatusConflict, "Email address is in use"
		case ErrUnauthorized:
			status, message = http.StatusUnauthorized, "Credentials or session are invalid"
		case ErrUnverified:
			status, message = http.StatusForbidden, "Verify your email address before signing in"
		case ErrLocked:
			status, message = http.StatusLocked, "Account is temporarily locked"
		case ErrInvalidToken:
			status, message = http.StatusBadRequest, "Token is invalid or expired"
		case ErrInvalidPassword:
			status, message = http.StatusBadRequest, "Password must contain between 10 and 128 characters"
		case ErrMailUnavailable:
			status, message = http.StatusServiceUnavailable, "Email delivery is unavailable"
		case ErrMembershipInactive:
			status, message = http.StatusForbidden, "An active company membership is required"
		}
		if status != 0 {
			httpapi.WriteError(w, r, status, string(code), message)
			return
		}
	}
	h.logger.ErrorContext(r.Context(), "authentication request failed")
	httpapi.WriteError(w, r, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
}

func readCookie(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func writeSession(w http.ResponseWriter, session Session) {
	setSessionCookies(w, session)
	httpapi.WriteJSON(w, http.StatusOK, session.User)
}

func setSessionCookies(w http.ResponseWriter, session Session) {
	writeCookie(w, accessCookie, session.AccessToken, "/api/v1", session.AccessExpires, int(accessTTL.Seconds()))
	writeCookie(w, refreshCookie, session.RefreshToken, "/api/v1", session.RefreshExpires, int(refreshTTL.Seconds()))
	// Replace the Step 2 cookie, whose narrower path excluded company switching.
	writeCookie(w, refreshCookie, "", authPath, time.Unix(0, 0), -1)
}

func clearSession(w http.ResponseWriter) {
	writeCookie(w, accessCookie, "", "/api/v1", time.Unix(0, 0), -1)
	writeCookie(w, refreshCookie, "", "/api/v1", time.Unix(0, 0), -1)
	writeCookie(w, refreshCookie, "", authPath, time.Unix(0, 0), -1)
}

func writeCookie(w http.ResponseWriter, name, value, path string, expires time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: path, Expires: expires, MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func requestClient(r *http.Request) Client {
	agent := r.UserAgent()
	if len(agent) > 512 {
		agent = agent[:512]
	}
	if !utf8.ValidString(agent) {
		agent = strings.ToValidUTF8(agent, "")
	}
	return Client{IP: clientIP(r), UserAgent: agent}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return ""
	}
	return addr.WithZone("").Unmap().String()
}

func RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(csrfHeader) != "1" {
			httpapi.WriteError(w, r, http.StatusForbidden, "csrf_required", "The X-CSRF-Protection header is required")
			return
		}
		next.ServeHTTP(w, r)
	})
}
