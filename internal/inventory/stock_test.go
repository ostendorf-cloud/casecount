// SPDX-License-Identifier: Elastic-2.0
package inventory_test

import (
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ostendorf-cloud/casecount/internal/db"
	"github.com/ostendorf-cloud/casecount/internal/db/dbtest"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/casecount/internal/inventory"
	"testing"
)

func TestWarehouse(t *testing.T) {
	c := dbtest.New(t)
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	user, e := uuid.NewV7()
	must(e)
	must(q.New(c.App).Admit(ctx, q.AdmitParams{Person: user, Address: "team@example.org", DisplayName: "Demo"}))
	var b, u, p uuid.UUID
	run := func(fn func(*q.Queries) error) error { return db.InUserTx(ctx, c.App, user, fn) }
	must(run(func(tx *q.Queries) error {
		rows, e := tx.Businesses(ctx)
		if e != nil {
			return e
		}
		b = rows[0].ID
		u, e = tx.CreateProduct(ctx, q.CreateProductParams{BusinessID: b, Name: "Mixer", Tracking: "unit"})
		if e != nil {
			return e
		}
		p, e = tx.CreateProduct(ctx, q.CreateProductParams{BusinessID: b, Name: "Cable", Tracking: "count"})
		return e
	}))
	change := func(n int32) error {
		return run(func(tx *q.Queries) error {
			return inventory.Change(ctx, tx, q.ChangeParams{BusinessID: b, ProductID: p, Delta: n, Reason: "correction", CreatedBy: user})
		})
	}
	add := func() error { return run(func(tx *q.Queries) error { return inventory.Add(ctx, tx, b, u, 2) }) }
	must(change(5))
	race := func(fn func() error, want error) {
		t.Helper()
		ch := make(chan error, 2)
		for range 2 {
			go func() { ch <- fn() }()
		}
		a, z := <-ch, <-ch
		if (a != nil || !errors.Is(z, want)) && (z != nil || !errors.Is(a, want)) {
			t.Fatalf("concurrent results %v %v", a, z)
		}
	}
	race(add, nil)
	race(func() error { return change(-4) }, inventory.ErrNegative)
	must(run(func(tx *q.Queries) error {
		units, e := tx.Units(ctx, q.UnitsParams{BusinessID: b, ProductID: u, Limit: 10})
		if e != nil {
			return e
		}
		if len(units) != 4 {
			t.Fatalf("units %d", len(units))
		}
		for i, state := range []string{"defective", "retired"} {
			if _, e = tx.EditUnit(ctx, q.EditUnitParams{BusinessID: b, ID: units[i].ID, State: &state}); e != nil {
				return e
			}
		}
		return nil
	}))
	must(db.Migrate(ctx, c.Owner, "Demo", true))
	must(db.Migrate(ctx, c.Owner, "Demo", false))
	must(run(func(tx *q.Queries) error {
		rows, e := tx.Products(ctx, q.ProductsParams{BusinessID: b, PageSize: 10})
		if e != nil {
			return e
		}
		if len(rows) != 2 || rows[0].Owned != 3 || rows[0].Usable != 2 || rows[1].Owned != 1 || rows[1].Usable != 1 {
			t.Fatalf("stock %+v", rows)
		}
		for _, id := range []uuid.UUID{u, p} {
			if e = tx.Archive(ctx, q.ArchiveParams{BusinessID: b, ID: id, Archive: true}); e != nil {
				return e
			}
		}
		return nil
	}))
	if !errors.Is(add(), inventory.ErrArchived) || !errors.Is(change(1), inventory.ErrArchived) {
		t.Fatal("archive accepted stock")
	}
	var bad int
	must(c.Owner.QueryRow(ctx, `SELECT count(*) FROM pg_class WHERE relnamespace IN ('public'::regnamespace,'accounts_go'::regnamespace) AND relkind='r' AND relname NOT IN ('goose_db_version','accounts_go_version') AND NOT(relrowsecurity AND relforcerowsecurity)`).Scan(&bad))
	if bad != 0 {
		t.Fatal("missing forced RLS")
	}
	for i, stmt := range []string{"INSERT INTO units(business_id,product_id,number) VALUES($1,$2,99)", "INSERT INTO stock_changes(business_id,product_id,delta,reason,created_by) VALUES($1,$2,2,'loss',(SELECT id FROM users LIMIT 1))"} {
		id := p
		if i == 1 {
			id = u
		}
		_, err := c.Owner.Exec(ctx, stmt, b, id)
		if err == nil {
			t.Fatal("wrong tracking accepted")
		}
	}
	var other uuid.UUID
	must(c.Owner.QueryRow(ctx, `WITH person AS (INSERT INTO users(email,name) VALUES('other@example.org','Other') RETURNING id), company AS (INSERT INTO businesses(name) VALUES('Other') RETURNING id) INSERT INTO business_members(business_id,user_id) SELECT company.id,person.id FROM person,company RETURNING user_id`).Scan(&other))
	if e = q.New(c.App).Admit(ctx, q.AdmitParams{Person: other}); e == nil {
		t.Fatal("ambiguous admission")
	}
	must(pgx.BeginFunc(ctx, c.App, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "SELECT set_config('app.user_id',$1,true)", other.String()); e != nil {
			return e
		}
		for _, stmt := range []string{"SELECT id FROM businesses WHERE id=$1", "SELECT id FROM business_members WHERE business_id=$1", "SELECT id FROM products WHERE business_id=$1", "SELECT id FROM units WHERE business_id=$1", "SELECT id FROM stock_changes WHERE business_id=$1", "UPDATE businesses SET next_unit_number=3 WHERE id=$1", "UPDATE products SET name='Other' WHERE business_id=$1", "UPDATE units SET note='Other' WHERE business_id=$1"} {
			tag, e := tx.Exec(ctx, stmt, b)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 0 {
				t.Fatal(stmt)
			}
		}
		return nil
	}))
}
