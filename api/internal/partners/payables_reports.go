package partners

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
)

type AgingVendorRow struct {
	VendorID   uuid.UUID `json:"vendor_id"`
	VendorCode string    `json:"vendor_code"`
	VendorName string    `json:"vendor_name"`
	AgingAmounts
}

type PayablesAgingReport struct {
	AsOf   string           `json:"as_of"`
	Basis  string           `json:"basis"`
	Items  []AgingVendorRow `json:"items"`
	Totals AgingAmounts     `json:"totals"`
}

type VendorStatement struct {
	VendorID       uuid.UUID       `json:"vendor_id"`
	VendorCode     string          `json:"vendor_code"`
	VendorName     string          `json:"vendor_name"`
	From           string          `json:"from"`
	To             string          `json:"to"`
	OpeningBalance string          `json:"opening_balance"`
	Lines          []StatementLine `json:"lines"`
	ClosingBalance string          `json:"closing_balance"`
}

type ReconciliationVendorRow struct {
	VendorID      uuid.UUID `json:"vendor_id"`
	VendorCode    string    `json:"vendor_code"`
	VendorName    string    `json:"vendor_name"`
	VendorBalance string    `json:"vendor_balance"`
	LedgerBalance string    `json:"ledger_balance"`
	Difference    string    `json:"difference"`
}

type PayablesReconciliationReport struct {
	AsOf                 string                    `json:"as_of"`
	HasAPMapping         bool                      `json:"has_ap_mapping"`
	LedgerAPBalance      string                    `json:"ledger_ap_balance"`
	VendorBalancesTotal  string                    `json:"vendor_balances_total"`
	Difference           string                    `json:"difference"`
	Reconciled           bool                      `json:"reconciled"`
	UnattributedLedgerAP string                    `json:"unattributed_ledger_ap"`
	Items                []ReconciliationVendorRow `json:"items"`
}

type reportVendor struct {
	id   uuid.UUID
	code string
	name string
}

type reportBill struct {
	id                  uuid.UUID
	vendorID            uuid.UUID
	number              string
	billDate            time.Time
	dueDate             time.Time
	vendorInvoiceNumber string
	isOpening           bool
	status              string
	totalCents          int64
	voidEntryID         *uuid.UUID
	voidedAt            *time.Time
}

type reportPayableCreditDoc struct {
	id          uuid.UUID
	vendorID    uuid.UUID
	docType     string
	number      string
	docDate     time.Time
	reference   string
	status      string
	totalCents  int64
	voidEntryID *uuid.UUID
	voidedAt    *time.Time
}

type reportPayableAllocation struct {
	billID      uuid.UUID
	paymentID   *uuid.UUID
	debitNoteID *uuid.UUID
	vendorID    uuid.UUID
	amountCents int64
	appliedOn   time.Time
	status      string
	reversedOn  *time.Time
}

type reportVendorRefund struct {
	id                uuid.UUID
	vendorID          uuid.UUID
	number            string
	refundDate        time.Time
	reference         string
	status            string
	amountCents       int64
	sourcePaymentID   *uuid.UUID
	sourceDebitNoteID *uuid.UUID
	voidEntryID       *uuid.UUID
	voidedAt          *time.Time
}

type historicalVendorData struct {
	vendors   []reportVendor
	bills     []reportBill
	credits   []reportPayableCreditDoc
	allocs    []reportPayableAllocation
	refunds   []reportVendorRefund
	voidDates map[uuid.UUID]time.Time
}

type vendorAsOfSnapshot struct {
	activeBills     []reportBill
	activeCredits   []reportPayableCreditDoc
	allocatedByBill map[uuid.UUID]int64
	usedByCredit    map[uuid.UUID]int64
	netByVendor     map[uuid.UUID]int64
}

