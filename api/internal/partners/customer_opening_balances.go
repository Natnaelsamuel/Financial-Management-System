package partners

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
)

type CustomerOpeningPreviewRow struct {
	Line           int      `json:"line"`
	CustomerCode   string   `json:"customer_code"`
	ExternalNumber string   `json:"external_number"`
	InvoiceDate    string   `json:"invoice_date"`
	DueDate        string   `json:"due_date"`
	Amount         string   `json:"amount"`
	Errors         []string `json:"errors"`
}

type CustomerOpeningPreview struct {
	OpeningDate string                      `json:"opening_date"`
	Total       string                      `json:"total"`
	CanImport   bool                        `json:"can_import"`
	Rows        []CustomerOpeningPreviewRow `json:"rows"`
}

type CustomerOpeningImportResult struct {
	OpeningDate string         `json:"opening_date"`
	Count       int            `json:"count"`
	Total       string         `json:"total"`
	Invoices    []SalesInvoice `json:"invoices"`
}

type CustomerOpeningCheck struct {
	OpeningInvoicesTotal  string   `json:"opening_invoices_total"`
	OpeningBalanceAR      string   `json:"opening_balance_ar"`
	Difference            string   `json:"difference"`
	Matches               bool     `json:"matches"`
	HasPostedOpeningEntry bool     `json:"has_posted_opening_entry"`
	Warnings              []string `json:"warnings"`
}

type parsedOpeningRow struct {
	line           int
	customer       partnerssql.CustomerRow
	externalNumber string
	invoiceDate    pgtype.Date
	dueDate        pgtype.Date
	amountNum      pgtype.Numeric
	amountCents    int64
}

func (s *Service) CheckCustomerOpeningBalances(ctx context.Context, identity auth.Identity) (CustomerOpeningCheck, error) {
	var result CustomerOpeningCheck
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		invTotal, err := partnerssql.New(tx).GetOpeningInvoicesTotal(ctx, identity.CompanyID)
		if err != nil {
			return err
		}
		arAmount, hasEntry, err := s.accounting.GetOpeningBalanceARAmountInTx(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		diff := subtractDecimals(invTotal, arAmount)
		matches := parseCentsString(diff) == 0
		warnings := []string{}
		if !matches {
			warnings = append(warnings, "Opening invoices total does not match the posted opening-balance accounts receivable amount")
		}
		result = CustomerOpeningCheck{
			OpeningInvoicesTotal:  invTotal,
			OpeningBalanceAR:      arAmount,
			Difference:            diff,
			Matches:               matches,
			HasPostedOpeningEntry: hasEntry,
			Warnings:              warnings,
		}
		return nil
	})
	return result, err
}

func (s *Service) ImportCustomerOpeningBalances(ctx context.Context, identity auth.Identity, openingDateStr, csvContent string, dryRun bool) (CustomerOpeningPreview, CustomerOpeningImportResult, error) {
	openingDate, err := parseDate(openingDateStr, "opening_date")
	if err != nil {
		return CustomerOpeningPreview{}, CustomerOpeningImportResult{}, err
	}
	rawRows, err := parseCustomerOpeningCSV(csvContent)
	if err != nil {
		return CustomerOpeningPreview{}, CustomerOpeningImportResult{}, err
	}

	if dryRun {
		var preview CustomerOpeningPreview
		err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
			var err error
			preview, _, err = s.validateOpeningRows(ctx, partnerssql.New(tx), identity.CompanyID, openingDate, rawRows)
			return err
		})
		return preview, CustomerOpeningImportResult{}, err
	}

	var imported CustomerOpeningImportResult
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		preview, validRows, err := s.validateOpeningRows(ctx, q, identity.CompanyID, openingDate, rawRows)
		if err != nil {
			return err
		}
		if !preview.CanImport {
			var details []map[string]any
			for _, r := range preview.Rows {
				for _, msg := range r.Errors {
					details = append(details, map[string]any{"line": r.Line, "message": msg})
				}
			}
			return httpapiErrorWithDetails("validation_failed", "Fix the CSV row errors before importing customer opening balances", details)
		}

		invoices := make([]SalesInvoice, 0, len(validRows))
		for _, r := range validRows {
			seq, err := s.accounting.NextNumber(ctx, tx, identity.CompanyID, "sales_invoice")
			if err != nil {
				return err
			}
			invNumber := fmt.Sprintf("INV-%06d", seq)
			row, err := q.CreateOpeningSalesInvoice(ctx, partnerssql.CreateOpeningSalesInvoiceParams{
				CompanyID: identity.CompanyID, CustomerID: r.customer.ID, InvoiceNumber: invNumber, NumberSeq: seq,
				InvoiceDate: r.invoiceDate, DueDate: r.dueDate, ExternalNumber: r.externalNumber,
				Total: r.amountNum, CreatedBy: identity.UserID,
			})
			if err != nil {
				return err
			}
			inv := salesInvoiceFrom(row, nil, nil)
			if err := recordInvoiceAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, "customer_opening_invoice_imported", inv.ID, nil, invoiceSnapshot(inv)); err != nil {
				return err
			}
			invoices = append(invoices, inv)
		}
		imported = CustomerOpeningImportResult{
			OpeningDate: openingDate.Format(time.DateOnly),
			Count:       len(invoices),
			Total:       preview.Total,
			Invoices:    invoices,
		}
		return nil
	})
	return CustomerOpeningPreview{}, imported, err
}

