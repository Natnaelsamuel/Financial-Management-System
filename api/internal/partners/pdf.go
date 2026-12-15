package partners

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
	"github.com/jackc/pgx/v5"
)

func (s *Service) SalesInvoicePDF(ctx context.Context, identity auth.Identity, id uuid.UUID) ([]byte, string, error) {
	inv, err := s.GetSalesInvoice(ctx, identity, id)
	if err != nil {
		return nil, "", err
	}
	cust, err := s.GetCustomer(ctx, identity, inv.CustomerID)
	if err != nil {
		return nil, "", err
	}
	membership, err := s.companies.Membership(ctx, identity)
	if err != nil {
		return nil, "", err
	}
	rateLabels, err := s.loadTaxRateLabels(ctx, identity, invoiceTaxIDs(inv.Lines))
	if err != nil {
		return nil, "", err
	}

	docNum := "DRAFT"
	filename := fmt.Sprintf("draft-sales-invoice-%s.pdf", inv.ID.String()[:8])
	if inv.InvoiceNumber != nil && *inv.InvoiceNumber != "" {
		docNum = *inv.InvoiceNumber
		filename = *inv.InvoiceNumber + ".pdf"
	}

	pdf := newDocPDF("Sales Invoice " + docNum)
	meta := [][2]string{
		{"Invoice No", docNum},
		{"Status", strings.ToUpper(inv.Status)},
		{"Invoice Date", inv.InvoiceDate},
		{"Due Date", inv.DueDate},
	}
	if inv.ExternalNumber != nil && *inv.ExternalNumber != "" {
		meta = append(meta, [2]string{"External No", *inv.ExternalNumber})
	}
	if inv.Reference != "" {
		meta = append(meta, [2]string{"Reference", inv.Reference})
	}

	drawDocumentHeader(pdf, membership.Company, cust, "SALES INVOICE", meta)
	drawInvoiceLinesTable(pdf, inv.Lines, inv.IsOpening, inv.Total)
	drawVATSummary(pdf, vatSummaryRows(inv.Lines, rateLabels))
	drawTotalsBlock(pdf, [][2]string{
		{"Subtotal", inv.Subtotal + " " + membership.Company.BaseCurrency},
		{"VAT Total", inv.VATTotal + " " + membership.Company.BaseCurrency},
		{"Grand Total", inv.Total + " " + membership.Company.BaseCurrency},
	})
	if inv.Notes != "" {
		drawNotesBlock(pdf, "Notes", inv.Notes)
	}
	drawDocumentWatermark(pdf, inv.Status)

	data, err := renderPDFBytes(pdf)
	return data, safePDFFilename(filename), err
}

func (s *Service) CreditNotePDF(ctx context.Context, identity auth.Identity, id uuid.UUID) ([]byte, string, error) {
	cn, err := s.GetCreditNote(ctx, identity, id)
	if err != nil {
		return nil, "", err
	}
	cust, err := s.GetCustomer(ctx, identity, cn.CustomerID)
	if err != nil {
		return nil, "", err
	}
	membership, err := s.companies.Membership(ctx, identity)
	if err != nil {
		return nil, "", err
	}
	rateLabels, err := s.loadTaxRateLabels(ctx, identity, invoiceTaxIDs(cn.Lines))
	if err != nil {
		return nil, "", err
	}

	docNum := "DRAFT"
	filename := fmt.Sprintf("draft-credit-note-%s.pdf", cn.ID.String()[:8])
	if cn.CreditNoteNumber != nil && *cn.CreditNoteNumber != "" {
		docNum = *cn.CreditNoteNumber
		filename = *cn.CreditNoteNumber + ".pdf"
	}

	pdf := newDocPDF("Credit Note " + docNum)
	meta := [][2]string{
		{"Credit Note No", docNum},
		{"Status", strings.ToUpper(cn.Status)},
		{"Date", cn.CreditNoteDate},
		{"Reason", cn.Reason},
	}
	if cn.Reference != "" {
		meta = append(meta, [2]string{"Reference", cn.Reference})
	}

	drawDocumentHeader(pdf, membership.Company, cust, "CREDIT NOTE", meta)
	drawInvoiceLinesTable(pdf, cn.Lines, false, cn.Total)
	drawVATSummary(pdf, vatSummaryRows(cn.Lines, rateLabels))
	drawTotalsBlock(pdf, [][2]string{
		{"Subtotal", cn.Subtotal + " " + membership.Company.BaseCurrency},
		{"VAT Total", cn.VATTotal + " " + membership.Company.BaseCurrency},
		{"Grand Total", cn.Total + " " + membership.Company.BaseCurrency},
	})
	if cn.Notes != "" {
		drawNotesBlock(pdf, "Notes", cn.Notes)
	}
	drawDocumentWatermark(pdf, cn.Status)

	data, err := renderPDFBytes(pdf)
	return data, safePDFFilename(filename), err
}