func (s *Service) PayablesAging(ctx context.Context, identity auth.Identity, asOf time.Time, vendorID *uuid.UUID, basis string) (PayablesAgingReport, error) {
	if basis != "due_date" && basis != "bill_date" {
		return PayablesAgingReport{}, fieldProblem("validation_failed", "basis must be due_date or bill_date", "basis")
	}

	var result PayablesAgingReport
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead

	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		data, err := s.loadHistoricalVendorData(ctx, tx, identity.CompanyID, vendorID)
		if err != nil {
			return err
		}
		snap := computeVendorAsOfSnapshot(data, asOf)

		byVendor := make(map[uuid.UUID]*agingAccumulator, len(data.vendors))
		for _, v := range data.vendors {
			byVendor[v.id] = &agingAccumulator{}
		}
		for _, b := range snap.activeBills {
			outstanding := b.totalCents - snap.allocatedByBill[b.id]
			if outstanding == 0 {
				continue
			}
			acc := byVendor[b.vendorID]
			if acc == nil {
				continue
			}
			refDate := b.dueDate
			if basis == "bill_date" {
				refDate = b.billDate
			}
			days := int(asOf.Sub(refDate).Hours() / 24)
			switch {
			case days <= 0:
				acc.notYetDue += outstanding
			case days <= 30:
				acc.days1To30 += outstanding
			case days <= 60:
				acc.days31To60 += outstanding
			case days <= 90:
				acc.days61To90 += outstanding
			default:
				acc.daysOver90 += outstanding
			}
		}
		for _, cr := range snap.activeCredits {
			unapplied := cr.totalCents - snap.usedByCredit[cr.id]
			if unapplied == 0 {
				continue
			}
			if acc := byVendor[cr.vendorID]; acc != nil {
				acc.unappliedCredits += unapplied
			}
		}

		items := make([]AgingVendorRow, 0, len(data.vendors))
		var totals agingAccumulator
		for _, v := range data.vendors {
			acc := byVendor[v.id]
			if vendorID == nil && !acc.hasActivity() {
				continue
			}
			totals.add(*acc)
			items = append(items, AgingVendorRow{
				VendorID:     v.id,
				VendorCode:   v.code,
				VendorName:   v.name,
				AgingAmounts: acc.amounts(),
			})
		}

		result = PayablesAgingReport{
			AsOf:   asOf.Format(time.DateOnly),
			Basis:  basis,
			Items:  items,
			Totals: totals.amounts(),
		}
		return nil
	})
	return result, err
}

