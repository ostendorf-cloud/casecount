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
		if err := db.Migrate(ctx, c.Owner, "Demo", down); err != nil {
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
