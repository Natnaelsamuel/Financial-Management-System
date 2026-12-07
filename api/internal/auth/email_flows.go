package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth/authsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
)

const (
	verifyPurpose = "verify_email"
	resetPurpose  = "reset_password"
	verifyTTL     = 24 * time.Hour
	resetTTL      = time.Hour
)

func (s *Service) Signup(ctx context.Context, address, password, name string) (User, error) {
	if !s.selfSignup {
		return User{}, ErrSignupDisabled
	}
	if !validPassword(password) {
		return User{}, ErrInvalidPassword
	}
	hash := hashPassword(password)
	var user User
	err := s.db.WithTx(ctx, db.TxOptions{}, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		row, err := q.CreateUser(ctx, authsql.CreateUserParams{Email: address, PasswordHash: hash, Name: name})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrEmailInUse
		case err != nil:
			return err
		}
		token := newToken()
		if _, err := q.CreateEmailToken(ctx, authsql.CreateEmailTokenParams{
			UserID: row.ID, Purpose: verifyPurpose, TokenHash: tokenHash(token), ExpiresAt: timestamp(s.now().Add(verifyTTL)),
		}); err != nil {
			return err
		}
		if err := recordUser(ctx, tx, "signup", row, nil, userSnapshot(row)); err != nil {
			return err
		}
		// A delivery failure rolls back signup so the same address can retry.
		if err := s.mail.Send(ctx, email.Message{
			To: address, Subject: "Verify your email",
			Body: "Verify your email within 24 hours.\r\n\r\n" + s.webPublicURL + "/verify-email#token=" + token + "\r\n\r\nVerification code:\r\n" + token,
		}); err != nil {
			return ErrMailUnavailable
		}
		user = publicUser(row)
		return nil
	})
	return user, err
}

func (s *Service) PreparePasswordReset(ctx context.Context, address string) (*email.Message, error) {
	var message *email.Message
	err := s.db.WithTx(ctx, db.TxOptions{}, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		user, err := q.LockUserByEmail(ctx, address)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil
		case err != nil:
			return err
		case !user.IsActive:
			return nil
		}
		token := newToken()
		expires := timestamp(s.now().Add(resetTTL))
		id, err := q.CreateEmailToken(ctx, authsql.CreateEmailTokenParams{
			UserID: user.ID, Purpose: resetPurpose, TokenHash: tokenHash(token), ExpiresAt: expires,
		})
		if err != nil {
			return err
		}
		if err := audit.Record(userActor(ctx, user), tx, audit.Entry{
			Action: "password_reset_requested", EntityType: "email_token", EntityID: id,
			After: audit.Snapshot{"purpose": resetPurpose, "expires_at": expires.Time},
		}); err != nil {
			return err
		}
		message = &email.Message{
			To: user.Email, Subject: "Reset your password",
			Body: "Reset your password within one hour.\r\n\r\n" + s.webPublicURL + "/reset-password#token=" + token + "\r\n\r\nReset code:\r\n" + token,
		}
		return nil
	})
	return message, err
}

func (s *Service) VerifyEmail(ctx context.Context, raw string) error {
	return s.consumeEmailToken(ctx, raw, verifyPurpose, func(tx pgx.Tx, q *authsql.Queries, user authsql.AuthUser, now time.Time) error {
		before := userSnapshot(user)
		if err := q.VerifyUserEmail(ctx, authsql.VerifyUserEmailParams{ID: user.ID, EmailVerifiedAt: timestamp(now)}); err != nil {
			return err
		}
		user.EmailVerifiedAt, user.UpdatedAt = timestamp(now), timestamp(now)
		return recordUser(ctx, tx, "email_verified", user, before, userSnapshot(user))
	})
}

func (s *Service) ResetPassword(ctx context.Context, raw, password string) error {
	if !validPassword(password) {
		return ErrInvalidPassword
	}
	return s.consumeEmailToken(ctx, raw, resetPurpose, func(tx pgx.Tx, q *authsql.Queries, user authsql.AuthUser, now time.Time) error {
		before := userSnapshot(user)
		if err := q.SetPassword(ctx, authsql.SetPasswordParams{
			ID: user.ID, PasswordHash: hashPassword(password), UpdatedAt: timestamp(now),
		}); err != nil {
			return err
		}
		if err := q.RevokeUserSessions(ctx, authsql.RevokeUserSessionsParams{UserID: user.ID, RevokedAt: timestamp(now)}); err != nil {
			return err
		}
		if err := q.InvalidateEmailTokens(ctx, authsql.InvalidateEmailTokensParams{
			UserID: user.ID, Purpose: resetPurpose, UsedAt: timestamp(now),
		}); err != nil {
			return err
		}
		user.FailedLoginCount, user.LockedUntil, user.UpdatedAt = 0, pgtype.Timestamptz{}, timestamp(now)
		after := userSnapshot(user)
		before["password_changed"], after["password_changed"] = false, true
		return recordUser(ctx, tx, "password_reset", user, before, after)
	})
}

func (s *Service) consumeEmailToken(ctx context.Context, raw, purpose string, apply func(pgx.Tx, *authsql.Queries, authsql.AuthUser, time.Time) error) error {
	hash := tokenHash(raw)
	return s.db.WithTx(ctx, db.TxOptions{}, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		id, err := q.FindEmailTokenUser(ctx, authsql.FindEmailTokenUserParams{
			TokenHash: hash, Purpose: purpose, CheckedAt: timestamp(s.now()),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		user, err := q.LockUser(ctx, id)
		if err != nil {
			return err
		}
		if !user.IsActive {
			return ErrInvalidToken
		}
		now := s.now().UTC()
		n, err := q.ConsumeEmailToken(ctx, authsql.ConsumeEmailTokenParams{
			TokenHash: hash, Purpose: purpose, UsedAt: timestamp(now),
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrInvalidToken
		}
		return apply(tx, q, user, now)
	})
}
