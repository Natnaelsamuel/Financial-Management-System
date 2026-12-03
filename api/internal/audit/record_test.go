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
