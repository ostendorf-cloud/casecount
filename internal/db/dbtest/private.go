// SPDX-License-Identifier: Elastic-2.0
// Package dbtest starts an isolated PostgreSQL cluster on a private socket.
package dbtest

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostendorf-cloud/casecount/internal/db"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type Cluster struct{ Owner, App, Accounts *pgxpool.Pool }

func Empty(t *testing.T) Cluster {
	t.Helper()
	dir, e := os.MkdirTemp("", "ccpg-")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	data := filepath.Join(dir, "db")
	run := func(name string, args ...string) {
		t.Helper()
		if out, e := exec.Command(name, args...).CombinedOutput(); e != nil {
			t.Fatalf("%s: %v %s", name, e, out)
		}
	}
	run("initdb", "-D", data, "-U", "postgres", "--auth=trust", "--no-sync", "--locale=C.UTF-8")
	run("pg_ctl", "-D", data, "-w", "-l", dir+"/log", "-o", "-c listen_addresses='' -k '"+strings.ReplaceAll(dir, "'", "'\\''")+"'", "start")
	t.Cleanup(func() { run("pg_ctl", "-D", data, "-m", "immediate", "stop") })
	ctx := context.Background()
	open := func(role, database string) *pgxpool.Pool {
		t.Helper()
		p, e := pgxpool.New(ctx, "postgres://"+role+"@/"+database+"?host="+url.QueryEscape(dir))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(p.Close)
		return p
	}
	if _, e := open("postgres", "postgres").Exec(ctx, "CREATE DATABASE casecount"); e != nil {
		t.Fatal(e)
	}
	roles, e := os.ReadFile("../../build/postgres/roles.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = open("postgres", "casecount").Exec(ctx, string(roles)); e != nil {
		t.Fatal(e)
	}
	return Cluster{open("casecount_migrate", "casecount"), open("casecount_app", "casecount"), open("casecount_accounts", "casecount")}
}
func New(t *testing.T) Cluster {
	t.Helper()
	c := Empty(t)
	ctx := t.Context()
	if e := db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", false); e != nil {
		t.Fatal(e)
	}
	for role, p := range map[string]*pgxpool.Pool{"casecount_app": c.App, "casecount_accounts": c.Accounts} {
		if e := db.CheckRole(ctx, p, role); e != nil {
			t.Fatal(e)
		}
	}
	return c
}

func (c Cluster) RollbackTo(t *testing.T, target int64) {
	t.Helper()
	ctx := t.Context()
	for {
		var version int64
		if err := c.Owner.QueryRow(ctx, "SELECT max(version_id) FROM goose_db_version WHERE is_applied").Scan(&version); err != nil {
			t.Fatal(err)
		}
		if version == target {
			return
		}
		if version < target {
			t.Fatalf("rolled back to %d, wanted %d", version, target)
		}
		if err := db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", true); err != nil {
			t.Fatal(err)
		}
	}
}
