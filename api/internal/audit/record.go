package audit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit/auditsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

type Actor struct {
	UserID     uuid.UUID
	Email      string
	Role       string
	IsPlatform bool
}

const PlatformAdminRole = "platform_admin"

type actorKey struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, actor)
}

func ActorFrom(ctx context.Context) Actor {
	actor, _ := ctx.Value(actorKey{}).(Actor)
	return actor
}

type Snapshot map[string]any

type Entry struct {
	CompanyID  uuid.UUID
	Action     string
	EntityType string
	EntityID   uuid.UUID
	Before     Snapshot
	After      Snapshot
}

// Record appends an entry using the transaction of the audited operation.
func Record(ctx context.Context, tx pgx.Tx, entry Entry) error {
	before, err := redact(entry.EntityType, entry.Before)
	if err != nil {
		return err
	}
	after, err := redact(entry.EntityType, entry.After)
	if err != nil {
		return err
	}
	actor := ActorFrom(ctx)
	request := httpapi.RequestMetadata(ctx)
	return auditsql.New(tx).InsertLog(ctx, auditsql.InsertLogParams{
		CompanyID: nullableUUID(entry.CompanyID), ActorUserID: nullableUUID(actor.UserID),
		ActorEmail: actor.Email, ActorRole: actor.Role, ActorIsPlatform: actor.IsPlatform,
		Action: entry.Action, EntityType: entry.EntityType, EntityID: nullableUUID(entry.EntityID),
		Before: before, After: after, IpAddress: request.IP, UserAgent: request.UserAgent, RequestID: request.ID,
	})
}

func nullableUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil}
}

