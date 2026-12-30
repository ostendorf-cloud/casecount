// SPDX-License-Identifier: Elastic-2.0
package httpserver_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/auth"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/db"
	"github.com/ostendorf-cloud/casecount/internal/db/dbtest"
	"github.com/ostendorf-cloud/casecount/internal/httpserver"
	"github.com/ostendorf-cloud/casecount/internal/oidcstub"
)

func tlsFixture(t *testing.T, site http.Handler, setup ...func(*config.Config, dbtest.Cluster)) (*httptest.Server, *oidcstub.Stub, dbtest.Cluster, *auth.Service) {
	t.Helper()
	c := dbtest.New(t)
	srv := httptest.NewUnstartedServer(nil)
	base := "https://" + srv.Listener.Addr().String()
	cfg := config.Config{Provider: "Crew ID", Public: base, Hosts: []string{srv.Listener.Addr().String()}, Client: "demo", ClientSecret: config.Secret(rand.Text())}
	for _, configure := range setup {
		configure(&cfg, c)
	}
	stub, e := oidcstub.New(oidcstub.Options{ClientID: cfg.Client, ClientSecret: string(cfg.ClientSecret), RedirectURLs: []string{base + "/v1/auth/callback", base + "/v1/oidc/crew/callback"}, Claims: claims()})
	must(t, e)
	provider := httptest.NewTLSServer(stub.Handler())
	t.Cleanup(provider.Close)
	stub.SetIssuer(provider.URL)
	cfg.Issuer = provider.URL
	service, e := auth.New(oidc.ClientContext(t.Context(), provider.Client()), cfg, c.App, c.Accounts)
	must(t, e)
	srv.Config.BaseContext = func(net.Listener) context.Context { return oidc.ClientContext(t.Context(), provider.Client()) }
	mux := http.NewServeMux()
	mux.Handle("/v1/", httpserver.New(cfg, c.App, c.Accounts, service))
	mux.Handle("/", site)
	mux.HandleFunc("POST /fixture/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		values := claims()
		if name != "crew" {
			values["name"] = name
			values["sub"] = name
			values["email"] = name + "@example.org"
		}
		stub.SetClaims(values)
		w.WriteHeader(204)
	})
	srv.Config.Handler = mux
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv, stub, c, service
}
func TestMembership(t *testing.T) {
	for _, scenario := range []string{"lifecycle", "removedLinks", "leftLinks", "failures", "revoke", "leave", "remove", "delete", "createDuringDelete", "listDuringDelete", "mismatch", "rollback"} {
		t.Run(scenario, func(t *testing.T) { t.Parallel(); membership(t, scenario) })
	}
}
func membership(t *testing.T, scenario string) {
	srv, stub, c, service := tlsFixture(t, http.NotFoundHandler())
	base := srv.URL
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	owner, e := cookiejar.New(nil)
	must(t, e)
	guest, e := cookiejar.New(nil)
	must(t, e)
	client.Jar = owner
	origin, e := url.Parse(base)
	must(t, e)
	call := func(method, path, body string, status int, result any) string {
		t.Helper()
		if strings.HasPrefix(path, "/") {
			path = base + path
		}
		req, err := http.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		must(t, err)
		req.Header.Set("Origin", base)
		req.Header.Set("Content-Type", "application/json")
		for _, v := range client.Jar.Cookies(origin) {
			if v.Name == "__Host-csrf" {
				req.Header.Set("X-CSRF-Token", v.Value)
			}
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal("request failed")
		}
		data, err := io.ReadAll(res.Body)
		must(t, err)
		must(t, res.Body.Close())
		if res.StatusCode != status {
			t.Fatalf("%s %s got %d want %d", method, req.URL.Path, res.StatusCode, status)
		}
		if result != nil {
			must(t, json.Unmarshal(data, result))
		}
		return res.Header.Get("Location")
	}
	follow := func(target string, status int) string {
		t.Helper()
		callback := call("GET", target, "", 302, nil)
		return call("GET", callback, "", status, nil)
	}
	follow(call("GET", "/v1/auth/sign-in", "", 302, nil), 303)
	var me gen.Me
	call("GET", "/v1/me", "", 200, &me)
	business := "/v1/businesses/" + me.Businesses[0].Id.String()
	invites := business + "/invitations"
	invite := func() string {
		t.Helper()
		var link gen.Link
		call("POST", invites, `{"email":"guest@example.org","role":"warehouse"}`, 200, &link)
		_, proof, ok := strings.Cut(link.Url, "#")
		if !ok {
			t.Fatal("missing proof")
		}
		var list gen.InvitationPage
		call("GET", invites, "", 200, &list)
		if len(list.Items) != 1 || list.Items[0].Role != "warehouse" || list.Items[0].Email == nil || *list.Items[0].Email != "guest@example.org" {
			t.Fatal("missing invitation")
		}
		return `{"proof":"` + proof + `"}`
	}
	start := func(path, body string) string {
		t.Helper()
		var link gen.Link
		call("POST", path, body, 200, &link)
		return link.Url
	}
	type operation struct {
		jar                http.CookieJar
		method, path, body string
	}
	launch := func(op operation, gate <-chan struct{}, result chan<- int) {
		t.Helper()
		jar := op.jar
		req, err := http.NewRequestWithContext(t.Context(), op.method, base+op.path, strings.NewReader(op.body))
		must(t, err)
		req.Header.Set("Origin", base)
		req.Header.Set("Content-Type", "application/json")
		for _, cookie := range jar.Cookies(origin) {
			if cookie.Name == "__Host-csrf" {
				req.Header.Set("X-CSRF-Token", cookie.Value)
			}
		}
		go func() {
			<-gate
			actor := http.Client{Timeout: 5 * time.Second, Transport: client.Transport, Jar: jar}
			response, err := actor.Do(req)
			if err != nil {
				result <- 0
				return
			}
			_ = response.Body.Close()
			result <- response.StatusCode
		}()
	}
	race := func(x, y operation, refused int) {
		t.Helper()
		result := make(chan int, 2)
		gate := make(chan struct{})
		launch(x, gate, result)
		launch(y, gate, result)
		close(gate)
		a, z := <-result, <-result
		if (a != 204 || z != refused) && (a != refused || z != 204) {
			t.Fatalf("concurrent responses %d %d", a, z)
		}
	}
	exec := func(query string) { t.Helper(); _, err := c.Owner.Exec(t.Context(), query); must(t, err) }
	check := func(query string) {
		t.Helper()
		var ok bool
		must(t, c.Owner.QueryRow(t.Context(), query).Scan(&ok))
		if !ok {
			t.Fatal(query)
		}
	}
	proof := invite()
	var open gen.InvitationPage
	if scenario == "failures" {
		call("GET", invites, "", 200, &open)
		locked, err := c.Owner.Begin(t.Context())
		must(t, err)
		defer func() { _ = locked.Rollback(context.Background()) }()
		_, err = locked.Exec(t.Context(), "SELECT id FROM businesses FOR UPDATE")
		must(t, err)
		call("DELETE", invites+"/"+open.Items[0].Id.String(), "", 409, nil)
		must(t, locked.Rollback(t.Context()))
		call("DELETE", invites+"/"+open.Items[0].Id.String(), "", 204, nil)
		call("POST", "/v1/invitation/start", proof, 403, nil)
		proof = invite()

		client.Jar = guest
		wrong := claims()
		wrong["sub"] = "other"
		wrong["email"] = "other@example.org"
		stub.SetClaims(wrong)
		follow(start("/v1/invitation/start", proof), 401)
		check("SELECT count(*)=1 FROM accounts_go.accounts")
		exec("UPDATE accounts_go.invitations SET created_at=now()-interval '2 days', expires_at=now()-interval '1 day'")
		call("POST", "/v1/invitation/start", proof, 403, nil)
		client.Jar = owner
		proof = invite()
		call("POST", invites, `{"email":"second@example.org","role":"office"}`, 200, nil)
		var page gen.InvitationPage
		call("GET", invites+"?limit=1", "", 200, &page)
		if len(page.Items) != 1 || page.NextCursor == nil {
			t.Fatal("invitation page")
		}
		call("GET", invites+"?limit=65", "", 400, nil)
		exec("REVOKE ALL ON accounts_go.invitations FROM casecount_accounts")
		call("GET", invites, "", 500, nil)
		call("POST", invites, `{"email":"new@example.org","role":"office"}`, 500, nil)
		call("POST", "/v1/invitation/start", proof, 500, nil)
		return
	}
	client.Jar = guest
	values := claims()
	values["email"] = "guest@example.org"
	values["sub"] = "guest"
	values["email_verified"] = false
	stub.SetClaims(values)
	follow(start("/v1/invitation/start", proof), 401)
	values["email_verified"] = true
	stub.SetClaims(values)
	follow(start("/v1/invitation/start", proof), 303)
	var member gen.Me
	call("GET", "/v1/me", "", 200, &member)
	if len(member.Businesses) != 1 || member.Businesses[0].Role != "warehouse" {
		t.Fatal("missing grant")
	}
	var product gen.Product
	call("POST", business+"/products", `{"name":"Cable","tracking":"count"}`, 200, &product)
	stock := business + "/products/" + product.Id.String() + "/stock-changes"
	call("POST", stock, `{"reason":"purchase","delta":3}`, 204, nil)
	var receipt gen.Receipt
	var unitID uuid.UUID
	var movement string
	if scenario == "lifecycle" {
		var fixture gen.Product
		call("POST", business+"/products", `{"name":"Mixer","tracking":"unit"}`, 200, &fixture)
		path := business + "/products/" + fixture.Id.String() + "/units"
		call("POST", path, `{"quantity":1}`, 204, nil)
		var numbered gen.UnitPage
		call("GET", path, "", 200, &numbered)
		if len(numbered.Items) != 1 {
			t.Fatal("expected one numbered unit")
		}
		unitID = numbered.Items[0].Id
		movement = `{"client_id":"` + uuid.NewString() + `","action":"service","units":["` + unitID.String() +
			`"],"expected":[{"id":"` + unitID.String() + `","version":"0:ready:"}]}`
		call("POST", business+"/movements", movement, 200, &receipt)
	}
	target := business + "/members/" + member.Id.String()
	client.Jar = owner
	first := business + "/members/" + me.Id.String()
	const confirm = `{"confirm":true}`
	if scenario == "createDuringDelete" || scenario == "listDuringDelete" {
		call("PATCH", target, `{"role":"owner"}`, 204, nil)
		stub.SetClaims(claims())
		follow(start("/v1/account/deletion/start", ""), 303)
		// Pause deletion after the account lock until the invitation holds the business.
		exec(`ALTER FUNCTION can_delete(uuid) RENAME TO check_delete;
			CREATE FUNCTION can_delete(person uuid) RETURNS boolean LANGUAGE plpgsql AS $$
			BEGIN
				PERFORM pg_advisory_xact_lock(42);
				RETURN public.check_delete(person);
			END $$;
			GRANT EXECUTE ON FUNCTION can_delete(uuid) TO casecount_accounts`)
		lock, err := c.Owner.Begin(t.Context())
		must(t, err)
		defer func() { _ = lock.Rollback(context.Background()) }()
		_, err = lock.Exec(t.Context(), "SELECT pg_advisory_xact_lock(42)")
		must(t, err)
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		defer cancel()
		wait := func(condition string) {
			t.Helper()
			for {
				var ready bool
				must(t, c.Owner.QueryRow(ctx, "SELECT EXISTS(SELECT FROM pg_locks WHERE "+condition+")").Scan(&ready))
				if ready {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		gate := make(chan struct{})
		close(gate)
		deletion, invitation := make(chan int, 1), make(chan int, 1)
		launch(operation{owner, "POST", "/v1/account/deletion/confirm", confirm}, gate, deletion)
		wait("locktype='advisory' AND NOT granted")
		op := operation{owner, "GET", invites, ""}
		if scenario == "createDuringDelete" {
			op = operation{owner, "POST", invites, `{"email":"second@example.org","role":"office"}`}
		}
		launch(op, gate, invitation)
		wait("relation='businesses'::regclass AND mode='RowShareLock' AND granted")
		must(t, lock.Rollback(t.Context()))
		if a, b := <-deletion, <-invitation; a != 409 || b != 200 {
			t.Fatalf("deletion %d, invitation %d", a, b)
		}
		return
	}
	if scenario == "leave" || scenario == "remove" || scenario == "delete" {
		call("PATCH", target, `{"role":"owner"}`, 204, nil)
		switch scenario {
		case "leave":
			race(operation{owner, "POST", business + "/leave", ""}, operation{guest, "POST", business + "/leave", ""}, 409)
		case "remove":
			race(operation{owner, "DELETE", first, ""}, operation{guest, "DELETE", target, ""}, 409)
		case "delete":
			stub.SetClaims(claims())
			follow(start("/v1/account/deletion/start", ""), 303)
			client.Jar = guest
			stub.SetClaims(values)
			follow(start("/v1/account/deletion/start", ""), 303)
			race(operation{owner, "POST", "/v1/account/deletion/confirm", confirm}, operation{guest, "POST", "/v1/account/deletion/confirm", confirm}, 409)
		}
		check("SELECT count(*)=1 FROM business_members m JOIN accounts_go.accounts a ON a.id=m.user_id WHERE m.role='owner' AND a.deleted_at IS NULL")
		return
	}
	if scenario == "lifecycle" {
		var conflict gen.Problem
		call("POST", invites, `{"email":"Guest@example.org","role":"office"}`, 409, &conflict)
		if conflict.Code != "conflict" {
			t.Fatal("expected membership conflict")
		}
	}
	var page gen.MemberPage
	call("GET", business+"/members?limit=1", "", 200, &page)
	if len(page.Items) != 1 || page.NextCursor == nil {
		t.Fatal("member page")
	}
	if scenario == "lifecycle" {
		for _, role := range []string{"office", "read_only"} {
			client.Jar = owner
			call("PATCH", target, `{"role":"`+role+`"}`, 204, nil)
			client.Jar = guest
			restore := `{"client_id":"` + uuid.NewString() + `","action":"restore","units":["` + unitID.String() +
				`"],"expected":[{"id":"` + unitID.String() + `","version":"1:ready:"}]}`
			for _, write := range []struct{ path, body string }{
				{"/movements", movement},
				{"/movements", restore},
				{"/locations", `{"name":"Shelf"}`},
				{"/containers", `{"unit_id":"` + unitID.String() + `","kind":"case"}`},
			} {
				var refusal gen.Problem
				call("POST", business+write.path, write.body, 403, &refusal)
				if refusal.Code != "forbidden" {
					t.Fatalf("%s %s refused as %s", role, write.path, refusal.Code)
				}
			}
			for _, path := range []string{"/positions", "/locations", "/containers", "/units/" + unitID.String() + "/history", "/jobs/" + uuid.NewString() + "/handover"} {
				call("GET", business+path, "", 200, nil)
			}
		}
		client.Jar = owner
	}
	call("PATCH", target, `{"role":"read_only"}`, 204, nil)
	client.Jar = guest
	call("POST", business+"/products", `{"name":"Cable","tracking":"count"}`, 403, nil)
	client.Jar = owner
	call("DELETE", target, "", 204, nil)
	call("POST", "/v1/invitation/start", proof, 403, nil)
	proof = invite()
	call("GET", invites, "", 200, &open)
	if scenario == "removedLinks" || scenario == "leftLinks" {
		_, spare, ok := strings.Cut(start(invites, `{"email":"guest@example.org","role":"office"}`), "#")
		if !ok {
			t.Fatal("missing second link")
		}
		client.Jar = guest
		follow(start("/v1/invitation/start", proof), 303)
		call("POST", "/v1/invitation/accept", confirm, 204, nil)
		if scenario == "leftLinks" {
			call("POST", business+"/leave", "", 204, nil)
		} else {
			client.Jar = owner
			call("DELETE", target, "", 204, nil)
			client.Jar = guest
		}
		follow(start("/v1/invitation/start", `{"proof":"`+spare+`"}`), 303)
		var refusal gen.Problem
		call("POST", "/v1/invitation/accept", confirm, 403, &refusal)
		if refusal.Code != "forbidden" {
			t.Fatal("expected rejected link")
		}
		call("GET", business+"/products", "", 404, nil)
		client.Jar = owner
		_, fresh, ok := strings.Cut(start(invites, `{"email":"guest@example.org","role":"warehouse"}`), "#")
		if !ok {
			t.Fatal("missing fresh link")
		}
		client.Jar = guest
		follow(start("/v1/invitation/start", `{"proof":"`+fresh+`"}`), 303)
		call("POST", "/v1/invitation/accept", confirm, 204, nil)
		call("GET", business+"/products", "", 200, nil)
		return
	}
	if scenario == "mismatch" {
		stub.SetClaims(claims())
		client.Jar, e = cookiejar.New(nil)
		must(t, e)
		follow(start("/v1/invitation/start", proof), 303)
		call("POST", "/v1/invitation/accept", confirm, 403, nil)
		check("SELECT count(*)=1 AND bool_and(role='owner') FROM business_members")
		check("SELECT count(*)=1 FROM accounts_go.invitation_acceptances")
		check("SELECT uses=0 FROM accounts_go.invitations ORDER BY created_at DESC LIMIT 1")
		stub.SetClaims(values)
	}
	client.Jar = guest
	follow(call("GET", "/v1/auth/sign-in", "", 302, nil), 303)
	call("GET", business+"/products", "", 404, nil)
	if follow(start("/v1/invitation/start", proof), 303) != "/en-US/join?confirm=1" {
		t.Fatal("expected continuation")
	}
	if scenario == "revoke" {
		race(operation{owner, "DELETE", invites + "/" + open.Items[0].Id.String(), ""}, operation{guest, "POST", "/v1/invitation/accept", confirm}, 403)
		check(`SELECT (uses=1 AND revoked_at IS NULL AND (SELECT count(*) FROM business_members)=2)
            OR (uses=0 AND revoked_at IS NOT NULL AND (SELECT count(*) FROM business_members)=1)
            FROM accounts_go.invitations ORDER BY created_at DESC LIMIT 1`)
		return
	}
	if scenario == "rollback" {
		exec("REVOKE EXECUTE ON FUNCTION grant_invitation(uuid,uuid,uuid,text,uuid) FROM casecount_accounts")
		call("POST", "/v1/invitation/accept", confirm, 500, nil)
		check("SELECT count(*)=1 FROM accounts_go.invitation_acceptances")
		check("SELECT uses=0 FROM accounts_go.invitations ORDER BY created_at DESC LIMIT 1")
		exec("GRANT EXECUTE ON FUNCTION grant_invitation(uuid,uuid,uuid,text,uuid) TO casecount_accounts")
		exec(`UPDATE accounts_go.invitations SET payload='{}' WHERE uses=0 AND revoked_at IS NULL`)
		call("POST", "/v1/invitation/accept", confirm, 500, nil)
		check("SELECT count(*)=1 FROM accounts_go.invitation_acceptances")
		check("SELECT count(*)=1 FROM business_members")
		check("SELECT uses=0 FROM accounts_go.invitations ORDER BY created_at DESC LIMIT 1")
		return
	}
	call("POST", "/v1/invitation/accept", confirm, 204, nil)
	call("GET", business+"/products", "", 200, nil)
	if scenario == "mismatch" {
		return
	}
	client.Jar = owner
	call("PATCH", target, `{"role":"owner"}`, 204, nil)

	demote := `{"role":"office"}`
	race(operation{owner, "PATCH", first, demote}, operation{guest, "PATCH", target, demote}, 409)
	call("GET", "/v1/me", "", 200, &me)
	if me.Businesses[0].Role == "owner" {
		call("PATCH", target, `{"role":"owner"}`, 204, nil)
	} else {
		client.Jar = guest
		call("PATCH", first, `{"role":"owner"}`, 204, nil)
	}
	client.Jar = owner
	call("DELETE", target, "", 204, nil)
	client.Jar = guest
	// The continuation is idempotent, including after removal.
	call("POST", "/v1/invitation/accept", confirm, 204, nil)
	call("GET", business+"/products", "", 404, nil)
	second, err := cookiejar.New(nil)
	must(t, err)
	client.Jar = second
	follow(call("GET", "/v1/auth/sign-in", "", 302, nil), 303)
	call("GET", "/v1/me", "", 200, nil)
	client.Jar = guest
	values["auth_time"] = 0
	stub.SetClaims(values)
	follow(start("/v1/account/deletion/start", ""), 401)
	delete(values, "auth_time")
	stub.SetClaims(values)
	follow(start("/v1/account/deletion/start", ""), 303)
	call("POST", "/v1/account/deletion/confirm", `{"confirm":true}`, 204, nil)
	call("GET", "/v1/me", "", 401, nil)
	client.Jar = second
	call("GET", "/v1/me", "", 401, nil)
	client.Jar = owner
	stub.SetClaims(claims())
	follow(start("/v1/account/deletion/start", ""), 303)
	call("POST", "/v1/account/deletion/confirm", confirm, 409, nil)
	call("POST", business+"/leave", "", 409, nil)
	must(t, service.Cleanup(t.Context()))
	must(t, service.Cleanup(t.Context()))
	var count int
	must(t, c.Owner.QueryRow(t.Context(), "SELECT count(*) FROM users").Scan(&count))
	var anonymous bool
	must(t, c.Owner.QueryRow(t.Context(), "SELECT sum(delta)=3 AND bool_and(created_by IS NULL) FROM stock_changes").Scan(&anonymous))
	if !anonymous {
		t.Fatal("stock attribution retained")
	}
	if count != 1 {
		t.Fatal("profile retained")
	}
	if scenario == "lifecycle" {
		for pass := range 2 {
			if pass == 1 {
				c.RollbackTo(t, 20261229163000)
				must(t, db.Migrate(t.Context(), c.Owner, "Demo", "crew@example.org", false))
			}
			check("SELECT count(*)=1 AND bool_and(created_by IS NULL) FROM movements")
			var replay gen.Receipt
			call("POST", business+"/movements", movement, 200, &replay)
			var history gen.EventPage
			call("GET", business+"/units/"+unitID.String()+"/history", "", 200, &history)
			if replay != receipt || len(history.Items) != 1 || history.Items[0].Id != receipt.Id ||
				history.Items[0].Destination != "service" || history.Items[0].Revision != 1 {
				t.Fatalf("movement history changed after deletion or rollback: %+v", history.Items)
			}
		}
	}
}
