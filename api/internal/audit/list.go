package audit

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit/auditsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

// Access carries the company scope and visibility selected by the route's membership checks.
type Access struct {
	CompanyID uuid.UUID
	UserID    uuid.UUID
	OwnOnly   bool
}

type Handler struct {
	db     *db.Pool
	logger *slog.Logger
}

func NewHandler(pool *db.Pool, logger *slog.Logger) *Handler {
	return &Handler{db: pool, logger: logger}
}

type logItem struct {
	ID              uuid.UUID       `json:"id"`
	CompanyID       *uuid.UUID      `json:"company_id"`
	OccurredAt      time.Time       `json:"occurred_at"`
	ActorUserID     *uuid.UUID      `json:"actor_user_id"`
	ActorEmail      string          `json:"actor_email"`
	ActorRole       string          `json:"actor_role"`
	ActorIsPlatform bool            `json:"actor_is_platform"`
	Action          string          `json:"action"`
	EntityType      string          `json:"entity_type"`
	EntityID        *uuid.UUID      `json:"entity_id"`
	Before          json.RawMessage `json:"before"`
	After           json.RawMessage `json:"after"`
	IP              string          `json:"ip"`
	UserAgent       string          `json:"user_agent"`
	RequestID       string          `json:"request_id"`
}

type logPage struct {
	Items    []logItem `json:"items"`
	Page     int32     `json:"page"`
	PageSize int32     `json:"page_size"`
}

func uuidPtr(value pgtype.UUID) *uuid.UUID {
	if !value.Valid {
		return nil
	}
	id := uuid.UUID(value.Bytes)
	return &id
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request, access Access) {
	if access.UserID == uuid.Nil || access.CompanyID == uuid.Nil {
		httpapi.WriteError(w, r, http.StatusForbidden, "forbidden", "An active company membership is required")
		return
	}
	h.respondList(w, r, access, false)
}

func (h *Handler) ListPlatform(w http.ResponseWriter, r *http.Request) {
	actor := ActorFrom(r.Context())
	if !actor.IsPlatform || actor.UserID == uuid.Nil {
		httpapi.WriteError(w, r, http.StatusForbidden, "forbidden", "Platform admin access is required")
		return
	}
	access := Access{UserID: actor.UserID}
	if value := r.URL.Query().Get("company_id"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil {
			httpapi.WriteError(w, r, http.StatusBadRequest, "validation_failed", "Provide a valid company ID")
			return
		}
		access.CompanyID = id
	}
	h.respondList(w, r, access, true)
}

func (h *Handler) respondList(w http.ResponseWriter, r *http.Request, access Access, platform bool) {
	filters, err := parseFilters(r.URL.Query())
	if err != nil {
		httpapi.WriteError(w, r, http.StatusBadRequest, "validation_failed", "Provide valid audit-log filters and pagination")
		return
	}
	page, err := h.list(r.Context(), access, filters, platform)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "list audit logs failed", "request_id", httpapi.RequestMetadata(r.Context()).ID)
		httpapi.WriteError(w, r, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, page)
}

type filters struct {
	Page       int32
	PageSize   int32
	UserID     pgtype.UUID
	EntityID   pgtype.UUID
	Action     pgtype.Text
	EntityType pgtype.Text
	From       pgtype.Timestamptz
	To         pgtype.Timestamptz
}

func parseFilters(query url.Values) (filters, error) {
	var result filters
	var err error
	result.Page, result.PageSize, err = httpapi.Pagination(query)
	if err != nil {
		return result, err
	}
	for _, field := range []struct {
		name   string
		target *pgtype.UUID
	}{{"user_id", &result.UserID}, {"entity_id", &result.EntityID}} {
		if value := query.Get(field.name); value != "" {
			id, err := uuid.Parse(value)
			if err != nil || id == uuid.Nil {
				return result, errors.New("invalid audit filter ID")
			}
			*field.target = nullableUUID(id)
		}
	}
	action, entityType := query.Get("action"), query.Get("entity_type")
	if len(action) > 100 || len(entityType) > 100 {
		return result, errors.New("audit filter too long")
	}
	result.Action = pgtype.Text{String: action, Valid: action != ""}
	result.EntityType = pgtype.Text{String: entityType, Valid: entityType != ""}
	result.From, err = parseBoundary(query.Get("from"), false)
	if err != nil {
		return result, err
	}
	result.To, err = parseBoundary(query.Get("to"), true)
	if err != nil {
		return result, err
	}
	if result.From.Valid && result.To.Valid && !result.From.Time.Before(result.To.Time) {
		return result, errors.New("invalid audit date range")
	}
	return result, nil
}

func parseBoundary(value string, end bool) (pgtype.Timestamptz, error) {
	if value == "" {
		return pgtype.Timestamptz{}, nil
	}
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		at, err = time.Parse(time.DateOnly, value)
		if err != nil {
			return pgtype.Timestamptz{}, err
		}
		if end {
			at = at.AddDate(0, 0, 1)
		}
	}
	return pgtype.Timestamptz{Time: at.UTC(), Valid: true}, nil
}

func (h *Handler) list(ctx context.Context, access Access, f filters, platform bool) (logPage, error) {
	page := logPage{Items: []logItem{}, Page: f.Page, PageSize: f.PageSize}
	query := auditsql.ListLogsParams{
		CompanyID: nullableUUID(access.CompanyID), UserID: f.UserID, EntityID: f.EntityID, Action: f.Action,
		EntityType: f.EntityType, FromTime: f.From, ToTime: f.To,
		PageSize: f.PageSize, PageOffset: int64(f.Page-1) * int64(f.PageSize),
	}
	if access.OwnOnly {
		query.VisibleActorID = nullableUUID(access.UserID)
	}
	opts := db.TxOptions{UserID: access.UserID.String(), Platform: platform}
	if !platform {
		opts.CompanyID = access.CompanyID.String()
	}
	err := h.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		rows, err := auditsql.New(tx).ListLogs(ctx, query)
		if err != nil {
			return err
		}
		for _, row := range rows {
			page.Items = append(page.Items, logItem{
				ID: row.ID, CompanyID: uuidPtr(row.CompanyID), OccurredAt: row.OccurredAt.Time.UTC(),
				ActorUserID: uuidPtr(row.ActorUserID), ActorEmail: row.ActorEmail,
				ActorRole: row.ActorRole, ActorIsPlatform: row.ActorIsPlatform,
				Action: row.Action, EntityType: row.EntityType, EntityID: uuidPtr(row.EntityID),
				Before: row.Before, After: row.After, IP: row.Ip, UserAgent: row.UserAgent, RequestID: row.RequestID,
			})
		}
		if platform {
			return Record(ctx, tx, Entry{Action: "platform_audit_logs_viewed", EntityType: "audit_log", EntityID: access.CompanyID})
		}
		return nil
	})
	return page, err
}
