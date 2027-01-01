// SPDX-License-Identifier: Elastic-2.0
package httpserver_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/auth"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/db/dbtest"
	"github.com/ostendorf-cloud/casecount/internal/httpserver"
	"github.com/ostendorf-cloud/casecount/internal/inventory"
	"github.com/ostendorf-cloud/casecount/internal/oidcstub"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func fixture(t *testing.T, site http.Handler) (string, *oidcstub.Stub, config.Config, dbtest.Cluster, func()) {
	t.Helper()
	c := dbtest.New(t)
	srv := httptest.NewUnstartedServer(nil)
	origin := "http://" + srv.Listener.Addr().String()
	cfg := config.Config{Solobill: map[uuid.UUID]config.Connection{}, Provider: "Crew ID", Public: origin, Hosts: []string{srv.Listener.Addr().String()}, Local: true, Client: "demo", ClientSecret: config.Secret(rand.Text())}
	stub, e := oidcstub.New(oidcstub.Options{ClientID: cfg.Client, ClientSecret: string(cfg.ClientSecret), RedirectURLs: []string{origin + "/v1/auth/callback"}, Claims: claims()})
	must(t, e)
	provider := httptest.NewServer(stub.Handler())
	t.Cleanup(provider.Close)
	stub.SetIssuer(provider.URL)
	cfg.Issuer = provider.URL
	var current atomic.Value
	restart := func() {
		service, e := auth.New(t.Context(), cfg, c.App, c.Accounts)
		must(t, e)
		mux := http.NewServeMux()
		api := httpserver.New(cfg, c.App, c.Accounts, service)
		mux.Handle("/v1/", api)
		mux.Handle("/readyz", api)
		mux.Handle("/", site)
		current.Store(mux)
	}
	restart()
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { current.Load().(*http.ServeMux).ServeHTTP(w, r) })
	srv.Start()
	t.Cleanup(srv.Close)
	return origin, stub, cfg, c, restart
}
func claims() map[string]any {
	return map[string]any{"email": "crew@example.org", "sub": "demo", "name": "Crew", "email_verified": true}
}
func TestRouter(t *testing.T) {
	base, stub, cfg, cluster, restart := fixture(t, http.NotFoundHandler())
	jar, e := cookiejar.New(nil)
	must(t, e)
	client := http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	csrf := ""
	origin := base
	request := func(method, path, body string, status int, code string, out any) string {
		t.Helper()
		if strings.HasPrefix(path, "/") {
			path = base + path
		}
		req, e := http.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		must(t, e)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("X-CSRF-Token", csrf)
		res, e := client.Do(req)
		must(t, e)
		defer func() { _ = res.Body.Close() }()
		data, e := io.ReadAll(res.Body)
		must(t, e)
		if res.StatusCode != status {
			t.Fatalf("%s %s got %d want %d", method, req.URL.Path, res.StatusCode, status)
		}
		if code != "" {
			var v gen.Problem
			must(t, json.Unmarshal(data, &v))
			if string(v.Code) != code || res.Header.Get("Content-Type") != "application/problem+json" {
				t.Fatalf("problem %s want %s", v.Code, code)
			}
		}
		if out != nil {
			must(t, json.Unmarshal(data, out))
		}
		if status == 405 && res.Header.Get("Allow") == "" {
			t.Fatal("missing Allow")
		}
		if status == 405 && req.URL.Path == "/v1/invitation/start" && res.Header.Get("Allow") != "POST" {
			t.Fatal("expected POST")
		}
		return res.Header.Get("Location")
	}
	random := uuid.NewString()
	products := "/v1/businesses/" + random + "/products"
	detail := products + "/" + random
	writes := map[string]string{"/v1/businesses/" + random + "/jobs": "POST", "/v1/businesses/" + random + "/jobs/" + random: "PATCH", "/v1/businesses/" + random + "/availability": "POST", products: "POST", detail: "PATCH", detail + "/archive": "POST", detail + "/restore": "POST", detail + "/units": "POST", detail + "/stock-changes": "POST", "/v1/businesses/" + random + "/units/" + random: "PATCH", "/v1/auth/sign-out": "POST"}
	for path, m := range writes {
		request(m, path, "", 401, "unauthorized", nil)
	}
	for _, path := range []string{"/v1/businesses/" + random + "/customers", "/v1/businesses/" + random + "/jobs/" + random + "/quote", "/v1/me", products, detail, detail + "/units", detail + "/stock-changes"} {
		request("GET", path, "", 401, "unauthorized", nil)
	}
	for _, what := range []string{"email", "email_verified", "nonce", "state", "success"} {
		values := claims()
		if what == "email_verified" {
			values[what] = false
		} else if what != "success" {
			values[what] = "another@example.org"
		}
		stub.SetClaims(values)
		start := request("GET", "/v1/auth/sign-in", "", 302, "", nil)
		callback := request("GET", start, "", 302, "", nil)
		if what == "state" {
			callback += "wrong"
		}
		if what == "success" {
			request("GET", callback, "", 303, "", nil)
		} else {
			request("GET", callback, "", 401, "unauthorized", nil)
		}
	}
	u, e := url.Parse(base)
	must(t, e)
	for path, m := range writes {
		request(m, path, "", 403, "forbidden", nil)
	}
	for _, v := range jar.Cookies(u) {
		if v.Name == "csrf" {
			csrf = v.Value
		}
	}
	origin = "https://other.example.org"
	for path, m := range writes {
		request(m, path, "", 403, "forbidden", nil)
	}
	request("POST", "/v1/invitation/start", "", 403, "forbidden", nil)
	origin = base
	request("GET", "/v1/invitation/start", "", 405, "method_not_allowed", nil)
	request("POST", "/v1/oidc/crew/callback", "", 405, "method_not_allowed", nil)
	request("GET", "/v1/unknown", "", 404, "not_found", nil)
	request("POST", "/v1/me", "", 405, "method_not_allowed", nil)
	var me gen.Me
	request("GET", "/v1/me", "", 200, "", &me)
	products = "/v1/businesses/" + me.Businesses[0].Id.String() + "/products"
	members := "/v1/businesses/" + me.Businesses[0].Id.String() + "/members"
	var team gen.MemberPage
	request("GET", members, "", 200, "", &team)
	if len(team.Items) != 1 || team.Items[0].Id != me.Id {
		t.Fatal("owner missing")
	}
	request("DELETE", members+"/"+me.Id.String(), "", 409, "last_owner", nil)
	request("PATCH", members+"/"+me.Id.String(), `{"role":"office"}`, 409, "last_owner", nil)
	request("POST", strings.TrimSuffix(members, "members")+"leave", "", 409, "last_owner", nil)
	var foreign uuid.UUID
	must(t, cluster.Owner.QueryRow(t.Context(), "INSERT INTO businesses(name) VALUES('Other') RETURNING id").Scan(&foreign))
	request("GET", "/v1/businesses/"+foreign.String()+"/products", "", 404, "not_found", nil)
	other := "/v1/businesses/" + foreign.String()
	for _, suffix := range []string{"/members", "/invitations"} {
		request("GET", other+suffix, "", 404, "not_found", nil)
		request("DELETE", other+suffix+"/"+me.Id.String(), "", 404, "not_found", nil)
		list := "/v1/businesses/" + me.Businesses[0].Id.String() + suffix
		request("GET", list+"?limit=0", "", 400, "invalid_request", nil)
		request("GET", list+"?limit=101", "", 400, "invalid_request", nil)
		request("GET", list+"?cursor=bad", "", 400, "invalid_cursor", nil)
	}
	request("PATCH", other+"/members/"+me.Id.String(), `{"role":"office"}`, 404, "not_found", nil)
	request("POST", other+"/leave", "", 404, "not_found", nil)
	request("POST", other+"/invitations", `{"role":"office","email":"a@example.org"}`, 404, "not_found", nil)
	var foreignProduct, foreignUnit uuid.UUID
	must(t, cluster.Owner.QueryRow(t.Context(), "INSERT INTO products(business_id,name,manufacturer,category,description,tracking) VALUES($1,'Reserved','','','','unit') RETURNING id", foreign).Scan(&foreignProduct))
	must(t, cluster.Owner.QueryRow(t.Context(), "INSERT INTO units(business_id,product_id,number) VALUES($1,$2,1) RETURNING id", foreign, foreignProduct).Scan(&foreignUnit))
	request("GET", products+"/"+foreignProduct.String(), "", 404, "not_found", nil)
	request("POST", products+"/"+foreignProduct.String()+"/units", `{"quantity":1}`, 404, "not_found", nil)
	request("PATCH", "/v1/businesses/"+me.Businesses[0].Id.String()+"/units/"+foreignUnit.String(), `{"state":"ready"}`, 404, "not_found", nil)
	request("GET", products+"?cursor=bad", "", 400, "invalid_cursor", nil)
	request("POST", products, `{"name":"Mixer","tracking":"unit","extra":1}`, 400, "invalid_request", nil)
	request("POST", products, `{"name":"`+strings.Repeat("x", 121)+`","tracking":"unit"}`, 400, "invalid_request", nil)
	pad := func(body string, size int) string {
		t.Helper()
		if len(body) >= size {
			t.Fatalf("request has %d bytes, want fewer than %d", len(body), size)
		}
		return body + strings.Repeat(" ", size-len(body))
	}
	request("POST", products, pad(`{"name":"Normal product","tracking":"unit"}`, (32<<10)+1), 400, "invalid_request", nil)
	var product gen.Product
	for range 3 {
		request("POST", products, `{"name":"Mixer","tracking":"unit"}`, 200, "", &product)
	}
	path := products + "/" + product.Id.String()
	request("POST", path+"/units", `{"quantity":101}`, 400, "invalid_quantity", nil)
	request("POST", path+"/units", `{"quantity":3}`, 204, "", nil)
	var units gen.UnitPage
	request("GET", path+"/units", "", 200, "", &units)
	if len(units.Items) != 3 {
		t.Fatal("missing units")
	}
	request("PATCH", path, `{"tracking":"count"}`, 409, "conflict", nil)
	unit := "/v1/businesses/" + me.Businesses[0].Id.String() + "/units/" + units.Items[0].Id.String()
	request("PATCH", unit, `{"state":"retired"}`, 204, "", nil)
	request("POST", path+"/archive", "", 204, "", nil)
	request("POST", path+"/units", `{"quantity":1}`, 409, "archived", nil)
	request("PATCH", unit, `{"state":"ready"}`, 409, "archived", nil)
	request("PATCH", unit, `{"state":"defective"}`, 409, "archived", nil)
	request("PATCH", unit, `{"note":"Stored"}`, 204, "", nil)
	request("GET", path, "", 200, "", &product)
	if product.Owned != 2 {
		t.Fatal("archived stock increased")
	}
	request("POST", path+"/restore", "", 204, "", nil)
	request("PATCH", unit, `{"state":"ready"}`, 204, "", nil)
	product = gen.Product{}
	request("GET", path, "", 200, "", &product)
	if product.Owned != 3 || product.ArchivedAt != nil {
		t.Fatal("restore lost stock")
	}
	seen := map[uuid.UUID]bool{}
	next := ""
	for range 3 {
		var page gen.ProductPage
		request("GET", products+"?limit=1"+next, "", 200, "", &page)
		if len(page.Items) != 1 || seen[page.Items[0].Id] {
			t.Fatal("bad page")
		}
		seen[page.Items[0].Id] = true
		if page.NextCursor == nil {
			break
		}
		next = "&cursor=" + *page.NextCursor
	}
	if len(seen) != 3 {
		t.Fatal("incomplete pages")
	}
	root := "/v1/businesses/" + me.Businesses[0].Id.String()
	jobs := root + "/jobs"
	request("GET", jobs+"/"+random, "", 404, "not_found", nil)
	request("GET", "/v1/businesses/"+foreign.String()+"/jobs", "", 404, "not_found", nil)
	encode := func(v any) string { t.Helper(); data, e := json.Marshal(v); must(t, e); return string(data) }
	start := "2099-01-01"
	end := "2099-01-02"
	line := gen.PackingLine{Packed: new(false), ProductId: product.Id, Quantity: 2, Picks: []uuid.UUID{units.Items[0].Id}}
	plan := gen.Plan{Name: "Show", State: "draft", FirstDay: start, LastDay: start, Lines: []gen.PackingLine{line}}
	bad := plan
	bad.LastDay = "2098-12-31"
	request("POST", jobs, encode(bad), 400, "invalid_request", nil)
	bad.LastDay = start
	bad.Lines = []gen.PackingLine{line, line}
	request("POST", jobs, encode(bad), 400, "invalid_request", nil)
	for _, picks := range [][]uuid.UUID{{foreignUnit}, {line.Picks[0], line.Picks[0]}, {line.Picks[0], units.Items[1].Id, units.Items[2].Id}} {
		bad.Lines = []gen.PackingLine{line}
		bad.Lines[0].Picks = picks
		if len(picks) == 1 {
			request("POST", jobs, encode(bad), 404, "not_found", nil)
		} else {
			request("POST", jobs, encode(bad), 400, "invalid_pick", nil)
		}
	}
	create := func(p gen.Plan) gen.Job {
		t.Helper()
		var job gen.Job
		request("POST", jobs, encode(p), 200, "", &job)
		return job
	}
	save := func(j gen.Job, state gen.PlanState, digest *string) gen.Job {
		t.Helper()
		j.Review.Plan.State = state
		var result gen.Job
		request("PATCH", jobs+"/"+j.Id.String(), encode(gen.Submission{Plan: j.Review.Plan, AcknowledgeDigest: digest}), 200, "", &result)
		return result
	}
	warn := func(j gen.Job, digest *string) *gen.Review {
		t.Helper()
		j.Review.Plan.State = "confirmed"
		var problem gen.Problem
		request("PATCH", jobs+"/"+j.Id.String(), encode(gen.Submission{Plan: j.Review.Plan, AcknowledgeDigest: digest}), 409, "reservation_conflict", &problem)
		if problem.Review == nil {
			t.Fatal("missing review")
		}
		return problem.Review
	}
	free := func(want int64) {
		t.Helper()
		var figures gen.Figures
		request("POST", root+"/availability", encode(gen.Period{FirstDay: start, LastDay: end, Products: []uuid.UUID{product.Id}}), 200, "", &figures)
		if figures.Items[0].Free != want {
			t.Fatalf("free %+v", figures)
		}
	}
	showDraft := create(plan)
	t.Run("paged service conflicts", func(t *testing.T) {
		var equipment gen.Product
		request("POST", products, `{"name":"Lights","tracking":"unit"}`, 200, "", &equipment)
		path := products + "/" + equipment.Id.String() + "/units"
		request("POST", path, `{"quantity":100}`, 204, "", nil)
		request("POST", path, `{"quantity":1}`, 204, "", nil)
		var page gen.UnitPage
		request("GET", path+"?limit=100", "", 200, "", &page)
		service := gen.Move{Action: "service", ClientId: uuid.New()}
		for _, u := range page.Items {
			service.Units = append(service.Units, u.Id)
			service.Expected = append(service.Expected, gen.Expectation{Id: u.Id, Version: "0:ready:"})
		}
		request("POST", root+"/movements", encode(service), 200, "", nil)
		proposal := gen.Plan{Name: "Light show", State: "draft", FirstDay: start, LastDay: end, Lines: []gen.PackingLine{{ProductId: equipment.Id, Quantity: 2, Packed: new(false), Picks: []uuid.UUID{}}}}
		j := create(proposal)
		first := warn(j, nil)
		item := first.Availability[0]
		if item.NextCursor == nil || item.Free != 1 || len(item.Issues) != 100 || item.Issues[0].Kind != "service" {
			t.Fatal("missing service page")
		}
		var next gen.Review
		request("POST", jobs+"/"+j.Id.String()+"/preview?cursor="+url.QueryEscape(*item.NextCursor), encode(first.Plan), 200, "", &next)
		if *next.Digest != *first.Digest || next.Availability[0].Issues[0].Kind != "shortage" {
			t.Fatal("missing continuation")
		}
		request("GET", path+"?cursor="+page.Items[99].Id.String(), "", 200, "", &page)
		last := page.Items[0].Id
		service.ClientId = uuid.New()
		service.Units = []uuid.UUID{last}
		service.Expected = []gen.Expectation{{Id: last, Version: "0:ready:"}}
		request("POST", root+"/movements", encode(service), 200, "", nil)
		current := warn(j, first.Digest)
		if *first.Digest == *current.Digest {
			t.Fatal("stale physical review")
		}
		save(j, "confirmed", current.Digest)
	})
	type response struct {
		status int
		data   []byte
		err    error
	}
	race := func(method, url, body string, ch chan response) {
		req, err := http.NewRequestWithContext(t.Context(), method, base+url, strings.NewReader(body))
		if err != nil {
			ch <- response{err: err}
			return
		}
		req.Header.Set("Origin", base)
		req.Header.Set("X-CSRF-Token", csrf)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			ch <- response{err: err}
			return
		}
		defer func() { _ = res.Body.Close() }()
		data, err := io.ReadAll(res.Body)
		ch <- response{res.StatusCode, data, err}
	}
	t.Run("physical handover", func(t *testing.T) {
		var gear gen.Product
		request("POST", products, `{"name":"Rig","tracking":"unit"}`, 200, "", &gear)
		url := products + "/" + gear.Id.String()
		request("POST", url+"/units", `{"quantity":3}`, 204, "", nil)
		var all gen.UnitPage
		request("GET", url+"/units", "", 200, "", &all)
		box, rack, mixer := all.Items[0].Id, all.Items[1].Id, all.Items[2].Id
		for id, kind := range map[uuid.UUID]string{box: "case", rack: "rack"} {
			request("POST", root+"/containers", encode(map[string]any{"unit_id": id, "kind": kind}), 200, "", nil)
		}
		var shelf gen.Location
		request("POST", root+"/locations", `{"name":"Shelf"}`, 200, "", &shelf)
		positions := func(id uuid.UUID) []gen.Position {
			var page gen.PositionPage
			request("GET", root+"/positions?root="+id.String(), "", 200, "", &page)
			return page.Items
		}
		move := func(a gen.MoveAction, id uuid.UUID, target *uuid.UUID) gen.Move {
			m := gen.Move{Action: a, Units: []uuid.UUID{id}, ClientId: uuid.New(), ContainerId: target}
			seen := map[uuid.UUID]bool{}
			for _, u := range positions(id) {
				seen[u.Id] = true
				m.Expected = append(m.Expected, gen.Expectation{Id: u.Id, Version: u.Version})
			}
			if target != nil && !seen[*target] {
				for _, u := range positions(*target) {
					if u.Id == *target {
						m.Expected = append(m.Expected, gen.Expectation{Id: u.Id, Version: u.Version})
					}
				}
			}
			return m
		}
		send := func(m gen.Move, code string) gen.Receipt {
			var result gen.Receipt
			if code == "" {
				request("POST", root+"/movements", encode(m), 200, "", &result)
			} else {
				request("POST", root+"/movements", encode(m), 409, code, nil)
			}
			return result
		}
		compete := func(a, b gen.Move, second int) {
			t.Helper()
			ch := make(chan response, 2)
			go race("POST", root+"/movements", encode(a), ch)
			go race("POST", root+"/movements", encode(b), ch)
			x, y := <-ch, <-ch
			must(t, x.err)
			must(t, y.err)
			if x.status > y.status {
				x, y = y, x
			}
			if x.status != 200 || y.status != second || (second == 200 && string(x.data) != string(y.data)) {
				t.Fatalf("concurrent movements %d %d", x.status, y.status)
			}
		}
		if initial := positions(box)[0]; initial.Destination != "warehouse" || initial.Revision != 0 {
			t.Fatal("unexpected initial position")
		}
		if len(positions(foreignUnit)) != 0 {
			t.Fatal("foreign position visible")
		}
		request("POST", root+"/containers", encode(gen.Container{UnitId: foreignUnit, Kind: "rack"}), 409, "invalid_move", nil)
		var foreignLocation uuid.UUID
		must(t, cluster.Owner.QueryRow(t.Context(), "INSERT INTO locations(business_id,name) VALUES($1,'Shelf') RETURNING id", foreign).Scan(&foreignLocation))
		cross := move("place", box, nil)
		cross.LocationId = &foreignLocation
		request("POST", root+"/movements", encode(cross), 404, "not_found", nil)
		cross = move("service", box, nil)
		cross.Units[0], cross.Expected[0].Id = foreignUnit, foreignUnit
		send(cross, "stale_move")
		compete(move("pack", box, &rack), move("pack", rack, &box), 409)
		for _, id := range []uuid.UUID{box, rack} {
			for _, u := range positions(id) {
				if u.Id == id && u.ParentId != nil {
					send(move("unpack", id, nil), "")
				}
			}
		}
		request("PATCH", root+"/units/"+box.String(), `{"state":"retired"}`, 204, "", nil)
		request("PATCH", root+"/units/"+box.String(), `{"state":"ready"}`, 204, "", nil)
		stale := move("service", box, nil)
		send(move("pack", mixer, &rack), "")
		send(move("pack", rack, &box), "")
		send(stale, "stale_move")
		request("PATCH", root+"/units/"+box.String(), `{"state":"retired"}`, 409, "invalid_move", nil)
		send(move("pack", box, &rack), "invalid_move")
		place := move("place", box, nil)
		place.LocationId = &shelf.Id
		place.Units = append(place.Units, mixer)
		send(place, "")
		if rows := positions(box); len(rows) != 3 || len(rows[2].Parents) != 2 || rows[2].MoreParents || *rows[2].LocationId != shelf.Id {
			t.Fatalf("nested placement %+v", rows)
		}
		job := save(create(gen.Plan{Name: "Rig", State: "draft", FirstDay: start, LastDay: end, Lines: []gen.PackingLine{{ProductId: gear.Id, Quantity: 1, Packed: new(false), Picks: []uuid.UUID{mixer}}}}), "confirmed", nil)
		hand := func(a gen.MoveAction, id uuid.UUID) gen.Move {
			m := move(a, id, nil)
			m.JobId = &job.Id
			m.JobVersion = job.Review.Plan.Version
			return m
		}
		check := func(day string, want int64) {
			var figures gen.Figures
			request("POST", root+"/availability", encode(gen.Period{FirstDay: day, LastDay: day, Products: []uuid.UUID{gear.Id}}), 200, "", &figures)
			if figures.Items[0].Free != want {
				t.Fatalf("on %s wanted %d got %+v", day, want, figures)
			}
		}
		firstTrip := hand("checkout", box)
		firstTrip.Extras = &[]uuid.UUID{rack, mixer}
		send(firstTrip, "")
		send(hand("return", mixer), "")
		if child := positions(mixer)[0]; child.Destination != "warehouse" || child.ParentId != nil {
			t.Fatalf("child not detached %+v", child)
		}
		if tree := positions(box); len(tree) != 2 || tree[0].Destination != "out" || tree[1].Destination != "out" {
			t.Fatalf("case changed on partial return %+v", tree)
		}
		check(start, 1)
		send(hand("return", box), "")
		send(move("pack", mixer, &rack), "")
		checkout := hand("checkout", box)
		send(checkout, "stale_move")
		checkout.Extras = &[]uuid.UUID{rack, mixer}
		compete(checkout, checkout, 200)
		receipt := send(checkout, "")
		if send(checkout, "") != receipt {
			t.Fatal("different receipt")
		}
		check(start, 0)
		check(time.Now().UTC().Format(time.DateOnly), 0)
		check("2099-01-03", 3)
		changed := checkout
		changed.Action = "return"
		send(changed, "reused_id")
		send(hand("checkout", box), "invalid_move")
		request("PATCH", root+"/units/"+mixer.String(), `{"state":"retired"}`, 409, "invalid_move", nil)
		edit := job.Review.Plan
		edit.Lines = append([]gen.PackingLine(nil), edit.Lines...)
		edit.Lines[0].Quantity = 2
		request("PATCH", jobs+"/"+job.Id.String(), encode(gen.Submission{Plan: edit}), 409, "outstanding", nil)
		edit.Lines[0].Quantity = 1
		edit.Lines[0].Picks = []uuid.UUID{box}
		request("PATCH", jobs+"/"+job.Id.String(), encode(gen.Submission{Plan: edit}), 409, "outstanding", nil)
		job.Review.Plan.Note = new("Gate B")
		job.Review.Plan.Lines[0].Packed = new(true)
		job = save(job, "confirmed", nil)
		request("GET", jobs+"/"+job.Id.String(), "", 200, "", &job)
		if *job.Review.Plan.Note != "Gate B" || !*job.Review.Plan.Lines[0].Packed || job.Review.Plan.Lines[0].Picks[0] != mixer || job.Review.Plan.Lines[0].Quantity != 1 {
			t.Fatal("unexpected saved packing list")
		}
		cancel := job.Review.Plan
		cancel.State = "canceled"
		request("PATCH", jobs+"/"+job.Id.String(), encode(gen.Submission{Plan: cancel}), 409, "outstanding", nil)
		request("POST", url+"/archive", "", 204, "", nil)
		back := hand("return", box)
		back.Exceptions = &[]gen.Exception{{Id: rack, Outcome: "defective"}, {Id: mixer, Outcome: "missing"}}
		send(back, "")
		check(start, 1)
		check("2099-01-03", 1)
		var left gen.PositionPage
		request("GET", jobs+"/"+job.Id.String()+"/handover", "", 200, "", &left)
		if len(left.Items) != 1 || left.Items[0].ParentId != nil || left.Items[0].Destination != "missing" {
			t.Fatalf("missing child %+v", left)
		}
		send(hand("return", mixer), "")
		if receipt != send(checkout, "") {
			t.Fatal("late replay")
		}
		check("2099-01-03", 2)
		send(move("service", mixer, nil), "")
		check("2099-01-03", 1)
		send(move("restore", mixer, nil), "")
		check("2099-01-03", 2)
		request("POST", url+"/restore", "", 204, "", nil)
		past := gen.Plan{Name: "Yesterday", State: "draft", FirstDay: "2020-01-01", LastDay: "2020-01-01", Lines: []gen.PackingLine{{ProductId: gear.Id, Quantity: 1, Packed: new(false), Picks: []uuid.UUID{}}}}
		job = save(create(past), "confirmed", nil)
		compete(hand("checkout", mixer), hand("checkout", mixer), 409)
		check(time.Now().UTC().Format(time.DateOnly), 1)
		absent := hand("return", mixer)
		absent.Exceptions = &[]gen.Exception{{Id: mixer, Outcome: "missing"}}
		send(absent, "")
		send(hand("lost", mixer), "")
		check(time.Now().UTC().Format(time.DateOnly), 1)
		_, err := cluster.Owner.Exec(t.Context(), `ALTER TABLE movement_units ADD CONSTRAINT test_rollback CHECK (destination<>'sold' OR unit_id<>'`+rack.String()+`')`)
		must(t, err)
		sale := move("sold", box, nil)
		request("POST", root+"/movements", encode(sale), 500, "internal_error", nil)
		if positions(box)[0].State != "ready" {
			t.Fatal("partial sale")
		}
		_, err = cluster.Owner.Exec(t.Context(), "ALTER TABLE movement_units DROP CONSTRAINT test_rollback")
		must(t, err)
		send(sale, "")
		request("PATCH", root+"/units/"+box.String(), `{"state":"retired","note":"Sold"}`, 200, "", nil)
		request("PATCH", root+"/units/"+mixer.String(), `{"state":"ready"}`, 409, "invalid_move", nil)
		var history gen.EventPage
		request("GET", root+"/units/"+mixer.String()+"/history", "", 200, "", &history)
		if len(history.Items) != 14 {
			t.Fatalf("history %+v", history)
		}
	})
	confirm := showDraft.Review.Plan
	confirm.State = "confirmed"
	firstPath := jobs + "/" + showDraft.Id.String()
	for _, digest := range []any{"not-a-digest", "", strings.Repeat("a", 63), strings.Repeat("0", 65), strings.Repeat("A", 64), strings.Repeat("g", 64), nil} {
		body := encode(map[string]any{"plan": confirm, "acknowledge_digest": digest})
		request("PATCH", firstPath, body, 400, "invalid_request", nil)
	}
	var savedDraft gen.Job
	request("GET", firstPath, "", 200, "", &savedDraft)
	if savedDraft.Review.Plan.State != "draft" || *savedDraft.Review.Plan.Version != *showDraft.Review.Plan.Version {
		t.Fatal("invalid acknowledgment changed the draft")
	}
	a := save(showDraft, "confirmed", nil)
	t.Run("recover accepted quote", func(t *testing.T) {
		b := me.Businesses[0].Id
		customerID := uuid.Must(uuid.NewV7())
		quoteID := uuid.Must(uuid.NewV7())
		var attempts []string
		var outage atomic.Bool
		type pause struct{ arrived, release chan struct{} }
		var slow atomic.Pointer[pause]
		drafts := map[string]bool{}
		enteredAgain := make(chan struct{})
		receipt := make(chan struct{})
		late := make(chan struct{})
		release := make(chan struct{})
		entered := make(chan struct{})
		resume := make(chan struct{})
		var mu sync.Mutex
		remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if gate := slow.Load(); gate != nil && strings.HasPrefix(r.URL.Path, root+"/customers") {
				gate.arrived <- struct{}{}
				<-gate.release
			}
			if outage.Load() {
				w.WriteHeader(503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case root + "/customers":
				if r.URL.Query().Get("cursor") == "more" {
					_, _ = w.Write([]byte(`{"items":[]}`))
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{"id": customerID, "name": "Crew", "archived": false}, map[string]any{"archived": true}}, "next_cursor": "more"})
			case root + "/customers/" + customerID.String():
				_ = json.NewEncoder(w).Encode(map[string]any{"id": customerID, "name": "Crew", "archived": false})
			case root + "/quotes":
				data, _ := io.ReadAll(r.Body)
				key := r.Header.Get("Idempotency-Key")
				var draft struct {
					Customer uuid.UUID    `json:"customer_id"`
					Discount gen.Discount `json:"discount"`
					Lines    []struct {
						VAT      int          `json:"vat_rate_permyriad"`
						Quantity int          `json:"quantity_thousandths"`
						Price    int          `json:"unit_price_cents"`
						Discount gen.Discount `json:"discount"`
					} `json:"lines"`
				}
				if json.Unmarshal(data, &draft) != nil || key == "" || draft.Customer != customerID || draft.Discount.Reason != "Voucher" || len(draft.Lines) != 1 || draft.Lines[0].Quantity != 4000 || draft.Lines[0].VAT != 700 || draft.Lines[0].Price != 150 || draft.Lines[0].Discount.Reason != "Team" {
					t.Error("missing draft fields")
				}
				mu.Lock()
				attempts = append(attempts, key+string(data))
				n := len(attempts)
				if n == 2 || n == 6 {
					drafts[key] = true
				}
				mu.Unlock()
				if n == 1 || n == 3 || n == 7 {
					w.WriteHeader(400)
					_, _ = w.Write([]byte(`{"code":"invalid_request"}`))
					return
				}
				if n == 4 {
					w.WriteHeader(403)
					return
				}
				if n == 5 {
					close(late)
					select {
					case <-release:
					case <-time.After(4 * time.Second):
						t.Error("late timeout")
					}
					w.WriteHeader(410)
					_, _ = w.Write([]byte(`{"code":"quote_gone"}`))
					return
				}
				if n == 6 {
					close(enteredAgain)
					select {
					case <-receipt:
					case <-time.After(4 * time.Second):
						t.Error("receipt timeout")
					}
				}
				if n == 2 {
					close(entered)
					select {
					case <-resume:
					case <-time.After(4 * time.Second):
						t.Error("draft request blocked a concurrent send")
					}
					panic(http.ErrAbortHandler)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"quote_id": quoteID})
			default:
				t.Error("unexpected route")
				http.NotFound(w, r)
			}
		}))
		defer remote.Close()
		var customer gen.Customer
		checkCustomer := func(method, path, name string) {
			var raw json.RawMessage
			request(method, path, `{"name":"`+name+`"}`, 200, "", &raw)
			must(t, json.Unmarshal(raw, &customer))
			if strings.Contains(string(raw), "address") || strings.Contains(string(raw), "email") || customer.Name != name {
				t.Fatal("optional contact fields must be omitted")
			}
		}
		checkCustomer("POST", root+"/customers", "Crew")
		contactPath := root + "/customers/" + customer.Id.String()
		request("PATCH", contactPath, `{"name":"Crew","address":"Hall","email":"a@example.org"}`, 200, "", nil)
		checkCustomer("PATCH", contactPath, "Crew A")
		request("GET", "/v1/businesses/"+foreign.String()+"/customers", "", 404, "not_found", nil)
		request("PATCH", root+"/customers/"+random, `{"name":"Crew"}`, 404, "not_found", nil)
		var page gen.CustomerPage
		request("GET", root+"/customers?search=rew", "", 200, "", &page)
		if len(page.Items) != 1 {
			t.Fatal("local search")
		}
		request("PATCH", path, `{"rentable":true,"day_rate_cents":125}`, 200, "", nil)
		quotePath := firstPath + "/quote"
		var review gen.Quote
		get := func() { review = gen.Quote{}; request("GET", quotePath, "", 200, "", &review) }
		get()
		settings := review.Settings
		settings.CustomerId = &customer.Id
		settings.ChargeableDays = new(int32(2))
		settings.Discounts = []gen.LineDiscount{{ProductId: product.Id, Discount: gen.Discount{Reason: "Team", PercentPermyriad: new(int32(1000))}}}
		settings.Discount = &gen.Discount{Reason: "Voucher", AmountCents: new(int64(50))}
		request("POST", quotePath, encode(settings), 200, "", &review)
		if review.NetCents == nil || *review.NetCents != "400" {
			t.Fatalf("net %+v", review)
		}
		request("POST", quotePath, encode(settings), 409, "stale_job", nil)
		connection := config.Connection{Server: remote.URL, Business: b, Credential: config.Secret(rand.Text())}
		cfg.Solobill[b] = connection
		defer delete(cfg.Solobill, b)
		settings.Version = review.Settings.Version
		request("POST", quotePath, encode(settings), 409, "stale_job", nil)
		page = gen.CustomerPage{}
		request("GET", root+"/customers", "", 200, "", &page)
		if len(page.Items) != 1 || page.NextCursor != "more" {
			t.Fatal("remote customers")
		}
		var next gen.CustomerPage
		request("GET", root+"/customers?cursor="+page.NextCursor, "", 200, "", &next)
		if len(next.Items) != 0 || next.NextCursor != "" {
			t.Fatal("cursor ignored")
		}
		outage.Store(true)
		request("GET", root+"/customers", "", 503, "source_unavailable", nil)
		outage.Store(false)
		settings = review.Settings
		settings.CustomerId = &customerID
		settings.Server = page.Server
		settings.BusinessId = page.BusinessId
		request("POST", quotePath, encode(settings), 200, "", nil)
		request("GET", firstPath, "", 200, "", &a)
		a = save(a, "confirmed", nil)
		get()
		if review.NetCents == nil || *review.NetCents != "400" {
			t.Fatal("lost discount")
		}
		send := func() string {
			return encode(gen.SendQuote{Review: review, VatRatePermyriad: 1900, Overrides: []gen.VatOverride{{ProductId: product.Id, VatRatePermyriad: 700}}})
		}
		t.Run("slow customers", func(t *testing.T) {
			_, err := cluster.Owner.Exec(t.Context(), "INSERT INTO business_members(business_id,user_id,role) VALUES($1,$2,'office')", foreign, me.Id)
			must(t, err)
			t.Cleanup(func() {
				_, err := cluster.Owner.Exec(context.Background(), "DELETE FROM business_members WHERE business_id=$1 AND user_id=$2", foreign, me.Id)
				must(t, err)
			})
			for _, name := range []string{"list", "open", "save", "send"} {
				t.Run(name, func(t *testing.T) {
					method, target, body, want := "GET", quotePath, "", 200
					switch name {
					case "list":
						target = root + "/customers"
					case "save":
						method, body, want = "POST", encode(review.Settings), 409
					case "send":
						method, target, body, want = "POST", quotePath+"/send", send(), 409
					}
					n := cluster.App.Config().MaxConns
					gate := &pause{make(chan struct{}, n), make(chan struct{})}
					slow.Store(gate)
					var group sync.WaitGroup
					resume := sync.OnceFunc(func() { slow.Store(nil); close(gate.release); group.Wait() })
					defer resume()
					for range n {
						group.Go(func() {
							req, err := http.NewRequestWithContext(t.Context(), method, base+target, strings.NewReader(body))
							if err != nil {
								t.Error(err)
								return
							}
							req.Header.Set("Content-Type", "application/json")
							req.Header.Set("Origin", origin)
							req.Header.Set("X-CSRF-Token", csrf)
							res, err := client.Do(req)
							if err != nil {
								t.Error(err)
								return
							}
							defer func() { _ = res.Body.Close() }()
							if res.StatusCode != want {
								t.Errorf("status %d want %d", res.StatusCode, want)
							}
							if want == 409 {
								var problem gen.Problem
								if json.NewDecoder(res.Body).Decode(&problem) != nil || problem.Code != "stale_job" {
									t.Error("expected stale job")
								}
							}
						})
					}
					deadline := time.After(3 * time.Second)
					for range n {
						select {
						case <-gate.arrived:
						case <-deadline:
							t.Fatal("customer lookups did not all reach Solobill")
						}
					}
					if got := cluster.App.Stat().AcquiredConns(); got != 0 {
						t.Fatalf("customer lookups retained %d connections", got)
					}
					request("GET", "/readyz", "", 200, "", nil)
					request("POST", other+"/customers", `{"name":"Other crew"}`, 200, "", nil)
					request("GET", other+"/customers", "", 200, "", nil)
					if want == 409 {
						a = save(a, "confirmed", nil)
					}
					resume()
					get()
				})
			}
		})
		request("PATCH", path, `{"day_rate_cents":150}`, 200, "", nil)
		request("POST", quotePath+"/send", send(), 409, "stale_job", nil)
		get()
		request("POST", quotePath+"/send", strings.Repeat(" ", 3<<20)+send(), 400, "invalid_request", nil)
		var result gen.Handover
		request("POST", quotePath+"/send", send(), 200, "", &result)
		if result.State != "rejected" {
			t.Fatal("validation error should allow correction")
		}
		get()
		data := send()
		done := make(chan struct{})
		go func() {
			defer close(done)
			request("POST", quotePath+"/send", data, 200, "", &result)
		}()
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("send did not reach provider")
		}
		var concurrent gen.Handover
		request("POST", quotePath+"/send", data, 200, "", &concurrent)
		var overlapping gen.Handover
		request("POST", quotePath+"/retry", "", 200, "", &overlapping)
		close(resume)
		if overlapping.State != "uncertain" {
			t.Fatal("overlapping rejection freed pending key")
		}
		<-done
		if concurrent.State != "pending" {
			t.Fatal("second send must reuse attempt")
		}
		if result.State != "uncertain" {
			t.Fatal(result.State)
		}
		request("PATCH", path, `{"rentable":false}`, 200, "", nil)
		a.Review.Plan.Lines[0].Packed = new(true)
		a = save(a, "confirmed", nil)
		delete(cfg.Solobill, b)
		restart()
		request("POST", quotePath+"/retry", "", 409, "retry_unavailable", nil)
		cfg.Solobill[b] = connection
		restart()
		request("POST", quotePath+"/retry", "", 200, "", &result)
		if result.State != "uncertain" {
			t.Fatal("revocation freed key")
		}
		replay := func() chan gen.Handover {
			ch := make(chan gen.Handover, 1)
			go func() {
				var h gen.Handover
				defer close(ch)
				request("POST", quotePath+"/retry", "", 200, "", &h)
				ch <- h
			}()
			return ch
		}
		wait := func(ch chan struct{}) {
			select {
			case <-ch:
			case <-time.After(5 * time.Second):
				t.Fatal("no replay")
			}
		}
		gone := replay()
		wait(late)
		success := replay()
		wait(enteredAgain)
		request("POST", quotePath+"/retry", "", 200, "", &result)
		if result.State != "uncertain" {
			t.Fatal("rejection freed key")
		}
		request("POST", quotePath+"/send", send(), 200, "", &result)
		if result.State != "uncertain" {
			t.Fatal("fresh send replaced attempt")
		}
		close(receipt)
		result = <-success
		close(release)
		if h := <-gone; h.State != "succeeded" || result.State != "succeeded" {
			t.Fatal("late failure replaced receipt")
		}
		restart()
		request("POST", quotePath+"/send", send(), 200, "", &result)
		get()
		mu.Lock()
		defer mu.Unlock()
		for _, attempt := range attempts[2:] {
			if attempt != attempts[1] {
				t.Fatal("replay changed")
			}
		}
		if len(drafts) != 1 || len(attempts) != 7 || attempts[0][:36] == attempts[1][:36] || attempts[1] != attempts[2] || result.State != "succeeded" || result.ReviewUrl == nil || *result.ReviewUrl != remote.URL+"/de-DE/businesses/"+b.String()+"/quotes/"+quoteID.String() || !review.Handover.Changed {
			t.Fatal("replay or status changed")
		}
	})

	plan.FirstDay = end
	plan.LastDay = end
	plan.Name = "Second"
	second := save(create(plan), "confirmed", nil)
	free(1)
	plan.Name = "Tour"
	plan.FirstDay = start
	plan.Lines[0].Quantity = 1
	tour := create(plan)
	var preview gen.Review
	proposal := tour.Review.Plan
	proposal.LastDay = "2099-01-03"
	request("POST", jobs+"/"+tour.Id.String()+"/preview", encode(proposal), 200, "", &preview)
	if len(preview.Availability) != 1 || preview.Availability[0].Free != 1 || len(preview.Availability[0].Issues) != 2 {
		t.Fatalf("bad preview %+v", preview)
	}
	var unchanged gen.Job
	request("GET", jobs+"/"+tour.Id.String(), "", 200, "", &unchanged)
	if unchanged.Review.Plan.LastDay != end {
		t.Fatal("preview was persisted")
	}
	warning := warn(tour, nil)
	if warning.Digest == nil || warning.Availability[0].Issues[0].Kind != "duplicate" {
		t.Fatal("expected duplicate with spare capacity")
	}
	request("PATCH", jobs+"/"+tour.Id.String(), encode(map[string]any{"plan": warning.Plan, "acknowledge": warning}), 400, "invalid_request", nil)
	tour.Review.Plan.Lines[0].Quantity = 2
	warning = warn(tour, warning.Digest)
	free(1)
	second = save(second, "canceled", nil)
	request("PATCH", jobs+"/"+tour.Id.String(), encode(gen.Submission{Plan: warning.Plan, AcknowledgeDigest: warning.Digest}), 409, "reservation_conflict", nil)
	warning = warn(tour, warning.Digest)
	if warning.Availability[0].Issues[0].Jobs[0].Id != a.Id {
		t.Fatal("wrong contributor")
	}
	previous := tour.Review.Plan
	tour = save(tour, "confirmed", warning.Digest)
	request("PATCH", jobs+"/"+tour.Id.String(), encode(gen.Submission{Plan: previous}), 409, "stale_job", nil)
	free(-1)
	tour.Review.Plan.Lines[0].Packed = new(true)
	tour = save(tour, "confirmed", nil)
	tourPath := jobs + "/" + tour.Id.String()
	for _, replacement := range []string{"", `"packed":null,`} {
		malformed := func(p gen.Plan) string { return strings.Replace(encode(p), `"packed":true,`, replacement, 1) }
		draft := tour.Review.Plan
		draft.State, draft.Version = "draft", nil
		request("POST", jobs, malformed(draft), 400, "invalid_request", nil)
		body := malformed(tour.Review.Plan)
		request("POST", tourPath+"/preview", body, 400, "invalid_request", nil)
		request("PATCH", tourPath, `{"plan":`+body+`}`, 400, "invalid_request", nil)
	}
	var packedJob gen.Job
	request("GET", tourPath, "", 200, "", &packedJob)
	if !*packedJob.Review.Plan.Lines[0].Packed {
		t.Fatal("invalid edit cleared packed mark")
	}
	tour.Review.Plan.Lines[0].Quantity = 3
	warn(tour, nil)
	free(-1)
	request("PATCH", unit, `{"impact_from":"2099-01-01"}`, 400, "invalid_request", nil)
	request("PATCH", unit, `{"state":"defective","impact_from":"2099-02-29"}`, 400, "invalid_request", nil)
	request("PATCH", unit, `{"state":"defective","impact_from":"2099-01-03"}`, 204, "", nil)
	var impacted gen.Figures
	request("PATCH", unit, `{"state":"defective","impact_from":"2099-01-01"}`, 200, "", &impacted)
	request("POST", jobs, encode(plan), 400, "invalid_pick", nil)
	if len(impacted.Items[0].Issues) < 2 {
		t.Fatal("lost invalid pick")
	}
	request("PATCH", unit, `{"state":"retired"}`, 200, "", &impacted)
	tour = save(tour, "canceled", nil)
	free(0)
	request("PATCH", unit, `{"state":"ready"}`, 204, "", nil)
	free(1)
	second = save(second, "draft", nil)

	second.Review.Plan.Lines = []gen.PackingLine{}
	save(second, "draft", nil)
	request("POST", path+"/archive", "", 204, "", nil)
	request("POST", jobs, encode(plan), 409, "archived", nil)
	request("GET", jobs+"/"+tour.Id.String(), "", 200, "", nil)
	request("POST", path+"/restore", "", 204, "", nil)

	var cable gen.Product
	request("POST", products, `{"name":"Cable","tracking":"count"}`, 200, "", &cable)
	changes := products + "/" + cable.Id.String() + "/stock-changes"
	bad.Lines = []gen.PackingLine{{Packed: new(false), ProductId: cable.Id, Quantity: 1, Picks: line.Picks}}
	request("POST", jobs, encode(bad), 400, "invalid_pick", nil)
	bad.Lines[0].Quantity = 0
	request("POST", jobs, encode(bad), 400, "invalid_request", nil)
	request("POST", changes, `{"delta":1,"reason":"purchase"}`, 204, "", nil)
	plan.Lines = []gen.PackingLine{{Packed: new(false), Quantity: 1, ProductId: cable.Id, Picks: []uuid.UUID{}}}
	first := create(plan)
	plan.Name = "Rival"
	rival := create(plan)
	ch := make(chan response, 2)
	submit := func(job gen.Job) {
		job.Review.Plan.State = "confirmed"
		go race("PATCH", jobs+"/"+job.Id.String(), encode(gen.Submission{Plan: job.Review.Plan}), ch)
	}
	submit(first)
	submit(rival)
	won, lost := <-ch, <-ch
	if won.status == 409 {
		won, lost = lost, won
	}
	must(t, won.err)
	must(t, lost.err)
	var winner gen.Job
	var problem gen.Problem
	must(t, json.Unmarshal(won.data, &winner))
	must(t, json.Unmarshal(lost.data, &problem))
	if won.status != 200 || lost.status != 409 || problem.Review == nil || problem.Review.Availability[0].Issues[0].Jobs[0].Name != winner.Review.Plan.Name {
		t.Fatal("last item race")
	}
	save(winner, "canceled", nil)
	plan.Name = "Third"
	third := create(plan)
	submit(third)
	go race("POST", changes, `{"delta":-1,"reason":"loss"}`, ch)
	one, two := <-ch, <-ch
	must(t, one.err)
	must(t, two.err)
	if one.status > two.status {
		one, two = two, one
	}
	if [2]int{one.status, two.status} != [2]int{200, 200} && [2]int{one.status, two.status} != [2]int{204, 409} {
		t.Fatalf("loss race %d %d", one.status, two.status)
	}

	request("POST", changes, `{"delta":4,"reason":"purchase"}`, 204, "", nil)
	plan.FirstDay = "2100-01-01"
	plan.LastDay = plan.FirstDay
	plan.Lines = append(plan.Lines, gen.PackingLine{Packed: new(false), ProductId: product.Id, Quantity: 1, Picks: []uuid.UUID{}})
	left := save(create(plan), "confirmed", nil)
	plan.Lines[0], plan.Lines[1] = plan.Lines[1], plan.Lines[0]
	right := save(create(plan), "confirmed", nil)
	left.Review.Plan.LastDay = "2100-01-02"
	right.Review.Plan.LastDay = "2100-01-02"
	submit(left)
	submit(right)
	for range 2 {
		result := <-ch
		must(t, result.err)
		if result.status != 200 {
			t.Fatalf("concurrent edit %d", result.status)
		}
	}
	plan.FirstDay = "2101-05-04"
	plan.LastDay = plan.FirstDay
	plan.Lines = []gen.PackingLine{line}
	picked := create(plan)
	submit(picked)
	go race("PATCH", unit, `{"state":"retired"}`, ch)
	one, two = <-ch, <-ch
	must(t, one.err)
	must(t, two.err)
	if one.status > two.status {
		one, two = two, one
	}
	if one.status != 200 || two.status != 200 && two.status != 409 {
		t.Fatalf("unit race %d %d", one.status, two.status)
	}
	large := gen.Plan{Name: "Festival", State: "draft", FirstDay: "2102-01-01", LastDay: "2102-03-01"}
	for i := range 100 {
		var item gen.Product
		request("POST", products, `{"tracking":"count","rentable":true,"day_rate_cents":100,"name":"Stand `+strconv.Itoa(i)+`"}`, 200, "", &item)
		request("POST", products+"/"+item.Id.String()+"/stock-changes", `{"delta":40,"reason":"purchase"}`, 204, "", nil)
		large.Lines = append(large.Lines, gen.PackingLine{Packed: new(false), ProductId: item.Id, Quantity: 1, Picks: []uuid.UUID{}})
	}
	t.Run("discounts follow products", func(t *testing.T) {
		p := large
		p.Lines = append([]gen.PackingLine{}, large.Lines[:2]...)
		p.LastDay = "2102-01-03"
		j := create(p)
		endpoint := jobs + "/" + j.Id.String()
		readQuote := func() gen.Quote {
			var v gen.Quote
			request("GET", endpoint+"/quote", "", 200, "", &v)
			return v
		}
		v := readQuote()
		if v.Days != 3 {
			t.Fatal("inclusive days")
		}
		settings := v.Settings
		settings.ChargeableDays = new(int32(1))
		id := p.Lines[0].ProductId
		settings.Discounts = []gen.LineDiscount{{ProductId: id, Discount: gen.Discount{Reason: "Demo", AmountCents: new(int64(1))}}}
		request("POST", endpoint+"/quote", encode(settings), 200, "", nil)
		request("GET", endpoint, "", 200, "", &j)
		lines := j.Review.Plan.Lines
		lines[0], lines[1] = lines[1], lines[0]
		j.Review.Plan.LastDay = "2102-01-04"
		j = save(j, "draft", nil)
		v = readQuote()
		if v.Days != 1 || len(v.Settings.Discounts) != 1 || v.Settings.Discounts[0].ProductId != id {
			t.Fatal("reorder changed settings")
		}
		settings = v.Settings
		settings.ChargeableDays = nil
		settings.Discounts = []gen.LineDiscount{}
		request("POST", endpoint+"/quote", encode(settings), 200, "", nil)
		v = readQuote()
		if v.Days != 4 || len(v.Settings.Discounts) != 0 {
			t.Fatal("reset failed")
		}
		settings = v.Settings
		settings.Discounts = []gen.LineDiscount{{ProductId: id, Discount: gen.Discount{Reason: "Demo", AmountCents: new(int64(1))}}}
		request("POST", endpoint+"/quote", encode(settings), 200, "", nil)
		request("GET", endpoint, "", 200, "", &j)
		j.Review.Plan.Lines = []gen.PackingLine{p.Lines[1]}
		j = save(j, "draft", nil)
		j.Review.Plan.Lines = p.Lines
		save(j, "draft", nil)
		if len(readQuote().Settings.Discounts) != 0 {
			t.Fatal("removed discount returned")
		}
	})
	for i := range 40 {
		booking := large
		booking.FirstDay = time.Date(2102, 1, i+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		save(create(booking), "confirmed", nil)
	}
	for i := range large.Lines {
		large.Lines[i].Quantity = 40
	}
	festival := create(large)
	review := warn(festival, nil)
	if size := len(encode(review)); size > 1<<20 || review.Digest == nil || len(review.Availability) != 100 {
		t.Fatalf("unexpected review size %d", size)
	}
	for _, item := range review.Availability {
		if len(item.Issues) != 40 {
			t.Fatal("missing intervals")
		}
		for i, v := range item.Issues {
			if v.Missing != int64(i+1) || len(v.Jobs) != 1 || v.Jobs[0].FirstDay != v.FirstDay {
				t.Fatalf("interval %+v", v)
			}
		}
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := inventory.Digest(canceled, nil, me.Businesses[0].Id, festival.Id, *review, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled review: %v", err)
	}
	retry := gen.Submission{Plan: review.Plan, AcknowledgeDigest: review.Digest}
	festivalPath := jobs + "/" + festival.Id.String()
	retry.Plan.Name = "Edited"
	request("PATCH", festivalPath, encode(retry), 409, "reservation_conflict", nil)
	retry.Plan.Name = large.Name
	request("PATCH", festivalPath, encode(retry), 200, "", nil)
	t.Run("maximum multilingual review", func(t *testing.T) {
		b := me.Businesses[0].Id
		customer := uuid.New()
		remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case root + "/customers/" + customer.String():
				_ = json.NewEncoder(w).Encode(map[string]any{"id": customer, "name": "Crew", "archived": false})
			case root + "/quotes":
				var draft struct {
					Lines []json.RawMessage `json:"lines"`
				}
				if json.NewDecoder(r.Body).Decode(&draft) != nil || len(draft.Lines) != 100 {
					t.Error("short draft")
				}
				w.WriteHeader(410)
				_, _ = w.Write([]byte(`{"code":"quote_gone"}`))
			default:
				t.Error("unexpected request")
			}
		}))
		defer remote.Close()
		cfg.Solobill[b] = config.Connection{Server: remote.URL, Business: b, Credential: config.Secret(rand.Text())}
		defer delete(cfg.Solobill, b)
		path := festivalPath + "/quote"
		var v gen.Quote
		request("GET", path, "", 200, "", &v)
		settings := v.Settings
		settings.Server = &remote.URL
		settings.BusinessId = &b
		settings.CustomerId = &customer
		for _, l := range large.Lines {
			settings.Discounts = append(settings.Discounts, gen.LineDiscount{ProductId: l.ProductId, Discount: gen.Discount{Reason: strings.Repeat("舞台🎶", 333) + "席", AmountCents: new(int64(1))}})
		}
		request("POST", path, encode(settings), 200, "", &v)
		body := encode(gen.SendQuote{Review: v, VatRatePermyriad: 1900, Overrides: []gen.VatOverride{}})
		if len(body) <= 512<<10 {
			t.Fatal("review too small")
		}
		var h gen.Handover
		request("POST", path+"/send", body, 200, "", &h)
		if h.Detail == nil || *h.Detail != "quote_gone" || h.Retry || h.State != "uncertain" {
			t.Fatal("deleted draft unlocked")
		}
		request("POST", path+"/retry", "", 409, "retry_unavailable", nil)
	})
	single := large
	single.Lines = single.Lines[:1]
	single.FirstDay, single.LastDay = "2103-01-01", "2103-01-01"
	itemPath := products + "/" + single.Lines[0].ProductId.String() + "/stock-changes"
	request("POST", itemPath, `{"delta":61,"reason":"purchase"}`, 204, "", nil)
	single.Lines[0].Quantity = 1
	var last gen.Job
	for range 101 {
		last = save(create(single), "confirmed", nil)
	}
	extra := create(single)
	firstPage := warn(extra, nil)
	item := firstPage.Availability[0]
	if item.NextCursor == nil || len(item.Issues) != 1 || len(item.Issues[0].Jobs) != 100 {
		t.Fatal("expected bounded first page")
	}
	extraPath := jobs + "/" + extra.Id.String()
	var continuation gen.Review
	request("POST", extraPath+"/preview?cursor="+url.QueryEscape(*item.NextCursor), encode(firstPage.Plan), 200, "", &continuation)
	more := continuation.Availability[0]
	if more.NextCursor != nil || len(more.Issues) != 1 || len(more.Issues[0].Jobs) != 1 || more.Issues[0].Jobs[0].Id != last.Id || *continuation.Digest != *firstPage.Digest {
		t.Fatal("missing continuation")
	}
	last.Review.Plan.Name = "Renamed"
	save(last, "confirmed", nil)
	retry = gen.Submission{Plan: firstPage.Plan, AcknowledgeDigest: firstPage.Digest}
	var stale gen.Problem
	request("PATCH", extraPath, encode(retry), 409, "reservation_conflict", &stale)
	retry.AcknowledgeDigest = stale.Review.Digest
	request("PATCH", extraPath, encode(retry), 200, "", nil)
	var impactPage gen.Figures
	request("POST", itemPath, `{"delta":-1,"reason":"loss","impact_from":"2103-01-01"}`, 200, "", &impactPage)
	cursor := impactPage.Items[0].NextCursor
	if cursor == nil || len(impactPage.Items[0].Issues[0].Jobs) != 100 {
		t.Fatal("missing impact page")
	}
	period := gen.Period{Products: []uuid.UUID{single.Lines[0].ProductId}, FirstDay: single.FirstDay, LastDay: "9999-12-31"}
	var rest gen.Figures
	request("POST", root+"/availability?cursor="+url.QueryEscape(*cursor), encode(period), 200, "", &rest)
	if rest.Items[0].NextCursor != nil || len(rest.Items[0].Issues[0].Jobs) != 2 || rest.Items[0].Free != -2 {
		t.Fatal("incomplete stock impact")
	}
	maxPlan := gen.Plan{Name: "Full equipment plan", State: "draft", FirstDay: "2104-01-01", LastDay: "2104-01-01"}
	for i := range 100 {
		var item gen.Product
		request("POST", products, encode(map[string]string{"name": "Case " + strconv.Itoa(i), "tracking": "unit"}), 200, "", &item)
		unitsPath := products + "/" + item.Id.String() + "/units"
		request("POST", unitsPath, `{"quantity":100}`, 204, "", nil)
		var allUnits gen.UnitPage
		request("GET", unitsPath+"?limit=100", "", 200, "", &allUnits)
		if len(allUnits.Items) != 100 {
			t.Fatalf("got %d units for line %d, want 100", len(allUnits.Items), i)
		}
		line := gen.PackingLine{Packed: new(false), ProductId: item.Id, Quantity: 100}
		for _, unit := range allUnits.Items {
			line.Picks = append(line.Picks, unit.Id)
		}
		maxPlan.Lines = append(maxPlan.Lines, line)
	}
	maxJob := create(maxPlan)
	maxPath := jobs + "/" + maxJob.Id.String()
	maxEdit := gen.Submission{Plan: maxJob.Review.Plan}
	request("POST", maxPath+"/preview", encode(maxEdit.Plan), 200, "", nil)
	request("PATCH", maxPath, encode(maxEdit), 200, "", &maxJob)
	maxEdit.Plan = maxJob.Review.Plan
	request("POST", jobs, pad(encode(maxPlan), (512<<10)+1), 400, "invalid_request", nil)
	request("POST", maxPath+"/preview", pad(encode(maxEdit.Plan), (512<<10)+1), 400, "invalid_request", nil)
	request("PATCH", maxPath, pad(encode(maxEdit), (512<<10)+1), 400, "invalid_request", nil)
	small := maxPlan
	small.Lines = []gen.PackingLine{maxPlan.Lines[0]}
	small.Lines[0].Quantity = 2
	small.Lines[0].Picks = small.Lines[0].Picks[:1]
	small.Lines[0].Packed = new(true)
	limited := create(small)
	limitedPath := jobs + "/" + limited.Id.String()
	for _, role := range []string{"read_only", "office", "warehouse"} {
		_, e = cluster.Owner.Exec(t.Context(), "UPDATE business_members SET role=$1 WHERE user_id=$2", role, me.Id)
		must(t, e)
		request("GET", "/v1/me", "", 200, "", &me)
		request("GET", members, "", 403, "forbidden", nil)
		if string(me.Businesses[0].Role) != role {
			t.Fatal("stale role")
		}
		request("GET", products, "", 200, "", nil)
		request("GET", jobs, "", 200, "", nil)
		request("GET", limitedPath, "", 200, "", nil)
		if role != "office" {
			request("GET", root+"/customers", "", 403, "forbidden", nil)
			request("POST", limitedPath+"/quote/send", "{}", 403, "forbidden", nil)
			request("GET", limitedPath+"/quote", "", 403, "forbidden", nil)
		} else {
			request("GET", limitedPath+"/quote", "", 200, "", nil)
			request("POST", limitedPath+"/quote/send", `{"vat_rate_permyriad":0,"overrides":[]}`, 400, "invalid_quote", nil)
		}
		request("GET", root+"/invitations", "", 403, "forbidden", nil)
		request("POST", root+"/invitations", `{"role":"office","email":"a@example.org"}`, 403, "forbidden", nil)
		request("DELETE", root+"/invitations/"+random, "", 403, "forbidden", nil)
		request("DELETE", members+"/"+random, "", 403, "forbidden", nil)
		request("PATCH", members+"/"+random, `{"role":"owner"}`, 403, "forbidden", nil)
		if role != "warehouse" {
			for endpoint, method := range writes {
				if strings.HasSuffix(endpoint, "/sign-out") || strings.Contains(endpoint, "/jobs") || strings.HasSuffix(endpoint, "/availability") {
					continue
				}
				request(method, strings.Replace(endpoint, random, me.Businesses[0].Id.String(), 1), `{}`, 403, "forbidden", nil)
			}
		}
		change := gen.Submission{Plan: limited.Review.Plan}
		change.Plan.Lines = []gen.PackingLine{limited.Review.Plan.Lines[0]}
		change.Plan.Lines[0].Quantity++
		request("PATCH", limitedPath, encode(change), 403, "forbidden", nil)
		change.Plan.Lines[0] = limited.Review.Plan.Lines[0]
		change.Plan.Lines[0].Packed = new(false)
		if role == "warehouse" {
			request("PATCH", limitedPath, encode(change), 200, "", nil)
		} else {
			request("PATCH", limitedPath, encode(change), 403, "forbidden", nil)
		}
		if role == "office" {
			change.Plan.Lines = []gen.PackingLine{}
			request("PATCH", limitedPath, encode(change), 403, "forbidden", nil)
			change.Plan.Name = "Office draft"
			change.Plan.Version = nil
			request("POST", jobs, encode(change.Plan), 200, "", nil)
		}
		if role != "office" {
			request("POST", jobs, encode(maxPlan), 403, "forbidden", nil)
		}
	}
	_, e = cluster.Owner.Exec(t.Context(), "DELETE FROM business_members WHERE user_id=$1", me.Id)
	must(t, e)
	request("GET", products, "", 404, "not_found", nil)
	request("GET", "/v1/me", "", 200, "", &me)
	if len(me.Businesses) != 0 {
		t.Fatal("stale membership")
	}
	request("POST", "/v1/auth/sign-out", "", 204, "", nil)
	request("GET", "/v1/me", "", 401, "unauthorized", nil)
}

