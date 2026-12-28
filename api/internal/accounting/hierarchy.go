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
		return fieldProblem("validation_failed", "Parent account must exist in the selected company", "parent_id")
	}
	if err != nil {
		return err
	}
	if err := validateParentType(parent, account); err != nil {
		return err
	}
	ancestors, err := q.AccountAncestors(ctx, accountingsql.AccountAncestorsParams{
		CompanyID: account.CompanyID, ID: parent.ID, MovingID: account.ID,
	})
	if err != nil {
		return err
	}
	if ancestors.Cycle {
		return fieldProblem("conflict", "Parent would create an account cycle", "parent_id")
	}
	if ancestors.Depth+height > maxDepth {
		return fieldProblem("conflict", "Accounts may be nested up to five levels", "parent_id")
	}
	return nil
}

func validateParentType(parent, account Account) error {
	if parent.IsPostable || parent.Type != account.Type {
		return fieldProblem("conflict", "Parent must be a header account of the same type", "parent_id")
	}
	return nil
}

func validateUpdate(ctx context.Context, tx pgx.Tx, q *accountingsql.Queries, linkedAccount LinkedAccountChecker, before, after Account) error {
	typeChanged := before.Type != after.Type
	if before.IsSystem && typeChanged {
		return fieldProblem("conflict", "System accounts cannot be retyped", "type")
	}
	if typeChanged || before.Code != after.Code || (before.IsPostable && !after.IsPostable) {
		if typeChanged || (before.IsPostable && !after.IsPostable) {
			mapped, err := q.AccountHasMappings(ctx, accountingsql.AccountHasMappingsParams{CompanyID: before.CompanyID, AccountID: before.ID})
			if err != nil {
				return err
			}
			if mapped {
				return problem("conflict", "Mapped accounts cannot change type or become headers")
			}
			if linkedAccount != nil {
				linked, err := linkedAccount(ctx, tx, before.CompanyID, before.ID)
				if err != nil {
					return err
				}
				if linked {
					return problem("conflict", "Bank-linked accounts cannot change type or become headers")
				}
			}
		}
		posted, err := q.AccountHasPostings(ctx, accountingsql.AccountHasPostingsParams{CompanyID: before.CompanyID, AccountID: before.ID})
		if err != nil {
			return err
		}
		if posted {
			return problem("conflict", "Accounts with postings cannot change code or type or become headers")
		}
	}
	if typeChanged || (!before.IsPostable && after.IsPostable) {
		children, err := q.HasChildren(ctx, accountingsql.HasChildrenParams{CompanyID: before.CompanyID, ParentID: before.ID})
		if err != nil {
			return err
		}
		if children {
			field := "is_postable"
			if typeChanged {
				field = "type"
			}
			return fieldProblem("conflict", "Accounts with children must remain headers of the same type", field)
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