func (s *Service) validateOpeningRows(ctx context.Context, q *partnerssql.Queries, companyID uuid.UUID, openingDate time.Time, rawRows []csvOpeningRow) (CustomerOpeningPreview, []parsedOpeningRow, error) {
	preview := CustomerOpeningPreview{
		OpeningDate: openingDate.Format(time.DateOnly),
		CanImport:   true,
		Rows:        make([]CustomerOpeningPreviewRow, 0, len(rawRows)),
	}
	valid := make([]parsedOpeningRow, 0, len(rawRows))
	var totalCents int64
	seenExt := make(map[string]struct{}, len(rawRows))

	for _, r := range rawRows {
		rowOut := CustomerOpeningPreviewRow{
			Line:           r.line,
			CustomerCode:   r.customerCode,
			ExternalNumber: r.externalNumber,
			InvoiceDate:    r.invoiceDate,
			DueDate:        r.dueDate,
			Amount:         r.amount,
			Errors:         []string{},
		}

		cust, err := q.GetCustomerByCode(ctx, companyID, r.customerCode)
		hasCustomer := err == nil
		if errors.Is(err, pgx.ErrNoRows) {
			rowOut.Errors = append(rowOut.Errors, "Unknown customer code")
		} else if err != nil {
			return CustomerOpeningPreview{}, nil, err
		}

		if r.externalNumber == "" || utf8.RuneCountInString(r.externalNumber) > 100 || strings.ContainsRune(r.externalNumber, 0) {
			rowOut.Errors = append(rowOut.Errors, "Provide an external_number of up to 100 characters")
		} else if hasCustomer {
			key := cust.ID.String() + "|" + r.externalNumber
			if _, dup := seenExt[key]; dup {
				rowOut.Errors = append(rowOut.Errors, "Duplicate external_number for this customer in CSV")
			} else {
				seenExt[key] = struct{}{}
				exists, err := q.HasOpeningInvoiceExternalNumber(ctx, companyID, cust.ID, r.externalNumber)
				if err != nil {
					return CustomerOpeningPreview{}, nil, err
				}
				if exists {
					rowOut.Errors = append(rowOut.Errors, "Opening invoice with this external_number already exists for this customer")
				}
			}
		}

		invDate, err := parseDate(r.invoiceDate, "invoice_date")
		if err != nil {
			rowOut.Errors = append(rowOut.Errors, "Provide invoice_date in YYYY-MM-DD format")
		} else if invDate.After(openingDate) {
			rowOut.Errors = append(rowOut.Errors, "invoice_date must be on or before opening_date")
		}

		var dueDate time.Time
		if r.dueDate == "" {
			if err == nil && hasCustomer {
				dueDate = invDate.AddDate(0, 0, int(cust.PaymentTermsDays))
				rowOut.DueDate = dueDate.Format(time.DateOnly)
			}
		} else {
			d, derr := parseDate(r.dueDate, "due_date")
			if derr != nil {
				rowOut.Errors = append(rowOut.Errors, "Provide due_date in YYYY-MM-DD format")
			} else {
				dueDate = d
				if err == nil && dueDate.Before(invDate) {
					rowOut.Errors = append(rowOut.Errors, "due_date cannot be earlier than invoice_date")
				}
			}
		}

		amtRat, amtNum, amtErr := parsePositiveDecimal(r.amount, "amount", false)
		var amtCents int64
		if amtErr != nil || !isTwoDecimalOrLess(amtRat) {
			rowOut.Errors = append(rowOut.Errors, "Provide a positive decimal amount with up to 2 decimal places")
		} else {
			amtCents = roundHalfUpCents(amtRat)
			totalCents += amtCents
		}

		if len(rowOut.Errors) > 0 {
			preview.CanImport = false
		} else {
			valid = append(valid, parsedOpeningRow{
				line:           r.line,
				customer:       cust,
				externalNumber: r.externalNumber,
				invoiceDate:    pgtype.Date{Time: invDate, Valid: true},
				dueDate:        pgtype.Date{Time: dueDate, Valid: true},
				amountNum:      amtNum,
				amountCents:    amtCents,
			})
		}
		preview.Rows = append(preview.Rows, rowOut)
	}

	preview.Total = formatCents(totalCents)
	return preview, valid, nil
}

