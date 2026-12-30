// SPDX-License-Identifier: Elastic-2.0
package db_test

import (
	"bytes"
	"os"
	"os/exec"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/ostendorf-cloud/casecount/internal/db"
	"github.com/ostendorf-cloud/casecount/internal/db/dbtest"
)

func TestMembershipMigration(t *testing.T) {
	t.Parallel()
	c := dbtest.Empty(t)
	conn := stdlib.OpenDBFromPool(c.Owner)
	defer func() { _ = conn.Close() }()
	previous, err := goose.NewProvider(goose.DialectPostgres, conn, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = previous.UpTo(t.Context(), 20261229192000); err != nil {
		t.Fatal(err)
	}
	if err = db.Accounts().Migrate(t.Context(), c.Owner); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	migrate := func() {
		t.Helper()
		if err := db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", false); err != nil {
			t.Fatal(err)
		}
	}
	rollback := func() {
		t.Helper()
		if _, err := previous.DownTo(ctx, 20261229192000); err != nil {
			t.Fatal(err)
		}
	}
	execute := func(sql string) {
		t.Helper()
		if _, err := c.Owner.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	check := func(sql string) {
		t.Helper()
		var ok bool
		if err := c.Owner.QueryRow(ctx, sql).Scan(&ok); err != nil || !ok {
			t.Fatalf("%s: %v, %v", sql, ok, err)
		}
	}
	check("SELECT to_regnamespace('membership_saved') IS NULL")
	execute(`INSERT INTO businesses(name) VALUES('Demo');
 INSERT INTO users(name,email) VALUES('Author','author@example.org'),('Crew','crew@example.org');
 INSERT INTO business_members(business_id,user_id) SELECT b.id,u.id FROM businesses b CROSS JOIN users u;
 INSERT INTO products(business_id,name,tracking,manufacturer,category,description) SELECT id,'Cable','count','','','' FROM businesses;
 INSERT INTO stock_changes(business_id,product_id,created_by,delta,reason,note)
 SELECT p.business_id,p.id,u.id,5,'purchase','Batch' FROM products p CROSS JOIN users u WHERE u.name='Author'`)
	migrate()
	check("SELECT count(*)=2 AND bool_and(m.role=CASE WHEN u.name='Crew' THEN 'owner' ELSE 'warehouse' END) FROM business_members m JOIN users u ON u.id=m.user_id")
	check("SELECT owner_initialized AND pending_owner IS NULL FROM businesses")
	check("SELECT u.name='Author' AND s.delta=5 FROM stock_changes s JOIN users u ON u.id=s.created_by")
	snapshot := func() []byte {
		t.Helper()
		cfg := c.Owner.Config().ConnConfig
		out, err := exec.CommandContext(ctx, "pg_dump", "-h", cfg.Host, "-U", cfg.User, "-d", cfg.Database, "--schema=public", "--exclude-table=public.goose_db_version", "--restrict-key=fixture").CombinedOutput()
		if err != nil {
			t.Fatalf("pg_dump: %v %s", err, out)
		}
		return out
	}
	before := snapshot()
	rollback()
	migrate()
	if !bytes.Equal(before, snapshot()) {
		t.Fatal("schema, grants or data changed on round trip")
	}
	execute(`DELETE FROM business_members WHERE user_id IN (SELECT id FROM users WHERE name='Author');
 DELETE FROM users WHERE name='Author';
 UPDATE business_members SET role='office';
 UPDATE businesses SET owner_initialized=true,pending_owner='owner@example.org'`)
	check("SELECT created_by IS NULL FROM stock_changes")
	rollback()
	check("SELECT u.email='' AND u.name='Anonymous' FROM stock_changes s JOIN users u ON s.created_by=u.id")
	check("SELECT NOT has_schema_privilege('casecount_app','membership_saved','USAGE') AND NOT has_schema_privilege('casecount_accounts','membership_saved','USAGE')")
	migrate()
	check("SELECT created_by IS NULL AND delta=5 AND note='Batch' FROM stock_changes")
	check("SELECT owner_initialized AND pending_owner='owner@example.org' FROM businesses")
	check("SELECT role='office' FROM business_members")
	check("SELECT count(*)=1 FROM users")
}

func TestUpgradeOwner(t *testing.T) {
	t.Parallel()
	c := dbtest.New(t)
	ctx := t.Context()
	execute := func(stmt string) {
		t.Helper()
		if _, err := c.Owner.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	execute(`UPDATE businesses SET owner_initialized=false,pending_owner=NULL;
 INSERT INTO users(email,name) VALUES ('Crew@example.org','First'),('crew@example.org','Second');
 INSERT INTO business_members(business_id,user_id) SELECT b.id,u.id FROM businesses b CROSS JOIN users u`)
	if _, err := c.Owner.Exec(ctx, "SELECT initialize_owner('crew@example.org')"); err == nil {
		t.Fatal("ambiguous owner accepted")
	}
	execute("UPDATE users SET email='other@example.org' WHERE name='Second'")
	ch := make(chan error, 2)
	for range 2 {
		go func() { _, err := c.Owner.Exec(ctx, "SELECT initialize_owner('crew@example.org')"); ch <- err }()
	}
	for range 2 {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	execute("SELECT initialize_owner('other@example.org')")
	var ok bool
	if err := c.Owner.QueryRow(ctx, `SELECT count(*)=2 AND bool_and(m.role=CASE WHEN u.name='First' THEN 'owner' ELSE 'warehouse' END) FROM business_members m JOIN users u ON u.id=m.user_id`).Scan(&ok); err != nil || !ok {
		t.Fatalf("owner changed: %v", err)
	}
	execute("INSERT INTO businesses(name) VALUES('Other')")
	if _, err := c.Owner.Exec(ctx, "SELECT initialize_owner('crew@example.org')"); err == nil {
		t.Fatal("ambiguous business accepted")
	}
}