func (s *Service) VendorStatement(ctx context.Context, identity auth.Identity, vendorID uuid.UUID, from, to *time.Time) (VendorStatement, error) {
	if from != nil && to != nil && from.After(*to) {
		return VendorStatement{}, fieldProblem("validation_failed", "from cannot be after to", "from")
	}

	var result VendorStatement
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead

	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		vendRow, err := partnerssql.New(tx).GetVendor(ctx, partnerssql.GetVendorParams{CompanyID: identity.CompanyID, ID: vendorID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVendorNotFound
		}
		if err != nil {
			return err
		}

		data, err := s.loadHistoricalVendorData(ctx, tx, identity.CompanyID, &vendorID)
		if err != nil {
			return err
		}

		var openingCents int64
		if from != nil {
			beforeFrom := from.AddDate(0, 0, -1)
			snapBefore := computeVendorAsOfSnapshot(data, beforeFrom)
			openingCents = snapBefore.netByVendor[vendorID]
		}

		type rawStmtLine struct {
			sortOrder int
			line      StatementLine
			delta     int64
		}
		var events []rawStmtLine
		inRange := func(d time.Time) bool {
			if from != nil && d.Before(*from) {
				return false
			}
			if to != nil && d.After(*to) {
				return false
			}
			return true
		}

		for _, b := range data.bills {
			if inRange(b.billDate) {
				dueStr := b.dueDate.Format(time.DateOnly)
				var extNum *string
				if b.isOpening && b.vendorInvoiceNumber != "" {
					ext := b.vendorInvoiceNumber
					extNum = &ext
				}
				events = append(events, rawStmtLine{
					sortOrder: 1,
					delta:     b.totalCents,
					line: StatementLine{
						Type: "bill", DocumentID: b.id, DocumentNumber: b.number,
						Date: b.billDate.Format(time.DateOnly), DueDate: &dueStr,
						ExternalNumber: extNum, Reference: b.vendorInvoiceNumber,
						Debit: "0.00", Credit: formatCents(b.totalCents),
					},
				})
			}
			if b.status == "void" {
				if vd, ok := resolveVoidDate(b.voidEntryID, b.voidedAt, data.voidDates); ok && inRange(vd) {
					events = append(events, rawStmtLine{
						sortOrder: 4,
						delta:     -b.totalCents,
						line: StatementLine{
							Type: "bill_void", DocumentID: b.id, DocumentNumber: b.number,
							Date: vd.Format(time.DateOnly), Reference: b.vendorInvoiceNumber,
							Debit: formatCents(b.totalCents), Credit: "0.00",
						},
					})
				}
			}
		}
		for _, cr := range data.credits {
			if inRange(cr.docDate) {
				order := 2
				if cr.docType == "debit_note" {
					order = 3
				}
				events = append(events, rawStmtLine{
					sortOrder: order,
					delta:     -cr.totalCents,
					line: StatementLine{
						Type: cr.docType, DocumentID: cr.id, DocumentNumber: cr.number,
						Date: cr.docDate.Format(time.DateOnly), Reference: cr.reference,
						Debit: formatCents(cr.totalCents), Credit: "0.00",
					},
				})
			}
			if cr.status == "void" {
				if vd, ok := resolveVoidDate(cr.voidEntryID, cr.voidedAt, data.voidDates); ok && inRange(vd) {
					events = append(events, rawStmtLine{
						sortOrder: 5,
						delta:     cr.totalCents,
						line: StatementLine{
							Type: cr.docType + "_void", DocumentID: cr.id, DocumentNumber: cr.number,
							Date: vd.Format(time.DateOnly), Reference: cr.reference,
							Debit: "0.00", Credit: formatCents(cr.totalCents),
						},
					})
				}
			}
		}
		for _, rf := range data.refunds {
			if inRange(rf.refundDate) {
				events = append(events, rawStmtLine{
					sortOrder: 3,
					delta:     rf.amountCents,
					line: StatementLine{
						Type: "refund", DocumentID: rf.id, DocumentNumber: rf.number,
						Date: rf.refundDate.Format(time.DateOnly), Reference: rf.reference,
						Debit: "0.00", Credit: formatCents(rf.amountCents),
					},
				})
			}
			if rf.status == "void" {
				if vd, ok := resolveVoidDate(rf.voidEntryID, rf.voidedAt, data.voidDates); ok && inRange(vd) {
					events = append(events, rawStmtLine{
						sortOrder: 6,
						delta:     -rf.amountCents,
						line: StatementLine{
							Type: "refund_void", DocumentID: rf.id, DocumentNumber: rf.number,
							Date: vd.Format(time.DateOnly), Reference: rf.reference,
							Debit: formatCents(rf.amountCents), Credit: "0.00",
						},
					})
				}
			}
		}

		sort.SliceStable(events, func(i, j int) bool {
			if events[i].line.Date != events[j].line.Date {
				return events[i].line.Date < events[j].line.Date
			}
			if events[i].sortOrder != events[j].sortOrder {
				return events[i].sortOrder < events[j].sortOrder
			}
			if events[i].line.DocumentNumber != events[j].line.DocumentNumber {
				return events[i].line.DocumentNumber < events[j].line.DocumentNumber
			}
			return events[i].line.DocumentID.String() < events[j].line.DocumentID.String()
		})

		running := openingCents
		lines := make([]StatementLine, 0, len(events))
		for _, ev := range events {
			running += ev.delta
			ev.line.RunningBalance = formatCents(running)
			lines = append(lines, ev.line)
		}

		fromStr, toStr := "", ""
		if from != nil {
			fromStr = from.Format(time.DateOnly)
		}
		if to != nil {
			toStr = to.Format(time.DateOnly)
		}
		result = VendorStatement{
			VendorID:       vendRow.ID,
			VendorCode:     vendRow.Code,
			VendorName:     vendRow.Name,
			From:           fromStr,
			To:             toStr,
			OpeningBalance: formatCents(openingCents),
			Lines:          lines,
			ClosingBalance: formatCents(running),
		}
		return nil
	})
	return result, err
}

