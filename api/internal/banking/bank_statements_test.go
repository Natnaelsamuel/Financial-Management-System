package banking_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

type stmtResponse struct {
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
}

type stmtLineResponse struct {
	ID            uuid.UUID `json:"id"`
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

type stmtDetailResponse struct {
	Statement stmtResponse       `json:"statement"`
	Items     []stmtLineResponse `json:"items"`
	Page      int32              `json:"page"`
	PageSize  int32              `json:"page_size"`
}

type stmtImportResponse struct {
	DryRun            bool               `json:"dry_run"`
	Statement         *stmtResponse      `json:"statement"`
	PreviewLines      []stmtLineResponse `json:"preview_lines"`
	ImportedCount     int                `json:"imported_count"`
	SkippedDuplicates int                `json:"skipped_duplicates"`
	RowErrors         []struct {
		Row     int    `json:"row"`
		Message string `json:"message"`
	} `json:"row_errors"`
	Warnings []string `json:"warnings"`
}

func (c *client) uploadStatement(t *testing.T, path, fileName, csvContent string, mapping any, dryRun bool, opening, closing string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", fileName)
	require.NoError(t, err)
	_, err = fw.Write([]byte(csvContent))
	require.NoError(t, err)
	if mapping != nil {
		raw, err := json.Marshal(mapping)
		require.NoError(t, err)
		require.NoError(t, mw.WriteField("mapping", string(raw)))
	}
	if dryRun {
		require.NoError(t, mw.WriteField("dry_run", "true"))
	} else {
		require.NoError(t, mw.WriteField("dry_run", "false"))
	}
	if opening != "" {
		require.NoError(t, mw.WriteField("opening_balance", opening))
	}
	if closing != "" {
		require.NoError(t, mw.WriteField("closing_balance", closing))
	}
	require.NoError(t, mw.Close())

	req := httptest.NewRequest(http.MethodPost, "https://example.test"+path, &buf)
	target, _ := url.Parse("https://example.test" + path)
	for _, cookie := range c.jar.Cookies(target) {
		req.AddCookie(cookie)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Protection", "1")
	res := httptest.NewRecorder()
	c.router.ServeHTTP(res, req)
	return res
}

func TestBankStatements(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "bstmt-admin@example.test")
	other, otherCompanyID := f.admin(t, "bstmt-other@example.test")

	finance, financeID := f.user(t, "bstmt-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	createAcct := func(code, name, subtype string) uuid.UUID {
		return decode[idResult](t, admin.request(t, "POST", "/api/v1/accounts", map[string]any{
			"code": code, "name": name, "type": "asset", "subtype": subtype, "is_postable": true,
		}, 201)).ID
	}
	bankGL := createAcct("1020", "CBE Checking", "bank")
	bankGL2 := createAcct("1021", "Awash Checking", "bank")
	cashGL := createAcct("1010", "Petty Cash", "cash")

	cbe := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "CBE Main", "kind": "bank", "account_id": bankGL,
	}, 201)).ID
	awash := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "Awash Main", "kind": "bank", "account_id": bankGL2,
	}, 201)).ID
	petty := decode[bankAccountResponse](t, admin.request(t, "POST", bankAccountsPath, map[string]any{
		"name": "Petty Cash", "kind": "cash", "account_id": cashGL,
	}, 201)).ID

	t.Run("cash account refused and import profile saved", func(t *testing.T) {
		mapping := map[string]any{
			"date_column":         "Date",
			"date_format":         "DD/MM/YYYY",
			"description_column":  "Description",
			"reference_column":    "Ref",
			"debit_column":        "Debit",
			"credit_column":       "Credit",
			"balance_column":      "Balance",
			"decimal_separator":   ".",
			"thousands_separator": ",",
		}
		admin.failure(t, "PUT", bankAccountsPath+"/"+petty.String()+"/import-profile", mapping, 400, "validation_failed")
		admin.request(t, "PUT", bankAccountsPath+"/"+cbe.String()+"/import-profile", mapping, 200)

		res := finance.uploadStatement(t, bankAccountsPath+"/"+petty.String()+"/statements/import", "cash.csv", "Date,Description,Amount\n01/02/2026,Test,10.00\n", map[string]any{
			"date_column": "Date", "date_format": "DD/MM/YYYY", "description_column": "Description", "amount_column": "Amount",
		}, true, "", "")
		require.Equal(t, 400, res.Code, res.Body.String())
	})

	t.Run("BOM, debit/credit columns, identical lines kept, balance warning, dry run, duplicate file, overlap skip", func(t *testing.T) {
		mapping := map[string]any{
			"date_column":         "Date",
			"date_format":         "DD/MM/YYYY",
			"description_column":  "Description",
			"reference_column":    "Ref",
			"debit_column":        "Debit",
			"credit_column":       "Credit",
			"balance_column":      "Balance",
			"decimal_separator":   ".",
			"thousands_separator": ",",
		}
		// Includes UTF-8 BOM + two identical lines + opening/closing mismatch warning
		csv1 := "\xEF\xBB\xBFDate,Description,Ref,Debit,Credit,Balance\n" +
			"01/02/2026,Bank fee,FEE-1,10.00,,990.00\n" +
			"01/02/2026,Bank fee,FEE-1,10.00,,990.00\n" +
			"02/02/2026,Customer deposit,DEP-1,,1200.50,2190.50\n"

		// Dry run saves nothing
		dryRes := finance.uploadStatement(t, bankAccountsPath+"/"+cbe.String()+"/statements/import", "feb1.csv", csv1, mapping, true, "1000.00", "2500.00")
		require.Equal(t, 200, dryRes.Code, dryRes.Body.String())
		dry := decode[stmtImportResponse](t, dryRes)
		require.True(t, dry.DryRun)
		require.Nil(t, dry.Statement)
		require.Empty(t, dry.RowErrors)
		require.Len(t, dry.PreviewLines, 3)
		require.Equal(t, "-10.00", dry.PreviewLines[0].Amount)
		require.Equal(t, "-10.00", dry.PreviewLines[1].Amount)
		require.Equal(t, "1200.50", dry.PreviewLines[2].Amount)
		require.NotEmpty(t, dry.Warnings)

		listEmpty := decode[struct {
			Items []stmtResponse `json:"items"`
		}](t, finance.request(t, "GET", bankAccountsPath+"/"+cbe.String()+"/statements", nil, 200))
		require.Empty(t, listEmpty.Items)

		// Real import commits all 3 lines (including both identical fees)
		impRes := finance.uploadStatement(t, bankAccountsPath+"/"+cbe.String()+"/statements/import", "feb1.csv", csv1, mapping, false, "1000.00", "2180.50")
		require.Equal(t, 201, impRes.Code, impRes.Body.String())
		imp := decode[stmtImportResponse](t, impRes)
		require.NotNil(t, imp.Statement)
		require.Equal(t, 3, imp.ImportedCount)
		require.Equal(t, 0, imp.SkippedDuplicates)
		require.Empty(t, imp.Warnings)
		stmtID := imp.Statement.ID

		// Duplicate exact file refused with 409
		dupRes := finance.uploadStatement(t, bankAccountsPath+"/"+cbe.String()+"/statements/import", "feb1-copy.csv", csv1, mapping, false, "", "")
		require.Equal(t, 409, dupRes.Code, dupRes.Body.String())

		// Re-saved copy with CRLF line endings (different file_hash, all lines already imported) refused with 409
		csv1CRLF := strings.ReplaceAll(strings.TrimPrefix(csv1, "\xEF\xBB\xBF"), "\n", "\r\n")
		dupLinesRes := finance.uploadStatement(t, bankAccountsPath+"/"+cbe.String()+"/statements/import", "feb1-crlf.csv", csv1CRLF, mapping, false, "", "")
		require.Equal(t, 409, dupLinesRes.Code, dupLinesRes.Body.String())
		require.Contains(t, dupLinesRes.Body.String(), "All statement lines in this file have already been imported")

		// Overlapping file skips duplicate lines and imports only new line
		csv2 := "Date,Description,Ref,Debit,Credit,Balance\n" +
			"02/02/2026,Customer deposit,DEP-1,,1200.50,2190.50\n" +
			"03/02/2026,Interest,INT-1,,25.00,2215.50\n"
		ovRes := finance.uploadStatement(t, bankAccountsPath+"/"+cbe.String()+"/statements/import", "feb2.csv", csv2, mapping, false, "", "")
		require.Equal(t, 201, ovRes.Code, ovRes.Body.String())
		ov := decode[stmtImportResponse](t, ovRes)
		require.Equal(t, 1, ov.ImportedCount)
		require.Equal(t, 1, ov.SkippedDuplicates)

		// Read paginated statement lines, toggle ignored/unmatched
		detail := decode[stmtDetailResponse](t, finance.request(t, "GET", "/api/v1/bank-statements/"+stmtID.String(), nil, 200))
		require.Len(t, detail.Items, 3)
		lineID := detail.Items[0].ID

		ignored := decode[stmtLineResponse](t, finance.request(t, "PATCH", "/api/v1/bank-statement-lines/"+lineID.String(), map[string]any{"status": "ignored"}, 200))
		require.Equal(t, "ignored", ignored.Status)
		unmatched := decode[stmtLineResponse](t, finance.request(t, "PATCH", "/api/v1/bank-statement-lines/"+lineID.String(), map[string]any{"status": "unmatched"}, 200))
		require.Equal(t, "unmatched", unmatched.Status)

		// Cross-tenant isolation
		other.failure(t, "GET", "/api/v1/bank-statements/"+stmtID.String(), nil, 404, "not_found")
		other.failure(t, "PATCH", "/api/v1/bank-statement-lines/"+lineID.String(), map[string]any{"status": "ignored"}, 404, "not_found")
		other.failure(t, "DELETE", "/api/v1/bank-statements/"+stmtID.String(), nil, 404, "not_found")
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: otherCompanyID.String()}, func(tx pgx.Tx) error {
			var count int
			require.NoError(t, tx.QueryRow(t.Context(), `SELECT count(*) FROM banking.bank_statements WHERE company_id = $1`, companyID).Scan(&count))
			require.Equal(t, 0, count)
			return nil
		}))

		// Cannot delete statement with a matched line
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `UPDATE banking.bank_statement_lines SET status = 'matched' WHERE id = $1`, lineID)
			return err
		}))
		finance.failure(t, "DELETE", "/api/v1/bank-statements/"+stmtID.String(), nil, 409, "conflict")
		finance.failure(t, "PATCH", "/api/v1/bank-statement-lines/"+lineID.String(), map[string]any{"status": "ignored"}, 409, "conflict")

		// Once unmatched, delete succeeds and is audited
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `UPDATE banking.bank_statement_lines SET status = 'unmatched' WHERE id = $1`, lineID)
			return err
		}))
		finance.request(t, "DELETE", "/api/v1/bank-statements/"+stmtID.String(), nil, 204)

		auditRes := decode[struct {
			Items []struct {
				Action string `json:"action"`
			} `json:"items"`
		}](t, admin.request(t, "GET", "/api/v1/audit-logs?entity_type=bank_statement&entity_id="+stmtID.String(), nil, 200))
		actions := make([]string, 0, len(auditRes.Items))
		for _, item := range auditRes.Items {
			actions = append(actions, item.Action)
		}
		require.Contains(t, actions, "bank_statement_imported")
		require.Contains(t, actions, "bank_statement_deleted")
	})

	t.Run("signed amount with European separators and row error reporting", func(t *testing.T) {
		mapping := map[string]any{
			"date_column":         "Date",
			"date_format":         "YYYY-MM-DD",
			"description_column":  "Memo",
			"amount_column":       "Amount",
			"decimal_separator":   ",",
			"thousands_separator": ".",
		}
		csv := "Date,Memo,Amount\n" +
			"2026-02-01,Deposit,\"1.234,56\"\n" +
			"2026-02-02,Fee,\"-15,00\"\n" +
			"not-a-date,Broken,\"10,00\"\n"
		res := finance.uploadStatement(t, bankAccountsPath+"/"+awash.String()+"/statements/import", "euro.csv", csv, mapping, false, "", "")
		require.Equal(t, 400, res.Code, res.Body.String())

		dryRes := finance.uploadStatement(t, bankAccountsPath+"/"+awash.String()+"/statements/import", "euro.csv", csv, mapping, true, "", "")
		require.Equal(t, 200, dryRes.Code, dryRes.Body.String())
		dry := decode[stmtImportResponse](t, dryRes)
		require.Len(t, dry.RowErrors, 1)
		require.Len(t, dry.PreviewLines, 2)
		require.Equal(t, "1234.56", dry.PreviewLines[0].Amount)
		require.Equal(t, "-15.00", dry.PreviewLines[1].Amount)
	})
}
