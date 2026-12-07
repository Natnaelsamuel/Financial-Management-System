package accounting

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
)

const maxDepth = 5

func validateParent(ctx context.Context, q *accountingsql.Queries, account Account, height int32) error {
	if account.ParentID == nil {
		return nil
	}
	parent, err := getAccount(ctx, q, account.CompanyID, *account.ParentID)
	if errors.Is(err, errAccountNotFound) {
		return problem("validation_failed", "Parent account must exist in the selected company")
	}
	if err != nil {
		return err
	}
	if parent.IsPostable || parent.Type != account.Type {
		return problem("conflict", "Parent must be a header account of the same type")
	}
	ancestors, err := q.AccountAncestors(ctx, accountingsql.AccountAncestorsParams{
		CompanyID: account.CompanyID, ID: parent.ID, MovingID: account.ID,
	})
	if err != nil {
		return err
	}
	if ancestors.Cycle {
		return problem("conflict", "Parent would create an account cycle")
	}
	if ancestors.Depth+height > maxDepth {
		return problem("conflict", "Accounts may be nested up to five levels")
	}
	return nil
}

func (s *Service) validateUpdate(ctx context.Context, tx pgx.Tx, q *accountingsql.Queries, before, after Account) error {
	typeChanged := before.Type != after.Type
	if before.IsSystem && typeChanged {
		return problem("conflict", "System accounts cannot be retyped")
	}
	if typeChanged || before.Code != after.Code {
		posted, err := s.postings.HasPostings(ctx, tx, before.CompanyID, before.ID)
		if err != nil {
			return err
		}
		if posted {
			return problem("conflict", "Accounts with postings cannot change code or type")
		}
	}
	if typeChanged || (!before.IsPostable && after.IsPostable) {
		children, err := q.HasChildren(ctx, accountingsql.HasChildrenParams{CompanyID: before.CompanyID, ParentID: before.ID})
		if err != nil {
			return err
		}
		if children {
			return problem("conflict", "Accounts with children must remain headers of the same type")
		}
	}
	// A supplied parent is decoded into a new pointer. Compare the IDs to avoid
	// walking an unchanged subtree.
	if after.ParentID == nil || (!typeChanged && before.ParentID != nil && *before.ParentID == *after.ParentID) {
		return nil
	}
	height, err := q.SubtreeHeight(ctx, accountingsql.SubtreeHeightParams{CompanyID: before.CompanyID, ID: before.ID})
	if err != nil {
		return err
	}
	return validateParent(ctx, q, after, height)
}
