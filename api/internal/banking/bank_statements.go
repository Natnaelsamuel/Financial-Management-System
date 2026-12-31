package banking

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
)

const (
	maxStatementBytes = 5 << 20 // 5 MB
	maxStatementLines = 5000
	maxPreviewLines   = 20
)

var (
	errStatementNotFound     = problem("not_found", "Bank statement not found")
	errStatementLineNotFound = problem("not_found", "Bank statement line not found")
)

type StatementMapping struct {
	DateColumn         string `json:"date_column"`
	DateFormat         string `json:"date_format"`
	DescriptionColumn  string `json:"description_column"`
	ReferenceColumn    string `json:"reference_column"`
	AmountColumn       string `json:"amount_column"`
	DebitColumn        string `json:"debit_column"`
	CreditColumn       string `json:"credit_column"`
	BalanceColumn      string `json:"balance_column"`
	DecimalSeparator   string `json:"decimal_separator"`
	ThousandsSeparator string `json:"thousands_separator"`
}

type BankStatement struct {
	ID             uuid.UUID `json:"id"`
	CompanyID      uuid.UUID `json:"company_id"`
	BankAccountID  uuid.UUID `json:"bank_account_id"`
	PeriodFrom     string    `json:"period_from"`
	PeriodTo       string    `json:"period_to"`
	OpeningBalance *string   `json:"opening_balance"`
	ClosingBalance *string   `json:"closing_balance"`
	FileName       string    `json:"file_name"`
	FileHash       string    `json:"file_hash"`
	LineCount      int       `json:"line_count"`
	ImportedBy     uuid.UUID `json:"imported_by"`
	ImportedAt     time.Time `json:"imported_at"`
}

type BankStatementLine struct {
	ID            uuid.UUID `json:"id"`
	CompanyID     uuid.UUID `json:"company_id"`
	StatementID   uuid.UUID `json:"statement_id"`
	BankAccountID uuid.UUID `json:"bank_account_id"`
	LineNumber    int       `json:"line_number"`
	TxnDate       string    `json:"txn_date"`
	Description   string    `json:"description"`
	Reference     string    `json:"reference"`
	Amount        string    `json:"amount"`
	BalanceAfter  *string   `json:"balance_after"`
	Status        string    `json:"status"`
}

type BankStatementDetail struct {
	Statement BankStatement       `json:"statement"`
	Items     []BankStatementLine `json:"items"`
	Page      int32               `json:"page"`
	PageSize  int32               `json:"page_size"`
}

type StatementRowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type StatementImportResult struct {
	DryRun            bool                `json:"dry_run"`
	Statement         *BankStatement      `json:"statement"`
	PreviewLines      []BankStatementLine `json:"preview_lines"`
	ImportedCount     int                 `json:"imported_count"`
	SkippedDuplicates int                 `json:"skipped_duplicates"`
	RowErrors         []StatementRowError `json:"row_errors"`
	Warnings          []string            `json:"warnings"`
}

type parsedStmtLine struct {
	lineNumber   int
	txnDate      time.Time
	txnDateStr   string
	description  string
	reference    string
	amountRat    *big.Rat
	amountStr    string
	balanceAfter *string
	lineHash     string
}

const stmtColumns = `
	id, company_id, bank_account_id, period_from::text, period_to::text,
	opening_balance::text, closing_balance::text, file_name, file_hash,
	line_count, imported_by, imported_at
`

const stmtLineColumns = `
	id, company_id, statement_id, bank_account_id, line_number,
	txn_date::text, description, reference, amount::text, balance_after::text, status
`

func scanStatement(row pgx.Row) (BankStatement, error) {
	var s BankStatement
	err := row.Scan(
		&s.ID, &s.CompanyID, &s.BankAccountID, &s.PeriodFrom, &s.PeriodTo,
		&s.OpeningBalance, &s.ClosingBalance, &s.FileName, &s.FileHash,
		&s.LineCount, &s.ImportedBy, &s.ImportedAt,
	)
	return s, err
}

