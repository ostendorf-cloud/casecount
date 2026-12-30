// SPDX-License-Identifier: Elastic-2.0
package inventory_test

import (
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	_, e = c.Owner.Exec(ctx, "SELECT admit($1, $2, $3)", user, "team@example.org", "Demo")
	must(e)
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
	var job uuid.UUID
	must(run(func(tx *q.Queries) error {
		j, e := tx.NewJob(ctx, q.NewJobParams{BusinessID: b, Name: "Show", State: "draft", FirstDay: "2027-01-01", LastDay: "2027-01-01"})
		if e != nil {
			return e
		}
		job = j.ID
		units, e := tx.Units(ctx, q.UnitsParams{BusinessID: b, ProductID: u, Limit: 4})
		if e != nil {
			return e
		}
		return tx.WriteLines(ctx, q.WriteLinesParams{BusinessID: b, JobID: job, Lines: []byte(`[{"product_id":"` + u.String() + `","quantity":1,"packed":true,"picks":["` + units[2].ID.String() + `"]}]`)})
	}))
	must(db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", true))
	must(db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", false))
	must(run(func(tx *q.Queries) error {
		lines, e := tx.Lines(ctx, q.LinesParams{BusinessID: b, JobID: job})
		if e != nil {
			return e
		}
		if len(lines) != 1 || !lines[0].Packed || len(lines[0].Picks) != 1 {
			t.Fatal("lost packing list")
		}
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
	for i, stmt := range []string{"INSERT INTO units(business_id,product_id,number) VALUES($1,$2,99)", "INSERT INTO stock_changes(business_id,product_id,delta,reason,note,created_by) VALUES($1,$2,2,'loss','',(SELECT id FROM users LIMIT 1))"} {
		id := p
		if i == 1 {
			id = u
		}
		_, err := c.Owner.Exec(ctx, stmt, b, id)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23503" {
			t.Fatalf("expected tracking foreign key, got %v", err)
		}
	}
	var other uuid.UUID
	must(c.Owner.QueryRow(ctx, `WITH person AS (INSERT INTO users(email,name) VALUES('other@example.org','Other') RETURNING id), company AS (INSERT INTO businesses(name) VALUES('Other') RETURNING id) INSERT INTO business_members(business_id,user_id) SELECT company.id,person.id FROM person,company RETURNING user_id`).Scan(&other))
	var unsafe bool
	must(c.Owner.QueryRow(ctx, `SELECT has_table_privilege('casecount_app','jobs','DELETE')
 OR EXISTS(SELECT FROM pg_class WHERE relnamespace='public'::regnamespace
 AND relname IN ('jobs','packing_lines','packing_picks')
 AND (has_table_privilege('casecount_accounts',oid,'SELECT,INSERT,UPDATE,DELETE')
 OR relowner<>current_user::regrole))`).Scan(&unsafe))
	if unsafe {
		t.Fatal("unexpected planning privileges")
	}
	for _, test := range []struct{ stmt, code string }{
		{"UPDATE jobs SET name='  '", "23514"},
		{"UPDATE jobs SET last_day=first_day-1", "23514"},
		{"UPDATE jobs SET state='unknown'", "23514"},
		{"UPDATE packing_lines SET quantity=0", "23514"},
		{"INSERT INTO packing_lines(business_id,job_id,product_id,quantity) SELECT business_id,job_id,product_id,1 FROM packing_lines", "23505"},
		{"INSERT INTO packing_picks(business_id,line_id,product_id,unit_id) SELECT business_id,line_id,product_id,unit_id FROM packing_picks", "23505"},
		{"UPDATE packing_picks SET product_id=(SELECT id FROM products WHERE tracking='count')", "23503"},
		{"UPDATE packing_lines SET business_id=(SELECT id FROM businesses WHERE name='Other')", "23503"},
	} {
		_, err := c.Owner.Exec(ctx, test.stmt)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != test.code {
			t.Fatalf("%s expected %s, got %v", test.stmt, test.code, err)
		}
	}
	if e = func() error { _, err := c.App.Exec(ctx, "SELECT admit($1,$2,$3)", other, "", ""); return err }(); e == nil {
		t.Fatal("ambiguous admission")
	}
	must(pgx.BeginFunc(ctx, c.App, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "SELECT set_config('app.user_id',$1,true)", other.String()); e != nil {
			return e
		}
		for stmt, want := range map[string]int64{
			"SELECT id FROM jobs": 0, "SELECT id FROM packing_lines": 0, "SELECT id FROM packing_picks": 0, "DELETE FROM packing_lines": 0,
			"SELECT id FROM users":             1,
			"SELECT id FROM businesses":        1,
			"SELECT id FROM business_members":  1,
			"SELECT id FROM products":          0,
			"SELECT id FROM units":             0,
			"SELECT id FROM stock_changes":     0,
			"UPDATE products SET name='Other'": 0,
			"UPDATE units SET note='Other'":    0,
		} {
			tag, e := tx.Exec(ctx, stmt)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != want {
				t.Fatalf("%s affected %d rows", stmt, tag.RowsAffected())
			}
		}
		tag, e := tx.Exec(ctx, "UPDATE businesses SET next_unit_number=3 WHERE id=$1", b)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 0 {
			t.Fatal("foreign business changed")
		}
		return nil
	}))

	for _, test := range []struct {
		stmt string
		args []any
	}{
		{"INSERT INTO business_members(business_id,user_id) VALUES($1,$2)", []any{b, other}},
		{"INSERT INTO products(business_id,name,tracking,manufacturer,category,description) VALUES($1,'Mixer','unit','','','')", []any{b}},
		{"INSERT INTO units(business_id,product_id,number) VALUES($1,$2,123)", []any{b, u}},
		{"INSERT INTO stock_changes(business_id,product_id,delta,reason,note,created_by) VALUES($1,$2,1,'purchase','',$3)", []any{b, p, other}},
		{"UPDATE stock_changes SET delta=1", nil},
		{"UPDATE users SET name='Other'", nil},
	} {
		e := pgx.BeginFunc(ctx, c.App, func(tx pgx.Tx) error {
			if _, e := tx.Exec(ctx, "SELECT set_config('app.user_id',$1,true)", other.String()); e != nil {
				return e
			}
			_, e := tx.Exec(ctx, test.stmt, test.args...)
			return e
		})
		var pg *pgconn.PgError
		if !errors.As(e, &pg) || pg.Code != "42501" {
			t.Fatalf("expected access refusal for %s, got %v", test.stmt, e)
		}
	}
}