func (s *Service) PayablesReconciliation(ctx context.Context, identity auth.Identity, asOf time.Time) (PayablesReconciliationReport, error) {
	var result PayablesReconciliationReport
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead

	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		data, err := s.loadHistoricalVendorData(ctx, tx, identity.CompanyID, nil)
		if err != nil {
			return err
		}
		snap := computeVendorAsOfSnapshot(data, asOf)

		apRec, err := s.accounting.GetAPReconciliationInTx(ctx, tx, identity.CompanyID, asOf)
		if err != nil {
			return err
		}
		ledgerTotalCents, err := parseCents(apRec.LedgerAPBalance)
		if err != nil {
			return err
		}

		items := make([]ReconciliationVendorRow, 0, len(data.vendors))
		var vendTotalCents int64
		for _, v := range data.vendors {
			vendBal := snap.netByVendor[v.id]
			vendTotalCents += vendBal
			ledgerBalStr := apRec.PartnerBalances[v.id]
			if ledgerBalStr == "" {
				ledgerBalStr = "0.00"
			}
			ledgerBal, err := parseCents(ledgerBalStr)
			if err != nil {
				return err
			}
			if vendBal == 0 && ledgerBal == 0 {
				continue
			}
			items = append(items, ReconciliationVendorRow{
				VendorID:      v.id,
				VendorCode:    v.code,
				VendorName:    v.name,
				VendorBalance: formatCents(vendBal),
				LedgerBalance: formatCents(ledgerBal),
				Difference:    formatCents(ledgerBal - vendBal),
			})
		}

		diff := ledgerTotalCents - vendTotalCents
		result = PayablesReconciliationReport{
			AsOf:                 asOf.Format(time.DateOnly),
			HasAPMapping:         apRec.HasMapping,
			LedgerAPBalance:      formatCents(ledgerTotalCents),
			VendorBalancesTotal:  formatCents(vendTotalCents),
			Difference:           formatCents(diff),
			Reconciled:           diff == 0,
			UnattributedLedgerAP: apRec.UnattributedAP,
			Items:                items,
		}
		return nil
	})
	return result, err
}

