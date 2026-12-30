package banking

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

func (s *Service) ReconciliationPDF(ctx context.Context, identity auth.Identity, id uuid.UUID) ([]byte, string, error) {
	var rpt ReconciliationReport
	var companyName, baseCurrency string
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		var err error
		rpt, err = s.buildReconciliationReportInTx(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		companyName, baseCurrency, err = companyHeaderInfoInTx(ctx, tx, identity.CompanyID)
		return err
	})
	if err != nil {
		return nil, "", err
	}

	docNum := "DRAFT"
	filename := fmt.Sprintf("draft-reconciliation-%s.pdf", rpt.ReconciliationID.String()[:8])
	if rpt.ReconciliationNumber != nil && *rpt.ReconciliationNumber != "" {
		docNum = *rpt.ReconciliationNumber
		filename = *rpt.ReconciliationNumber + ".pdf"
	}

	pdf := newBankingPDF("Bank Reconciliation " + docNum)
	drawBankingHeader(pdf, companyName, "BANK RECONCILIATION", [][2]string{
		{"Reconciliation No", docNum},
		{"Status", strings.ToUpper(rpt.Status)},
		{"Bank Account", rpt.BankAccountName},
		{"Statement Date", rpt.StatementDate},
	})

	drawSummaryTable(pdf, "Summary", [][2]string{
		{"Beginning Balance", rpt.BeginningBalance + " " + baseCurrency},
		{fmt.Sprintf("Cleared Deposits (%d)", rpt.ClearedDepositsCount), rpt.ClearedDepositsTotal + " " + baseCurrency},
		{fmt.Sprintf("Cleared Payments (%d)", rpt.ClearedPaymentsCount), rpt.ClearedPaymentsTotal + " " + baseCurrency},
		{"Cleared Total", rpt.ClearedTotal + " " + baseCurrency},
		{"Cleared Balance", rpt.ClearedBalance + " " + baseCurrency},
		{"Statement Ending Balance", rpt.StatementEndingBalance + " " + baseCurrency},
	})

	drawOutstandingTable(pdf, "Outstanding Deposits", rpt.OutstandingDeposits, rpt.OutstandingDepositsTotal+" "+baseCurrency)
	drawOutstandingTable(pdf, "Outstanding Payments", rpt.OutstandingPayments, rpt.OutstandingPaymentsTotal+" "+baseCurrency)

	drawSummaryTable(pdf, "Reconciliation Proof", [][2]string{
		{"Total Outstanding Items", rpt.OutstandingTotal + " " + baseCurrency},
		{"Adjusted Ledger Balance", rpt.AdjustedLedgerBalance + " " + baseCurrency},
		{"Ledger Balance (as of statement date)", rpt.LedgerBalance + " " + baseCurrency},
		{"Proof Difference", rpt.ProofDifference + " " + baseCurrency},
	})

	drawSignatureLines(pdf, []string{"Prepared by", "Reviewed by", "Date"})
	switch rpt.Status {
	case "draft":
		drawWatermark(pdf, "DRAFT")
	case "undone":
		drawWatermark(pdf, "UNDONE")
	}

	data, err := renderBankingPDF(pdf)
	return data, safePDFFilename(filename), err
}

func (s *Service) BankTransactionPDF(ctx context.Context, identity auth.Identity, id uuid.UUID) ([]byte, string, error) {
	var txn BankTransaction
	var companyName, baseCurrency, fromName, counterLabel string
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		var err error
		txn, err = getBankTxn(ctx, tx, identity.CompanyID, id)
		if err != nil {
			return err
		}
		companyName, baseCurrency, err = companyHeaderInfoInTx(ctx, tx, identity.CompanyID)
		if err != nil {
			return err
		}
		acct, err := getBankAccount(ctx, tx, identity.CompanyID, txn.BankAccountID)
		if err != nil {
			return err
		}
		fromName = acct.Name
		if txn.Kind == "transfer" && txn.ToBankAccountID != nil {
			toAcct, err := getBankAccount(ctx, tx, identity.CompanyID, *txn.ToBankAccountID)
			if err != nil {
				return err
			}
			counterLabel = toAcct.Name
		} else if txn.CounterAcctID != nil {
			acctGL, err := s.accounting.GetAccountInTx(ctx, tx, identity.CompanyID, *txn.CounterAcctID)
			if err != nil {
				return err
			}
			counterLabel = acctGL.Code + " - " + acctGL.Name
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}

	docNum := "DRAFT"
	filename := fmt.Sprintf("draft-bank-transaction-%s.pdf", txn.ID.String()[:8])
	if txn.Number != nil && *txn.Number != "" {
		docNum = *txn.Number
		filename = *txn.Number + ".pdf"
	}

	title := "BANK " + strings.ToUpper(txn.Kind) + " VOUCHER"
	pdf := newBankingPDF(title + " " + docNum)
	meta := [][2]string{
		{"Voucher No", docNum},
		{"Kind", strings.ToUpper(txn.Kind)},
		{"Status", strings.ToUpper(txn.Status)},
		{"Date", txn.TxnDate},
		{"Bank Account", fromName},
		{"Counter Account", counterLabel},
		{"Amount", txn.Amount + " " + baseCurrency},
	}
	if txn.Reference != "" {
		meta = append(meta, [2]string{"Reference", txn.Reference})
	}
	if txn.Description != "" {
		meta = append(meta, [2]string{"Description", txn.Description})
	}
	if txn.VoidReason != nil && *txn.VoidReason != "" {
		meta = append(meta, [2]string{"Void Reason", *txn.VoidReason})
	}

	drawBankingHeader(pdf, companyName, title, meta)
	drawSignatureLines(pdf, []string{"Prepared by", "Approved by", "Received by"})
	switch txn.Status {
	case "draft":
		drawWatermark(pdf, "DRAFT")
	case "void":
		drawWatermark(pdf, "VOID")
	}

	data, err := renderBankingPDF(pdf)
	return data, safePDFFilename(filename), err
}

