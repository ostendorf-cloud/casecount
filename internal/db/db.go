// SPDX-License-Identifier: Elastic-2.0
// Package db manages the separate application and session schemas.
package db

import (
	"context"
	"embed"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/ostendorf-cloud/accounts-go"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"io/fs"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed access.sql
var access string

func Accounts() accounts.PostgresConfig { return accounts.PostgresConfig{Schema: "accounts_go"} }

func Migrate(ctx context.Context, p *pgxpool.Pool, name, owner string, down bool) error {
	conn := stdlib.OpenDBFromPool(p)
	defer func() { _ = conn.Close() }()
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	g, err := goose.NewProvider(goose.DialectPostgres, conn, files, goose.WithAllowOutofOrder(true), goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	if down {
		_, err = g.Down(ctx)
		return err
	}
	if _, err = g.Up(ctx); err != nil {
		return err
	}
	if err = Accounts().Migrate(ctx, p); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, access); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "LOCK TABLE businesses IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO businesses(name) SELECT $1 WHERE NOT EXISTS(SELECT 1 FROM businesses)", name)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "SELECT initialize_owner($1)", owner)
		return err
	})
}
func CheckRole(ctx context.Context, p *pgxpool.Pool, role string) error {
	var ok bool
	err := p.QueryRow(ctx, `SELECT current_user=$1 AND NOT rolsuper AND NOT rolbypassrls AND NOT rolcreaterole
 AND NOT EXISTS (SELECT FROM pg_class c JOIN pg_namespace n ON c.relnamespace=n.oid
 WHERE n.nspname IN ('public','accounts_go') AND c.relkind='r' AND
 (pg_has_role(c.relowner,'MEMBER') OR (n.nspname=CASE WHEN $1='casecount_app' THEN 'accounts_go' ELSE 'public' END
 AND has_table_privilege(c.oid,'SELECT,INSERT,DELETE,UPDATE'))))
 FROM pg_roles WHERE rolname=current_user`, role).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("unsafe database role")
	}
	return nil
}
