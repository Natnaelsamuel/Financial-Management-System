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

type VendorOpeningPreviewRow struct {
	Line           int      `json:"line"`
	VendorCode     string   `json:"vendor_code"`
	ExternalNumber string   `json:"external_number"`
	BillDate       string   `json:"bill_date"`
	DueDate        string   `json:"due_date"`
	Amount         string   `json:"amount"`
	Errors         []string `json:"errors"`
}

type VendorOpeningPreview struct {
	OpeningDate string                    `json:"opening_date"`
	Total       string                    `json:"total"`
	CanImport   bool                      `json:"can_import"`
	Rows        []VendorOpeningPreviewRow `json:"rows"`
}

type VendorOpeningImportResult struct {
	OpeningDate string         `json:"opening_date"`
	Count       int            `json:"count"`
	Total       string         `json:"total"`
	Bills       []PurchaseBill `json:"bills"`
}

type VendorOpeningCheck struct {
	OpeningBillsTotal     string   `json:"opening_bills_total"`
	OpeningBalanceAP      string   `json:"opening_balance_ap"`
	Difference            string   `json:"difference"`
	Matches               bool     `json:"matches"`
	HasPostedOpeningEntry bool     `json:"has_posted_opening_entry"`
	Warnings              []string `json:"warnings"`
}

type parsedVendorOpeningRow struct {
	vendor         partnerssql.PartnersVendor
	externalNumber string
	billDate       pgtype.Date
	dueDate        pgtype.Date
	amountNum      pgtype.Numeric
	amountCents    int64
}

func (s *Service) CheckVendorOpeningBalances(ctx context.Context, identity auth.Identity) (VendorOpeningCheck, error) {
	var result VendorOpeningCheck
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		billTotal, err := partnerssql.New(tx).GetOpeningPurchaseBillsTotal(ctx, identity.CompanyID)
		if err != nil {
			return err
		}
		apAmount, hasEntry, err := s.accounting.GetOpeningBalanceAPAmountInTx(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		diff := subtractDecimals(billTotal, apAmount)
		matches := parseCentsString(diff) == 0
		warnings := []string{}
		if !matches {
			warnings = append(warnings, "Opening bills total does not match the posted opening-balance accounts payable amount")
		}
		result = VendorOpeningCheck{
			OpeningBillsTotal:     billTotal,
			OpeningBalanceAP:      apAmount,
			Difference:            diff,
			Matches:               matches,
			HasPostedOpeningEntry: hasEntry,
			Warnings:              warnings,
		}
		return nil
	})
	return result, err
}

func (s *Service) ImportVendorOpeningBalances(ctx context.Context, identity auth.Identity, openingDateStr, csvContent string, dryRun bool) (VendorOpeningPreview, VendorOpeningImportResult, error) {
	openingDate, err := parseDate(openingDateStr, "opening_date")
	if err != nil {
		return VendorOpeningPreview{}, VendorOpeningImportResult{}, err
	}
	rawRows, err := parseVendorOpeningCSV(csvContent)
	if err != nil {
		return VendorOpeningPreview{}, VendorOpeningImportResult{}, err
	}

	if dryRun {
		var preview VendorOpeningPreview
		err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
			var err error
			preview, _, err = validateVendorOpeningRows(ctx, partnerssql.New(tx), identity.CompanyID, openingDate, rawRows)
			return err
		})
		return preview, VendorOpeningImportResult{}, err
	}

	var imported VendorOpeningImportResult
	err = s.companies.WithAdminTx(ctx, identity, func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		preview, validRows, err := validateVendorOpeningRows(ctx, q, identity.CompanyID, openingDate, rawRows)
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
			return httpapiErrorWithDetails("validation_failed", "Fix the CSV row errors before importing vendor opening balances", details)
		}

		bills := make([]PurchaseBill, 0, len(validRows))
		for _, r := range validRows {
			seq, err := s.accounting.NextNumber(ctx, tx, identity.CompanyID, "purchase_bill")
			if err != nil {
				return err
			}
			billNumber := fmt.Sprintf("BILL-%06d", seq)
			row, err := q.CreateOpeningPurchaseBill(ctx, partnerssql.CreateOpeningPurchaseBillParams{
				CompanyID: identity.CompanyID, VendorID: r.vendor.ID, BillNumber: billNumber, NumberSeq: seq,
				VendorInvoiceNumber: r.externalNumber, BillDate: r.billDate, DueDate: r.dueDate,
				Total: r.amountNum, CreatedBy: identity.UserID,
			})
			if err != nil {
				return mapPurchaseBillWriteError(err)
			}
			bill := purchaseBillFrom(row, nil)
			if err := recordBillAudit(ctx, tx, identity.CompanyID, identity.UserID, company.Admin, "vendor_opening_bill_imported", bill.ID, nil, billSnapshot(bill)); err != nil {
				return err
			}
			bills = append(bills, bill)
		}
		imported = VendorOpeningImportResult{
			OpeningDate: openingDate.Format(time.DateOnly),
			Count:       len(bills),
			Total:       preview.Total,
			Bills:       bills,
		}
		return nil
	})
	return VendorOpeningPreview{}, imported, err
}