func (s *Service) BankRegisterPDF(ctx context.Context, identity auth.Identity, bankAccountID uuid.UUID, fromDate, toDate *time.Time) ([]byte, string, error) {
	var acct BankAccount
	var rpt BankRegisterReport
	var companyName, baseCurrency string
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead
	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		var err error
		rpt, acct, err = s.buildBankRegisterInTx(ctx, tx, identity.CompanyID, bankAccountID, fromDate, toDate, "all", 1, 0, false)
		if err != nil {
			return err
		}
		companyName, baseCurrency, err = companyHeaderInfoInTx(ctx, tx, identity.CompanyID)
		return err
	})
	if err != nil {
		return nil, "", err
	}

	period := "All posted dates"
	if rpt.From != nil || rpt.To != nil {
		f, t := "Start", "Latest"
		if rpt.From != nil {
			f = *rpt.From
		}
		if rpt.To != nil {
			t = *rpt.To
		}
		period = f + " to " + t
	}

	pdf := newBankingPDF("Bank Register " + acct.Name)
	drawBankingHeader(pdf, companyName, "BANK ACCOUNT REGISTER", [][2]string{
		{"Account", acct.Name},
		{"Period", period},
		{"Opening Balance", rpt.OpeningBalance + " " + baseCurrency},
		{"Closing Balance", rpt.ClosingBalance + " " + baseCurrency},
	})

	pdf.Ln(4)
	pdf.SetFont("Helvetica", "B", 8)
	pdf.SetFillColor(238, 242, 240)
	pdf.CellFormat(20, 7, "Date", "1", 0, "L", true, 0, "")
	pdf.CellFormat(24, 7, "Number", "1", 0, "L", true, 0, "")
	pdf.CellFormat(56, 7, "Description", "1", 0, "L", true, 0, "")
	pdf.CellFormat(24, 7, "Source", "1", 0, "L", true, 0, "")
	pdf.CellFormat(24, 7, "Amount", "1", 0, "R", true, 0, "")
	pdf.CellFormat(24, 7, "Balance", "1", 0, "R", true, 0, "")
	pdf.CellFormat(18, 7, "Cleared", "1", 1, "C", true, 0, "")

	pdf.SetFont("Helvetica", "", 8)
	for _, it := range rpt.Items {
		cleared := "No"
		if it.Cleared {
			cleared = "Yes"
			if it.ReconciliationNumber != nil {
				cleared = *it.ReconciliationNumber
			}
		}
		pdf.CellFormat(20, 6, it.Date, "1", 0, "L", false, 0, "")
		pdf.CellFormat(24, 6, truncateASCII(it.Number, 14), "1", 0, "L", false, 0, "")
		pdf.CellFormat(56, 6, truncateASCII(it.Description, 34), "1", 0, "L", false, 0, "")
		pdf.CellFormat(24, 6, truncateASCII(it.Source, 14), "1", 0, "L", false, 0, "")
		pdf.CellFormat(24, 6, it.SignedAmount, "1", 0, "R", false, 0, "")
		pdf.CellFormat(24, 6, it.RunningBalance, "1", 0, "R", false, 0, "")
		pdf.CellFormat(18, 6, truncateASCII(cleared, 10), "1", 1, "C", false, 0, "")
	}

	filename := fmt.Sprintf("register-%s.pdf", acct.ID.String()[:8])
	data, err := renderBankingPDF(pdf)
	return data, safePDFFilename(filename), err
}

func companyHeaderInfoInTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (string, string, error) {
	var name, currency string
	err := tx.QueryRow(ctx, `SELECT name, base_currency FROM company.companies WHERE id = $1`, companyID).Scan(&name, &currency)
	return name, currency, err
}

func newBankingPDF(title string) *fpdf.Fpdf {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetTitle(title, false)
	pdf.SetMargins(10, 12, 10)
	pdf.AddPage()
	return pdf
}

func drawBankingHeader(pdf *fpdf.Fpdf, companyName, title string, meta [][2]string) {
	pdf.SetFont("Helvetica", "B", 14)
	pdf.CellFormat(0, 8, toLatin(companyName), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 12)
	pdf.CellFormat(0, 7, toLatin(title), "", 1, "L", false, 0, "")
	pdf.Ln(3)
	for _, pair := range meta {
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(42, 6, toLatin(pair[0])+":", "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(0, 6, toLatin(pair[1]), "", 1, "L", false, 0, "")
	}
	pdf.Ln(3)
}

func drawSummaryTable(pdf *fpdf.Fpdf, heading string, rows [][2]string) {
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(0, 7, toLatin(heading), "", 1, "L", false, 0, "")
	for _, pair := range rows {
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(120, 6, toLatin(pair[0]), "1", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(70, 6, toLatin(pair[1]), "1", 1, "R", false, 0, "")
	}
	pdf.Ln(4)
}

func drawOutstandingTable(pdf *fpdf.Fpdf, heading string, items []OutstandingItem, total string) {
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(0, 7, toLatin(heading), "", 1, "L", false, 0, "")
	if len(items) == 0 {
		pdf.SetFont("Helvetica", "I", 9)
		pdf.CellFormat(0, 6, "None", "", 1, "L", false, 0, "")
		pdf.Ln(3)
		return
	}
	pdf.SetFont("Helvetica", "B", 8)
	pdf.SetFillColor(238, 242, 240)
	pdf.CellFormat(24, 6, "Date", "1", 0, "L", true, 0, "")
	pdf.CellFormat(32, 6, "Number", "1", 0, "L", true, 0, "")
	pdf.CellFormat(94, 6, "Description", "1", 0, "L", true, 0, "")
	pdf.CellFormat(40, 6, "Amount", "1", 1, "R", true, 0, "")

	pdf.SetFont("Helvetica", "", 8)
	for _, it := range items {
		pdf.CellFormat(24, 6, it.Date, "1", 0, "L", false, 0, "")
		pdf.CellFormat(32, 6, truncateASCII(it.Number, 18), "1", 0, "L", false, 0, "")
		pdf.CellFormat(94, 6, truncateASCII(it.Description, 56), "1", 0, "L", false, 0, "")
		pdf.CellFormat(40, 6, it.SignedAmount, "1", 1, "R", false, 0, "")
	}
	pdf.SetFont("Helvetica", "B", 8)
	pdf.CellFormat(150, 6, "Total", "1", 0, "R", false, 0, "")
	pdf.CellFormat(40, 6, toLatin(total), "1", 1, "R", false, 0, "")
	pdf.Ln(4)
}

func drawSignatureLines(pdf *fpdf.Fpdf, labels []string) {
	pdf.Ln(10)
	colW := 190.0 / float64(len(labels))
	pdf.SetFont("Helvetica", "", 9)
	for range labels {
		pdf.CellFormat(colW, 6, "______________________", "", 0, "C", false, 0, "")
	}
	pdf.Ln(6)
	for _, label := range labels {
		pdf.CellFormat(colW, 5, toLatin(label), "", 0, "C", false, 0, "")
	}
	pdf.Ln(4)
}

func drawWatermark(pdf *fpdf.Fpdf, text string) {
	pageCount := pdf.PageCount()
	for p := 1; p <= pageCount; p++ {
		pdf.SetPage(p)
		pdf.SetFont("Helvetica", "B", 54)
		pdf.SetTextColor(215, 215, 215)
		pdf.TransformBegin()
		pdf.TransformRotate(35, 105, 150)
		pdf.SetXY(35, 135)
		pdf.CellFormat(140, 20, toLatin(text), "", 0, "C", false, 0, "")
		pdf.TransformEnd()
		pdf.SetTextColor(0, 0, 0)
	}
}

func renderBankingPDF(pdf *fpdf.Fpdf) ([]byte, error) {
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func safePDFFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "document.pdf"
	}
	return out
}

func toLatin(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0x20 && r <= 0x7E {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func truncateASCII(s string, maxLen int) string {
	clean := toLatin(s)
	if len(clean) <= maxLen {
		return clean
	}
	if maxLen <= 3 {
		return clean[:maxLen]
	}
	return clean[:maxLen-3] + "..."
}

func (h *Handler) respondPDF(w http.ResponseWriter, r *http.Request, data []byte, filename string, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
