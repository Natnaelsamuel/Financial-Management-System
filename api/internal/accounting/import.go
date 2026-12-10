package accounting

import (
	"cmp"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

const maxCSVBytes = 2 << 20

var csvColumns = []string{"code", "name", "type", "subtype", "parent_code", "is_postable"}
var requiredSubtypes = []string{"cash", "bank", "accounts_receivable", "accounts_payable", "retained_earnings"}
var errCSVTooLarge = problem("validation_failed", "CSV must be no larger than 2 MiB")

type importRow struct {
	Line     int      `json:"line"`
	Code     string   `json:"code"`
	Name     string   `json:"name"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

type importReport struct {
	Rows      []importRow `json:"rows"`
	Warnings  []string    `json:"warnings"`
	CanImport bool        `json:"can_import"`
	Imported  int         `json:"imported"`
}

type chartEntry struct {
	account    Account
	parentCode string
	depth      int
	report     importRow
}

func chartEntryFrom(line int, code, name, kind, parentCode string, postable bool) chartEntry {
	return chartEntry{
		account:    Account{Code: code, Name: name, Type: kind, IsPostable: postable, IsActive: true},
		parentCode: parentCode,
		report:     importRow{Line: line, Code: code, Name: name, Errors: []string{}, Warnings: []string{}},
	}
}

func openCSV(content string) (*csv.Reader, []string, error) {
	if len(content) > maxCSVBytes {
		return nil, nil, errCSVTooLarge
	}
	if !utf8.ValidString(content) {
		return nil, nil, problem("validation_failed", "CSV must be encoded as UTF-8")
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(content, "\ufeff")))
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		return nil, nil, problem("validation_failed", "Provide a CSV with a header row")
	}
	return reader, header, nil
}

func csvColumnPositions(header, supported []string) (map[string]int, error) {
	columns := make(map[string]int, len(header))
	for index, value := range header {
		key := strings.ToLower(strings.TrimSpace(value))
		if !slices.Contains(supported, key) {
			return nil, problem("validation_failed", "Use the supported CSV column names")
		}
		if _, found := columns[key]; found {
			return nil, problem("validation_failed", "CSV column names must be unique")
		}
		columns[key] = index
	}
	return columns, nil
}

func readCSV(content string) ([]chartEntry, error) {
	reader, header, err := openCSV(content)
	if err != nil {
		return nil, err
	}
	columns, err := csvColumnPositions(header, csvColumns)
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"code", "name", "type"} {
		if _, found := columns[key]; !found {
			return nil, problem("validation_failed", "CSV must contain code, name, and type columns")
		}
	}
	var rows []chartEntry
	for {
		values, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line := len(rows) + 2
		if len(values) > 0 {
			line, _ = reader.FieldPos(0)
		}
		if err != nil {
			var parse *csv.ParseError
			if errors.As(err, &parse) {
				line = parse.StartLine
			}
			entry := chartEntryFrom(line, "", "", "", "", false)
			entry.report.Errors = append(entry.report.Errors, "CSV row has an invalid field count or quoting")
			rows = append(rows, entry)
			continue
		}
		value := func(key string) string {
			if position, found := columns[key]; found {
				return strings.TrimSpace(values[position])
			}
			return ""
		}
		postable := strings.ToLower(value("is_postable"))
		entry := chartEntryFrom(line, value("code"), value("name"), strings.ToLower(value("type")), value("parent_code"), postable != "false")
		if postable != "" && postable != "true" && postable != "false" {
			entry.report.Errors = append(entry.report.Errors, "is_postable must be true or false")
		}
		if subtype := value("subtype"); subtype != "" {
			entry.account.Subtype = &subtype
		}
		rows = append(rows, entry)
	}
	return rows, nil
}

func (s *Service) importChart(ctx context.Context, identity auth.Identity, entries []chartEntry, confirm bool) (importReport, error) {
	var report importReport
	// Confirmations and ordinary chart writes take the same company lock. The
	// submitted CSV is checked again against the current chart before any insert.
	err := s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := accountingsql.New(tx)
		rows, err := q.ChartAccounts(ctx, identity.CompanyID)
		if err != nil {
			return err
		}
		byID := make(map[uuid.UUID]string, len(rows))
		nodes := make(map[string]*chartEntry, len(rows)+len(entries))
		for _, row := range rows {
			byID[row.ID] = row.Code
		}
		for _, row := range rows {
			entry := &chartEntry{account: Account{
				ID: row.ID, Code: row.Code, Type: row.Type, Subtype: row.Subtype,
				IsPostable: row.IsPostable, IsActive: row.IsActive,
			}}
			if row.ParentID != nil {
				entry.parentCode = byID[*row.ParentID]
			}
			nodes[row.Code] = entry
		}
		report = planChart(entries, nodes)
		if !confirm {
			return nil
		}
		return insertChart(ctx, tx, q, identity, entries, nodes, &report)
	})
	return report, err
}

func insertChart(ctx context.Context, tx pgx.Tx, q *accountingsql.Queries, identity auth.Identity, entries []chartEntry, nodes map[string]*chartEntry, report *importReport) error {
	if !report.CanImport {
		return nil
	}
	// Sort pointers so nodes still point to the original accounts as IDs are assigned.
	ordered := make([]*chartEntry, 0, len(entries))
	for i := range entries {
		ordered = append(ordered, &entries[i])
	}
	slices.SortStableFunc(ordered, func(a, b *chartEntry) int { return cmp.Compare(a.depth, b.depth) })
	for _, entry := range ordered {
		account := entry.account
		account.CompanyID = identity.CompanyID
		if parent := nodes[entry.parentCode]; parent != nil {
			account.ParentID = &parent.account.ID
		}
		created, err := insertAccount(ctx, tx, q, identity, account)
		if err != nil {
			return err
		}
		entry.account.ID = created.ID
	}
	report.Imported = len(entries)
	return nil
}

func planChart(entries []chartEntry, nodes map[string]*chartEntry) importReport {
	result := importReport{Rows: make([]importRow, 0, len(entries)), Warnings: []string{}, CanImport: true}
	for i := range entries {
		entry := &entries[i]
		if len(entry.report.Errors) != 0 {
			continue
		}
		if err := validate(entry.account); err != nil {
			entry.report.Errors = append(entry.report.Errors, err.Error())
			continue
		}
		if existing := nodes[entry.account.Code]; existing != nil {
			if existing.report.Line == 0 {
				entry.report.Errors = append(entry.report.Errors, "This code already exists in the chart")
			} else {
				message := "This code occurs more than once in the CSV"
				if len(existing.report.Errors) == 0 {
					existing.report.Errors = append(existing.report.Errors, message)
				}
				entry.report.Errors = append(entry.report.Errors, message)
			}
			continue
		}
		nodes[entry.account.Code] = entry
	}
	for i := range entries {
		entry := &entries[i]
		if len(entry.report.Errors) == 0 {
			if err := checkImportBranch(entry, nodes); err != nil {
				entry.report.Errors = append(entry.report.Errors, err.Error())
			}
		}
		result.CanImport = result.CanImport && len(entry.report.Errors) == 0
		result.Rows = append(result.Rows, entry.report)
	}
	subtypes := make(map[string]bool)
	for _, entry := range nodes {
		if entry.account.Subtype != nil && len(entry.report.Errors) == 0 {
			subtypes[*entry.account.Subtype] = true
		}
	}
	for _, subtype := range requiredSubtypes {
		if !subtypes[subtype] {
			result.Warnings = append(result.Warnings, "Chart is missing an account with subtype "+subtype)
		}
	}
	return result
}

func checkImportBranch(entry *chartEntry, nodes map[string]*chartEntry) error {
	seen := map[string]bool{entry.account.Code: true}
	depth := 1
	for child := entry; child.parentCode != ""; depth++ {
		parent := nodes[child.parentCode]
		if parent == nil {
			return problem("validation_failed", "Parent code was not found in this chart or file")
		}
		if seen[parent.account.Code] {
			return problem("conflict", "Parent would create an account cycle")
		}
		if depth >= maxDepth {
			return problem("conflict", "Accounts may be nested up to five levels")
		}
		if err := validateParentType(parent.account, child.account); err != nil {
			return err
		}
		if depth == 1 && !parent.account.IsActive {
			entry.report.Warnings = append(entry.report.Warnings, "Parent account is inactive")
		}
		seen[parent.account.Code] = true
		child = parent
	}
	entry.depth = depth
	return nil
}