func TestMembershipCSRF(t *testing.T) {
	base, _, _, _, _ := fixture(t, http.NotFoundHandler())
	jar, e := cookiejar.New(nil)
	must(t, e)
	client := http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	call := func(method, path, origin, csrf string, want int) string {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, path, nil)
		must(t, err)
		req.Header.Set("Origin", origin)
		req.Header.Set("X-CSRF-Token", csrf)
		res, err := client.Do(req)
		must(t, err)
		must(t, res.Body.Close())
		if res.StatusCode != want {
			t.Fatalf("%s %s got %d want %d", method, req.URL.Path, res.StatusCode, want)
		}
		return res.Header.Get("Location")
	}
	random := uuid.NewString()
	writes := map[string]string{}
	prefix := "/v1/businesses/" + random
	writes[prefix+"/customers"] = "POST"
	writes[prefix+"/customers/"+random] = "PATCH"
	for _, suffix := range []string{"", "/send", "/retry"} {
		writes[prefix+"/jobs/"+random+"/quote"+suffix] = "POST"
	}
	writes[prefix+"/members/"+random] = "PATCH"
	writes[prefix+"/members/"+uuid.NewString()] = "DELETE"
	writes[prefix+"/leave"] = "POST"
	writes[prefix+"/invitations"] = "POST"
	writes[prefix+"/invitations/"+random] = "DELETE"
	for _, path := range []string{"/v1/invitation/accept", "/v1/account/deletion/start", "/v1/account/deletion/confirm"} {
		writes[path] = "POST"
	}

	for path, m := range writes {
		call(m, base+path, base, "", 401)
	}
	target := call("GET", base+"/v1/auth/sign-in", "", "", 302)
	call("GET", call("GET", target, "", "", 302), "", "", 303)
	u, err := url.Parse(base)
	must(t, err)
	var csrf string
	for _, cookie := range jar.Cookies(u) {
		if cookie.Name == "csrf" {
			csrf = cookie.Value
		}
	}
	if csrf == "" {
		t.Fatal("missing csrf cookie")
	}
	for path, m := range writes {
		call(m, base+path, base, "", 403)
		call(m, base+path, "https://other.example.org", csrf, 403)
	}
}
