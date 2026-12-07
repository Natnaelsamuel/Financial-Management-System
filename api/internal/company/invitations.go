package company

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company/companysql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
)

const (
	ErrInviteUnavailable Error = "invitation_unavailable"
	ErrInviteEmail       Error = "invitation_email_mismatch"
	ErrInviteSignIn      Error = "invitation_sign_in_required"
	ErrDuplicateMember   Error = "conflict"
	ErrCompanyMail       Error = "email_unavailable"
)

type Invitation struct {
	ID         uuid.UUID  `json:"id"`
	CompanyID  uuid.UUID  `json:"company_id"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	InvitedBy  uuid.UUID  `json:"invited_by"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

type InvitationPage struct {
	Items    []Invitation `json:"items"`
	Page     int32        `json:"page"`
	PageSize int32        `json:"page_size"`
}

func (s *Service) Invitations(ctx context.Context, identity auth.Identity, page, size int32) (InvitationPage, error) {
	result := InvitationPage{Items: []Invitation{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := companysql.New(tx)
		if err := requireAdmin(ctx, q, identity); err != nil {
			return err
		}
		rows, err := q.ListOpenInvitations(ctx, companysql.ListOpenInvitationsParams{
			CompanyID: identity.CompanyID, PageSize: size, PageOffset: int64(page-1) * int64(size),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, invitationFrom(row))
		}
		return nil
	})
	return result, err
}

func invitationFrom(row companysql.CompanyInvitation) Invitation {
	return Invitation{
		ID: row.ID, CompanyID: row.CompanyID, Email: row.Email, Role: row.Role, InvitedBy: row.InvitedBy,
		ExpiresAt: row.ExpiresAt.Time.UTC(), AcceptedAt: inviteTime(row.AcceptedAt), RevokedAt: inviteTime(row.RevokedAt),
	}
}

func inviteTime(stamp pgtype.Timestamptz) *time.Time {
	if !stamp.Valid {
		return nil
	}
	at := stamp.Time.UTC()
	return &at
}

func invitationSnapshot(invite Invitation) audit.Snapshot {
	return audit.Snapshot{
		"id": invite.ID, "email": invite.Email, "role": invite.Role, "invited_by": invite.InvitedBy,
		"expires_at": invite.ExpiresAt, "accepted_at": invite.AcceptedAt, "revoked_at": invite.RevokedAt,
	}
}

func (s *Service) Invite(ctx context.Context, identity auth.Identity, sender email.Sender, address, role string) (Invitation, error) {
	var result Invitation
	var secret [32]byte
	_, _ = rand.Read(secret[:]) // Go's crypto/rand.Read always fills the buffer or terminates.
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	digest := sha256.Sum256([]byte(token))
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := companysql.New(tx)
		if err := lockAdmin(ctx, q, identity); err != nil {
			return err
		}
		invite, err := q.CreateInvitation(ctx, companysql.CreateInvitationParams{
			CompanyID: identity.CompanyID, Email: address, Role: role, TokenHash: digest[:], InvitedBy: identity.UserID,
		})
		if err != nil {
			return err
		}
		result = invitationFrom(invite)
		if err := audit.Record(adminActor(ctx, identity.UserID), tx, audit.Entry{
			CompanyID: identity.CompanyID, Action: "invitation_created", EntityType: "invitation", EntityID: invite.ID,
			After: invitationSnapshot(result),
		}); err != nil {
			return err
		}
		if err := sender.Send(ctx, email.Message{
			To: address, Subject: "Company invitation",
			Body: "Submit this token to POST /api/v1/invitations/{token}/accept within seven days.\r\n\r\n" + token,
		}); err != nil {
			return ErrCompanyMail
		}
		return nil
	})
	return result, err
}