func scanStatementLine(row pgx.Row) (BankStatementLine, error) {
	var l BankStatementLine
	err := row.Scan(
		&l.ID, &l.CompanyID, &l.StatementID, &l.BankAccountID, &l.LineNumber,
		&l.TxnDate, &l.Description, &l.Reference, &l.Amount, &l.BalanceAfter, &l.Status,
	)
	return l, err
}

func normalizeMapping(m StatementMapping) (StatementMapping, error) {
	m.DateColumn = strings.TrimSpace(m.DateColumn)
	m.DateFormat = strings.TrimSpace(m.DateFormat)
	m.DescriptionColumn = strings.TrimSpace(m.DescriptionColumn)
	m.ReferenceColumn = strings.TrimSpace(m.ReferenceColumn)
	m.AmountColumn = strings.TrimSpace(m.AmountColumn)
	m.DebitColumn = strings.TrimSpace(m.DebitColumn)
	m.CreditColumn = strings.TrimSpace(m.CreditColumn)
	m.BalanceColumn = strings.TrimSpace(m.BalanceColumn)

	if m.DecimalSeparator == "" {
		m.DecimalSeparator = "."
	}
	if m.DecimalSeparator != "." && m.DecimalSeparator != "," {
		return m, fieldProblem("validation_failed", "decimal_separator must be '.' or ','", "decimal_separator")
	}
	if m.ThousandsSeparator == m.DecimalSeparator {
		return m, fieldProblem("validation_failed", "thousands_separator must differ from decimal_separator", "thousands_separator")
	}
	if m.ThousandsSeparator != "" && m.ThousandsSeparator != "," && m.ThousandsSeparator != "." && m.ThousandsSeparator != " " {
		return m, fieldProblem("validation_failed", "thousands_separator must be ',', '.', ' ', or empty", "thousands_separator")
	}
	if m.DateColumn == "" {
		return m, fieldProblem("validation_failed", "Provide date_column", "date_column")
	}
	if _, ok := dateFormatLayout(m.DateFormat); !ok {
		return m, fieldProblem("validation_failed", "date_format must be YYYY-MM-DD, DD/MM/YYYY, or MM/DD/YYYY", "date_format")
	}
	if m.DescriptionColumn == "" {
		return m, fieldProblem("validation_failed", "Provide description_column", "description_column")
	}
	hasAmount := m.AmountColumn != ""
	hasDebitCredit := m.DebitColumn != "" || m.CreditColumn != ""
	if hasAmount == hasDebitCredit {
		return m, problem("validation_failed", "Specify either amount_column or separate debit_column and credit_column")
	}
	if hasDebitCredit && (m.DebitColumn == "" || m.CreditColumn == "") {
		return m, problem("validation_failed", "Provide both debit_column and credit_column when not using amount_column")
	}
	return m, nil
}

func dateFormatLayout(format string) (string, bool) {
	switch format {
	case "YYYY-MM-DD":
		return "2006-01-02", true
	case "DD/MM/YYYY":
		return "02/01/2006", true
	case "MM/DD/YYYY":
		return "01/02/2006", true
	default:
		return "", false
	}
}

func (s *Service) SaveImportProfile(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, mapping StatementMapping) (StatementMapping, error) {
	norm, err := normalizeMapping(mapping)
	if err != nil {
		return StatementMapping{}, err
	}
	raw, err := json.Marshal(norm)
	if err != nil {
		return StatementMapping{}, err
	}
	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, bankAccountID)
		if err != nil {
			return err
		}
		if acct.Kind != "bank" {
			return problem("validation_failed", "Cash accounts do not support bank statements or import profiles")
		}
		if _, err := tx.Exec(ctx, `UPDATE banking.bank_accounts SET import_profile = $3 WHERE company_id = $1 AND id = $2`, identity.CompanyID, bankAccountID, raw); err != nil {
			return err
		}
		return recordBankAccountAudit(ctx, tx, identity.CompanyID, acct.ID, "bank_account_import_profile_updated", bankAccountSnapshot(acct), bankAccountSnapshot(acct))
	}, company.Admin, company.Finance)
	return norm, err
}

