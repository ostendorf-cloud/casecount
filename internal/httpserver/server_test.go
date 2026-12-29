// SPDX-License-Identifier: Elastic-2.0
package httpserver_test

import (
	"crypto/rand"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/auth"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/db/dbtest"
	"github.com/ostendorf-cloud/casecount/internal/httpserver"
	"github.com/ostendorf-cloud/casecount/internal/oidcstub"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func fixture(t *testing.T, site http.Handler) (string, *oidcstub.Stub, config.Config, dbtest.Cluster) {
	t.Helper()
	c := dbtest.New(t)
	srv := httptest.NewUnstartedServer(nil)
	origin := "http://" + srv.Listener.Addr().String()
	cfg := config.Config{Provider: "Crew ID", Public: origin, Hosts: []string{srv.Listener.Addr().String()}, Local: true, Allowed: []string{"crew@example.org"}, Client: "demo", ClientSecret: config.Secret(rand.Text())}
	stub, e := oidcstub.New(oidcstub.Options{ClientID: cfg.Client, ClientSecret: string(cfg.ClientSecret), RedirectURLs: []string{origin + "/v1/auth/callback"}, Claims: claims()})
	must(t, e)
	provider := httptest.NewServer(stub.Handler())
	t.Cleanup(provider.Close)
	stub.SetIssuer(provider.URL)
	cfg.Issuer = provider.URL
	service, e := auth.New(t.Context(), cfg, c.App, c.Accounts)
	must(t, e)
	mux := http.NewServeMux()
	mux.Handle("/v1/", httpserver.New(cfg, c.App, c.Accounts, service))
	mux.Handle("/", site)
	srv.Config.Handler = mux
	srv.Start()
	t.Cleanup(srv.Close)
	return origin, stub, cfg, c
}
func claims() map[string]any {
	return map[string]any{"email": "crew@example.org", "sub": "demo", "name": "Crew", "email_verified": true}
}
func TestRouter(t *testing.T) {
	base, stub, cfg, cluster := fixture(t, http.NotFoundHandler())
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
		return res.Header.Get("Location")
	}
	random := uuid.NewString()
	products := "/v1/businesses/" + random + "/products"
	detail := products + "/" + random
	writes := map[string]string{products: "POST", detail: "PATCH", detail + "/archive": "POST", detail + "/restore": "POST", detail + "/units": "POST", detail + "/stock-changes": "POST", "/v1/businesses/" + random + "/units/" + random: "PATCH", "/v1/auth/sign-out": "POST"}
	for path, m := range writes {
		request(m, path, "", 401, "unauthorized", nil)
	}
	for _, path := range []string{"/v1/me", products, detail, detail + "/units", detail + "/stock-changes"} {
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
	origin = base
	request("GET", "/v1/unknown", "", 404, "not_found", nil)
	request("POST", "/v1/me", "", 405, "method_not_allowed", nil)
	var me gen.Me
	request("GET", "/v1/me", "", 200, "", &me)
	products = "/v1/businesses/" + me.Businesses[0].Id.String() + "/products"
	var foreign uuid.UUID
	must(t, cluster.Owner.QueryRow(t.Context(), "INSERT INTO businesses(name) VALUES('Other') RETURNING id").Scan(&foreign))
	request("GET", "/v1/businesses/"+foreign.String()+"/products", "", 404, "not_found", nil)
	var foreignProduct, foreignUnit uuid.UUID
	must(t, cluster.Owner.QueryRow(t.Context(), "INSERT INTO products(business_id,name,manufacturer,category,description,tracking) VALUES($1,'Reserved','','','','unit') RETURNING id", foreign).Scan(&foreignProduct))
	must(t, cluster.Owner.QueryRow(t.Context(), "INSERT INTO units(business_id,product_id,number) VALUES($1,$2,1) RETURNING id", foreign, foreignProduct).Scan(&foreignUnit))
	request("GET", products+"/"+foreignProduct.String(), "", 404, "not_found", nil)
	request("POST", products+"/"+foreignProduct.String()+"/units", `{"quantity":1}`, 404, "not_found", nil)
	request("PATCH", "/v1/businesses/"+me.Businesses[0].Id.String()+"/units/"+foreignUnit.String(), `{"state":"ready"}`, 404, "not_found", nil)
	request("GET", products+"?cursor=bad", "", 400, "invalid_cursor", nil)
	request("POST", products, `{"name":"Mixer","tracking":"unit","extra":1}`, 400, "invalid_request", nil)
	request("POST", products, `{"name":"`+strings.Repeat("x", 121)+`","tracking":"unit"}`, 400, "invalid_request", nil)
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
	cfg.Allowed[0] = "removed@example.org"
	request("GET", "/v1/me", "", 401, "unauthorized", nil)
	cfg.Allowed[0] = "crew@example.org"
	request("POST", "/v1/auth/sign-out", "", 204, "", nil)
	request("GET", "/v1/me", "", 401, "unauthorized", nil)
}
