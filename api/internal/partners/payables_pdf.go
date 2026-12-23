package partners

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
)

func (s *Service) VendorPaymentPDF(ctx context.Context, identity auth.Identity, id uuid.UUID) ([]byte, string, error) {
	pay, err := s.GetVendorPayment(ctx, identity, id)
	if err != nil {
		return nil, "", err
	}
	vend, err := s.GetVendor(ctx, identity, pay.VendorID)
	if err != nil {
		return nil, "", err
	}
	membership, err := s.companies.Membership(ctx, identity)
	if err != nil {
		return nil, "", err
	}
	billNumbers, err := s.loadBillNumbers(ctx, identity, payableAllocBillIDs(pay.Allocations))
	if err != nil {
		return nil, "", err
	}

	docNum := "DRAFT"
	filename := fmt.Sprintf("draft-vendor-payment-%s.pdf", pay.ID.String()[:8])
	if pay.PaymentNumber != nil && *pay.PaymentNumber != "" {
		docNum = *pay.PaymentNumber
		filename = *pay.PaymentNumber + ".pdf"
	}

	pdf := newDocPDF("Payment Voucher " + docNum)
	meta := [][2]string{
		{"Voucher No", docNum},
		{"Status", strings.ToUpper(pay.Status)},
		{"Payment Date", pay.PaymentDate},
		{"Payment Method", strings.ToUpper(pay.PaymentMethod)},
	}
	if pay.Reference != "" {
		meta = append(meta, [2]string{"Reference", pay.Reference})
	}

	drawVendorDocumentHeader(pdf, membership.Company, vend, "PAYMENT VOUCHER", "Pay To", meta)
	drawTable(pdf,
		[]string{"Bill", "Applied On", "Status", "Amount"},
		[]float64{65, 40, 35, 50},
		[]string{"L", "L", "L", "R"},
		vendorPaymentAllocTableRows(pay.Allocations, billNumbers),
	)
	drawTotalsBlock(pdf, [][2]string{
		{"Amount Paid", pay.AmountPaid + " " + membership.Company.BaseCurrency},
		{"Withholding Tax", pay.WithholdingAmount + " " + membership.Company.BaseCurrency},
		{"Total Settled", pay.TotalSettled + " " + membership.Company.BaseCurrency},
		{"Unapplied Amount", pay.UnappliedAmount + " " + membership.Company.BaseCurrency},
	})
	if pay.Notes != "" {
		drawNotesBlock(pdf, "Notes", pay.Notes)
	}
	drawSignatureLines(pdf, []string{"Prepared by", "Approved by", "Received by"})
	drawDocumentWatermark(pdf, pay.Status)

	data, err := renderPDFBytes(pdf)
	return data, safePDFFilename(filename), err
}

func (s *Service) DebitNotePDF(ctx context.Context, identity auth.Identity, id uuid.UUID) ([]byte, string, error) {
	dn, err := s.GetDebitNote(ctx, identity, id)
	if err != nil {
		return nil, "", err
	}
	vend, err := s.GetVendor(ctx, identity, dn.VendorID)
	if err != nil {
		return nil, "", err
	}
	membership, err := s.companies.Membership(ctx, identity)
	if err != nil {
		return nil, "", err
	}
	rateLabels, err := s.loadTaxRateLabels(ctx, identity, billTaxIDs(dn.Lines))
	if err != nil {
		return nil, "", err
	}

	docNum := "DRAFT"
	filename := fmt.Sprintf("draft-debit-note-%s.pdf", dn.ID.String()[:8])
	if dn.DebitNoteNumber != nil && *dn.DebitNoteNumber != "" {
		docNum = *dn.DebitNoteNumber
		filename = *dn.DebitNoteNumber + ".pdf"
	}

	pdf := newDocPDF("Debit Note " + docNum)
	meta := [][2]string{
		{"Debit Note No", docNum},
		{"Status", strings.ToUpper(dn.Status)},
		{"Date", dn.DebitNoteDate},
		{"Reason", dn.Reason},
	}
	if dn.VendorReference != "" {
		meta = append(meta, [2]string{"Vendor Ref", dn.VendorReference})
	}

	drawVendorDocumentHeader(pdf, membership.Company, vend, "DEBIT NOTE", "Vendor", meta)
	drawBillLinesTable(pdf, dn.Lines)
	drawVATSummary(pdf, billVATSummaryRows(dn.Lines, rateLabels))
	drawTotalsBlock(pdf, [][2]string{
		{"Subtotal", dn.Subtotal + " " + membership.Company.BaseCurrency},
		{"VAT Total", dn.VATTotal + " " + membership.Company.BaseCurrency},
		{"Grand Total", dn.Total + " " + membership.Company.BaseCurrency},
	})
	if dn.Notes != "" {
		drawNotesBlock(pdf, "Notes", dn.Notes)
	}
	drawDocumentWatermark(pdf, dn.Status)

	data, err := renderPDFBytes(pdf)
	return data, safePDFFilename(filename), err
}

