package accounting

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

type templateOverview struct {
	ID           uuid.UUID `json:"id"`
	Key          string    `json:"key"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	IsDraft      bool      `json:"is_draft"`
	AccountCount int32     `json:"account_count"`
}

func (s *Service) listTemplates(ctx context.Context) ([]templateOverview, error) {
	var rows []accountingsql.ListAccountTemplatesRow
	err := s.db.WithTx(ctx, db.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		rows, err = accountingsql.New(tx).ListAccountTemplates(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	result := make([]templateOverview, 0, len(rows))
	for _, row := range rows {
		result = append(result, templateOverview{
			ID: row.ID, Key: row.Key, Name: row.Name, Description: row.Description,
			IsDraft: row.IsDraft, AccountCount: row.AccountCount,
		})
	}
	return result, nil
}

func (s *Service) applyTemplate(ctx context.Context, identity auth.Identity, key string) (importReport, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return importReport{}, fieldProblem("validation_failed", "Provide a template key", "template_key")
	}
	var report importReport
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		id, err := q.GetAccountTemplateID(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem("not_found", "Chart template not found")
		}
		if err != nil {
			return err
		}
		hasAccounts, err := q.HasAccounts(ctx, identity.CompanyID)
		if err != nil {
			return err
		}
		if hasAccounts {
			return problem("conflict", "A template can only be applied to an empty chart of accounts")
		}
		lines, err := q.ListAccountTemplateLines(ctx, id)
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return errors.New("account template has no lines")
		}
		entries := make([]chartEntry, 0, len(lines))
		for i, line := range lines {
			entry := chartEntryFrom(i+1, line.Code, line.Name, line.Type, csvValue(line.ParentCode), line.IsPostable)
			entry.account.Subtype = line.Subtype
			entry.account.IsSystem = line.IsSystem
			entries = append(entries, entry)
		}
		nodes := make(map[string]*chartEntry, len(entries))
		report = planChart(entries, nodes)
		return insertChart(ctx, tx, q, identity, entries, nodes, &report)
	})
	return report, err
}
