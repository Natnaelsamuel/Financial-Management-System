package auth

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth/authsql"
)

type ProvisionError string

func (e ProvisionError) Error() string { return string(e) }

const (
	ErrProvisionEmail    ProvisionError = "provide a valid email address"
	ErrProvisionNewUser  ProvisionError = "a new account requires a name and a password of 10 to 128 characters"
	ErrProvisionInactive ProvisionError = "an existing account must be active and email-verified before promotion"
	ErrProvisionRole     ProvisionError = "platform admin provisioning requires a fin_owner connection"
)

type ProvisionResult struct {
	User   User
	Action string
}

// ProvisionPlatformAdmin is for the operator CLI and runs using a fin_owner connection.
func ProvisionPlatformAdmin(ctx context.Context, owner *pgx.Conn, address, name, password string) (ProvisionResult, error) {
	var result ProvisionResult
	address = strings.TrimSpace(address)
	if validator.New().Var(address, "required,max=254,email,ascii") != nil {
		return result, ErrProvisionEmail
	}
	err := pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		var allowed bool
		if err := tx.QueryRow(ctx, `SELECT session_user = 'fin_owner' AND current_user = 'fin_owner'`).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return ErrProvisionRole
		}
		q := authsql.New(tx)
		before, err := q.LockUserByEmail(ctx, address)
		if errors.Is(err, pgx.ErrNoRows) {
			name = strings.TrimSpace(name)
			if name == "" || utf8.RuneCountInString(name) > 120 || strings.ContainsRune(name, 0) || !utf8.ValidString(password) || !validPassword(password) {
				return ErrProvisionNewUser
			}
			user, createErr := q.CreatePlatformUser(ctx, authsql.CreatePlatformUserParams{
				Email: address, Name: name, PasswordHash: hashPassword(password),
			})
			if !errors.Is(createErr, pgx.ErrNoRows) {
				if createErr != nil {
					return createErr
				}
				result = ProvisionResult{User: publicUser(user), Action: "created"}
				return recordProvision(ctx, tx, "platform_admin_created", user, nil)
			}
			// Another process inserted this email after the first lookup.
			before, err = q.LockUserByEmail(ctx, address)
		}
		if err != nil {
			return err
		}
		if !before.IsActive || !before.EmailVerifiedAt.Valid {
			return ErrProvisionInactive
		}
		if before.IsPlatformAdmin {
			result = ProvisionResult{User: publicUser(before), Action: "already a platform admin"}
			return nil
		}
		user, err := q.PromotePlatformUser(ctx, before.ID)
		if err != nil {
			return err
		}
		result = ProvisionResult{User: publicUser(user), Action: "promoted"}
		return recordProvision(ctx, tx, "platform_admin_promoted", user, userSnapshot(before))
	})
	return result, err
}

func recordProvision(ctx context.Context, tx pgx.Tx, action string, user authsql.AuthUser, before audit.Snapshot) error {
	ctx = audit.WithActor(ctx, audit.Actor{Role: "platform_cli", IsPlatform: true})
	return audit.Record(ctx, tx, audit.Entry{
		Action: action, EntityType: "user", EntityID: user.ID, Before: before, After: userSnapshot(user),
	})
}
