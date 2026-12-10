package company

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company/companysql"
)

// WithAdminTx locks the selected company and checks the user's current access before a write.
func (s *Service) WithAdminTx(ctx context.Context, identity auth.Identity, fn func(pgx.Tx) error) error {
	return s.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, _ string) error { return fn(tx) }, Admin)
}

// WithMemberWriteTx locks the company, rechecks current access, and passes the live role to fn.
func (s *Service) WithMemberWriteTx(ctx context.Context, identity auth.Identity, fn func(pgx.Tx, string) error, roles ...string) error {
	return s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		role, err := LockMemberForWrite(ctx, tx, identity, roles...)
		if err != nil {
			return err
		}
		return fn(tx, role)
	})
}

// LockMemberForWrite locks the selected company and checks the member's current role in an existing transaction.
func LockMemberForWrite(ctx context.Context, tx pgx.Tx, identity auth.Identity, roles ...string) (string, error) {
	return lockMember(ctx, companysql.New(tx), identity, roles...)
}

const (
	ErrNotFound  Error = "not_found"
	ErrLastAdmin Error = "last_active_admin"
)

type Accounts interface {
	FindUsers(context.Context, pgx.Tx, []uuid.UUID) (map[uuid.UUID]auth.DirectoryUser, error)
	CreateInvitedUser(context.Context, pgx.Tx, string, string, string) (auth.User, error)
}

type CompanyUser struct {
	ID        uuid.UUID `json:"id"`
	CompanyID uuid.UUID `json:"company_id"`
	UserID    uuid.UUID `json:"user_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type UsersPage struct {
	Items    []CompanyUser `json:"items"`
	Page     int32         `json:"page"`
	PageSize int32         `json:"page_size"`
}

type MemberChanges struct {
	Role   *string `json:"role" validate:"omitempty,oneof=admin finance"`
	Status *string `json:"status" validate:"omitempty,oneof=disabled"`
}

func userFrom(member companysql.CompanyMembership, profile auth.DirectoryUser) CompanyUser {
	return CompanyUser{
		ID: member.ID, CompanyID: member.CompanyID, UserID: member.UserID, Email: profile.Email, Name: profile.Name,
		Role: member.Role, Status: member.Status, CreatedAt: member.CreatedAt.Time.UTC(),
	}
}

func memberSnapshot(row companysql.CompanyMembership) audit.Snapshot {
	return audit.Snapshot{
		"id": row.ID, "company_id": row.CompanyID, "user_id": row.UserID, "role": row.Role,
		"status": row.Status, "created_at": row.CreatedAt.Time.UTC(),
	}
}

func (s *Service) Users(ctx context.Context, identity auth.Identity, accounts Accounts, page, size int32) (UsersPage, error) {
	result := UsersPage{Items: []CompanyUser{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := companysql.New(tx)
		if err := requireAdmin(ctx, q, identity); err != nil {
			return err
		}
		rows, err := q.ListCompanyUsers(ctx, companysql.ListCompanyUsersParams{
			CompanyID: identity.CompanyID, Limit: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.UserID)
		}
		profiles, err := accounts.FindUsers(ctx, tx, ids)
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, userFrom(row, profiles[row.UserID]))
		}
		return nil
	})
	return result, err
}

func (s *Service) UpdateUser(ctx context.Context, identity auth.Identity, accounts Accounts, id uuid.UUID, changes MemberChanges) (CompanyUser, error) {
	if changes == (MemberChanges{}) {
		return CompanyUser{}, ErrValidation
	}
	var result CompanyUser
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := companysql.New(tx)
		if err := lockAdmin(ctx, q, identity); err != nil {
			return err
		}
		member, err := q.GetCompanyUser(ctx, companysql.GetCompanyUserParams{CompanyID: identity.CompanyID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		role, status := valueOr(changes.Role, member.Role), valueOr(changes.Status, member.Status)
		if member.Role == Admin && member.Status == "active" && (role != Admin || status != "active") {
			count, err := q.CountActiveAdmins(ctx, identity.CompanyID)
			if err != nil {
				return err
			}
			if count <= 1 {
				return ErrLastAdmin
			}
		}
		updated, err := q.UpdateCompanyUser(ctx, companysql.UpdateCompanyUserParams{
			CompanyID: identity.CompanyID, ID: id, Role: role, Status: status,
		})
		if err != nil {
			return err
		}
		profiles, err := accounts.FindUsers(ctx, tx, []uuid.UUID{updated.UserID})
		if err != nil {
			return err
		}
		result = userFrom(updated, profiles[updated.UserID])
		return audit.Record(adminActor(ctx, identity.UserID), tx, audit.Entry{
			CompanyID: identity.CompanyID, Action: "membership_updated", EntityType: "membership", EntityID: member.ID,
			Before: memberSnapshot(member), After: memberSnapshot(updated),
		})
	})
	return result, err
}

func requireAdmin(ctx context.Context, q *companysql.Queries, identity auth.Identity) error {
	_, err := requireMemberRole(ctx, q, identity, Admin)
	return err
}

func requireMemberRole(ctx context.Context, q *companysql.Queries, identity auth.Identity, roles ...string) (string, error) {
	member, err := q.CompanyForMember(ctx, companysql.CompanyForMemberParams{ID: identity.CompanyID, UserID: identity.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrMembership
	}
	if err != nil {
		return "", err
	}
	if err := usableCompany(member.CompanyCompany.Status); err != nil {
		return "", err
	}
	if !slices.Contains(roles, member.Role) {
		return "", ErrForbidden
	}
	return member.Role, nil
}

func lockAdmin(ctx context.Context, q *companysql.Queries, identity auth.Identity) error {
	_, err := lockMember(ctx, q, identity, Admin)
	return err
}

// Recheck membership after waiting for the company lock.
func lockMember(ctx context.Context, q *companysql.Queries, identity auth.Identity, roles ...string) (string, error) {
	_, err := q.LockCompanyForMember(ctx, companysql.LockCompanyForMemberParams{ID: identity.CompanyID, UserID: identity.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrMembership
	}
	if err != nil {
		return "", err
	}
	return requireMemberRole(ctx, q, identity, roles...)
}

func adminActor(ctx context.Context, userID uuid.UUID) context.Context {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, Admin
	return audit.WithActor(ctx, actor)
}
