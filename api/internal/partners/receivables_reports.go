package partners

import (
	"context"
	"errors"
	"math/big"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners/partnerssql"
)

type AgingAmounts struct {
	NotYetDue        string `json:"not_yet_due"`
	Days1To30        string `json:"days_1_to_30"`
	Days31To60       string `json:"days_31_to_60"`
	Days61To90       string `json:"days_61_to_90"`
	DaysOver90       string `json:"days_over_90"`
	BalanceDue       string `json:"balance_due"`
	UnappliedCredits string `json:"unapplied_credits"`
	NetBalance       string `json:"net_balance"`
}

type AgingCustomerRow struct {
	CustomerID   uuid.UUID `json:"customer_id"`
	CustomerCode string    `json:"customer_code"`
	CustomerName string    `json:"customer_name"`
	AgingAmounts
}

type ReceivablesAgingReport struct {
	AsOf   string             `json:"as_of"`
	Basis  string             `json:"basis"`
	Items  []AgingCustomerRow `json:"items"`
	Totals AgingAmounts       `json:"totals"`
}

type StatementLine struct {
	Type           string    `json:"type"`
	DocumentID     uuid.UUID `json:"document_id"`
	DocumentNumber string    `json:"document_number"`
	Date           string    `json:"date"`
	DueDate        *string   `json:"due_date,omitempty"`
	ExternalNumber *string   `json:"external_number,omitempty"`
	Reference      string    `json:"reference"`
	Debit          string    `json:"debit"`
	Credit         string    `json:"credit"`
	RunningBalance string    `json:"running_balance"`
}

type CustomerStatement struct {
	CustomerID     uuid.UUID       `json:"customer_id"`
	CustomerCode   string          `json:"customer_code"`
	CustomerName   string          `json:"customer_name"`
	From           string          `json:"from"`
	To             string          `json:"to"`
	OpeningBalance string          `json:"opening_balance"`
	Lines          []StatementLine `json:"lines"`
	ClosingBalance string          `json:"closing_balance"`
}

type ReconciliationCustomerRow struct {
	CustomerID      uuid.UUID `json:"customer_id"`
	CustomerCode    string    `json:"customer_code"`
	CustomerName    string    `json:"customer_name"`
	CustomerBalance string    `json:"customer_balance"`
	LedgerBalance   string    `json:"ledger_balance"`
	Difference      string    `json:"difference"`
}

type ReceivablesReconciliationReport struct {
	AsOf                  string                      `json:"as_of"`
	HasARMapping          bool                        `json:"has_ar_mapping"`
	LedgerARBalance       string                      `json:"ledger_ar_balance"`
	CustomerBalancesTotal string                      `json:"customer_balances_total"`
	Difference            string                      `json:"difference"`
	Reconciled            bool                        `json:"reconciled"`
	UnattributedLedgerAR  string                      `json:"unattributed_ledger_ar"`
	Items                 []ReconciliationCustomerRow `json:"items"`
}

type reportCustomer struct {
	id   uuid.UUID
	code string
	name string
}

type reportInvoice struct {
	id             uuid.UUID
	customerID     uuid.UUID
	number         string
	invoiceDate    time.Time
	dueDate        time.Time
	externalNumber *string
	reference      string
	status         string
	totalCents     int64
	voidEntryID    *uuid.UUID
	voidedAt       *time.Time
}

type reportCreditDoc struct {
	id          uuid.UUID
	customerID  uuid.UUID
	docType     string
	number      string
	docDate     time.Time
	reference   string
	status      string
	totalCents  int64
	voidEntryID *uuid.UUID
	voidedAt    *time.Time
}

type reportAllocation struct {
	invoiceID    uuid.UUID
	receiptID    *uuid.UUID
	creditNoteID *uuid.UUID
	customerID   uuid.UUID
	amountCents  int64
	appliedOn    time.Time
	status       string
	reversedOn   *time.Time
}

