// SPDX-License-Identifier: Elastic-2.0
package db_test

import (
	"testing"

	"github.com/ostendorf-cloud/casecount/internal/db"
	"github.com/ostendorf-cloud/casecount/internal/db/dbtest"
)

func TestMembershipMigration(t *testing.T) {
	t.Parallel()
	c := dbtest.New(t)
	ctx := t.Context()
	migrate := func(down bool) {
		t.Helper()
		if err := db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", down); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string) {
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
	migrate(true)
	exec(`INSERT INTO users(name,email) VALUES('Author','author@example.org'),('Crew','crew@example.org');
 INSERT INTO business_members(business_id,user_id) SELECT b.id,u.id FROM businesses b CROSS JOIN users u;
 INSERT INTO products(business_id,name,tracking,manufacturer,category,description) SELECT id,'Cable','count','','','' FROM businesses;
 INSERT INTO stock_changes(business_id,product_id,created_by,delta,reason,note)
 SELECT p.business_id,p.id,u.id,5,'purchase','Batch' FROM products p CROSS JOIN users u WHERE u.name='Author'`)
	migrate(false)
	check("SELECT count(*)=2 AND bool_and(role='warehouse') FROM business_members")
	exec(`DELETE FROM business_members WHERE user_id IN (SELECT id FROM users WHERE name='Author');
 DELETE FROM users WHERE name='Author';
 UPDATE business_members SET role='office';
 UPDATE businesses SET owner_initialized=true,pending_owner='owner@example.org'`)
	check("SELECT created_by IS NULL FROM stock_changes")
	migrate(true)
	check("SELECT u.email='' AND u.name='Anonymous' FROM stock_changes s JOIN users u ON s.created_by=u.id")
	check("SELECT NOT has_schema_privilege('casecount_app','membership_saved','USAGE') AND NOT has_schema_privilege('casecount_accounts','membership_saved','USAGE')")
	migrate(false)
	check("SELECT created_by IS NULL AND delta=5 AND note='Batch' FROM stock_changes")
	check("SELECT owner_initialized AND pending_owner='owner@example.org' FROM businesses")
	check("SELECT role='office' FROM business_members")
	check("SELECT count(*)=1 FROM users")
}

func TestUpgradeOwner(t *testing.T) {
	t.Parallel()
	c := dbtest.New(t)
	ctx := t.Context()
	exec := func(stmt string) {
		t.Helper()
		if _, err := c.Owner.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE businesses SET owner_initialized=false,pending_owner=NULL;
 INSERT INTO users(email,name) VALUES ('Crew@example.org','First'),('crew@example.org','Second');
 INSERT INTO business_members(business_id,user_id) SELECT b.id,u.id FROM businesses b CROSS JOIN users u`)
	if _, err := c.Owner.Exec(ctx, "SELECT initialize_owner('crew@example.org')"); err == nil {
		t.Fatal("ambiguous owner accepted")
	}
	exec("UPDATE users SET email='other@example.org' WHERE name='Second'")
	ch := make(chan error, 2)
	for range 2 {
		go func() { _, err := c.Owner.Exec(ctx, "SELECT initialize_owner('crew@example.org')"); ch <- err }()
	}
	for range 2 {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	exec("SELECT initialize_owner('other@example.org')")
	var ok bool
	if err := c.Owner.QueryRow(ctx, `SELECT count(*)=2 AND bool_and(m.role=CASE WHEN u.name='First' THEN 'owner' ELSE 'warehouse' END) FROM business_members m JOIN users u ON u.id=m.user_id`).Scan(&ok); err != nil || !ok {
		t.Fatalf("owner changed: %v", err)
	}
	exec("INSERT INTO businesses(name) VALUES('Other')")
	if _, err := c.Owner.Exec(ctx, "SELECT initialize_owner('crew@example.org')"); err == nil {
		t.Fatal("ambiguous business accepted")
	}
}