func (s *Service) ReceiptPDF(ctx context.Context, identity auth.Identity, id uuid.UUID) ([]byte, string, error) {
	rct, err := s.GetReceipt(ctx, identity, id)
	if err != nil {
		return nil, "", err
	}
	cust, err := s.GetCustomer(ctx, identity, rct.CustomerID)
	if err != nil {
		return nil, "", err
	}
	membership, err := s.companies.Membership(ctx, identity)
	if err != nil {
		return nil, "", err
	}

	docNum := "DRAFT"
	filename := fmt.Sprintf("draft-receipt-%s.pdf", rct.ID.String()[:8])
	if rct.ReceiptNumber != nil && *rct.ReceiptNumber != "" {
		docNum = *rct.ReceiptNumber
		filename = *rct.ReceiptNumber + ".pdf"
	}

	pdf := newDocPDF("Receipt " + docNum)
	meta := [][2]string{
		{"Receipt No", docNum},
		{"Status", strings.ToUpper(rct.Status)},
		{"Receipt Date", rct.ReceiptDate},
		{"Payment Method", strings.ToUpper(rct.PaymentMethod)},
	}
	if rct.Reference != "" {
		meta = append(meta, [2]string{"Reference", rct.Reference})
	}

	drawDocumentHeader(pdf, membership.Company, cust, "CUSTOMER RECEIPT", meta)
	drawTable(pdf,
		[]string{"Invoice", "Applied On", "Status", "Amount"},
		[]float64{65, 40, 35, 50},
		[]string{"L", "L", "L", "R"},
		receiptAllocTableRows(rct.Allocations),
	)
	drawTotalsBlock(pdf, [][2]string{
		{"Amount Received", rct.AmountReceived + " " + membership.Company.BaseCurrency},
		{"Withholding Tax", rct.WithholdingAmount + " " + membership.Company.BaseCurrency},
		{"Total Settled", rct.TotalSettled + " " + membership.Company.BaseCurrency},
		{"Unapplied Amount", rct.UnappliedAmount + " " + membership.Company.BaseCurrency},
	})
	if rct.Notes != "" {
		drawNotesBlock(pdf, "Notes", rct.Notes)
	}
	drawDocumentWatermark(pdf, rct.Status)

	data, err := renderPDFBytes(pdf)
	return data, safePDFFilename(filename), err
}

func (s *Service) CustomerStatementPDF(ctx context.Context, identity auth.Identity, customerID uuid.UUID, from, to *time.Time) ([]byte, string, error) {
	stmt, err := s.CustomerStatement(ctx, identity, customerID, from, to)
	if err != nil {
		return nil, "", err
	}
	cust, err := s.GetCustomer(ctx, identity, customerID)
	if err != nil {
		return nil, "", err
	}
	membership, err := s.companies.Membership(ctx, identity)
	if err != nil {
		return nil, "", err
	}

	periodLabel := "All dates"
	if stmt.From != "" || stmt.To != "" {
		fromLbl, toLbl := stmt.From, stmt.To
		if fromLbl == "" {
			fromLbl = "Beginning"
		}
		if toLbl == "" {
			toLbl = "Present"
		}
		periodLabel = fromLbl + " to " + toLbl
	}

	pdf := newDocPDF("Customer Statement " + cust.Code)
	meta := [][2]string{
		{"Customer Code", cust.Code},
		{"Period", periodLabel},
		{"Currency", membership.Company.BaseCurrency},
		{"Opening Balance", stmt.OpeningBalance},
	}
	drawDocumentHeader(pdf, membership.Company, cust, "CUSTOMER STATEMENT", meta)

	rows := make([][]string, 0, len(stmt.Lines))
	for _, l := range stmt.Lines {
		rows = append(rows, []string{
			l.Date,
			strings.ReplaceAll(l.Type, "_", " "),
			l.DocumentNumber,
			l.Debit,
			l.Credit,
			l.RunningBalance,
		})
	}
	drawTable(pdf,
		[]string{"Date", "Type", "Document", "Debit", "Credit", "Balance"},
		[]float64{26, 30, 44, 30, 30, 30},
		[]string{"L", "L", "L", "R", "R", "R"},
		rows,
	)
	drawTotalsBlock(pdf, [][2]string{
		{"Opening Balance", stmt.OpeningBalance + " " + membership.Company.BaseCurrency},
		{"Closing Balance", stmt.ClosingBalance + " " + membership.Company.BaseCurrency},
	})

	data, err := renderPDFBytes(pdf)
	return data, safePDFFilename("statement-" + cust.Code + ".pdf"), err
}