func isTwoDecimalOrLess(r *big.Rat) bool {
	scaled := new(big.Rat).Mul(r, big.NewRat(100, 1))
	return scaled.IsInt()
}

type csvOpeningRow struct {
	line           int
	customerCode   string
	externalNumber string
	invoiceDate    string
	dueDate        string
	amount         string
}

func parseCustomerOpeningCSV(content string) ([]csvOpeningRow, error) {
	if !utf8.ValidString(content) {
		return nil, problem("validation_failed", "CSV file must be valid UTF-8")
	}
	content = strings.TrimPrefix(content, "\ufeff")
	reader := csv.NewReader(strings.NewReader(content))
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return nil, problem("validation_failed", "CSV file is empty")
	}
	if err != nil {
		return nil, problem("validation_failed", "Provide a valid CSV file")
	}

	cols := make(map[string]int, len(header))
	for i, h := range header {
		cols[strings.ToLower(strings.TrimSpace(h))] = i
	}
	required := []string{"customer_code", "external_number", "invoice_date", "due_date", "amount"}
	for _, req := range required {
		if _, ok := cols[req]; !ok {
			return nil, problem("validation_failed", fmt.Sprintf("CSV header must include %s", req))
		}
	}

	var rows []csvOpeningRow
	lineNum := 1
	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		lineNum++
		if err != nil {
			return nil, problem("validation_failed", fmt.Sprintf("Invalid CSV syntax on line %d", lineNum))
		}
		if len(rec) != len(header) {
			return nil, problem("validation_failed", fmt.Sprintf("Wrong number of columns on line %d", lineNum))
		}
		rows = append(rows, csvOpeningRow{
			line:           lineNum,
			customerCode:   strings.TrimSpace(rec[cols["customer_code"]]),
			externalNumber: strings.TrimSpace(rec[cols["external_number"]]),
			invoiceDate:    strings.TrimSpace(rec[cols["invoice_date"]]),
			dueDate:        strings.TrimSpace(rec[cols["due_date"]]),
			amount:         strings.TrimSpace(rec[cols["amount"]]),
		})
		if len(rows) > 500 {
			return nil, problem("validation_failed", "CSV may contain at most 500 customer opening balance rows")
		}
	}
	if len(rows) == 0 {
		return nil, problem("validation_failed", "CSV must contain at least one data row")
	}
	return rows, nil
}

type detailedError struct {
	issue   Error
	details []map[string]any
}

func (e detailedError) Error() string { return e.issue.Message }
func (e detailedError) Unwrap() error { return e.issue }

func httpapiErrorWithDetails(code, message string, details []map[string]any) error {
	return detailedError{issue: problem(code, message), details: details}
}
