package company

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
)

const setRLSScope = `
	SELECT set_config('app.company_id', $1, true), set_config('app.user_id', $2, true)
`

func TestCompanyRowLevelSecurity(t *testing.T) {
	pool := dbtest.Open(t, 1)
	ctx := t.Context()

	t.Run("all tenant tables are owned by fin_owner and force RLS", func(t *testing.T) {
		var violations []string
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT ARRAY(
				SELECT format('%I.%I', n.nspname, c.relname)
				FROM pg_class c
				JOIN pg_namespace n ON n.oid = c.relnamespace
				WHERE n.nspname IN ('company', 'accounting', 'audit', 'partners')
				  AND c.relkind IN ('r', 'p')
				  AND (
				      (n.nspname = 'company' AND c.relname = 'companies')
				      OR EXISTS (
				          SELECT FROM pg_attribute a
				          WHERE a.attrelid = c.oid AND a.attname = 'company_id'
				            AND a.attnum > 0 AND NOT a.attisdropped
				      )
				  )
				  AND NOT (c.relrowsecurity AND c.relforcerowsecurity AND pg_get_userbyid(c.relowner) = 'fin_owner')
				ORDER BY n.nspname, c.relname
			)
		`).Scan(&violations))
		require.Empty(t, violations)
	})

	createUser := func(email string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		require.NoError(t, pool.QueryRow(ctx, `
			INSERT INTO auth.users (email, password_hash, name)
			VALUES ($1, 'unused', 'Test User') RETURNING id
		`, email).Scan(&id))
		return id
	}
	createCompany := func(name string, users ...uuid.UUID) (uuid.UUID, []uuid.UUID) {
		t.Helper()
		id := uuid.New()
		memberships := make([]uuid.UUID, len(users))
		require.NoError(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, setRLSScope, id.String(), ""); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO company.companies (id, name) VALUES ($1, $2)", id, name); err != nil {
				return err
			}
			for i, user := range users {
				err := tx.QueryRow(ctx, `
					INSERT INTO company.memberships (company_id, user_id, role)
					VALUES ($1, $2, 'admin') RETURNING id
				`, id, user).Scan(&memberships[i])
				if err != nil {
					return err
				}
			}
			return nil
		}))
		return id, memberships
	}

	userA := createUser("user-a@example.test")
	userB := createUser("user-b@example.test")
	companyA, membersA := createCompany("Company A", userA, userB)
	companyB, membersB := createCompany("Company B", userB)

	// Use a fresh connection to check settings that have never been set.
	conn, err := pgx.ConnectConfig(ctx, pool.Config().ConnConfig)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close(context.Background()) })

	for _, tc := range []struct {
		name        string
		setScope    bool
		companyID   string
		userID      string
		companies   []uuid.UUID
		memberships []uuid.UUID
	}{
		{name: "unset settings"},
		{name: "empty settings", setScope: true},
		{
			name: "company scope only", setScope: true, companyID: companyA.String(),
			companies: []uuid.UUID{companyA}, memberships: membersA,
		},
		{
			name: "user scope only", setScope: true, userID: userA.String(),
			companies: []uuid.UUID{companyA}, memberships: membersA[:1],
		},
		{
			name: "company and user scope", setScope: true, companyID: companyA.String(), userID: userB.String(),
			companies: []uuid.UUID{companyA, companyB}, memberships: []uuid.UUID{membersA[0], membersA[1], membersB[0]},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
				if tc.setScope {
					if _, err := tx.Exec(ctx, setRLSScope, tc.companyID, tc.userID); err != nil {
						return err
					}
				}
				var companies, memberships []uuid.UUID
				if err := tx.QueryRow(ctx, `
					SELECT ARRAY(SELECT id FROM company.companies), ARRAY(SELECT id FROM company.memberships)
				`).Scan(&companies, &memberships); err != nil {
					return err
				}
				require.ElementsMatch(t, tc.companies, companies)
				require.ElementsMatch(t, tc.memberships, memberships)
				return nil
			}))
		})
	}

	t.Run("out-of-scope inserts are rejected", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			query string
			args  []any
		}{
			{"company", "INSERT INTO company.companies (id, name) VALUES ($1, 'Unscoped Company')", []any{uuid.New()}},
			{"own membership in company B", "INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'admin')", []any{companyB, userA}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
					if _, err := tx.Exec(ctx, setRLSScope, companyA.String(), userA.String()); err != nil {
						return err
					}
					_, err := tx.Exec(ctx, tc.query, tc.args...)
					return err
				})
				var pgErr *pgconn.PgError
				require.ErrorAs(t, err, &pgErr)
				require.Equal(t, "42501", pgErr.Code)
				require.Contains(t, pgErr.Message, "row-level security")
			})
		}
	})

	t.Run("company B updates and deletes affect zero rows", func(t *testing.T) {
		// This user can read company B and their membership there.
		require.NoError(t, pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, setRLSScope, companyA.String(), userB.String()); err != nil {
				return err
			}
			for _, query := range []string{
				"UPDATE company.companies SET name = 'Changed' WHERE id = $1",
				"UPDATE company.memberships SET role = 'finance' WHERE company_id = $1",
				"DELETE FROM company.companies WHERE id = $1",
				"DELETE FROM company.memberships WHERE company_id = $1",
			} {
				tag, err := tx.Exec(ctx, query, companyB)
				if err != nil {
					return err
				}
				require.Zero(t, tag.RowsAffected(), query)
			}
			return nil
		}))
	})
}