func (s *Service) ImportBankStatement(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, fileName string, rawBytes []byte, mapping StatementMapping, dryRun bool, openingRaw, closingRaw string) (StatementImportResult, error) {
	if len(rawBytes) == 0 {
		return StatementImportResult{}, problem("validation_failed", "CSV file is empty")
	}
	if len(rawBytes) > maxStatementBytes {
		return StatementImportResult{}, problem("validation_failed", "CSV file must be at most 5 MB")
	}
	if !utf8.Valid(rawBytes) {
		return StatementImportResult{}, problem("validation_failed", "CSV file must be valid UTF-8")
	}
	cleanBytes := bytes.TrimPrefix(rawBytes, []byte{0xEF, 0xBB, 0xBF})
	sum := sha256.Sum256(cleanBytes)
	fileHash := hex.EncodeToString(sum[:])

	norm, err := normalizeMapping(mapping)
	if err != nil {
		return StatementImportResult{}, err
	}
	var openingPtr, closingPtr *string
	var openingRat, closingRat *big.Rat
	if strings.TrimSpace(openingRaw) != "" {
		r, str, err := parseSignedDecimal(openingRaw, ".", "")
		if err != nil {
			return StatementImportResult{}, fieldProblem("validation_failed", "opening_balance must be a valid decimal", "opening_balance")
		}
		openingPtr = &str
		openingRat = r
	}
	if strings.TrimSpace(closingRaw) != "" {
		r, str, err := parseSignedDecimal(closingRaw, ".", "")
		if err != nil {
			return StatementImportResult{}, fieldProblem("validation_failed", "closing_balance must be a valid decimal", "closing_balance")
		}
		closingPtr = &str
		closingRat = r
	}

	parsed, rowErrors, warnings, err := parseStatementCSV(cleanBytes, norm, openingRat, closingRat)
	if err != nil {
		return StatementImportResult{}, err
	}

	safeName := strings.TrimSpace(filepath.Base(fileName))
	if safeName == "" || safeName == "." {
		safeName = "statement.csv"
	}
	if utf8.RuneCountInString(safeName) > 255 {
		safeName = string([]rune(safeName)[:255])
	}

	result := StatementImportResult{
		DryRun:       dryRun,
		PreviewLines: make([]BankStatementLine, 0, min(len(parsed), maxPreviewLines)),
		RowErrors:    rowErrors,
		Warnings:     warnings,
	}

	err = s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		acct, err := getBankAccountForUpdate(ctx, tx, identity.CompanyID, bankAccountID)
		if err != nil {
			return err
		}
		if acct.Kind != "bank" {
			return problem("validation_failed", "Cash accounts do not support bank statements")
		}
		if !dryRun && len(rowErrors) > 0 {
			return problem("validation_failed", fmt.Sprintf("CSV contains %d row error(s); fix them before importing", len(rowErrors)))
		}
		if len(parsed) == 0 && len(rowErrors) == 0 {
			return problem("validation_failed", "CSV file contains no statement lines")
		}

		// Find existing line hashes for this bank account to skip duplicates across overlapping files.
		existingHashes := map[string]bool{}
		if len(parsed) > 0 {
			hashes := make([]string, len(parsed))
			for i, l := range parsed {
				hashes[i] = l.lineHash
			}
			hRows, err := tx.Query(ctx, `
				SELECT line_hash FROM banking.bank_statement_lines
				WHERE company_id = $1 AND bank_account_id = $2 AND line_hash = ANY($3)`,
				identity.CompanyID, bankAccountID, hashes,
			)
			if err != nil {
				return err
			}
			for hRows.Next() {
				var h string
				if err := hRows.Scan(&h); err != nil {
					hRows.Close()
					return err
				}
				existingHashes[h] = true
			}
			hRows.Close()
			if err := hRows.Err(); err != nil {
				return err
			}
		}

		newLines := make([]parsedStmtLine, 0, len(parsed))
		for _, l := range parsed {
			if existingHashes[l.lineHash] {
				result.SkippedDuplicates++
				continue
			}
			newLines = append(newLines, l)
		}

		for i, l := range parsed {
			if i >= maxPreviewLines {
				break
			}
			result.PreviewLines = append(result.PreviewLines, BankStatementLine{
				CompanyID:     identity.CompanyID,
				BankAccountID: bankAccountID,
				LineNumber:    l.lineNumber,
				TxnDate:       l.txnDateStr,
				Description:   l.description,
				Reference:     l.reference,
				Amount:        l.amountStr,
				BalanceAfter:  l.balanceAfter,
				Status:        "unmatched",
			})
		}

		if dryRun {
			return nil
		}

		// Refuse duplicate exact file upload
		var dupFile bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM banking.bank_statements
				WHERE company_id = $1 AND bank_account_id = $2 AND file_hash = $3
			)`, identity.CompanyID, bankAccountID, fileHash,
		).Scan(&dupFile); err != nil {
			return err
		}
		if dupFile {
			return problem("conflict", "This bank statement file has already been imported")
		}
		if len(newLines) == 0 {
			return problem("conflict", "All statement lines in this file have already been imported")
		}

		periodFrom, periodTo := parsed[0].txnDate, parsed[0].txnDate
		for _, l := range parsed[1:] {
			if l.txnDate.Before(periodFrom) {
				periodFrom = l.txnDate
			}
			if l.txnDate.After(periodTo) {
				periodTo = l.txnDate
			}
		}

		row := tx.QueryRow(ctx, `
			INSERT INTO banking.bank_statements (
				company_id, bank_account_id, period_from, period_to,
				opening_balance, closing_balance, file_name, file_hash, line_count, imported_by
			) VALUES ($1, $2, $3, $4, $5::numeric, $6::numeric, $7, $8, $9, $10)
			RETURNING `+stmtColumns,
			identity.CompanyID, bankAccountID,
			pgtype.Date{Time: periodFrom, Valid: true}, pgtype.Date{Time: periodTo, Valid: true},
			openingPtr, closingPtr, safeName, fileHash, len(newLines), identity.UserID,
		)
		stmt, err := scanStatement(row)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return problem("conflict", "This bank statement file has already been imported")
			}
			return err
		}

		for i, l := range newLines {
			if _, err := tx.Exec(ctx, `
				INSERT INTO banking.bank_statement_lines (
					company_id, statement_id, bank_account_id, line_number,
					txn_date, description, reference, amount, balance_after, line_hash, status
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8::numeric, $9::numeric, $10, 'unmatched')`,
				identity.CompanyID, stmt.ID, bankAccountID, i+1,
				pgtype.Date{Time: l.txnDate, Valid: true}, l.description, l.reference,
				l.amountStr, l.balanceAfter, l.lineHash,
			); err != nil {
				return err
			}
		}

		// Save mapping as the account's import profile
		profileRaw, err := json.Marshal(norm)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE banking.bank_accounts SET import_profile = $3 WHERE company_id = $1 AND id = $2`, identity.CompanyID, bankAccountID, profileRaw); err != nil {
			return err
		}

		result.Statement = &stmt
		result.ImportedCount = len(newLines)
		return recordStatementAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "bank_statement", stmt.ID, "bank_statement_imported", nil, audit.Snapshot{
			"id": stmt.ID, "company_id": stmt.CompanyID, "bank_account_id": stmt.BankAccountID,
			"period_from": stmt.PeriodFrom, "period_to": stmt.PeriodTo,
			"opening_balance": stmt.OpeningBalance, "closing_balance": stmt.ClosingBalance,
			"file_name": stmt.FileName, "file_hash": stmt.FileHash,
			"line_count": stmt.LineCount, "skipped_duplicates": result.SkippedDuplicates,
		})
	}, company.Admin, company.Finance)
	return result, err
}

