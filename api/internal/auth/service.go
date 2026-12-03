package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth/authsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
)

type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrSignupDisabled     Error = "signup_disabled"
	ErrEmailInUse         Error = "conflict"
	ErrUnauthorized       Error = "invalid_credentials"
	ErrUnverified         Error = "email_not_verified"
	ErrLocked             Error = "account_locked"
	ErrInvalidToken       Error = "invalid_token"
	ErrInvalidPassword    Error = "validation_failed"
	ErrMailUnavailable    Error = "email_unavailable"
	ErrMembershipInactive Error = "membership_inactive"
)

// AuditEvent carries the fields needed by the future audit module.
type AuditEvent struct {
	Action string
	UserID uuid.UUID
	At     time.Time
}

type Auditor interface {
	Record(context.Context, pgx.Tx, AuditEvent) error
}

// CompanyMemberships resolves an active role for the transaction's authenticated user.
type CompanyMemberships interface {
	ResolveCompanyRole(context.Context, pgx.Tx, uuid.UUID) (string, error)
}

type Service struct {
	db                *db.Pool
	key               []byte
	selfSignup        bool
	mail              email.Sender
	audit             Auditor
	companies         CompanyMemberships
	now               func() time.Time
	dummyPasswordHash string
}

func NewService(pool *db.Pool, key []byte, selfSignup bool, mail email.Sender, audit Auditor, companies CompanyMemberships) *Service {
	return &Service{
		db: pool, key: key, selfSignup: selfSignup, mail: mail, audit: audit, companies: companies, now: time.Now,
		dummyPasswordHash: hashPassword(newToken()),
	}
}

type User struct {
	ID              uuid.UUID  `json:"id"`
	Email           string     `json:"email"`
	Name            string     `json:"name"`
	IsActive        bool       `json:"is_active"`
	IsPlatformAdmin bool       `json:"is_platform_admin"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func publicUser(row authsql.AuthUser) User {
	user := User{
		ID: row.ID, Email: row.Email, Name: row.Name, IsActive: row.IsActive,
		IsPlatformAdmin: row.IsPlatformAdmin, CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
	if row.EmailVerifiedAt.Valid {
		verified := row.EmailVerifiedAt.Time.UTC()
		user.EmailVerifiedAt = &verified
	}
	return user
}

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func (s *Service) Me(ctx context.Context, accessToken string) (User, error) {
	identity, err := s.readIdentity(accessToken)
	if err != nil {
		return User{}, err
	}
	return s.activeUser(ctx, identity.UserID)
}

func (s *Service) activeUser(ctx context.Context, id uuid.UUID) (User, error) {
	var user User
	err := s.db.WithTx(ctx, db.TxOptions{UserID: id.String()}, func(tx pgx.Tx) error {
		row, err := authsql.New(tx).GetUser(ctx, id)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrUnauthorized
		case err != nil:
			return err
		case !row.IsActive || !row.EmailVerifiedAt.Valid:
			return ErrUnauthorized
		}
		user = publicUser(row)
		return nil
	})
	return user, err
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, action string, userID uuid.UUID, at time.Time) error {
	if s.audit == nil {
		return nil
	}
	return s.audit.Record(ctx, tx, AuditEvent{Action: action, UserID: userID, At: at})
}