func (s *Service) VendorStatementPDF(ctx context.Context, identity auth.Identity, vendorID uuid.UUID, from, to *time.Time) ([]byte, string, error) {
	stmt, err := s.VendorStatement(ctx, identity, vendorID, from, to)
	if err != nil {
		return nil, "", err
	}
	vend, err := s.GetVendor(ctx, identity, vendorID)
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

	pdf := newDocPDF("Vendor Statement " + vend.Code)
	meta := [][2]string{
		{"Vendor Code", vend.Code},
		{"Period", periodLabel},
		{"Currency", membership.Company.BaseCurrency},
		{"Opening Balance", stmt.OpeningBalance},
	}
	drawVendorDocumentHeader(pdf, membership.Company, vend, "VENDOR STATEMENT", "Vendor", meta)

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
	return data, safePDFFilename("statement-" + vend.Code + ".pdf"), err
}

func (s *Service) loadBillNumbers(ctx context.Context, identity auth.Identity, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	numbers := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return numbers, nil
	}
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		q := partnerssql.New(tx)
		for _, id := range ids {
			if _, ok := numbers[id]; ok {
				continue
			}
			bill, err := q.GetPurchaseBill(ctx, identity.CompanyID, id)
			if err != nil {
				return err
			}
			if bill.BillNumber != nil && *bill.BillNumber != "" {
				numbers[id] = *bill.BillNumber
			} else {
				numbers[id] = id.String()[:8]
			}
		}
		return nil
	})
	return numbers, err
}

func payableAllocBillIDs(allocs []PayableAllocation) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(allocs))
	for _, a := range allocs {
		ids = append(ids, a.BillID)
	}
	return ids
}

func vendorPaymentAllocTableRows(allocs []PayableAllocation, billNumbers map[uuid.UUID]string) [][]string {
	if len(allocs) == 0 {
		return [][]string{{"No allocations", "-", "-", "0.00"}}
	}
	rows := make([][]string, 0, len(allocs))
	for _, a := range allocs {
		billLabel := a.BillID.String()[:8]
		if num, ok := billNumbers[a.BillID]; ok && num != "" {
			billLabel = num
		}
		applied := a.AppliedOn
		if applied == "" {
			applied = "-"
		}
		rows = append(rows, []string{billLabel, applied, a.Status, a.Amount})
	}
	return rows
}

func billTaxIDs(lines []PurchaseBillLine) []uuid.UUID {
	var ids []uuid.UUID
	for _, l := range lines {
		if l.TaxRateID != nil {
			ids = append(ids, *l.TaxRateID)
		}
	}
	return ids
}

func billVATSummaryRows(lines []PurchaseBillLine, rates map[uuid.UUID]accounting.TaxRate) []vatSummaryRow {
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

func drawVendorDocumentHeader(pdf *fpdf.Fpdf, comp company.Company, vend Vendor, docTitle, partyHeading string, meta [][2]string) {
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
	pdf.CellFormat(95, 6, latinText(partyHeading), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	pdf.CellFormat(95, 5, latinText(fmt.Sprintf("%s (%s)", vend.Name, vend.Code)), "", 1, "L", false, 0, "")
	if vend.TIN != "" {
		pdf.CellFormat(95, 5, latinText("TIN: "+vend.TIN), "", 1, "L", false, 0, "")
	}
	if vend.Address != "" {
		pdf.MultiCell(95, 5, latinText(vend.Address), "", "L", false)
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

func drawBillLinesTable(pdf *fpdf.Fpdf, lines []PurchaseBillLine) {
	rows := make([][]string, 0, len(lines))
	for _, l := range lines {
		rows = append(rows, []string{l.Description, l.Quantity, l.UnitPrice, l.LineNet, l.VATAmount, l.LineTotal})
	}
	drawTable(pdf,
		[]string{"Description", "Qty", "Price", "Net", "VAT", "Total"},
		[]float64{70, 20, 25, 25, 22, 28},
		[]string{"L", "R", "R", "R", "R", "R"},
		rows,
	)
}

func drawSignatureLines(pdf *fpdf.Fpdf, labels []string) {
	if len(labels) == 0 {
		return
	}
	pdf.Ln(14)
	colW := 190.0 / float64(len(labels))
	y := pdf.GetY()
	for i, label := range labels {
		x := 10.0 + float64(i)*colW
		pdf.Line(x+4, y, x+colW-4, y)
		pdf.SetXY(x, y+2)
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(colW, 5, latinText(label), "", 0, "C", false, 0, "")
	}
	pdf.Ln(8)
}
