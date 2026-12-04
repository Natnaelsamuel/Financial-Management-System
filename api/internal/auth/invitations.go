package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth/authsql"
)

type DirectoryUser struct {
	ID    uuid.UUID
	Email string
	Name  string
}

func (s *Service) FindUsers(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID]DirectoryUser, error) {
	rows, err := authsql.New(tx).FindUsers(ctx, ids)
	if err != nil {
		return nil, err
	}
	users := make(map[uuid.UUID]DirectoryUser, len(rows))
	for _, row := range rows {
		users[row.ID] = DirectoryUser(row)
	}
	return users, nil
}

// CreateInvitedUser uses the verified email of an invitation inside its acceptance transaction.
func (s *Service) CreateInvitedUser(ctx context.Context, tx pgx.Tx, address, name, password string) (User, error) {
	q := authsql.New(tx)
	exists, err := q.ExistsByEmail(ctx, address)
	if err != nil {
		return User{}, err
	}
	if exists {
		return User{}, ErrEmailInUse
	}
	name = strings.TrimSpace(name)
	if name == "" || !validPassword(password) {
		return User{}, ErrInvalidPassword
	}
	row, err := q.CreateUser(ctx, authsql.CreateUserParams{Email: address, Name: name, PasswordHash: hashPassword(password)})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrEmailInUse
	}
	if err != nil {
		return User{}, err
	}
	now := timestamp(s.now())
	if err := q.VerifyUserEmail(ctx, authsql.VerifyUserEmailParams{ID: row.ID, EmailVerifiedAt: now}); err != nil {
		return User{}, err
	}
	row.EmailVerifiedAt, row.UpdatedAt = now, now
	return publicUser(row), nil
}
