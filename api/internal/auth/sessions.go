package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth/authsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const (
	maxFailedLogins = 5
	lockDuration    = 15 * time.Minute
)

type Client struct {
	IP        string
	UserAgent string
}

type Session struct {
	User           User
	Identity       Identity
	AccessToken    string
	RefreshToken   string
	AccessExpires  time.Time
	RefreshExpires time.Time
}

func (s *Service) Login(ctx context.Context, email, password string, client Client) (Session, error) {
	var session Session
	var rejected error
	err := s.db.WithTx(ctx, db.TxOptions{}, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		user, err := q.LockUserByEmail(ctx, email)
		now := s.now().UTC()
		if errors.Is(err, pgx.ErrNoRows) {
			passwordMatches(s.dummyPasswordHash, password)
			rejected = ErrUnauthorized
			return audit.Record(audit.WithActor(ctx, audit.Actor{Email: email}), tx, audit.Entry{
				Action: "login_failure", EntityType: "user",
			})
		}
		if err != nil {
			return err
		}
		before := userSnapshot(user)
		switch {
		case !user.IsActive:
			passwordMatches(s.dummyPasswordHash, password)
			rejected = ErrUnauthorized
		case user.LockedUntil.Valid && now.Before(user.LockedUntil.Time):
			rejected = ErrLocked
		case !passwordMatches(user.PasswordHash, password):
			rejected = ErrUnauthorized
			failures := user.FailedLoginCount + 1
			if user.LockedUntil.Valid {
				failures = 1
			}
			var lockedUntil pgtype.Timestamptz
			if failures >= maxFailedLogins {
				lockedUntil = timestamp(now.Add(lockDuration))
			}
			if err := q.SetLoginState(ctx, authsql.SetLoginStateParams{
				ID: user.ID, FailedLoginCount: failures, LockedUntil: lockedUntil, UpdatedAt: timestamp(now),
			}); err != nil {
				return err
			}
			user.FailedLoginCount, user.LockedUntil, user.UpdatedAt = failures, lockedUntil, timestamp(now)
		case !user.EmailVerifiedAt.Valid:
			rejected = ErrUnverified
		}
		if rejected != nil {
			// Commit failure counters and audit records before returning the rejection.
			return recordUser(ctx, tx, "login_failure", user, before, userSnapshot(user))
		}
		if user.FailedLoginCount != 0 || user.LockedUntil.Valid {
			if err := q.SetLoginState(ctx, authsql.SetLoginStateParams{ID: user.ID, UpdatedAt: timestamp(now)}); err != nil {
				return err
			}
			user.UpdatedAt = timestamp(now)
			user.FailedLoginCount, user.LockedUntil = 0, pgtype.Timestamptz{}
		}
		session, _, err = s.issueSession(ctx, q, user, Identity{UserID: user.ID}, uuid.New(), client, now)
		if err != nil {
			return err
		}
		return recordUser(ctx, tx, "login_success", user, before, userSnapshot(user))
	})
	if err != nil {
		return Session{}, err
	}
	return session, rejected
}

func (s *Service) Refresh(ctx context.Context, raw string, client Client) (Session, error) {
	return s.rotate(ctx, raw, client, Identity{})
}