func validateVendorOpeningRows(ctx context.Context, q *partnerssql.Queries, companyID uuid.UUID, openingDate time.Time, rawRows []csvVendorOpeningRow) (VendorOpeningPreview, []parsedVendorOpeningRow, error) {
	preview := VendorOpeningPreview{
		OpeningDate: openingDate.Format(time.DateOnly),
		CanImport:   true,
		Rows:        make([]VendorOpeningPreviewRow, 0, len(rawRows)),
	}
	valid := make([]parsedVendorOpeningRow, 0, len(rawRows))
	var totalCents int64
	seenExt := make(map[string]struct{}, len(rawRows))

	for _, r := range rawRows {
		rowOut := VendorOpeningPreviewRow{
			Line:           r.line,
			VendorCode:     r.vendorCode,
			ExternalNumber: r.externalNumber,
			BillDate:       r.billDate,
			DueDate:        r.dueDate,
			Amount:         r.amount,
			Errors:         []string{},
		}

		vend, err := q.GetVendorByCode(ctx, companyID, r.vendorCode)
		hasVendor := err == nil
		if errors.Is(err, pgx.ErrNoRows) {
			rowOut.Errors = append(rowOut.Errors, "Unknown vendor code")
		} else if err != nil {
			return VendorOpeningPreview{}, nil, err
		}

		if r.externalNumber == "" || utf8.RuneCountInString(r.externalNumber) > 100 || strings.ContainsRune(r.externalNumber, 0) {
			rowOut.Errors = append(rowOut.Errors, "Provide an external_number of up to 100 characters")
		} else if hasVendor {
			key := vend.ID.String() + "|" + strings.ToLower(r.externalNumber)
			if _, dup := seenExt[key]; dup {
				rowOut.Errors = append(rowOut.Errors, "Duplicate external_number for this vendor in CSV")
			} else {
				seenExt[key] = struct{}{}
				exists, err := q.HasDuplicateVendorInvoiceNumber(ctx, partnerssql.HasDuplicateVendorInvoiceNumberParams{
					CompanyID: companyID, VendorID: vend.ID, VendorInvoiceNumber: r.externalNumber,
				})
				if err != nil {
					return VendorOpeningPreview{}, nil, err
				}
				if exists {
					rowOut.Errors = append(rowOut.Errors, "A bill with this external_number already exists for this vendor")
				}
			}
		}

		billDate, dateErr := parseDate(r.billDate, "bill_date")
		if dateErr != nil {
			rowOut.Errors = append(rowOut.Errors, dateErr.Error())
		} else if billDate.After(openingDate) {
			rowOut.Errors = append(rowOut.Errors, "bill_date must be on or before opening_date")
		}

		var dueDate time.Time
		if r.dueDate == "" {
			if dateErr == nil && hasVendor {
				dueDate = billDate.AddDate(0, 0, int(vend.PaymentTermsDays))
				rowOut.DueDate = dueDate.Format(time.DateOnly)
			}
		} else {
			var dueErr error
			dueDate, dueErr = parseDate(r.dueDate, "due_date")
			if dueErr != nil {
				rowOut.Errors = append(rowOut.Errors, dueErr.Error())
			} else if dateErr == nil && dueDate.Before(billDate) {
				rowOut.Errors = append(rowOut.Errors, "due_date cannot be earlier than bill_date")
			}
		}

		amtRat, amtNum, amtErr := parsePositiveDecimal(r.amount, "amount", false)
		var amtCents int64
		if amtErr != nil {
			rowOut.Errors = append(rowOut.Errors, amtErr.Error())
		} else {
			amtCents = roundHalfUpCents(amtRat)
			if amtCents <= 0 {
				rowOut.Errors = append(rowOut.Errors, "Amount must be greater than zero")
			}
		}

		if len(rowOut.Errors) > 0 {
			preview.CanImport = false
		} else {
			totalCents += amtCents
			valid = append(valid, parsedVendorOpeningRow{
				vendor:         vend,
				externalNumber: r.externalNumber,
				billDate:       pgtype.Date{Time: billDate, Valid: true},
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

type csvVendorOpeningRow struct {
	line           int
	vendorCode     string
	externalNumber string
	billDate       string
	dueDate        string
	amount         string
}

func parseVendorOpeningCSV(content string) ([]csvVendorOpeningRow, error) {
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return nil, fieldProblem("validation_failed", "CSV must be valid UTF-8 text", "file")
	}
	content = strings.TrimPrefix(content, "\ufeff")
	reader := csv.NewReader(strings.NewReader(content))
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return nil, fieldProblem("validation_failed", "CSV header row is required", "file")
	}
	if err != nil {
		return nil, fieldProblem("validation_failed", "Provide a valid CSV file", "file")
	}
	colIdx := make(map[string]int, len(header))
	for i, h := range header {
		colIdx[strings.TrimSpace(h)] = i
	}
	for _, required := range []string{"vendor_code", "external_number", "bill_date", "due_date", "amount"} {
		if _, ok := colIdx[required]; !ok {
			return nil, fieldProblem("validation_failed", "CSV must include vendor_code, external_number, bill_date, due_date, and amount columns", "file")
		}
	}

	var rows []csvVendorOpeningRow
	line := 1
	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fieldProblem("validation_failed", fmt.Sprintf("CSV syntax error on line %d", line+1), "file")
		}
		line++
		if len(rec) != len(header) {
			return nil, fieldProblem("validation_failed", fmt.Sprintf("CSV line %d must have %d columns", line, len(header)), "file")
		}
		rows = append(rows, csvVendorOpeningRow{
			line:           line,
			vendorCode:     strings.TrimSpace(rec[colIdx["vendor_code"]]),
			externalNumber: strings.TrimSpace(rec[colIdx["external_number"]]),
			billDate:       strings.TrimSpace(rec[colIdx["bill_date"]]),
			dueDate:        strings.TrimSpace(rec[colIdx["due_date"]]),
			amount:         strings.TrimSpace(rec[colIdx["amount"]]),
		})
		if len(rows) > 200 {
			return nil, fieldProblem("validation_failed", "CSV may contain at most 200 rows", "file")
		}
	}
	if len(rows) == 0 {
		return nil, fieldProblem("validation_failed", "CSV must contain at least 1 row", "file")
	}
	// Verify math/big is used for any future precision checks; unused import guard not needed as roundHalfUpCents handles big.Rat.
	_ = big.NewRat
	return rows, nil
}
