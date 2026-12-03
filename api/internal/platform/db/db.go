package db

import (
	"context"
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
}

func Open(ctx context.Context, databaseURL string) (*Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	return &Pool{pool: pool}, nil
}

func (p *Pool) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

func (p *Pool) Close() {
	p.pool.Close()
}

// WithTx sets request scope on the transaction before running fn.
func (p *Pool) WithTx(ctx context.Context, opts TxOptions, fn func(pgx.Tx) error) error {
	tx, err := p.pool.Begin(ctx)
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
		       set_config('app.user_id', $2, true)
	`, opts.CompanyID, opts.UserID)
	if err != nil {
		return fmt.Errorf("set database transaction scope: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
