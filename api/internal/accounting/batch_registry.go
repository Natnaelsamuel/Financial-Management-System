package accounting

import (
	"context"
	"math/big"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

type BatchItemPreviewLine struct {
	AccountID   uuid.UUID  `json:"account_id"`
	AccountCode string     `json:"account_code"`
	AccountName string     `json:"account_name"`
	Debit       string     `json:"debit"`
	Credit      string     `json:"credit"`
	Description string     `json:"description"`
	PartnerID   *uuid.UUID `json:"partner_id,omitempty"`
}

type BatchItemSummary struct {
	ItemType         string                 `json:"item_type"`
	ItemID           uuid.UUID              `json:"item_id"`
	DocumentNumber   *string                `json:"document_number"`
	Date             string                 `json:"date"`
	Reference        string                 `json:"reference"`
	Status           string                 `json:"status"`
	CreatedAt        time.Time              `json:"created_at"`
	DebitTotal       string                 `json:"debit_total"`
	CreditTotal      string                 `json:"credit_total"`
	JournalEntryID   *uuid.UUID             `json:"journal_entry_id,omitempty"`
	PreviewLines     []BatchItemPreviewLine `json:"preview_lines"`
	ValidationIssues []Error                `json:"validation_issues"`
}

type BatchItemPostResult struct {
	DocumentNumber *string
	JournalEntry   JournalEntryDetail
}

type BatchItemProvider interface {
	ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]BatchItemSummary, error)
	AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) error
	DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) error
	ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]Error, error)
	PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role string, batchID, itemID uuid.UUID) (BatchItemPostResult, error)
}

// RegisterBatchItemType registers a document or entry provider for journal batches.
func (s *Service) RegisterBatchItemType(itemType string, provider BatchItemProvider) {
	if s.batchProviders == nil {
		s.batchProviders = map[string]BatchItemProvider{}
	}
	if itemType != "" && provider != nil {
		s.batchProviders[itemType] = provider
	}
}

func (s *Service) AddJournalBatchItem(ctx context.Context, identity auth.Identity, batchID uuid.UUID, itemType string, itemID uuid.UUID) error {
	provider, ok := s.batchProviders[itemType]
	if !ok {
		return fieldProblem("validation_failed", "Provide a supported item_type", "item_type")
	}
	if itemID == uuid.Nil {
		return fieldProblem("validation_failed", "Provide a valid item_id", "item_id")
	}
	return s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		q := accountingsql.New(tx)
		batchRow, err := lockOpenJournalBatch(ctx, q, identity.CompanyID, batchID)
		if err != nil {
			return err
		}
		return provider.AttachBatchItem(ctx, tx, identity.CompanyID, identity.UserID, batchRoleForTx(batchRow.CreatedBy, identity.UserID, ctx), batchID, itemID)
	})
}

func (s *Service) RemoveJournalBatchItem(ctx context.Context, identity auth.Identity, batchID uuid.UUID, itemType string, itemID uuid.UUID) error {
	provider, ok := s.batchProviders[itemType]
	if !ok {
		return fieldProblem("validation_failed", "Provide a supported item_type", "item_type")
	}
	if itemID == uuid.Nil {
		return fieldProblem("validation_failed", "Provide a valid item_id", "item_id")
	}
	return s.withJournalWriteTx(ctx, identity, func(ctx context.Context, tx pgx.Tx) error {
		q := accountingsql.New(tx)
		batchRow, err := lockOpenJournalBatch(ctx, q, identity.CompanyID, batchID)
		if err != nil {
			return err
		}
		return provider.DetachBatchItem(ctx, tx, identity.CompanyID, identity.UserID, batchRoleForTx(batchRow.CreatedBy, identity.UserID, ctx), batchID, itemID)
	})
}

func batchRoleForTx(_ uuid.UUID, _ uuid.UUID, ctx context.Context) string {
	// The write role is resolved and attached to audit context by withJournalWriteTx.
	_ = ctx
	return ""
}

type journalEntryBatchProvider struct{}