func parseStatementCSV(data []byte, m StatementMapping, openingRat, closingRat *big.Rat) ([]parsedStmtLine, []StatementRowError, []string, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return nil, nil, nil, problem("validation_failed", "CSV file must contain a header row")
	}
	colIndex := make(map[string]int, len(header))
	for i, h := range header {
		key := strings.ToLower(strings.TrimSpace(h))
		if key != "" {
			colIndex[key] = i
		}
	}
	lookup := func(name string, required bool) (int, error) {
		if name == "" {
			return -1, nil
		}
		idx, ok := colIndex[strings.ToLower(name)]
		if !ok {
			if required {
				return -1, problem("validation_failed", fmt.Sprintf("Column %q not found in CSV header", name))
			}
			return -1, nil
		}
		return idx, nil
	}

	dateIdx, err := lookup(m.DateColumn, true)
	if err != nil {
		return nil, nil, nil, err
	}
	descIdx, err := lookup(m.DescriptionColumn, true)
	if err != nil {
		return nil, nil, nil, err
	}
	refIdx, err := lookup(m.ReferenceColumn, false)
	if err != nil {
		return nil, nil, nil, err
	}
	balIdx, err := lookup(m.BalanceColumn, false)
	if err != nil {
		return nil, nil, nil, err
	}
	amtIdx, err := lookup(m.AmountColumn, m.AmountColumn != "")
	if err != nil {
		return nil, nil, nil, err
	}
	debitIdx, err := lookup(m.DebitColumn, m.DebitColumn != "")
	if err != nil {
		return nil, nil, nil, err
	}
	creditIdx, err := lookup(m.CreditColumn, m.CreditColumn != "")
	if err != nil {
		return nil, nil, nil, err
	}

	layout, _ := dateFormatLayout(m.DateFormat)
	cell := func(row []string, idx int) string {
		if idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	parsed := []parsedStmtLine{}
	rowErrors := []StatementRowError{}
	seenCount := map[string]int{}
	sumRat := new(big.Rat)
	rowNum := 1
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		rowNum++
		if err != nil {
			rowErrors = append(rowErrors, StatementRowError{Row: rowNum, Message: "Malformed CSV row"})
			continue
		}
		if len(parsed)+len(rowErrors) >= maxStatementLines {
			return nil, nil, nil, problem("validation_failed", "CSV file exceeds maximum of 5,000 lines")
		}
		dateRaw := cell(row, dateIdx)
		txnDate, err := time.Parse(layout, dateRaw)
		if err != nil {
			rowErrors = append(rowErrors, StatementRowError{Row: rowNum, Message: fmt.Sprintf("Invalid date %q for format %s", dateRaw, m.DateFormat)})
			continue
		}
		desc := cell(row, descIdx)
		if utf8.RuneCountInString(desc) > 500 {
			desc = string([]rune(desc)[:500])
		}
		ref := cell(row, refIdx)
		if utf8.RuneCountInString(ref) > 120 {
			ref = string([]rune(ref)[:120])
		}

		var amtRat *big.Rat
		var amtStr string
		if amtIdx >= 0 {
			amtRat, amtStr, err = parseSignedDecimal(cell(row, amtIdx), m.DecimalSeparator, m.ThousandsSeparator)
			if err != nil {
				rowErrors = append(rowErrors, StatementRowError{Row: rowNum, Message: "Invalid amount"})
				continue
			}
		} else {
			dRaw, cRaw := cell(row, debitIdx), cell(row, creditIdx)
			if dRaw == "" && cRaw == "" {
				rowErrors = append(rowErrors, StatementRowError{Row: rowNum, Message: "Both debit and credit are empty"})
				continue
			}
			amtRat = new(big.Rat)
			if dRaw != "" {
				dr, _, err := parseSignedDecimal(dRaw, m.DecimalSeparator, m.ThousandsSeparator)
				if err != nil {
					rowErrors = append(rowErrors, StatementRowError{Row: rowNum, Message: "Invalid debit amount"})
					continue
				}
				amtRat.Sub(amtRat, dr)
			}
			if cRaw != "" {
				cr, _, err := parseSignedDecimal(cRaw, m.DecimalSeparator, m.ThousandsSeparator)
				if err != nil {
					rowErrors = append(rowErrors, StatementRowError{Row: rowNum, Message: "Invalid credit amount"})
					continue
				}
				amtRat.Add(amtRat, cr)
			}
			amtStr = amtRat.FloatString(2)
		}

		var balPtr *string
		balKey := ""
		if balIdx >= 0 {
			bRaw := cell(row, balIdx)
			if bRaw != "" {
				_, bStr, err := parseSignedDecimal(bRaw, m.DecimalSeparator, m.ThousandsSeparator)
				if err != nil {
					rowErrors = append(rowErrors, StatementRowError{Row: rowNum, Message: "Invalid balance amount"})
					continue
				}
				balPtr = &bStr
				balKey = bStr
			}
		}

		dateStr := txnDate.Format(time.DateOnly)
		baseKey := dateStr + "|" + amtStr + "|" + desc + "|" + ref + "|" + balKey
		seenCount[baseKey]++
		h := sha256.Sum256(fmt.Appendf(nil, "%s|%d", baseKey, seenCount[baseKey]))
		lineHash := hex.EncodeToString(h[:])

		sumRat.Add(sumRat, amtRat)
		parsed = append(parsed, parsedStmtLine{
			lineNumber:   len(parsed) + 1,
			txnDate:      txnDate,
			txnDateStr:   dateStr,
			description:  desc,
			reference:    ref,
			amountRat:    amtRat,
			amountStr:    amtStr,
			balanceAfter: balPtr,
			lineHash:     lineHash,
		})
	}

	warnings := []string{}
	if openingRat != nil && closingRat != nil {
		expected := new(big.Rat).Add(openingRat, sumRat)
		if expected.Cmp(closingRat) != 0 {
			diff := new(big.Rat).Sub(expected, closingRat)
			warnings = append(warnings, fmt.Sprintf("Opening balance plus statement lines (%s) does not equal closing balance (%s); difference %s",
				expected.FloatString(2), closingRat.FloatString(2), diff.FloatString(2)))
		}
	}
	return parsed, rowErrors, warnings, nil
}