type reportRefund struct {
	id                 uuid.UUID
	customerID         uuid.UUID
	number             string
	refundDate         time.Time
	reference          string
	status             string
	amountCents        int64
	sourceReceiptID    *uuid.UUID
	sourceCreditNoteID *uuid.UUID
	voidEntryID        *uuid.UUID
	voidedAt           *time.Time
}

type historicalPartnerData struct {
	customers []reportCustomer
	invoices  []reportInvoice
	credits   []reportCreditDoc
	allocs    []reportAllocation
	refunds   []reportRefund
	voidDates map[uuid.UUID]time.Time
}

type agingAccumulator struct {
	notYetDue        int64
	days1To30        int64
	days31To60       int64
	days61To90       int64
	daysOver90       int64
	unappliedCredits int64
}

func (a *agingAccumulator) add(other agingAccumulator) {
	a.notYetDue += other.notYetDue
	a.days1To30 += other.days1To30
	a.days31To60 += other.days31To60
	a.days61To90 += other.days61To90
	a.daysOver90 += other.daysOver90
	a.unappliedCredits += other.unappliedCredits
}

func (a agingAccumulator) amounts() AgingAmounts {
	balDue := a.notYetDue + a.days1To30 + a.days31To60 + a.days61To90 + a.daysOver90
	return AgingAmounts{
		NotYetDue:        formatCents(a.notYetDue),
		Days1To30:        formatCents(a.days1To30),
		Days31To60:       formatCents(a.days31To60),
		Days61To90:       formatCents(a.days61To90),
		DaysOver90:       formatCents(a.daysOver90),
		BalanceDue:       formatCents(balDue),
		UnappliedCredits: formatCents(a.unappliedCredits),
		NetBalance:       formatCents(balDue - a.unappliedCredits),
	}
}

func (a agingAccumulator) hasActivity() bool {
	return a.notYetDue != 0 || a.days1To30 != 0 || a.days31To60 != 0 ||
		a.days61To90 != 0 || a.daysOver90 != 0 || a.unappliedCredits != 0
}

func (s *Service) ReceivablesAging(ctx context.Context, identity auth.Identity, asOf time.Time, customerID *uuid.UUID, basis string) (ReceivablesAgingReport, error) {
	if basis != "due_date" && basis != "invoice_date" {
		return ReceivablesAgingReport{}, fieldProblem("validation_failed", "basis must be due_date or invoice_date", "basis")
	}

	var result ReceivablesAgingReport
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead

	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		data, err := s.loadHistoricalPartnerData(ctx, tx, identity.CompanyID, customerID)
		if err != nil {
			return err
		}
		snap := computeAsOfSnapshot(data, asOf)

		byCustomer := make(map[uuid.UUID]*agingAccumulator, len(data.customers))
		for _, c := range data.customers {
			byCustomer[c.id] = &agingAccumulator{}
		}
		for _, inv := range snap.activeInvoices {
			outstanding := inv.totalCents - snap.allocatedByInvoice[inv.id]
			if outstanding == 0 {
				continue
			}
			acc := byCustomer[inv.customerID]
			if acc == nil {
				continue
			}
			refDate := inv.dueDate
			if basis == "invoice_date" {
				refDate = inv.invoiceDate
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
			unapplied := cr.totalCents - snap.allocatedByCredit[cr.id]
			if unapplied == 0 {
				continue
			}
			if acc := byCustomer[cr.customerID]; acc != nil {
				acc.unappliedCredits += unapplied
			}
		}

		items := make([]AgingCustomerRow, 0, len(data.customers))
		var totals agingAccumulator
		for _, c := range data.customers {
			acc := byCustomer[c.id]
			if customerID == nil && !acc.hasActivity() {
				continue
			}
			totals.add(*acc)
			items = append(items, AgingCustomerRow{
				CustomerID:   c.id,
				CustomerCode: c.code,
				CustomerName: c.name,
				AgingAmounts: acc.amounts(),
			})
		}

		result = ReceivablesAgingReport{
			AsOf:   asOf.Format(time.DateOnly),
			Basis:  basis,
			Items:  items,
			Totals: totals.amounts(),
		}
		return nil
	})
	return result, err
}

