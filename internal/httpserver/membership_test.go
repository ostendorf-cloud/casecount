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

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/auth"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/db/dbtest"
	"github.com/ostendorf-cloud/casecount/internal/httpserver"
	"github.com/ostendorf-cloud/casecount/internal/oidcstub"
)

func tlsFixture(t *testing.T, site http.Handler) (*httptest.Server, *oidcstub.Stub, dbtest.Cluster, *auth.Service) {
	t.Helper()
	c := dbtest.New(t)
	srv := httptest.NewUnstartedServer(nil)
	base := "https://" + srv.Listener.Addr().String()
	cfg := config.Config{Provider: "Crew ID", Public: base, Hosts: []string{srv.Listener.Addr().String()}, Client: "demo", ClientSecret: config.Secret(rand.Text())}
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
		if len(list.Items) != 1 || list.Items[0].Role != "warehouse" {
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
	proof := invite()
	var open gen.InvitationPage
	call("GET", invites, "", 200, &open)
	call("DELETE", invites+"/"+open.Items[0].Id.String(), "", 204, nil)
	call("POST", "/v1/invitation/start", proof, 403, nil)
	proof = invite()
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
	target := business + "/members/" + member.Id.String()
	client.Jar = owner
	call("PATCH", target, `{"role":"read_only"}`, 204, nil)
	client.Jar = guest
	call("POST", business+"/products", `{"name":"Cable","tracking":"count"}`, 403, nil)
	client.Jar = owner
	call("DELETE", target, "", 204, nil)
	call("POST", "/v1/invitation/start", proof, 403, nil)
	proof = invite()
	client.Jar = guest
	follow(call("GET", "/v1/auth/sign-in", "", 302, nil), 303)
	call("GET", business+"/products", "", 404, nil)
	if follow(start("/v1/invitation/start", proof), 303) != "/en-US/join?confirm=1" {
		t.Fatal("expected continuation")
	}
	call("POST", "/v1/invitation/accept", `{"confirm":true}`, 204, nil)
	call("GET", business+"/products", "", 200, nil)
	client.Jar = owner
	call("PATCH", target, `{"role":"owner"}`, 204, nil)
	first := business + "/members/" + me.Id.String()
	result := make(chan int, 2)
	for endpoint, jar := range map[string]http.CookieJar{first: owner, target: guest} {
		req, err := http.NewRequestWithContext(t.Context(), "PATCH", base+endpoint, strings.NewReader(`{"role":"office"}`))
		must(t, err)
		req.Header.Set("Origin", base)
		req.Header.Set("Content-Type", "application/json")
		for _, cookie := range jar.Cookies(origin) {
			if cookie.Name == "__Host-csrf" {
				req.Header.Set("X-CSRF-Token", cookie.Value)
			}
		}
		go func() {
			actor := http.Client{Transport: client.Transport, Jar: jar}
			response, err := actor.Do(req)
			if err != nil {
				result <- 0
				return
			}
			_ = response.Body.Close()
			result <- response.StatusCode
		}()
	}
	a, z := <-result, <-result
	if (a != 204 || z != 409) && (a != 409 || z != 204) {
		t.Fatalf("concurrent demotions %d %d", a, z)
	}
	call("GET", "/v1/me", "", 200, &me)
	if me.Businesses[0].Role == "owner" {
		call("PATCH", target, `{"role":"owner"}`, 204, nil)
	} else {
		client.Jar = guest
		call("PATCH", first, `{"role":"owner"}`, 204, nil)
	}
	client.Jar = guest
	values["auth_time"] = 0
	stub.SetClaims(values)
	follow(start("/v1/account/deletion/start", ""), 401)
	delete(values, "auth_time")
	stub.SetClaims(values)
	follow(start("/v1/account/deletion/start", ""), 303)
	call("POST", "/v1/account/deletion/confirm", `{"confirm":true}`, 204, nil)
	call("GET", "/v1/me", "", 401, nil)
	client.Jar = owner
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
}
