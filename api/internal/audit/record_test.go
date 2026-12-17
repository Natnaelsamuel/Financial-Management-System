package audit

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestRedact(t *testing.T) {
	encoded, err := redact("user", Snapshot{
		"email": "user@example.test", "name": map[string]any{"password": "nested-secret"},
		"failed_login_count": int32(2), "is_active": true, "locked_until": nil,
		"password": "reset-secret", "password_hash": "argon2-secret",
		"token_hash": "token-hash", "access_token": "access-value", "refresh_token": "refresh-value",
		"email_token": "verification-value",
	})
	require.NoError(t, err)
	require.JSONEq(t, `{"email":"user@example.test","failed_login_count":2,"is_active":true,"locked_until":null}`, string(encoded))
	encoded, err = redact("session", nil)
	require.NoError(t, err)
	require.Nil(t, encoded)
}

func TestRedactJournalEntry(t *testing.T) {
	encoded, err := redact("journal_entry", Snapshot{
		"description": "Journal entry",
		"token":       "header secret",
		"lines": []Snapshot{
			{"line_number": int32(1), "debit": "1.00", "credit": "0.00", "memo": "Receipt", "token": "line secret"},
			{"line_number": int32(2), "debit": "0.00", "credit": "1.00", "memo": Snapshot{"token": "nested secret"}},
		},
	})
	require.NoError(t, err)
	require.JSONEq(t, `{"description":"Journal entry","lines":[
		{"line_number":1,"debit":"1.00","credit":"0.00","memo":"Receipt"},
		{"line_number":2,"debit":"0.00","credit":"1.00"}]}`, string(encoded))
}

func TestRedactPhase3Entities(t *testing.T) {
	idA := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	idB := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	voidReason := "Entered in error"

	cases := []struct {
		entity   string
		snapshot Snapshot
		wantJSON string
	}{
		{
			entity: "tax_rate",
			snapshot: Snapshot{
				"name": "VAT 15%", "rate": "15.0000", "kind": "vat",
				"applies_to": "sales", "account_id": &idA, "is_active": true, "secret": "drop",
			},
			wantJSON: `{"name":"VAT 15%","rate":"15.0000","kind":"vat","applies_to":"sales","account_id":"11111111-1111-1111-1111-111111111111","is_active":true}`,
		},
		{
			entity: "account_mapping",
			snapshot: Snapshot{
				"key": "accounts_receivable", "account_id": idA, "account_code": "1200", "account_name": "Accounts receivable", "secret": "drop",
			},
			wantJSON: `{"key":"accounts_receivable","account_id":"11111111-1111-1111-1111-111111111111","account_code":"1200","account_name":"Accounts receivable"}`,
		},
		{
			entity: "customer",
			snapshot: Snapshot{
				"code": "C-000001", "name": "Selam Trading", "tin": "0044556677", "payment_terms_days": int32(30),
				"credit_limit": "1000.00", "is_withholding_agent": false, "is_active": true, "secret": "drop",
			},
			wantJSON: `{"code":"C-000001","name":"Selam Trading","tin":"0044556677","payment_terms_days":30,"credit_limit":"1000.00","is_withholding_agent":false,"is_active":true}`,
		},
		{
			entity: "sales_invoice",
			snapshot: Snapshot{
				"customer_id": idA, "invoice_number": "INV-000001", "invoice_date": "2032-01-10", "due_date": "2032-02-09",
				"status": "posted", "reference": "SO-77", "subtotal": "200.00", "vat_total": "30.00", "total": "230.00",
				"journal_entry_id": &idB, "batch_id": nil, "void_reason": &voidReason, "void_entry_id": &idB, "secret": "drop",
			},
			wantJSON: `{"customer_id":"11111111-1111-1111-1111-111111111111","invoice_number":"INV-000001","invoice_date":"2032-01-10","due_date":"2032-02-09","status":"posted","reference":"SO-77","subtotal":"200.00","vat_total":"30.00","total":"230.00","journal_entry_id":"22222222-2222-2222-2222-222222222222","batch_id":null,"void_reason":"Entered in error","void_entry_id":"22222222-2222-2222-2222-222222222222"}`,
		},
		{
			entity: "receipt",
			snapshot: Snapshot{
				"customer_id": idA, "receipt_number": "RCT-000001", "receipt_date": "2032-01-20", "account_id": idB,
				"payment_method": "cash", "amount_received": "200.00", "withholding_amount": "0.00", "total_settled": "200.00",
				"force_withholding": false, "status": "void", "journal_entry_id": &idB, "batch_id": &idA, "void_reason": &voidReason, "void_entry_id": &idB, "secret": "drop",
			},
			wantJSON: `{"customer_id":"11111111-1111-1111-1111-111111111111","receipt_number":"RCT-000001","receipt_date":"2032-01-20","account_id":"22222222-2222-2222-2222-222222222222","payment_method":"cash","amount_received":"200.00","withholding_amount":"0.00","total_settled":"200.00","force_withholding":false,"status":"void","journal_entry_id":"22222222-2222-2222-2222-222222222222","batch_id":"11111111-1111-1111-1111-111111111111","void_reason":"Entered in error","void_entry_id":"22222222-2222-2222-2222-222222222222"}`,
		},
		{
			entity: "credit_note",
			snapshot: Snapshot{
				"customer_id": idA, "original_invoice_id": &idB, "credit_note_number": "CN-000001", "credit_note_date": "2032-01-22",
				"reason": "Service discount", "status": "posted", "subtotal": "50.00", "vat_total": "7.50", "total": "57.50",
				"journal_entry_id": &idB, "batch_id": nil, "void_reason": nil, "void_entry_id": nil, "secret": "drop",
			},
			wantJSON: `{"customer_id":"11111111-1111-1111-1111-111111111111","original_invoice_id":"22222222-2222-2222-2222-222222222222","credit_note_number":"CN-000001","credit_note_date":"2032-01-22","reason":"Service discount","status":"posted","subtotal":"50.00","vat_total":"7.50","total":"57.50","journal_entry_id":"22222222-2222-2222-2222-222222222222","batch_id":null,"void_reason":null,"void_entry_id":null}`,
		},
		{
			entity: "allocation",
			snapshot: Snapshot{
				"customer_id": idA, "invoice_id": idB, "receipt_id": &idA, "credit_note_id": nil,
				"amount": "50.00", "status": "active", "applied_on": "2032-01-20", "reversed_on": nil, "secret": "drop",
			},
			wantJSON: `{"customer_id":"11111111-1111-1111-1111-111111111111","invoice_id":"22222222-2222-2222-2222-222222222222","receipt_id":"11111111-1111-1111-1111-111111111111","credit_note_id":null,"amount":"50.00","status":"active","applied_on":"2032-01-20","reversed_on":null}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.entity, func(t *testing.T) {
			encoded, err := redact(tc.entity, tc.snapshot)
			require.NoError(t, err)
			require.JSONEq(t, tc.wantJSON, string(encoded))
		})
	}
}