func (p *journalEntryBatchProvider) ListBatchItems(ctx context.Context, tx pgx.Tx, companyID, batchID uuid.UUID, forUpdate bool) ([]BatchItemSummary, error) {
	q := accountingsql.New(tx)
	var ids []uuid.UUID
	var err error
	if forUpdate {
		ids, err = q.LockJournalBatchEntries(ctx, accountingsql.LockJournalBatchEntriesParams{CompanyID: companyID, BatchID: &batchID})
	} else {
		ids, err = q.GetJournalBatchEntryIDs(ctx, accountingsql.GetJournalBatchEntryIDsParams{CompanyID: companyID, BatchID: &batchID})
	}
	if err != nil {
		return nil, err
	}
	items := make([]BatchItemSummary, 0, len(ids))
	for _, id := range ids {
		entry, err := getJournalEntry(ctx, q, companyID, id)
		if err != nil {
			return nil, err
		}
		if isDocumentSourceType(entry.SourceType) {
			continue
		}
		preview := make([]BatchItemPreviewLine, 0, len(entry.Lines))
		acctCache := make(map[uuid.UUID]Account, len(entry.Lines))
		for _, l := range entry.Lines {
			acct, ok := acctCache[l.AccountID]
			if !ok {
				if a, err := getAccount(ctx, q, companyID, l.AccountID); err == nil {
					acct = a
					acctCache[l.AccountID] = a
				}
			}
			preview = append(preview, BatchItemPreviewLine{
				AccountID:   l.AccountID,
				AccountCode: acct.Code,
				AccountName: acct.Name,
				Debit:       l.Debit,
				Credit:      l.Credit,
				Description: l.Memo,
				PartnerID:   l.PartnerID,
			})
		}
		jeID := entry.ID
		items = append(items, BatchItemSummary{
			ItemType:       "journal_entry",
			ItemID:         entry.ID,
			DocumentNumber: entry.EntryNumber,
			Date:           entry.EntryDate,
			Reference:      entry.Description,
			Status:         entry.Status,
			CreatedAt:      entry.CreatedAt,
			DebitTotal:     entry.TotalDebit,
			CreditTotal:    entry.TotalCredit,
			JournalEntryID: &jeID,
			PreviewLines:   preview,
		})
	}
	return items, nil
}

func (p *journalEntryBatchProvider) AttachBatchItem(ctx context.Context, tx pgx.Tx, companyID, _ uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	q := accountingsql.New(tx)
	entry, err := getJournalEntry(ctx, q, companyID, itemID)
	if err != nil {
		return err
	}
	if entry.Status != "draft" {
		return errJournalNotDraft
	}
	if entry.BatchID != nil && *entry.BatchID == batchID {
		return nil
	}
	if entry.BatchID != nil {
		return problem("conflict", "Journal entry already belongs to another batch")
	}
	return (Poster{}).setJournalEntryBatch(ctx, tx, entry, &batchID)
}

func (p *journalEntryBatchProvider) DetachBatchItem(ctx context.Context, tx pgx.Tx, companyID, _ uuid.UUID, _ string, batchID, itemID uuid.UUID) error {
	q := accountingsql.New(tx)
	entry, err := getJournalEntry(ctx, q, companyID, itemID)
	if err != nil {
		return err
	}
	if entry.BatchID == nil || *entry.BatchID != batchID {
		return problem("not_found", "Journal entry is not in this batch")
	}
	if entry.Status != "draft" {
		return errJournalNotDraft
	}
	return (Poster{}).setJournalEntryBatch(ctx, tx, entry, nil)
}

func (p *journalEntryBatchProvider) ValidateBatchItem(ctx context.Context, tx pgx.Tx, companyID, itemID uuid.UUID, lock bool) ([]Error, error) {
	q := accountingsql.New(tx)
	entry, err := getJournalEntry(ctx, q, companyID, itemID)
	if err != nil {
		return nil, err
	}
	_, issues, err := validatePosting(ctx, tx, q, entry, lock)
	return issues, err
}

func (p *journalEntryBatchProvider) PostBatchItem(ctx context.Context, tx pgx.Tx, companyID, _ uuid.UUID, _ string, _ uuid.UUID, itemID uuid.UUID) (BatchItemPostResult, error) {
	q := accountingsql.New(tx)
	entry, err := getJournalEntry(ctx, q, companyID, itemID)
	if err != nil {
		return BatchItemPostResult{}, err
	}
	periodID, issues, err := validatePosting(ctx, tx, q, entry, true)
	if err != nil {
		return BatchItemPostResult{}, err
	}
	if len(issues) > 0 {
		return BatchItemPostResult{}, issues[0]
	}
	posted, err := (Poster{}).postValidated(ctx, tx, entry, periodID)
	if err != nil {
		return BatchItemPostResult{}, err
	}
	return BatchItemPostResult{DocumentNumber: posted.EntryNumber, JournalEntry: posted}, nil
}

func sortBatchItems(items []BatchItemSummary) {
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.Before(items[j].CreatedAt)
		}
		if items[i].ItemType != items[j].ItemType {
			return items[i].ItemType < items[j].ItemType
		}
		return items[i].ItemID.String() < items[j].ItemID.String()
	})
}

func sumBatchRat(values []string) (string, error) {
	total := new(big.Rat)
	for _, v := range values {
		r, ok := new(big.Rat).SetString(v)
		if !ok {
			return "", problem("internal_error", "Invalid decimal amount")
		}
		total.Add(total, r)
	}
	return total.FloatString(2), nil
}

func diffBatchRat(actual, expected string) (string, error) {
	a, okA := new(big.Rat).SetString(actual)
	e, okE := new(big.Rat).SetString(expected)
	if !okA || !okE {
		return "", problem("internal_error", "Invalid decimal amount")
	}
	return new(big.Rat).Sub(a, e).FloatString(2), nil
}
