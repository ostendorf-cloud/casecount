// SPDX-License-Identifier: Elastic-2.0

package db

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
)

// InUserTx runs fn in one transaction that sees and writes only what the person may. This is the
// only place that sets the person. The setting is local to the transaction, so a pooled connection
// does not keep it.
func InUserTx(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", userID.String()); err != nil {
			return fmt.Errorf("set the person of the transaction: %w", err)
		}
		return fn(sqlcgen.New(tx))
	})
}

func inTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(context.WithoutCancel(ctx))
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