func (s *Service) loadHistoricalVendorData(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, vendorID *uuid.UUID) (historicalVendorData, error) {
	var data historicalVendorData
	vendQuery := `SELECT id, code, name FROM partners.vendors WHERE company_id = $1`
	vendArgs := []any{companyID}
	if vendorID != nil {
		vendQuery += ` AND id = $2`
		vendArgs = append(vendArgs, *vendorID)
	}
	vendQuery += ` ORDER BY code ASC, id ASC`
	vRows, err := tx.Query(ctx, vendQuery, vendArgs...)
	if err != nil {
		return data, err
	}
	defer vRows.Close()
	for vRows.Next() {
		var v reportVendor
		if err := vRows.Scan(&v.id, &v.code, &v.name); err != nil {
			return data, err
		}
		data.vendors = append(data.vendors, v)
	}
	if err := vRows.Err(); err != nil {
		return data, err
	}

	var voidIDs []uuid.UUID
	billQuery := `
		SELECT id, vendor_id, COALESCE(bill_number, ''), bill_date, due_date,
		       vendor_invoice_number, is_opening, status, total::text, void_entry_id, voided_at
		FROM partners.purchase_bills
		WHERE company_id = $1 AND status IN ('posted', 'void')`
	billArgs := []any{companyID}
	if vendorID != nil {
		billQuery += ` AND vendor_id = $2`
		billArgs = append(billArgs, *vendorID)
	}
	bRows, err := tx.Query(ctx, billQuery, billArgs...)
	if err != nil {
		return data, err
	}
	defer bRows.Close()
	for bRows.Next() {
		var b reportBill
		var billDate, dueDate pgtype.Date
		var totalStr string
		var voidedAt pgtype.Timestamptz
		if err := bRows.Scan(&b.id, &b.vendorID, &b.number, &billDate, &dueDate,
			&b.vendorInvoiceNumber, &b.isOpening, &b.status, &totalStr, &b.voidEntryID, &voidedAt); err != nil {
			return data, err
		}
		b.billDate, b.dueDate = billDate.Time, dueDate.Time
		if voidedAt.Valid {
			t := voidedAt.Time.UTC()
			b.voidedAt = &t
		}
		if b.totalCents, err = parseCents(totalStr); err != nil {
			return data, err
		}
		if b.voidEntryID != nil {
			voidIDs = append(voidIDs, *b.voidEntryID)
		}
		data.bills = append(data.bills, b)
	}
	if err := bRows.Err(); err != nil {
		return data, err
	}

	payQuery := `
		SELECT id, vendor_id, COALESCE(payment_number, ''), payment_date, reference,
		       status, total_settled::text, void_entry_id, voided_at
		FROM partners.vendor_payments
		WHERE company_id = $1 AND status IN ('posted', 'void')`
	payArgs := []any{companyID}
	if vendorID != nil {
		payQuery += ` AND vendor_id = $2`
		payArgs = append(payArgs, *vendorID)
	}
	if err := loadPayableCreditDocs(ctx, tx, payQuery, payArgs, "vendor_payment", &data.credits, &voidIDs); err != nil {
		return data, err
	}

	dnQuery := `
		SELECT id, vendor_id, COALESCE(debit_note_number, ''), debit_note_date, vendor_reference,
		       status, total::text, void_entry_id, voided_at
		FROM partners.debit_notes
		WHERE company_id = $1 AND status IN ('posted', 'void')`
	dnArgs := []any{companyID}
	if vendorID != nil {
		dnQuery += ` AND vendor_id = $2`
		dnArgs = append(dnArgs, *vendorID)
	}
	if err := loadPayableCreditDocs(ctx, tx, dnQuery, dnArgs, "debit_note", &data.credits, &voidIDs); err != nil {
		return data, err
	}

	allocQuery := `
		SELECT bill_id, payment_id, debit_note_id, vendor_id, amount::text, applied_on, status, reversed_on
		FROM partners.payable_allocations
		WHERE company_id = $1 AND status IN ('active', 'reversed')`
	allocArgs := []any{companyID}
	if vendorID != nil {
		allocQuery += ` AND vendor_id = $2`
		allocArgs = append(allocArgs, *vendorID)
	}
	aRows, err := tx.Query(ctx, allocQuery, allocArgs...)
	if err != nil {
		return data, err
	}
	defer aRows.Close()
	for aRows.Next() {
		var a reportPayableAllocation
		var amtStr string
		var applied, reversed pgtype.Date
		if err := aRows.Scan(&a.billID, &a.paymentID, &a.debitNoteID, &a.vendorID, &amtStr, &applied, &a.status, &reversed); err != nil {
			return data, err
		}
		a.appliedOn = applied.Time
		if reversed.Valid {
			t := reversed.Time
			a.reversedOn = &t
		}
		if a.amountCents, err = parseCents(amtStr); err != nil {
			return data, err
		}
		data.allocs = append(data.allocs, a)
	}
	if err := aRows.Err(); err != nil {
		return data, err
	}

	rfQuery := `
		SELECT id, vendor_id, COALESCE(refund_number, ''), refund_date, reference,
		       status, amount::text, source_payment_id, source_debit_note_id, void_entry_id, voided_at
		FROM partners.refunds
		WHERE company_id = $1 AND direction = 'vendor' AND status IN ('posted', 'void')`
	rfArgs := []any{companyID}
	if vendorID != nil {
		rfQuery += ` AND vendor_id = $2`
		rfArgs = append(rfArgs, *vendorID)
	}
	rfRows, err := tx.Query(ctx, rfQuery, rfArgs...)
	if err != nil {
		return data, err
	}
	defer rfRows.Close()
	for rfRows.Next() {
		var rf reportVendorRefund
		var rfDate pgtype.Date
		var amtStr string
		var voidedAt pgtype.Timestamptz
		if err := rfRows.Scan(&rf.id, &rf.vendorID, &rf.number, &rfDate, &rf.reference,
			&rf.status, &amtStr, &rf.sourcePaymentID, &rf.sourceDebitNoteID, &rf.voidEntryID, &voidedAt); err != nil {
			return data, err
		}
		rf.refundDate = rfDate.Time
		if voidedAt.Valid {
			t := voidedAt.Time.UTC()
			rf.voidedAt = &t
		}
		if rf.amountCents, err = parseCents(amtStr); err != nil {
			return data, err
		}
		if rf.voidEntryID != nil {
			voidIDs = append(voidIDs, *rf.voidEntryID)
		}
		data.refunds = append(data.refunds, rf)
	}
	if err := rfRows.Err(); err != nil {
		return data, err
	}

	data.voidDates, err = s.accounting.GetEntryDatesInTx(ctx, tx, companyID, voidIDs)
	return data, err
}