func (s *Service) rotate(ctx context.Context, raw string, client Client, selection Identity) (Session, error) {
	var session Session
	rejected := false
	hash := tokenHash(raw)
	var userID uuid.UUID
	err := s.db.WithTx(ctx, db.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		userID, err = authsql.New(tx).FindRefreshUser(ctx, hash)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && selection.UserID != uuid.Nil && userID != selection.UserID) {
		return Session{}, ErrUnauthorized
	}
	if err != nil {
		return Session{}, err
	}
	err = s.db.WithTx(ctx, db.TxOptions{UserID: userID.String()}, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		user, err := q.LockUser(ctx, userID)
		if err != nil {
			return err
		}
		previous, err := q.GetRefreshToken(ctx, hash)
		if err != nil {
			return err
		}
		now := s.now().UTC()
		if previous.ReplacedBy.Valid {
			rejected = true
			// Returning nil here commits revocation before reporting the replay.
			return revokeSession(ctx, tx, q, user, previous, now, "refresh_reused")
		}
		if !user.IsActive || !user.EmailVerifiedAt.Valid || previous.RevokedAt.Valid || !now.Before(previous.ExpiresAt.Time) {
			return ErrUnauthorized
		}
		identity := Identity{UserID: userID, CompanyID: selection.CompanyID}
		if identity.CompanyID == uuid.Nil && previous.ActiveCompanyID.Valid {
			identity.CompanyID = previous.ActiveCompanyID.Bytes
		}
		if identity.CompanyID != uuid.Nil {
			if s.companies == nil {
				return ErrMembershipInactive
			}
			identity.Role, err = s.companies.ResolveCompanyRole(ctx, tx, identity.CompanyID)
			if err != nil {
				return err
			}
			if identity.Role == "" {
				return ErrMembershipInactive
			}
		}
		var replacement uuid.UUID
		session, replacement, err = s.issueSession(ctx, q, user, identity, previous.FamilyID, client, now)
		if err != nil {
			return err
		}
		if err := q.ReplaceRefreshToken(ctx, authsql.ReplaceRefreshTokenParams{
			ID: previous.ID, RevokedAt: timestamp(now), ReplacedBy: pgtype.UUID{Bytes: replacement, Valid: true},
		}); err != nil {
			return err
		}
		action := "session_refreshed"
		if selection.CompanyID != uuid.Nil {
			action = "company_switched"
		}
		actor := audit.Actor{UserID: user.ID, Email: user.Email, Role: identity.Role, IsPlatform: user.IsPlatformAdmin}
		return recordSession(audit.WithActor(ctx, actor), tx, action, user, previous.FamilyID,
			sessionSnapshot(previous.ActiveCompanyID, previous.ExpiresAt.Time, false),
			sessionSnapshot(pgtype.UUID{Bytes: identity.CompanyID, Valid: identity.CompanyID != uuid.Nil}, session.RefreshExpires, false))
	})
	if err != nil {
		return Session{}, err
	}
	if rejected {
		return Session{}, ErrUnauthorized
	}
	return session, nil
}

func (s *Service) Logout(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}
	return s.db.WithTx(ctx, db.TxOptions{}, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		user, token, err := lockRefreshUser(ctx, q, tokenHash(raw))
		if errors.Is(err, ErrUnauthorized) {
			return nil
		}
		if err != nil {
			return err
		}
		return revokeSession(ctx, tx, q, user, token, s.now().UTC(), "logout")
	})
}

func revokeSession(ctx context.Context, tx pgx.Tx, q *authsql.Queries, user authsql.AuthUser, token authsql.GetRefreshTokenRow, now time.Time, action string) error {
	revoked, err := q.RevokeFamily(ctx, authsql.RevokeFamilyParams{FamilyID: token.FamilyID, RevokedAt: timestamp(now)})
	if err != nil {
		return err
	}
	return recordSession(ctx, tx, action, user, token.FamilyID,
		sessionSnapshot(token.ActiveCompanyID, token.ExpiresAt.Time, revoked == 0),
		sessionSnapshot(token.ActiveCompanyID, token.ExpiresAt.Time, true))
}

// All changes to a user's refresh tokens acquire the user row lock first.
func lockRefreshUser(ctx context.Context, q *authsql.Queries, hash []byte) (authsql.AuthUser, authsql.GetRefreshTokenRow, error) {
	id, err := q.FindRefreshUser(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return authsql.AuthUser{}, authsql.GetRefreshTokenRow{}, ErrUnauthorized
	}
	if err != nil {
		return authsql.AuthUser{}, authsql.GetRefreshTokenRow{}, err
	}
	user, err := q.LockUser(ctx, id)
	if err != nil {
		return authsql.AuthUser{}, authsql.GetRefreshTokenRow{}, err
	}
	token, err := q.GetRefreshToken(ctx, hash)
	return user, token, err
}

func (s *Service) issueSession(ctx context.Context, q *authsql.Queries, user authsql.AuthUser, identity Identity, family uuid.UUID, client Client, now time.Time) (Session, uuid.UUID, error) {
	access, err := s.signAccessToken(identity, now)
	if err != nil {
		return Session{}, uuid.Nil, err
	}
	refresh := newToken()
	expires := timestamp(now.Add(refreshTTL))
	id, err := q.CreateRefreshToken(ctx, authsql.CreateRefreshTokenParams{
		UserID: user.ID, FamilyID: family, TokenHash: tokenHash(refresh), ExpiresAt: expires,
		UserAgent: client.UserAgent, IpAddress: client.IP, CreatedAt: timestamp(now),
		ActiveCompanyID: pgtype.UUID{Bytes: identity.CompanyID, Valid: identity.CompanyID != uuid.Nil},
	})
	if err != nil {
		return Session{}, uuid.Nil, err
	}
	return Session{
		User: publicUser(user), Identity: identity, AccessToken: access, RefreshToken: refresh,
		AccessExpires: now.Add(accessTTL), RefreshExpires: expires.Time,
	}, id, nil
}