func (s *Service) RevokeInvitation(ctx context.Context, identity auth.Identity, id uuid.UUID) error {
	return s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := companysql.New(tx)
		if err := lockAdmin(ctx, q, identity); err != nil {
			return err
		}
		before, err := q.GetCompanyInvitation(ctx, companysql.GetCompanyInvitationParams{CompanyID: identity.CompanyID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		after, err := q.RevokeInvitation(ctx, companysql.RevokeInvitationParams{CompanyID: identity.CompanyID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteUnavailable
		}
		if err != nil {
			return err
		}
		return audit.Record(adminActor(ctx, identity.UserID), tx, audit.Entry{
			CompanyID: identity.CompanyID, Action: "invitation_revoked", EntityType: "invitation", EntityID: id,
			Before: invitationSnapshot(invitationFrom(before)), After: invitationSnapshot(invitationFrom(after)),
		})
	})
}

type AccountDetails struct {
	Name     string `json:"name" validate:"max=120"`
	Password string `json:"password" validate:"max=128"`
}

func (s *Service) AcceptInvitation(ctx context.Context, accounts Accounts, token string, details AccountDetails) (CompanyUser, error) {
	var result CompanyUser
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		return result, ErrNotFound
	}
	digest := sha256.Sum256([]byte(token))
	actor := audit.ActorFrom(ctx)
	opts := db.TxOptions{}
	if actor.UserID != uuid.Nil {
		opts.UserID = actor.UserID.String()
	}
	err = s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		q := companysql.New(tx)
		if err := q.SetInvitationProof(ctx, digest[:]); err != nil {
			return err
		}
		row, err := q.InvitationForAcceptance(ctx, digest[:])
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		invite := row.CompanyInvitation
		if invite.AcceptedAt.Valid || invite.RevokedAt.Valid || row.Expired {
			return ErrInviteUnavailable
		}
		if err := usableCompany(row.CompanyStatus); err != nil {
			return err
		}
		if _, err := q.LockInvitationForAcceptance(ctx, digest[:]); errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteUnavailable
		} else if err != nil {
			return err
		}

		var profile auth.DirectoryUser
		var created bool
		if actor.UserID != uuid.Nil {
			if !strings.EqualFold(actor.Email, invite.Email) {
				return ErrInviteEmail
			}
			users, err := accounts.FindUsers(ctx, tx, []uuid.UUID{actor.UserID})
			if err != nil {
				return err
			}
			profile = users[actor.UserID]
		} else {
			user, err := accounts.CreateInvitedUser(ctx, tx, invite.Email, details.Name, details.Password)
			switch {
			case errors.Is(err, auth.ErrEmailInUse):
				return ErrInviteSignIn
			case errors.Is(err, auth.ErrInvalidPassword):
				return ErrValidation
			case err != nil:
				return err
			}
			profile = auth.DirectoryUser{ID: user.ID, Email: user.Email, Name: user.Name}
			actor = audit.Actor{UserID: user.ID, Email: user.Email, IsPlatform: user.IsPlatformAdmin}
			created = true
			if err := q.SetInvitationActor(ctx, user.ID); err != nil {
				return err
			}
		}
		membership, err := q.JoinInvitedCompany(ctx, companysql.JoinInvitedCompanyParams{
			CompanyID: invite.CompanyID, UserID: actor.UserID, Role: invite.Role,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrDuplicateMember
		}
		if err != nil {
			return err
		}
		accepted, err := q.MarkInvitationAccepted(ctx, digest[:])
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteUnavailable
		}
		if err != nil {
			return err
		}
		actor.Role = membership.Role
		after := invitationSnapshot(invitationFrom(accepted))
		after["membership_id"], after["user_id"], after["account_created"] = membership.ID, actor.UserID, created
		result = userFrom(membership, profile)
		return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
			CompanyID: invite.CompanyID, Action: "invitation_accepted", EntityType: "invitation", EntityID: invite.ID,
			Before: invitationSnapshot(invitationFrom(invite)), After: after,
		})
	})
	return result, err
}
