// Package dbtest starts a disposable PostgreSQL database for integration tests.
package dbtest

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Natnaelsamuel/Financial-Management-System/api/migrations"
)

// Open starts PostgreSQL, applies the migrations as fin_owner, and returns a
// fin_app pool. The pool and container are cleaned up when t finishes.
func Open(t testing.TB, maxConns int32) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("PostgreSQL integration test requires Docker")
	}

	const (
		database      = "financial_management_test"
		ownerPassword = "test-owner"
		appPassword   = "test-app"
	)
	bootstrap, err := migrations.Files.ReadFile("bootstrap/10-create-roles.sh")
	if err != nil {
		t.Fatalf("read PostgreSQL role bootstrap: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	container, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase(database),
		testcontainers.WithEnv(map[string]string{
			"FIN_OWNER_PASSWORD": ownerPassword,
			"FIN_APP_PASSWORD":   appPassword,
		}),
		testcontainers.WithFiles(testcontainers.ContainerFile{
			Reader:            bytes.NewReader(bootstrap),
			ContainerFilePath: "/docker-entrypoint-initdb.d/10-create-roles.sh",
			FileMode:          0o755,
		}),
		postgres.BasicWaitStrategies(),
	)
	if container != nil {
		testcontainers.CleanupContainer(t, container)
	}
	if err != nil {
		t.Fatalf("start PostgreSQL test container: %v", err)
	}

	endpoint, err := container.PortEndpoint(ctx, "5432/tcp", "")
	if err != nil {
		t.Fatalf("get PostgreSQL endpoint: %v", err)
	}
	databaseURL := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("fin_owner", ownerPassword),
		Host:     endpoint,
		Path:     "/" + database,
		RawQuery: "sslmode=disable&connect_timeout=5",
	}
	migrateAsOwner(t, databaseURL.String())

	databaseURL.User = url.UserPassword("fin_app", appPassword)
	config, err := pgxpool.ParseConfig(databaseURL.String())
	if err != nil {
		t.Fatal("parse PostgreSQL test pool configuration")
	}
	config.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("open PostgreSQL test pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("connect as fin_app: %v", err)
	}
	return pool
}

func migrateAsOwner(t testing.TB, databaseURL string) {
	t.Helper()
	source, err := iofs.New(migrations.Files, ".")
	if err != nil {
		t.Fatalf("open migration source: %v", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, databaseURL)
	if err != nil {
		t.Fatalf("open PostgreSQL migrations: %v", err)
	}
	defer func() {
		sourceErr, databaseErr := m.Close()
		if err := errors.Join(sourceErr, databaseErr); err != nil {
			t.Errorf("close PostgreSQL migrations: %v", err)
		}
	}()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("apply PostgreSQL migrations: %v", err)
	}
}
