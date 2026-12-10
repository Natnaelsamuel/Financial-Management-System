package accounting

import (
	"encoding/csv"
	"errors"
	"io"
	"math/big"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
)

type openingBalanceRow struct {
	Line        int     `json:"line"`
	AccountCode string  `json:"account_code"`
	Debit       string  `json:"debit"`
	Credit      string  `json:"credit"`
	Errors      []Error `json:"errors"`
}

type openingBalancePreview struct {
	OpeningDate string              `json:"opening_date"`
	Rows        []openingBalanceRow `json:"rows"`
	TotalDebit  string              `json:"total_debit"`
	TotalCredit string              `json:"total_credit"`
	Difference  string              `json:"difference"`
	IsBalanced  bool                `json:"is_balanced"`
	CanImport   bool                `json:"can_import"`
	Warnings    []string            `json:"warnings"`
}

func parseOpeningBalanceCSV(content string) ([]openingBalanceRow, error) {
	reader, header, err := openCSV(content)
	if err != nil {
		return nil, err
	}
	required := []string{"account_code", "debit", "credit"}
	columns, err := csvColumnPositions(header, required)
	if err != nil || len(columns) != len(required) {
		return nil, fieldProblem("validation_failed", "Use the account_code, debit, and credit columns exactly once", "file")
	}
	var rows []openingBalanceRow
	for {
		values, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if len(rows) == maxJournalLines {
			return nil, fieldProblem("validation_failed", "Opening balance CSV may contain up to 200 rows", "file")
		}
		if err != nil {
			line := len(rows) + 2
			var parse *csv.ParseError
			if errors.As(err, &parse) {
				line = parse.StartLine
			}
			rows = append(rows, openingBalanceRow{Line: line, Errors: []Error{
				fieldProblem("validation_failed", "CSV row has an invalid field count or quoting", "file"),
			}})
			continue
		}
		line, _ := reader.FieldPos(0)
		rows = append(rows, openingBalanceRow{
			Line: line, AccountCode: strings.TrimSpace(values[columns["account_code"]]),
			Debit: strings.TrimSpace(values[columns["debit"]]), Credit: strings.TrimSpace(values[columns["credit"]]), Errors: []Error{},
		})
	}
	if len(rows) == 0 {
		return nil, fieldProblem("validation_failed", "Provide at least one opening balance row", "file")
	}
	return rows, nil
}

func planOpeningBalances(date string, rows []openingBalanceRow, chart []accountingsql.ChartAccountsRow) (openingBalancePreview, []journalDraftLine) {
	accounts := make(map[string]accountingsql.ChartAccountsRow, len(chart))
	for _, account := range chart {
		accounts[account.Code] = account
	}
	lines := make([]journalDraftLine, 0, len(rows))
	var debits, credits big.Int
	for i := range rows {
		row := &rows[i]
		if len(row.Errors) != 0 {
			continue
		}
		line, ok := row.prepareLine(accounts)
		if !ok {
			continue
		}
		lines = append(lines, line)
		debits.Add(&debits, amountCents(line.debit))
		credits.Add(&credits, amountCents(line.credit))
	}
	difference := new(big.Int).Sub(&debits, &credits)
	preview := openingBalancePreview{
		OpeningDate: date, Rows: rows, Warnings: []string{}, CanImport: len(lines) == len(rows),
		TotalDebit: formatCents(&debits), TotalCredit: formatCents(&credits), Difference: formatCents(difference),
		IsBalanced: difference.Sign() == 0 && debits.Sign() > 0,
	}
	if difference.Sign() != 0 {
		preview.Warnings = append(preview.Warnings, "Total debits and credits differ")
	}
	return preview, lines
}

func (r *openingBalanceRow) prepareLine(accounts map[string]accountingsql.ChartAccountsRow) (journalDraftLine, bool) {
	account, found := accounts[r.AccountCode]
	switch {
	case !found:
		r.Errors = append(r.Errors, fieldProblem("validation_failed", "Unknown account code", "account_code"))
	case !account.IsPostable:
		r.Errors = append(r.Errors, fieldProblem("validation_failed", "A header account cannot receive an opening balance", "account_code"))
	case !account.IsActive:
		r.Errors = append(r.Errors, fieldProblem("validation_failed", "An inactive account cannot receive an opening balance", "account_code"))
	}
	debit := r.parseAmount(r.Debit, "debit")
	credit := r.parseAmount(r.Credit, "credit")
	if debit.Valid && credit.Valid && debit.Int.Sign() == credit.Int.Sign() {
		r.Errors = append(r.Errors, fieldProblem("validation_failed", "Use exactly one positive debit or credit amount", "debit"))
	}
	return journalDraftLine{accountID: account.ID, debit: debit, credit: credit}, len(r.Errors) == 0
}

func (r *openingBalanceRow) parseAmount(value, field string) pgtype.Numeric {
	var input *string
	if value != "" {
		input = &value
	}
	amount, err := parseJournalAmount(input, field)
	if err != nil {
		r.Errors = append(r.Errors, fieldProblem("validation_failed", err.Error(), field))
	}
	return amount
}

func amountCents(amount pgtype.Numeric) *big.Int {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(amount.Exp)+2), nil)
	return scale.Mul(scale, amount.Int)
}

func formatCents(cents *big.Int) string {
	return new(big.Rat).SetFrac(cents, big.NewInt(100)).FloatString(2)
}