func loadPayableCreditDocs(ctx context.Context, tx pgx.Tx, query string, args []any, docType string, out *[]reportPayableCreditDoc, voidIDs *[]uuid.UUID) error {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cr reportPayableCreditDoc
		var d pgtype.Date
		var totalStr string
		var voidedAt pgtype.Timestamptz
		if err := rows.Scan(&cr.id, &cr.vendorID, &cr.number, &d, &cr.reference, &cr.status, &totalStr, &cr.voidEntryID, &voidedAt); err != nil {
			return err
		}
		cr.docType = docType
		cr.docDate = d.Time
		if voidedAt.Valid {
			t := voidedAt.Time.UTC()
			cr.voidedAt = &t
		}
		if cr.totalCents, err = parseCents(totalStr); err != nil {
			return err
		}
		if cr.voidEntryID != nil {
			*voidIDs = append(*voidIDs, *cr.voidEntryID)
		}
		*out = append(*out, cr)
	}
	return rows.Err()
}

func computeVendorAsOfSnapshot(data historicalVendorData, asOf time.Time) vendorAsOfSnapshot {
	snap := vendorAsOfSnapshot{
		allocatedByBill: map[uuid.UUID]int64{},
		usedByCredit:    map[uuid.UUID]int64{},
		netByVendor:     map[uuid.UUID]int64{},
	}
	billSet := make(map[uuid.UUID]bool, len(data.bills))
	for _, b := range data.bills {
		if docActiveAsOf(b.status, b.billDate, b.voidEntryID, b.voidedAt, data.voidDates, asOf) {
			snap.activeBills = append(snap.activeBills, b)
			billSet[b.id] = true
			snap.netByVendor[b.vendorID] += b.totalCents
		}
	}
	crSet := make(map[uuid.UUID]bool, len(data.credits))
	for _, cr := range data.credits {
		if docActiveAsOf(cr.status, cr.docDate, cr.voidEntryID, cr.voidedAt, data.voidDates, asOf) {
			snap.activeCredits = append(snap.activeCredits, cr)
			crSet[cr.id] = true
			snap.netByVendor[cr.vendorID] -= cr.totalCents
		}
	}
	for _, a := range data.allocs {
		if a.appliedOn.After(asOf) || !billSet[a.billID] {
			continue
		}
		if a.status == "reversed" && (a.reversedOn == nil || !a.reversedOn.After(asOf)) {
			continue
		}
		var creditID uuid.UUID
		if a.paymentID != nil && crSet[*a.paymentID] {
			creditID = *a.paymentID
		} else if a.debitNoteID != nil && crSet[*a.debitNoteID] {
			creditID = *a.debitNoteID
		} else {
			continue
		}
		snap.allocatedByBill[a.billID] += a.amountCents
		snap.usedByCredit[creditID] += a.amountCents
	}
	for _, rf := range data.refunds {
		if !docActiveAsOf(rf.status, rf.refundDate, rf.voidEntryID, rf.voidedAt, data.voidDates, asOf) {
			continue
		}
		snap.netByVendor[rf.vendorID] += rf.amountCents
		if rf.sourcePaymentID != nil && crSet[*rf.sourcePaymentID] {
			snap.usedByCredit[*rf.sourcePaymentID] += rf.amountCents
		} else if rf.sourceDebitNoteID != nil && crSet[*rf.sourceDebitNoteID] {
			snap.usedByCredit[*rf.sourceDebitNoteID] += rf.amountCents
		}
	}
	return snap
}
