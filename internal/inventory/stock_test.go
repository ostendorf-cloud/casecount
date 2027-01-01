// SPDX-License-Identifier: Elastic-2.0
package inventory_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/db"
	"github.com/ostendorf-cloud/casecount/internal/db/dbtest"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/casecount/internal/inventory"
	"slices"
	"testing"
	"time"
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
		j, e := tx.NewJob(ctx, q.NewJobParams{BusinessID: b, Name: "Show", State: "confirmed", FirstDay: "2027-01-01", LastDay: "2027-01-01"})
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
	c.RollbackTo(t, 20261230010146)
	must(db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", false))
	_, e = c.Owner.Exec(ctx, `WITH m AS (INSERT INTO movements(business_id,client_id,request,created_by,action) VALUES($1,uuidv7(),'{}',$2,'checkout') RETURNING id)
 INSERT INTO movement_units(business_id,movement_id,unit_id,job_id,destination,outcome,revision)
 SELECT $1,m.id,p.unit_id,$3,'out','none',1 FROM m,packing_picks p`, b, user, job)
	must(e)
	movementSnapshot := func() string {
		var result string
		must(c.Owner.QueryRow(ctx, `SELECT jsonb_build_array(to_jsonb(m),to_jsonb(u),pg_get_viewdef('last_moves'),(SELECT jsonb_agg(pg_get_constraintdef(oid) ORDER BY conname) FROM pg_constraint WHERE conrelid='movement_units'::regclass))::text FROM movements m JOIN movement_units u ON m.id=u.movement_id`).Scan(&result))
		return result
	}
	for _, actor := range []*uuid.UUID{nil, &b} {
		e := pgx.BeginFunc(ctx, c.App, func(tx pgx.Tx) error {
			if _, e := tx.Exec(ctx, "SELECT set_config('app.user_id',$1,true)", user.String()); e != nil {
				return e
			}
			_, e := tx.Exec(ctx, "INSERT INTO movements(business_id,client_id,request,created_by,action) VALUES($1,uuidv7(),'{}',$2,'checkout')", b, actor)
			return e
		})
		var pg *pgconn.PgError
		if !errors.As(e, &pg) || pg.Code != "42501" {
			t.Fatalf("expected movement author policy refusal, got %v", e)
		}
	}
	movementBefore := movementSnapshot()
	c.RollbackTo(t, 20261229163000)
	must(db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", false))
	if movementSnapshot() != movementBefore {
		t.Fatal("movement rollback changed data or constraints")
	}
	if e = run(func(tx *q.Queries) error {
		_, err := tx.NewCustomer(ctx, q.NewCustomerParams{BusinessID: b, Name: "Demo"})
		return err
	}); e == nil {
		t.Fatal("warehouse role created a customer")
	}
	_, e = c.Owner.Exec(ctx, "UPDATE business_members SET role='office' WHERE business_id=$1 AND user_id=$2", b, user)
	must(e)
	must(run(func(tx *q.Queries) error {
		customer, e := tx.NewCustomer(ctx, q.NewCustomerParams{BusinessID: b, Name: "Demo"})
		if e != nil {
			return e
		}
		if _, e = tx.SetQuote(ctx, q.SetQuoteParams{BusinessID: b, ID: job, LocalCustomerID: &customer.ID, ChargeableDays: new(int32(2))}); e != nil {
			return e
		}
		if _, e = tx.SetDiscounts(ctx, q.SetDiscountsParams{BusinessID: b, JobID: job, Discounts: []byte(`[{"product_id":"` + u.String() + `","discount":{"amount_cents":10,"reason":"Group"}}]`)}); e != nil {
			return e
		}
		if e = tx.EditProduct(ctx, q.EditProductParams{BusinessID: b, ID: u, Rentable: new(true), DayRateCents: new(int64(100))}); e != nil {
			return e
		}
		_, e = tx.ReserveQuote(ctx, q.ReserveQuoteParams{BusinessID: b, JobID: job, Destination: "https://example.com", RemoteBusiness: b, RequestKey: uuid.Must(uuid.NewV7()), Snapshot: []byte("{}")})
		return e
	}))
	snapshot := func() string {
		t.Helper()
		var data string
		must(c.Owner.QueryRow(ctx, `SELECT jsonb_build_array(
 (SELECT jsonb_agg(c) FROM local_customers c),(SELECT jsonb_agg(h) FROM quote_handovers h),
 (SELECT jsonb_agg(j) FROM jobs j),(SELECT jsonb_agg(p ORDER BY id) FROM products p),
 (SELECT jsonb_agg(to_jsonb(l)-'id'-'created_at'-'updated_at') FROM packing_lines l),
 (SELECT jsonb_agg(unit_id) FROM packing_picks),
 (SELECT jsonb_agg(pg_get_constraintdef(oid) ORDER BY conname) FROM pg_constraint WHERE conrelid IN ('jobs'::regclass,'quote_handovers'::regclass,'packing_lines'::regclass,'local_customers'::regclass)),
 (SELECT jsonb_agg(indexdef ORDER BY indexname) FROM pg_indexes WHERE schemaname='public'))::text`).Scan(&data))
		return data
	}
	before := snapshot()
	daily := func() {
		t.Helper()
		var free int
		must(c.Owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM units WHERE product_id=$1 AND state='ready') - sum(l.quantity)
 FROM jobs j JOIN packing_lines l ON j.business_id=l.business_id AND j.id=l.job_id
 WHERE l.product_id=$1 AND j.state='confirmed' AND DATE '2027-01-01' BETWEEN first_day AND last_day`, u).Scan(&free))
		if free != 1 {
			t.Fatal("daily availability changed", free)
		}
	}
	daily()
	c.RollbackTo(t, 20261230032600)
	// Keep a writer open while PostgreSQL waits for the concurrent index build.
	writer, e := c.Owner.Begin(ctx)
	must(e)
	defer func() { _ = writer.Rollback(ctx) }()
	_, e = writer.Exec(ctx, "UPDATE jobs SET name=name")
	must(e)
	finished := make(chan error, 1)
	go func() { finished <- db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", false) }()
	for deadline := time.Now().Add(5 * time.Second); ; {
		var active bool
		must(c.Owner.QueryRow(ctx, "SELECT EXISTS(SELECT FROM pg_stat_progress_create_index WHERE relid='jobs'::regclass)").Scan(&active))
		if active {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("index build could not start alongside a writer")
		}
		time.Sleep(10 * time.Millisecond)
	}
	must(pgx.BeginFunc(ctx, c.Owner, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "LOCK TABLE jobs IN ROW EXCLUSIVE MODE NOWAIT")
		return err
	}))
	must(writer.Commit(ctx))
	must(<-finished)
	c.RollbackTo(t, 20261230010148)
	var isolated bool
	must(c.Owner.QueryRow(ctx, `SELECT to_regclass('public.quote_handovers') IS NULL AND NOT has_schema_privilege('casecount_app','quotes_saved','USAGE') AND NOT has_schema_privilege('casecount_accounts','quotes_saved','USAGE')`).Scan(&isolated))
	if !isolated {
		t.Fatal("rollback exposed quotes")
	}
	daily()
	_, e = c.Owner.Exec(ctx, `CREATE TEMP TABLE picks AS SELECT * FROM packing_picks;
 WITH removed AS (DELETE FROM packing_lines RETURNING business_id,job_id,product_id,quantity,packed)
 INSERT INTO packing_lines(business_id,job_id,product_id,quantity,packed) SELECT business_id,job_id,product_id,quantity,packed FROM removed;
 INSERT INTO packing_picks(business_id,line_id,product_id,unit_id)
 SELECT l.business_id,l.id,l.product_id,p.unit_id FROM packing_lines l JOIN picks p USING(business_id,product_id)`)
	must(e)
	must(db.Migrate(ctx, c.Owner, "Demo", "crew@example.org", false))
	daily()
	if snapshot() != before {
		t.Fatal("quote schema or populated data changed")
	}
	must(run(func(tx *q.Queries) error {
		lines, e := tx.Lines(ctx, q.LinesParams{BusinessID: b, JobID: job})
		if e != nil {
			return e
		}
		j, e := tx.QuoteJob(ctx, q.QuoteJobParams{BusinessID: b, ID: job})
		if e != nil || j.LocalCustomerID == nil || j.ChargeableDays == nil || *j.ChargeableDays != 2 {
			t.Fatal("lost quote settings", e)
		}
		if _, e = tx.Attempt(ctx, q.AttemptParams{BusinessID: b, JobID: job}); e != nil {
			return e
		}
		if len(lines) != 1 || lines[0].DiscountReason == nil || *lines[0].DiscountReason != "Group" || !lines[0].Packed || len(lines[0].Picks) != 1 {
			t.Fatal("lost packing list")
		}
		rows, e := tx.Products(ctx, q.ProductsParams{BusinessID: b, PageSize: 10})
		if e != nil {
			return e
		}
		if len(rows) != 2 || !rows[0].Rentable || rows[0].Owned != 3 || rows[0].Usable != 2 || rows[1].Owned != 1 || rows[1].Usable != 1 {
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
 AND relname IN ('jobs','packing_lines','packing_picks','movements','movement_units','locations','containers','local_customers','quote_handovers')
 AND (has_table_privilege('casecount_accounts',oid,'SELECT,INSERT,UPDATE,DELETE')
 OR (relname IN ('quote_handovers','local_customers') AND
 (has_table_privilege('casecount_app',oid,'DELETE,TRUNCATE') OR NOT has_table_privilege('casecount_app',oid,'SELECT')
 OR NOT has_table_privilege('casecount_app',oid,'INSERT') OR NOT has_table_privilege('casecount_app',oid,'UPDATE')))
 OR relowner<>current_user::regrole))`).Scan(&unsafe))
	if unsafe {
		t.Fatal("unexpected planning privileges")
	}
	for _, test := range []struct{ stmt, code string }{
		{"UPDATE movement_units SET job_id=NULL", "23514"},
		{"UPDATE movement_units SET revision=0", "23514"},
		{"UPDATE jobs SET chargeable_days=0", "23514"},
		{"UPDATE jobs SET remote_server='example'", "23514"},
		{"UPDATE jobs SET discount_reason=' '", "23514"},
		{"UPDATE packing_lines SET discount_percent_permyriad=10", "23514"},
		{"UPDATE products SET rentable=true,day_rate_cents=NULL", "23514"},
		{"UPDATE quote_handovers SET state='succeeded'", "23514"},
		{"UPDATE quote_handovers SET business_id=(SELECT id FROM businesses WHERE name='Other')", "23503"},
		{"UPDATE local_customers SET business_id=(SELECT id FROM businesses WHERE name='Other')", "23503"},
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
			"SELECT id FROM movements": 0, "SELECT unit_id FROM last_moves": 0, "SELECT id FROM jobs": 0, "SELECT id FROM packing_lines": 0, "SELECT id FROM packing_picks": 0, "DELETE FROM packing_lines": 0,
			"SELECT id FROM local_customers": 0, "SELECT id FROM quote_handovers": 0, "UPDATE local_customers SET name='Other'": 0, "UPDATE quote_handovers SET state='rejected'": 0,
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
		{"DELETE FROM movements", nil}, {"UPDATE movement_units SET revision=2", nil}, {"UPDATE stock_changes SET delta=1", nil},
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

	_, e = c.Owner.Exec(ctx, `WITH company AS (SELECT id FROM businesses WHERE name='Other'),
 product AS (INSERT INTO products(business_id,name,tracking,manufacturer,category,description)
 SELECT id,'Case','unit','','','' FROM company RETURNING business_id,id),
 unit AS (INSERT INTO units(business_id,product_id,number) SELECT business_id,id,1 FROM product RETURNING business_id,id),
 shelf AS (INSERT INTO locations(business_id,name) SELECT id,'Shelf' FROM company),
 booking AS (INSERT INTO jobs(business_id,name,first_day,last_day) SELECT id,'Tour',CURRENT_DATE,CURRENT_DATE FROM company),
 move AS (INSERT INTO movements(business_id,client_id,request,created_by,action) SELECT id,uuidv7(),'{}',$1,'place' FROM company)
 INSERT INTO containers(business_id,unit_id,kind) SELECT business_id,id,'case' FROM unit`, other)
	must(e)
	for _, stmt := range []string{
		"UPDATE movement_units SET unit_id=(SELECT id FROM units WHERE business_id<>$1)",
		"UPDATE movement_units SET parent_id=(SELECT unit_id FROM containers WHERE business_id<>$1)",
		"UPDATE movement_units SET job_id=(SELECT id FROM jobs WHERE business_id<>$1)",
		"UPDATE movement_units SET movement_id=(SELECT id FROM movements WHERE business_id<>$1)",
		"UPDATE movement_units SET destination='warehouse',job_id=NULL,location_id=(SELECT id FROM locations) WHERE business_id=$1",
		"INSERT INTO containers(business_id,unit_id,kind) SELECT $1,id,'rack' FROM units WHERE business_id<>$1",
	} {
		_, err := c.Owner.Exec(ctx, stmt, b)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23503" {
			t.Fatalf("%s expected cross-business foreign key refusal, got %v", stmt, err)
		}
	}
}