func parseSignedDecimal(raw, decimalSep, thousandsSep string) (*big.Rat, string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, "", errors.New("empty amount")
	}
	if thousandsSep != "" {
		s = strings.ReplaceAll(s, thousandsSep, "")
	}
	if decimalSep == "," {
		s = strings.ReplaceAll(s, ",", ".")
	}
	rat, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, "", errors.New("invalid decimal")
	}
	return rat, rat.FloatString(2), nil
}

func (s *Service) ListBankStatements(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, page, size int32) (Page[BankStatement], error) {
	result := Page[BankStatement]{Items: []BankStatement{}, Page: page, PageSize: size}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		if _, err := getBankAccount(ctx, tx, identity.CompanyID, bankAccountID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT `+stmtColumns+` FROM banking.bank_statements
			WHERE company_id = $1 AND bank_account_id = $2
			ORDER BY period_to DESC, id DESC
			LIMIT $3 OFFSET $4`,
			identity.CompanyID, bankAccountID, size, int64(page-1)*int64(size),
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			st, err := scanStatement(rows)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, st)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Service) GetBankStatement(ctx context.Context, identity auth.Identity, statementID uuid.UUID, page, size int32) (BankStatementDetail, error) {
	result := BankStatementDetail{Items: []BankStatementLine{}, Page: page, PageSize: size}
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `SELECT `+stmtColumns+` FROM banking.bank_statements WHERE company_id = $1 AND id = $2`, identity.CompanyID, statementID)
		st, err := scanStatement(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatementNotFound
		}
		if err != nil {
			return err
		}
		result.Statement = st
		rows, err := tx.Query(ctx, `
			SELECT `+stmtLineColumns+` FROM banking.bank_statement_lines
			WHERE company_id = $1 AND statement_id = $2
			ORDER BY line_number
			LIMIT $3 OFFSET $4`,
			identity.CompanyID, statementID, size, int64(page-1)*int64(size),
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			l, err := scanStatementLine(rows)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, l)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Service) UpdateStatementLineStatus(ctx context.Context, identity auth.Identity, lineID uuid.UUID, status string) (BankStatementLine, error) {
	if status != "ignored" && status != "unmatched" {
		return BankStatementLine{}, fieldProblem("validation_failed", "status must be ignored or unmatched", "status")
	}
	var result BankStatementLine
	err := s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		row := tx.QueryRow(ctx, `SELECT `+stmtLineColumns+` FROM banking.bank_statement_lines WHERE company_id = $1 AND id = $2 FOR UPDATE`, identity.CompanyID, lineID)
		before, err := scanStatementLine(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatementLineNotFound
		}
		if err != nil {
			return err
		}
		if before.Status == "matched" {
			return problem("conflict", "Matched statement lines cannot be changed")
		}
		upd := tx.QueryRow(ctx, `
			UPDATE banking.bank_statement_lines SET status = $3
			WHERE company_id = $1 AND id = $2
			RETURNING `+stmtLineColumns,
			identity.CompanyID, lineID, status,
		)
		result, err = scanStatementLine(upd)
		if err != nil {
			return err
		}
		return recordStatementAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "bank_statement_line", lineID, "bank_statement_line_updated",
			audit.Snapshot{"id": before.ID, "company_id": before.CompanyID, "statement_id": before.StatementID, "bank_account_id": before.BankAccountID, "line_number": before.LineNumber, "txn_date": before.TxnDate, "amount": before.Amount, "status": before.Status},
			audit.Snapshot{"id": result.ID, "company_id": result.CompanyID, "statement_id": result.StatementID, "bank_account_id": result.BankAccountID, "line_number": result.LineNumber, "txn_date": result.TxnDate, "amount": result.Amount, "status": result.Status},
		)
	}, company.Admin, company.Finance)
	return result, err
}

func (s *Service) DeleteBankStatement(ctx context.Context, identity auth.Identity, statementID uuid.UUID) error {
	return s.companies.WithMemberWriteTx(ctx, identity, func(tx pgx.Tx, role string) error {
		row := tx.QueryRow(ctx, `SELECT `+stmtColumns+` FROM banking.bank_statements WHERE company_id = $1 AND id = $2`, identity.CompanyID, statementID)
		before, err := scanStatement(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatementNotFound
		}
		if err != nil {
			return err
		}
		var hasMatched bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM banking.bank_statement_lines
				WHERE company_id = $1 AND statement_id = $2 AND status = 'matched'
			)`, identity.CompanyID, statementID,
		).Scan(&hasMatched); err != nil {
			return err
		}
		if hasMatched {
			return problem("conflict", "Statements with matched lines cannot be deleted")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM banking.bank_statements WHERE company_id = $1 AND id = $2`, identity.CompanyID, statementID); err != nil {
			return err
		}
		return recordStatementAudit(ctx, tx, identity.CompanyID, identity.UserID, role, "bank_statement", before.ID, "bank_statement_deleted",
			audit.Snapshot{
				"id": before.ID, "company_id": before.CompanyID, "bank_account_id": before.BankAccountID,
				"period_from": before.PeriodFrom, "period_to": before.PeriodTo,
				"opening_balance": before.OpeningBalance, "closing_balance": before.ClosingBalance,
				"file_name": before.FileName, "file_hash": before.FileHash, "line_count": before.LineCount,
			}, nil)
	}, company.Admin, company.Finance)
}

func recordStatementAudit(ctx context.Context, tx pgx.Tx, companyID, userID uuid.UUID, role, entityType string, id uuid.UUID, action string, before, after audit.Snapshot) error {
	actor := audit.ActorFrom(ctx)
	actor.UserID, actor.Role = userID, role
	return audit.Record(audit.WithActor(ctx, actor), tx, audit.Entry{
		CompanyID: companyID, Action: action, EntityType: entityType, EntityID: id, Before: before, After: after,
	})
}