var allowedFields = map[string][]string{
	"user": {"id", "email", "name", "is_active", "is_platform_admin", "email_verified_at", "failed_login_count", "locked_until", "created_at", "updated_at", "password_changed"},
	"company": {"id", "name", "tin", "address", "contact_phone", "registration_notes", "base_currency", "fiscal_year_start_month", "calendar_type",
		"accounting_method", "language", "finance_can_view_all_activity", "posting_mode", "batch_requires_second_poster", "status",
		"reviewed_by", "reviewed_at", "rejection_reason", "plan_id", "created_at", "updated_at", "accounting_settings_complete"},
	"invitation": {"id", "email", "role", "invited_by", "expires_at", "accepted_at", "revoked_at", "membership_id", "user_id", "account_created"},
	"membership": {"id", "company_id", "user_id", "role", "status", "created_at"},
	"account": {"id", "company_id", "code", "name", "type", "subtype", "parent_id", "normal_balance",
		"is_postable", "is_active", "is_system", "created_at", "updated_at"},
	"fiscal_year": {"id", "company_id", "name", "start_date", "end_date", "status", "closed_by", "closed_at", "created_at", "updated_at", "reopen_reason"},
	"fiscal_period": {"id", "company_id", "fiscal_year_id", "number", "name", "start_date", "end_date", "status",
		"closed_by", "closed_at", "created_at", "updated_at", "reopen_reason"},
	"journal_entry": {"id", "company_id", "entry_number", "number_seq", "entry_date", "fiscal_period_id", "batch_id", "description", "source_type", "source_id",
		"status", "version", "reverses_entry_id", "reversed_by_entry_id", "created_by", "created_at", "updated_by", "updated_at", "posted_by", "posted_at",
		"total_debit", "total_credit", "is_balanced", "lines", "reversal_reason"},
	"journal_line": {"id", "company_id", "entry_id", "line_number", "account_id", "debit", "credit", "memo"},
	"journal_batch": {"id", "company_id", "batch_number", "name", "description", "status", "control_total", "version", "created_by",
		"created_at", "updated_at", "posted_by", "posted_at", "entry_count", "entry_numbers", "total_debit", "total_credit"},
	"tax_rate":        {"name", "rate", "kind", "applies_to", "account_id", "input_account_id", "is_active"},
	"account_mapping": {"key", "account_id", "account_code", "account_name"},
	"customer": {"code", "name", "tin", "vat_registration_number", "contact_name", "phone", "email", "address",
		"payment_terms_days", "credit_limit", "is_withholding_agent", "is_active", "notes"},
	"vendor": {"code", "name", "tin", "vat_registration_number", "contact_name", "phone", "email", "address",
		"bank_name", "bank_account_number", "payment_terms_days", "default_withholding_rate_id", "is_active", "notes"},
	"purchase_bill": {"vendor_id", "bill_number", "vendor_invoice_number", "bill_date", "due_date", "status",
		"subtotal", "vat_total", "total", "journal_entry_id", "void_reason", "void_entry_id"},
	"vendor_payment": {"vendor_id", "payment_number", "payment_date", "account_id", "payment_method", "amount_paid",
		"withholding_amount", "total_settled", "status", "journal_entry_id", "void_reason", "void_entry_id"},
	"payable_allocation": {"vendor_id", "bill_id", "payment_id", "debit_note_id", "amount", "status", "applied_on", "reversed_on"},
	"debit_note": {"vendor_id", "original_bill_id", "debit_note_number", "debit_note_date", "reason",
		"status", "subtotal", "vat_total", "total", "journal_entry_id", "void_reason", "void_entry_id"},
	"refund": {"direction", "customer_id", "vendor_id", "refund_number", "refund_date", "account_id",
		"payment_method", "amount", "source_receipt_id", "source_credit_note_id", "source_payment_id",
		"source_debit_note_id", "status", "journal_entry_id", "void_reason", "void_entry_id"},
	"sales_invoice": {"customer_id", "invoice_number", "invoice_date", "due_date", "status", "reference",
		"subtotal", "vat_total", "total", "journal_entry_id", "batch_id", "void_reason", "void_entry_id"},
	"receipt": {"customer_id", "receipt_number", "receipt_date", "account_id", "payment_method", "amount_received",
		"withholding_amount", "total_settled", "force_withholding", "status", "journal_entry_id", "batch_id", "void_reason", "void_entry_id"},
	"credit_note": {"customer_id", "original_invoice_id", "credit_note_number", "credit_note_date", "reason",
		"status", "subtotal", "vat_total", "total", "journal_entry_id", "batch_id", "void_reason", "void_entry_id"},
	"allocation": {"customer_id", "invoice_id", "receipt_id", "credit_note_id", "amount", "status", "applied_on", "reversed_on"},
	"bank_account": {"id", "company_id", "name", "kind", "account_id", "bank_name", "account_number",
		"default_fee_account_id", "default_interest_account_id", "is_active", "notes", "version",
		"reconcile_start_date", "reconcile_start_balance", "ledger_balance", "opening_items_total", "difference"},
	"opening_item": {"id", "company_id", "bank_account_id", "kind", "item_date", "reference", "description", "amount"},
	"reconciliation": {"id", "company_id", "bank_account_id", "reconciliation_number", "statement_date",
		"statement_ending_balance", "beginning_balance", "cleared_total", "cleared_balance",
		"difference", "ticked_count", "status", "version", "undo_reason"},
	"bank_transaction": {"id", "company_id", "kind", "bank_account_id", "counter_account_id", "to_bank_account_id",
		"txn_date", "amount", "reference", "description", "number", "number_seq", "status",
		"journal_entry_id", "batch_id", "version", "void_reason", "void_entry_id"},
	"bank_statement": {"id", "company_id", "bank_account_id", "period_from", "period_to",
		"opening_balance", "closing_balance", "file_name", "file_hash", "line_count", "skipped_duplicates"},
	"bank_statement_line": {"id", "company_id", "statement_id", "bank_account_id",
		"line_number", "txn_date", "amount", "status"},
	"session":     {"active_company_id", "expires_at", "revoked"},
	"email_token": {"purpose", "expires_at"},
}

func redact(entity string, state Snapshot) ([]byte, error) {
	if state == nil {
		return nil, nil
	}
	return json.Marshal(safeSnapshot(entity, state))
}

func safeSnapshot(entity string, state Snapshot) Snapshot {
	safe := make(Snapshot)
	for _, key := range allowedFields[entity] {
		value, present := state[key]
		if !present {
			continue
		}
		if entity == "journal_entry" && key == "lines" {
			if lines, ok := value.([]Snapshot); ok {
				safeLines := make([]Snapshot, 0, len(lines))
				for _, line := range lines {
					safeLines = append(safeLines, safeSnapshot("journal_line", line))
				}
				safe[key] = safeLines
			}
			continue
		}
		if entity == "journal_batch" && key == "entry_numbers" {
			if numbers, ok := value.([]string); ok {
				safe[key] = numbers
			}
			continue
		}
		switch value.(type) {
		case nil, string, *string, bool, int, int32, *int64, uuid.UUID, *uuid.UUID, time.Time, *time.Time:
			safe[key] = value
		}
	}
	return safe
}
