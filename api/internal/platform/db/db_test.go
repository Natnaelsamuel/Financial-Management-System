package db

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db/dbtest"
)

func TestPostgresFoundation(t *testing.T) {
	raw, ownerURL := dbtest.OpenWithOwner(t, 2)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, err := Open(ctx, raw.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	scope := TxOptions{
		CompanyID: "11111111-1111-4111-8111-111111111111",
		UserID:    "22222222-2222-4222-8222-222222222222",
	}

	t.Run("schemas and restricted app role", func(t *testing.T) {
		var role string
		var restricted, canConnect, canCreate, canReadMigrations bool
		var schemas, extensions int
		err := pool.pool.QueryRow(ctx, `
			SELECT current_user,
			       NOT (rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb),
			       has_database_privilege(current_database(), 'CONNECT'),
			       has_database_privilege(current_database(), 'CREATE,TEMP'),
			       has_table_privilege('public.schema_migrations', 'SELECT,INSERT,UPDATE,DELETE'),
			       (SELECT count(*) FROM pg_namespace
			        WHERE nspname IN ('auth', 'company', 'accounting', 'audit')
			          AND pg_get_userbyid(nspowner) = 'fin_owner'
			          AND has_schema_privilege(oid, 'USAGE')
			          AND NOT has_schema_privilege(oid, 'CREATE')),
			       (SELECT count(*) FROM pg_extension WHERE extname IN ('citext', 'pgcrypto'))
			FROM pg_roles WHERE rolname = current_user
		`).Scan(&role, &restricted, &canConnect, &canCreate, &canReadMigrations, &schemas, &extensions)
		if err != nil {
			t.Fatal(err)
		}
		if role != "fin_app" || !restricted || !canConnect || canCreate || canReadMigrations || schemas != 4 || extensions != 2 {
			t.Errorf("role=%s restricted=%t connect=%t create=%t migrate_table_access=%t schemas=%d extensions=%d",
				role, restricted, canConnect, canCreate, canReadMigrations, schemas, extensions)
		}
	})

	t.Run("API pool rejects the owner role", func(t *testing.T) {
		owner, err := Open(ctx, ownerURL)
		if err != nil {
			t.Fatal(err)
		}
		defer owner.Close()
		if err := owner.Ping(ctx); err == nil || !strings.Contains(err.Error(), "require the restricted fin_app role") {
			t.Fatalf("Ping with fin_owner = %v, want API role rejection", err)
		}
	})

	t.Run("commits and clears transaction settings", func(t *testing.T) {
		spare := acquire(t, ctx, pool.pool)
		defer spare.Release()
		var pid int
		err := pool.WithTx(ctx, scope, func(tx pgx.Tx) error {
			pid = assertScope(t, ctx, tx, scope)
			// LISTEN takes effect only when its transaction commits.
			_, err := tx.Exec(ctx, "LISTEN tx_committed")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		conn := acquire(t, ctx, pool.pool)
		defer conn.Release()
		if got := assertScope(t, ctx, conn, TxOptions{}); got != pid {
			t.Fatalf("reused backend = %d, want %d", got, pid)
		}
		assertListening(t, ctx, conn, "tx_committed", true)
		if _, err := conn.Exec(ctx, "UNLISTEN tx_committed"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("clears settings and rolls back callback errors after cancellation", func(t *testing.T) {
		spare := acquire(t, ctx, pool.pool)
		defer spare.Release()
		requestCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		callbackErr := errors.New("callback failed")
		var pid int
		err := pool.WithTx(requestCtx, scope, func(tx pgx.Tx) error {
			pid = assertScope(t, requestCtx, tx, scope)
			if _, err := tx.Exec(requestCtx, "LISTEN tx_failed"); err != nil {
				return err
			}
			cancel()
			return callbackErr
		})
		if !errors.Is(err, callbackErr) {
			t.Fatalf("WithTx error = %v, want %v", err, callbackErr)
		}
		conn := acquire(t, ctx, pool.pool)
		defer conn.Release()
		if got := assertScope(t, ctx, conn, TxOptions{}); got != pid {
			t.Fatalf("reused backend = %d, want %d", got, pid)
		}
		assertListening(t, ctx, conn, "tx_failed", false)
	})

	t.Run("rolls back and propagates panic", func(t *testing.T) {
		spare := acquire(t, ctx, pool.pool)
		defer spare.Release()
		cause := errors.New("callback panicked")
		var pid int
		func() {
			defer func() {
				if got := recover(); got != cause {
					t.Errorf("recovered %v, want %v", got, cause)
				}
			}()
			if err := pool.WithTx(ctx, scope, func(tx pgx.Tx) error {
				pid = assertScope(t, ctx, tx, scope)
				if _, err := tx.Exec(ctx, "LISTEN tx_panicked"); err != nil {
					return err
				}
				panic(cause)
			}); err != nil {
				t.Error(err)
			}
		}()
		conn := acquire(t, ctx, pool.pool)
		defer conn.Release()
		if got := assertScope(t, ctx, conn, TxOptions{}); got != pid {
			t.Fatalf("reused backend = %d, want %d", got, pid)
		}
		assertListening(t, ctx, conn, "tx_panicked", false)
	})

	t.Run("isolates two checked-out connections", func(t *testing.T) {
		otherScope := TxOptions{
			CompanyID: "33333333-3333-4333-8333-333333333333",
			UserID:    "44444444-4444-4444-8444-444444444444",
		}
		err := pool.WithTx(ctx, scope, func(outer pgx.Tx) error {
			outerPID := assertScope(t, ctx, outer, scope)
			assertScope(t, ctx, pool.pool, TxOptions{})
			if err := pool.WithTx(ctx, otherScope, func(inner pgx.Tx) error {
				if assertScope(t, ctx, inner, otherScope) == outerPID {
					t.Error("transactions used the same backend")
				}
				assertScope(t, ctx, outer, scope)
				return nil
			}); err != nil {
				return err
			}
			assertScope(t, ctx, pool.pool, TxOptions{})
			assertScope(t, ctx, outer, scope)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func acquire(t *testing.T, ctx context.Context, pool *pgxpool.Pool) *pgxpool.Conn {
	t.Helper()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func assertScope(t *testing.T, ctx context.Context, conn interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, want TxOptions) int {
	t.Helper()
	var pid int
	var got TxOptions
	if err := conn.QueryRow(ctx, `
		SELECT pg_backend_pid(),
		       COALESCE(current_setting('app.company_id', true), ''),
		       COALESCE(current_setting('app.user_id', true), '')
	`).Scan(&pid, &got.CompanyID, &got.UserID); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("backend %d scope = %+v, want %+v", pid, got, want)
	}
	return pid
}

func assertListening(t *testing.T, ctx context.Context, conn *pgxpool.Conn, channel string, want bool) {
	t.Helper()
	var got bool
	if err := conn.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM pg_listening_channels() AS channels(name) WHERE name = $1)
	`, channel).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("listening on %s = %t, want %t", channel, got, want)
	}
}
