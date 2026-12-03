package auth

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth/authsql"
)

func userActor(ctx context.Context, user authsql.AuthUser) context.Context {
	actor := audit.ActorFrom(ctx)
	if actor.UserID != user.ID {
		actor.Role = ""
	}
	actor.UserID = user.ID
	actor.Email = user.Email
	actor.IsPlatform = user.IsPlatformAdmin
	return audit.WithActor(ctx, actor)
}

func userSnapshot(user authsql.AuthUser) audit.Snapshot {
	profile := publicUser(user)
	return audit.Snapshot{
		"id": profile.ID, "email": profile.Email, "name": profile.Name, "is_active": profile.IsActive,
		"is_platform_admin": profile.IsPlatformAdmin, "email_verified_at": profile.EmailVerifiedAt,
		"created_at": profile.CreatedAt, "updated_at": profile.UpdatedAt,
		"failed_login_count": user.FailedLoginCount, "locked_until": optionalTime(user.LockedUntil),
	}
}

func optionalTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	at := value.Time.UTC()
	return &at
}

func recordUser(ctx context.Context, tx pgx.Tx, action string, user authsql.AuthUser, before, after audit.Snapshot) error {
	return audit.Record(userActor(ctx, user), tx, audit.Entry{
		Action: action, EntityType: "user", EntityID: user.ID, Before: before, After: after,
	})
}

func sessionSnapshot(company pgtype.UUID, expires time.Time, revoked bool) audit.Snapshot {
	var companyID *uuid.UUID
	if company.Valid {
		id := uuid.UUID(company.Bytes)
		companyID = &id
	}
	return audit.Snapshot{"active_company_id": companyID, "expires_at": expires.UTC(), "revoked": revoked}
}

func recordSession(ctx context.Context, tx pgx.Tx, action string, user authsql.AuthUser, family uuid.UUID, before, after audit.Snapshot) error {
	return audit.Record(userActor(ctx, user), tx, audit.Entry{
		Action: action, EntityType: "session", EntityID: family, Before: before, After: after,
	})
}