func nestedCases(t *testing.T, size int, run func(context.Context, *q.Queries, uuid.UUID, uuid.UUID) error) {
	t.Helper()
	c := dbtest.New(t)
	ctx := t.Context()
	user := uuid.New()
	if _, err := c.Owner.Exec(ctx, "SELECT admit($1,$2,$3)", user, "team@example.org", "Demo"); err != nil {
		t.Fatal(err)
	}
	var b uuid.UUID
	if err := c.Owner.QueryRow(ctx, "SELECT id FROM businesses").Scan(&b); err != nil {
		t.Fatal(err)
	}
	_, err := c.Owner.Exec(ctx, `WITH product AS (
 INSERT INTO products(business_id,name,tracking,manufacturer,category,description)
 VALUES($1,'Case','unit','','','') RETURNING id),
 cases AS (INSERT INTO units(business_id,product_id,number)
 SELECT $1,id,n FROM product,generate_series(1,$2::integer) n RETURNING id)
 INSERT INTO containers(business_id,unit_id,kind) SELECT $1,id,'case' FROM cases`, b, size)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Owner.Exec(ctx, `WITH move AS (
 INSERT INTO movements(business_id,client_id,request,created_by,action) VALUES($1,uuidv7(),'{}',$2,'pack') RETURNING id)
 INSERT INTO movement_units(business_id,movement_id,unit_id,parent_id,destination,outcome,revision)
 SELECT $1,m.id,u.id,lag(u.id) OVER (PARTITION BY u.number=$3 AND $3>1000 ORDER BY u.id),'warehouse','none',1 FROM units u,move m WHERE u.business_id=$1`, b, user, size)
	if err != nil {
		t.Fatal(err)
	}
	err = db.InUserTx(ctx, c.App, user, func(tx *q.Queries) error {
		return run(ctx, tx, b, user)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMoveDeepCases(t *testing.T) {
	nestedCases(t, 20000, func(ctx context.Context, tx *q.Queries, b, user uuid.UUID) error {
		units, err := tx.Positions(ctx, q.PositionsParams{BusinessID: b, AllUnits: true, PageSize: 20000})
		if err != nil {
			return err
		}
		if len(units) != 20000 {
			return errors.New("expected 20000 cases")
		}
		deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		m := gen.Move{Action: "service", ClientId: uuid.New(), Units: []uuid.UUID{units[0].ID}}
		if _, err = inventory.Move(deadline, tx, b, user, m); !errors.Is(err, inventory.ErrPlan) {
			return fmt.Errorf("expected size refusal, got %v", err)
		}
		leaf, target := units[19999], units[19998]
		m = gen.Move{Action: "pack", ClientId: uuid.New(), Units: []uuid.UUID{leaf.ID}, ContainerId: &target.ID,
			Expected: []gen.Expectation{{Id: leaf.ID, Version: leaf.Version}, {Id: target.ID, Version: target.Version}}}
		if _, err = inventory.Move(deadline, tx, b, user, m); err != nil {
			return err
		}
		rows, err := inventory.Positions(deadline, tx, q.PositionsParams{BusinessID: b, AfterID: units[19899].ID, PageSize: 100}, &units[0].ID)
		if err != nil {
			return err
		}
		if len(rows) != 100 || rows[99].ID != leaf.ID {
			return errors.New("expected the packed case inside the outermost case")
		}
		for i, row := range rows {
			if !slices.Equal(row.Parents, []uuid.UUID{units[19899+i].ID, units[19898+i].ID}) || !row.MoreParents {
				return fmt.Errorf("expected the two nearest parents, got %v %t", row.Parents, row.MoreParents)
			}
		}
		data, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		if len(data) > 100_000 {
			return fmt.Errorf("page of 100 units has %d bytes", len(data))
		}
		return nil
	})
}

func TestMoveNestedCases(t *testing.T) {
	nestedCases(t, 1000, func(ctx context.Context, tx *q.Queries, b, user uuid.UUID) error {
		units, err := tx.Positions(ctx, q.PositionsParams{BusinessID: b, AllUnits: true, PageSize: 1000})
		if err != nil {
			return err
		}
		if len(units) != 1000 {
			return errors.New("expected 1000 nested cases")
		}
		m := gen.Move{Action: "service", ClientId: uuid.New(), Units: []uuid.UUID{units[0].ID}}
		for _, u := range units {
			m.Expected = append(m.Expected, gen.Expectation{Id: u.ID, Version: u.Version})
		}
		deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if _, err = inventory.Move(deadline, tx, b, user, m); err != nil {
			return err
		}
		rows, err := inventory.Positions(ctx, tx, q.PositionsParams{BusinessID: b, PageSize: 1000}, &units[0].ID)
		if err != nil {
			return err
		}
		if len(rows) != 1000 {
			return errors.New("innermost case did not move with its parents")
		}
		for i, row := range rows {
			var parents []uuid.UUID
			for j := i - 1; j >= max(0, i-2); j-- {
				parents = append(parents, units[j].ID)
			}
			if row.Destination != "service" || !slices.Equal(row.Parents, parents) || row.MoreParents != (i > 2) {
				return fmt.Errorf("unexpected position at depth %d: %+v", i, row)
			}
		}
		return nil
	})
}

func TestReviewedCaseGrowsPastLimit(t *testing.T) {
	nestedCases(t, 1001, func(ctx context.Context, tx *q.Queries, b, user uuid.UUID) error {
		units, err := tx.Positions(ctx, q.PositionsParams{BusinessID: b, AllUnits: true, PageSize: 1001})
		if err != nil {
			return err
		}
		if len(units) != 1001 {
			return errors.New("expected a full subtree and an empty case")
		}
		target := units[1000]
		review := gen.Move{Action: "service", ClientId: uuid.New(), Units: []uuid.UUID{target.ID},
			Expected: []gen.Expectation{{Id: target.ID, Version: target.Version}}}
		pack := gen.Move{Action: "pack", ClientId: uuid.New(), Units: []uuid.UUID{units[0].ID}, ContainerId: &target.ID}
		for _, u := range units {
			pack.Expected = append(pack.Expected, gen.Expectation{Id: u.ID, Version: u.Version})
		}
		if _, err = inventory.Move(ctx, tx, b, user, pack); err != nil {
			return err
		}
		if _, err = inventory.Move(ctx, tx, b, user, review); !errors.Is(err, inventory.ErrStaleMove) {
			return fmt.Errorf("expected stale review after packing, got %v", err)
		}
		return nil
	})
}