func (s *Service) loadTaxRateLabels(ctx context.Context, identity auth.Identity, ids []uuid.UUID) (map[uuid.UUID]accounting.TaxRate, error) {
	labels := make(map[uuid.UUID]accounting.TaxRate, len(ids))
	if len(ids) == 0 {
		return labels, nil
	}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		for _, id := range ids {
			if _, ok := labels[id]; ok {
				continue
			}
			tr, err := s.accounting.GetTaxRateInTx(ctx, tx, identity.CompanyID, id)
			if err != nil {
				return err
			}
			labels[id] = tr
		}
		return nil
	})
	return labels, err
}

func invoiceTaxIDs(lines []SalesInvoiceLine) []uuid.UUID {
	var ids []uuid.UUID
	for _, l := range lines {
		if l.TaxRateID != nil {
			ids = append(ids, *l.TaxRateID)
		}
	}
	return ids
}

type vatSummaryRow struct {
	label  string
	net    string
	vat    string
	netVal int64
	vatVal int64
}

func vatSummaryRows(lines []SalesInvoiceLine, rates map[uuid.UUID]accounting.TaxRate) []vatSummaryRow {
	type key struct {
		id  string
		lbl string
	}
	acc := map[key]*vatSummaryRow{}
	for _, l := range lines {
		k := key{id: "", lbl: "No VAT (0.00%)"}
		if l.TaxRateID != nil {
			k.id = l.TaxRateID.String()
			if tr, ok := rates[*l.TaxRateID]; ok {
				k.lbl = fmt.Sprintf("%s (%s%%)", tr.Name, tr.Rate)
			} else {
				k.lbl = "Tax Rate"
			}
		}
		entry, ok := acc[k]
		if !ok {
			entry = &vatSummaryRow{label: k.lbl}
			acc[k] = entry
		}
		entry.netVal += parseCentsString(l.LineNet)
		entry.vatVal += parseCentsString(l.VATAmount)
	}
	out := make([]vatSummaryRow, 0, len(acc))
	for _, row := range acc {
		row.net = formatCents(row.netVal)
		row.vat = formatCents(row.vatVal)
		out = append(out, *row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].label < out[j].label })
	return out
}

func receiptAllocTableRows(allocs []Allocation) [][]string {
	if len(allocs) == 0 {
		return [][]string{{"No allocations", "-", "-", "0.00"}}
	}
	rows := make([][]string, 0, len(allocs))
	for _, a := range allocs {
		applied := a.AppliedOn
		if applied == "" {
			applied = "-"
		}
		rows = append(rows, []string{a.InvoiceID.String()[:8], applied, a.Status, a.Amount})
	}
	return rows
}

func newDocPDF(title string) *fpdf.Fpdf {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetTitle(latinText(title), true)
	pdf.SetMargins(10, 12, 10)
	pdf.SetAutoPageBreak(true, 14)
	pdf.AddPage()
	return pdf
}

