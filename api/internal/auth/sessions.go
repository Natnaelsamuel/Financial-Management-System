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
			return s.record(ctx, tx, "login_failure", uuid.Nil, now)
		}
		if err != nil {
			return err
		}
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
		case !user.EmailVerifiedAt.Valid:
			rejected = ErrUnverified
		}
		if rejected != nil {
			// Commit failure counters and audit records before returning the rejection.
			return s.record(ctx, tx, "login_failure", user.ID, now)
		}
		if user.FailedLoginCount != 0 || user.LockedUntil.Valid {
			if err := q.SetLoginState(ctx, authsql.SetLoginStateParams{ID: user.ID, UpdatedAt: timestamp(now)}); err != nil {
				return err
			}
			user.UpdatedAt = timestamp(now)
		}
		session, _, err = s.issueSession(ctx, q, user, Identity{UserID: user.ID}, uuid.New(), client, now)
		if err != nil {
			return err
		}
		return s.record(ctx, tx, "login_success", user.ID, now)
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
			return q.RevokeFamily(ctx, authsql.RevokeFamilyParams{FamilyID: previous.FamilyID, RevokedAt: timestamp(now)})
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
		return q.ReplaceRefreshToken(ctx, authsql.ReplaceRefreshTokenParams{
			ID: previous.ID, RevokedAt: timestamp(now), ReplacedBy: pgtype.UUID{Bytes: replacement, Valid: true},
		})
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
		now := s.now().UTC()
		if err := q.RevokeFamily(ctx, authsql.RevokeFamilyParams{FamilyID: token.FamilyID, RevokedAt: timestamp(now)}); err != nil {
			return err
		}
		return s.record(ctx, tx, "logout", user.ID, now)
	})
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
	expires := now.Add(refreshTTL)
	id, err := q.CreateRefreshToken(ctx, authsql.CreateRefreshTokenParams{
		UserID: user.ID, FamilyID: family, TokenHash: tokenHash(refresh), ExpiresAt: timestamp(expires),
		UserAgent: client.UserAgent, IpAddress: client.IP, CreatedAt: timestamp(now),
		ActiveCompanyID: pgtype.UUID{Bytes: identity.CompanyID, Valid: identity.CompanyID != uuid.Nil},
	})
	if err != nil {
		return Session{}, uuid.Nil, err
	}
	return Session{
		User: publicUser(user), Identity: identity, AccessToken: access, RefreshToken: refresh,
		AccessExpires: now.Add(accessTTL), RefreshExpires: expires,
	}, id, nil
}
