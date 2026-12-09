package audit

import (
	"testing"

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