func drawDocumentHeader(pdf *fpdf.Fpdf, comp company.Company, cust Customer, docTitle string, meta [][2]string) {
	pdf.SetFont("Helvetica", "B", 15)
	pdf.CellFormat(110, 8, latinText(comp.Name), "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 14)
	pdf.CellFormat(80, 8, latinText(docTitle), "", 1, "R", false, 0, "")

	pdf.SetFont("Helvetica", "", 9)
	if comp.TIN != "" {
		pdf.CellFormat(110, 5, latinText("TIN: "+comp.TIN), "", 1, "L", false, 0, "")
	}
	if comp.Address != "" {
		pdf.MultiCell(110, 5, latinText(comp.Address), "", "L", false)
	}
	pdf.Ln(4)

	startY := pdf.GetY()
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(95, 6, "Bill To", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	pdf.CellFormat(95, 5, latinText(fmt.Sprintf("%s (%s)", cust.Name, cust.Code)), "", 1, "L", false, 0, "")
	if cust.TIN != "" {
		pdf.CellFormat(95, 5, latinText("TIN: "+cust.TIN), "", 1, "L", false, 0, "")
	}
	if cust.Address != "" {
		pdf.MultiCell(95, 5, latinText(cust.Address), "", "L", false)
	}
	leftEndY := pdf.GetY()

	pdf.SetY(startY)
	for _, pair := range meta {
		pdf.SetX(110)
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(35, 5, latinText(pair[0]+":"), "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(55, 5, latinText(pair[1]), "", 1, "R", false, 0, "")
	}
	if pdf.GetY() < leftEndY {
		pdf.SetY(leftEndY)
	}
	pdf.Ln(5)
}

func drawInvoiceLinesTable(pdf *fpdf.Fpdf, lines []SalesInvoiceLine, isOpening bool, openingTotal string) {
	rows := make([][]string, 0, len(lines))
	if isOpening && len(lines) == 0 {
		rows = append(rows, []string{"Opening balance", "1", openingTotal, openingTotal, "0.00", openingTotal})
	} else {
		for _, l := range lines {
			rows = append(rows, []string{l.Description, l.Quantity, l.UnitPrice, l.LineNet, l.VATAmount, l.LineTotal})
		}
	}
	drawTable(pdf,
		[]string{"Description", "Qty", "Price", "Net", "VAT", "Total"},
		[]float64{70, 20, 25, 25, 22, 28},
		[]string{"L", "R", "R", "R", "R", "R"},
		rows,
	)
}

func drawVATSummary(pdf *fpdf.Fpdf, rows []vatSummaryRow) {
	if len(rows) == 0 {
		return
	}
	tableRows := make([][]string, 0, len(rows))
	for _, r := range rows {
		tableRows = append(tableRows, []string{r.label, r.net, r.vat})
	}
	pdf.Ln(2)
	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(190, 6, "VAT Summary", "", 1, "L", false, 0, "")
	drawTable(pdf,
		[]string{"Tax Rate", "Taxable Net", "VAT Amount"},
		[]float64{100, 45, 45},
		[]string{"L", "R", "R"},
		tableRows,
	)
}

func drawTable(pdf *fpdf.Fpdf, headers []string, widths []float64, aligns []string, rows [][]string) {
	pdf.SetFillColor(240, 242, 245)
	pdf.SetFont("Helvetica", "B", 9)
	for i, h := range headers {
		pdf.CellFormat(widths[i], 7, latinText(h), "1", 0, aligns[i], true, 0, "")
	}
	pdf.Ln(-1)

	pdf.SetFont("Helvetica", "", 9)
	for _, row := range rows {
		for i, col := range row {
			pdf.CellFormat(widths[i], 6, latinText(col), "1", 0, aligns[i], false, 0, "")
		}
		pdf.Ln(-1)
	}
	pdf.Ln(3)
}

func drawTotalsBlock(pdf *fpdf.Fpdf, pairs [][2]string) {
	for i, pair := range pairs {
		pdf.SetX(115)
		style := ""
		if i == len(pairs)-1 {
			style = "B"
		}
		pdf.SetFont("Helvetica", style, 10)
		pdf.CellFormat(40, 6, latinText(pair[0]), "", 0, "L", false, 0, "")
		pdf.CellFormat(45, 6, latinText(pair[1]), "", 1, "R", false, 0, "")
	}
	pdf.Ln(3)
}

func drawNotesBlock(pdf *fpdf.Fpdf, title, body string) {
	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(190, 5, latinText(title), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	pdf.MultiCell(190, 5, latinText(body), "", "L", false)
}

func drawDocumentWatermark(pdf *fpdf.Fpdf, status string) {
	label := ""
	switch status {
	case "draft":
		label = "DRAFT"
	case "void":
		label = "VOID"
	default:
		return
	}
	pdf.SetFont("Helvetica", "B", 54)
	pdf.SetTextColor(220, 220, 220)
	pdf.TransformBegin()
	pdf.TransformRotate(45, 105, 148)
	pdf.Text(55, 155, label)
	pdf.TransformEnd()
	pdf.SetTextColor(0, 0, 0)
}

func renderPDFBytes(pdf *fpdf.Fpdf) ([]byte, error) {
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
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "document.pdf"
	}
	return out
}

func latinText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0x20 && r <= 0x7e {
			b.WriteRune(r)
		} else if r == '\n' || r == '\r' || r == '\t' {
			b.WriteRune(' ')
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

var _ = partnerssql.New