func (s *Service) CustomerStatement(ctx context.Context, identity auth.Identity, customerID uuid.UUID, from, to *time.Time) (CustomerStatement, error) {
	if from != nil && to != nil && from.After(*to) {
		return CustomerStatement{}, fieldProblem("validation_failed", "from cannot be after to", "from")
	}

	var result CustomerStatement
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead

	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		custRow, err := partnerssql.New(tx).GetCustomer(ctx, partnerssql.GetCustomerParams{CompanyID: identity.CompanyID, ID: customerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errCustomerNotFound
		}
		if err != nil {
			return err
		}

		data, err := s.loadHistoricalPartnerData(ctx, tx, identity.CompanyID, &customerID)
		if err != nil {
			return err
		}

		var openingCents int64
		if from != nil {
			beforeFrom := from.AddDate(0, 0, -1)
			snapBefore := computeAsOfSnapshot(data, beforeFrom)
			openingCents = snapBefore.netByCustomer[customerID]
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

		for _, inv := range data.invoices {
			if inRange(inv.invoiceDate) {
				dueStr := inv.dueDate.Format(time.DateOnly)
				events = append(events, rawStmtLine{
					sortOrder: 1,
					delta:     inv.totalCents,
					line: StatementLine{
						Type: "invoice", DocumentID: inv.id, DocumentNumber: inv.number,
						Date: inv.invoiceDate.Format(time.DateOnly), DueDate: &dueStr,
						ExternalNumber: inv.externalNumber, Reference: inv.reference,
						Debit: formatCents(inv.totalCents), Credit: "0.00",
					},
				})
			}
			if inv.status == "void" {
				if vd, ok := resolveVoidDate(inv.voidEntryID, inv.voidedAt, data.voidDates); ok && inRange(vd) {
					events = append(events, rawStmtLine{
						sortOrder: 4,
						delta:     -inv.totalCents,
						line: StatementLine{
							Type: "invoice_void", DocumentID: inv.id, DocumentNumber: inv.number,
							Date: vd.Format(time.DateOnly), Reference: inv.reference,
							Debit: "0.00", Credit: formatCents(inv.totalCents),
						},
					})
				}
			}
		}
		for _, cr := range data.credits {
			if inRange(cr.docDate) {
				order := 2
				if cr.docType == "credit_note" {
					order = 3
				}
				events = append(events, rawStmtLine{
					sortOrder: order,
					delta:     -cr.totalCents,
					line: StatementLine{
						Type: cr.docType, DocumentID: cr.id, DocumentNumber: cr.number,
						Date: cr.docDate.Format(time.DateOnly), Reference: cr.reference,
						Debit: "0.00", Credit: formatCents(cr.totalCents),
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
							Debit: formatCents(cr.totalCents), Credit: "0.00",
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
						Debit: formatCents(rf.amountCents), Credit: "0.00",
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
							Debit: "0.00", Credit: formatCents(rf.amountCents),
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
		result = CustomerStatement{
			CustomerID:     custRow.ID,
			CustomerCode:   custRow.Code,
			CustomerName:   custRow.Name,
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

func (s *Service) ReceivablesReconciliation(ctx context.Context, identity auth.Identity, asOf time.Time) (ReceivablesReconciliationReport, error) {
	var result ReceivablesReconciliationReport
	opts := identity.TxOptions()
	opts.Isolation = pgx.RepeatableRead

	err := s.db.WithTx(ctx, opts, func(tx pgx.Tx) error {
		data, err := s.loadHistoricalPartnerData(ctx, tx, identity.CompanyID, nil)
		if err != nil {
			return err
		}
		snap := computeAsOfSnapshot(data, asOf)

		arRec, err := s.accounting.GetARReconciliationInTx(ctx, tx, identity.CompanyID, asOf)
		if err != nil {
			return err
		}
		ledgerTotalCents, err := parseCents(arRec.LedgerARBalance)
		if err != nil {
			return err
		}

		items := make([]ReconciliationCustomerRow, 0, len(data.customers))
		var custTotalCents int64
		for _, c := range data.customers {
			custBal := snap.netByCustomer[c.id]
			custTotalCents += custBal
			ledgerBalStr := arRec.PartnerBalances[c.id]
			if ledgerBalStr == "" {
				ledgerBalStr = "0.00"
			}
			ledgerBal, err := parseCents(ledgerBalStr)
			if err != nil {
				return err
			}
			if custBal == 0 && ledgerBal == 0 {
				continue
			}
			items = append(items, ReconciliationCustomerRow{
				CustomerID:      c.id,
				CustomerCode:    c.code,
				CustomerName:    c.name,
				CustomerBalance: formatCents(custBal),
				LedgerBalance:   formatCents(ledgerBal),
				Difference:      formatCents(ledgerBal - custBal),
			})
		}

		diff := ledgerTotalCents - custTotalCents
		result = ReceivablesReconciliationReport{
			AsOf:                  asOf.Format(time.DateOnly),
			HasARMapping:          arRec.HasMapping,
			LedgerARBalance:       formatCents(ledgerTotalCents),
			CustomerBalancesTotal: formatCents(custTotalCents),
			Difference:            formatCents(diff),
			Reconciled:            diff == 0,
			UnattributedLedgerAR:  arRec.UnattributedAR,
			Items:                 items,
		}
		return nil
	})
	return result, err
}

func (s *Service) loadHistoricalPartnerData(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, customerID *uuid.UUID) (historicalPartnerData, error) {
	var data historicalPartnerData
	custQuery := `SELECT id, code, name FROM partners.customers WHERE company_id = $1`
	custArgs := []any{companyID}
	if customerID != nil {
		custQuery += ` AND id = $2`
		custArgs = append(custArgs, *customerID)
	}
	custQuery += ` ORDER BY code ASC, id ASC`
	cRows, err := tx.Query(ctx, custQuery, custArgs...)
	if err != nil {
		return data, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var c reportCustomer
		if err := cRows.Scan(&c.id, &c.code, &c.name); err != nil {
			return data, err
		}
		data.customers = append(data.customers, c)
	}
	if err := cRows.Err(); err != nil {
		return data, err
	}

	var voidIDs []uuid.UUID
	invQuery := `
		SELECT id, customer_id, COALESCE(invoice_number, ''), invoice_date, due_date,
		       external_number, reference, status, total::text, void_entry_id, voided_at
		FROM partners.sales_invoices
		WHERE company_id = $1 AND status IN ('posted', 'void')`
	invArgs := []any{companyID}
	if customerID != nil {
		invQuery += ` AND customer_id = $2`
		invArgs = append(invArgs, *customerID)
	}
	iRows, err := tx.Query(ctx, invQuery, invArgs...)
	if err != nil {
		return data, err
	}
	defer iRows.Close()
	for iRows.Next() {
		var inv reportInvoice
		var invDate, dueDate pgtype.Date
		var totalStr string
		var voidedAt pgtype.Timestamptz
		if err := iRows.Scan(&inv.id, &inv.customerID, &inv.number, &invDate, &dueDate,
			&inv.externalNumber, &inv.reference, &inv.status, &totalStr, &inv.voidEntryID, &voidedAt); err != nil {
			return data, err
		}
		inv.invoiceDate, inv.dueDate = invDate.Time, dueDate.Time
		if voidedAt.Valid {
			t := voidedAt.Time.UTC()
			inv.voidedAt = &t
		}
		if inv.totalCents, err = parseCents(totalStr); err != nil {
			return data, err
		}
		if inv.voidEntryID != nil {
			voidIDs = append(voidIDs, *inv.voidEntryID)
		}
		data.invoices = append(data.invoices, inv)
	}
	if err := iRows.Err(); err != nil {
		return data, err
	}

	rctQuery := `
		SELECT id, customer_id, COALESCE(receipt_number, ''), receipt_date, reference,
		       status, total_settled::text, void_entry_id, voided_at
		FROM partners.receipts
		WHERE company_id = $1 AND status IN ('posted', 'void')`
	rctArgs := []any{companyID}
	if customerID != nil {
		rctQuery += ` AND customer_id = $2`
		rctArgs = append(rctArgs, *customerID)
	}
	if err := loadCreditDocs(ctx, tx, rctQuery, rctArgs, "receipt", &data.credits, &voidIDs); err != nil {
		return data, err
	}

	cnQuery := `
		SELECT id, customer_id, COALESCE(credit_note_number, ''), credit_note_date, reference,
		       status, total::text, void_entry_id, voided_at
		FROM partners.credit_notes
		WHERE company_id = $1 AND status IN ('posted', 'void')`
	cnArgs := []any{companyID}
	if customerID != nil {
		cnQuery += ` AND customer_id = $2`
		cnArgs = append(cnArgs, *customerID)
	}
	if err := loadCreditDocs(ctx, tx, cnQuery, cnArgs, "credit_note", &data.credits, &voidIDs); err != nil {
		return data, err
	}

	allocQuery := `
		SELECT invoice_id, receipt_id, credit_note_id, customer_id, amount::text, applied_on, status, reversed_on
		FROM partners.allocations
		WHERE company_id = $1 AND status IN ('active', 'reversed')`
	allocArgs := []any{companyID}
	if customerID != nil {
		allocQuery += ` AND customer_id = $2`
		allocArgs = append(allocArgs, *customerID)
	}
	aRows, err := tx.Query(ctx, allocQuery, allocArgs...)
	if err != nil {
		return data, err
	}
	defer aRows.Close()
	for aRows.Next() {
		var a reportAllocation
		var amtStr string
		var applied, reversed pgtype.Date
		if err := aRows.Scan(&a.invoiceID, &a.receiptID, &a.creditNoteID, &a.customerID, &amtStr, &applied, &a.status, &reversed); err != nil {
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
		SELECT id, customer_id, COALESCE(refund_number, ''), refund_date, reference,
		       status, amount::text, source_receipt_id, source_credit_note_id, void_entry_id, voided_at
		FROM partners.refunds
		WHERE company_id = $1 AND direction = 'customer' AND status IN ('posted', 'void')`
	rfArgs := []any{companyID}
	if customerID != nil {
		rfQuery += ` AND customer_id = $2`
		rfArgs = append(rfArgs, *customerID)
	}
	rfRows, err := tx.Query(ctx, rfQuery, rfArgs...)
	if err != nil {
		return data, err
	}
	defer rfRows.Close()
	for rfRows.Next() {
		var rf reportRefund
		var rfDate pgtype.Date
		var amtStr string
		var voidedAt pgtype.Timestamptz
		if err := rfRows.Scan(&rf.id, &rf.customerID, &rf.number, &rfDate, &rf.reference,
			&rf.status, &amtStr, &rf.sourceReceiptID, &rf.sourceCreditNoteID, &rf.voidEntryID, &voidedAt); err != nil {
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

func loadCreditDocs(ctx context.Context, tx pgx.Tx, query string, args []any, docType string, out *[]reportCreditDoc, voidIDs *[]uuid.UUID) error {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cr reportCreditDoc
		var d pgtype.Date
		var totalStr string
		var voidedAt pgtype.Timestamptz
		if err := rows.Scan(&cr.id, &cr.customerID, &cr.number, &d, &cr.reference, &cr.status, &totalStr, &cr.voidEntryID, &voidedAt); err != nil {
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

type asOfSnapshot struct {
	activeInvoices     []reportInvoice
	activeCredits      []reportCreditDoc
	allocatedByInvoice map[uuid.UUID]int64
	allocatedByCredit  map[uuid.UUID]int64
	netByCustomer      map[uuid.UUID]int64
}

func computeAsOfSnapshot(data historicalPartnerData, asOf time.Time) asOfSnapshot {
	snap := asOfSnapshot{
		allocatedByInvoice: map[uuid.UUID]int64{},
		allocatedByCredit:  map[uuid.UUID]int64{},
		netByCustomer:      map[uuid.UUID]int64{},
	}
	invSet := make(map[uuid.UUID]bool, len(data.invoices))
	for _, inv := range data.invoices {
		if docActiveAsOf(inv.status, inv.invoiceDate, inv.voidEntryID, inv.voidedAt, data.voidDates, asOf) {
			snap.activeInvoices = append(snap.activeInvoices, inv)
			invSet[inv.id] = true
			snap.netByCustomer[inv.customerID] += inv.totalCents
		}
	}
	crSet := make(map[uuid.UUID]bool, len(data.credits))
	for _, cr := range data.credits {
		if docActiveAsOf(cr.status, cr.docDate, cr.voidEntryID, cr.voidedAt, data.voidDates, asOf) {
			snap.activeCredits = append(snap.activeCredits, cr)
			crSet[cr.id] = true
			snap.netByCustomer[cr.customerID] -= cr.totalCents
		}
	}
	for _, a := range data.allocs {
		if a.appliedOn.After(asOf) || !invSet[a.invoiceID] {
			continue
		}
		if a.status == "reversed" && (a.reversedOn == nil || !a.reversedOn.After(asOf)) {
			continue
		}
		var creditID uuid.UUID
		if a.receiptID != nil && crSet[*a.receiptID] {
			creditID = *a.receiptID
		} else if a.creditNoteID != nil && crSet[*a.creditNoteID] {
			creditID = *a.creditNoteID
		} else {
			continue
		}
		snap.allocatedByInvoice[a.invoiceID] += a.amountCents
		snap.allocatedByCredit[creditID] += a.amountCents
	}
	for _, rf := range data.refunds {
		if !docActiveAsOf(rf.status, rf.refundDate, rf.voidEntryID, rf.voidedAt, data.voidDates, asOf) {
			continue
		}
		snap.netByCustomer[rf.customerID] += rf.amountCents
		if rf.sourceReceiptID != nil && crSet[*rf.sourceReceiptID] {
			snap.allocatedByCredit[*rf.sourceReceiptID] += rf.amountCents
		} else if rf.sourceCreditNoteID != nil && crSet[*rf.sourceCreditNoteID] {
			snap.allocatedByCredit[*rf.sourceCreditNoteID] += rf.amountCents
		}
	}
	return snap
}

func docActiveAsOf(status string, docDate time.Time, voidEntryID *uuid.UUID, voidedAt *time.Time, voidDates map[uuid.UUID]time.Time, asOf time.Time) bool {
	if docDate.After(asOf) {
		return false
	}
	if status == "posted" {
		return true
	}
	if status != "void" {
		return false
	}
	if vd, ok := resolveVoidDate(voidEntryID, voidedAt, voidDates); ok {
		return vd.After(asOf)
	}
	return false
}

func resolveVoidDate(voidEntryID *uuid.UUID, voidedAt *time.Time, voidDates map[uuid.UUID]time.Time) (time.Time, bool) {
	if voidEntryID != nil {
		if d, ok := voidDates[*voidEntryID]; ok {
			return d, true
		}
	}
	if voidedAt != nil {
		y, m, d := voidedAt.UTC().Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), true
	}
	return time.Time{}, false
}

func parseCents(s string) (int64, error) {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, errors.New("invalid decimal amount")
	}
	return roundHalfUpCents(r), nil
}
