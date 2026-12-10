package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool manages database connections and starts transactions with request scope.
type Pool struct {
	pool *pgxpool.Pool
}

// TxOptions carries the verified IDs for the transaction. An empty ID leaves that scope unset.
type TxOptions struct {
	CompanyID string
	UserID    string
	Platform  bool
	Isolation pgx.TxIsoLevel
}

func Open(ctx context.Context, databaseURL string) (*Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	cfg.AfterConnect = verifyAppRole
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Pool{pool: pool}, nil
}

func verifyAppRole(ctx context.Context, conn *pgx.Conn) error {
	var allowed bool
	err := conn.QueryRow(ctx, `
		SELECT session_user = 'fin_app' AND current_user = 'fin_app'
		       AND NOT (rolsuper OR rolbypassrls)
		       AND NOT pg_has_role(current_user, 'fin_owner', 'MEMBER')
		FROM pg_roles WHERE rolname = current_user
	`).Scan(&allowed)
	if err != nil {
		return fmt.Errorf("verify API database role: %w", err)
	}
	if !allowed {
		return errors.New("API database connections require the restricted fin_app role")
	}
	return nil
}

func (p *Pool) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

func (p *Pool) Close() {
	p.pool.Close()
}

// WithTx sets request scope on the transaction before running fn.
func (p *Pool) WithTx(ctx context.Context, opts TxOptions, fn func(pgx.Tx) error) error {
	tx, err := p.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: opts.Isolation})
	if err != nil {
		return fmt.Errorf("begin database transaction: %w", err)
	}
	defer func() {
		// Give PostgreSQL time to roll back even if the request was canceled.
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	_, err = tx.Exec(ctx, `
		SELECT set_config('app.company_id', $1, true),
		       set_config('app.user_id', $2, true),
		       set_config('app.platform_access', $3::boolean::text, true)
	`, opts.CompanyID, opts.UserID, opts.Platform)
	if err != nil {
		return fmt.Errorf("set database transaction scope: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
