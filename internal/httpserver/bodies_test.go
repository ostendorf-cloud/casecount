// SPDX-License-Identifier: Elastic-2.0
package httpserver_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/auth"
	"github.com/ostendorf-cloud/casecount/internal/httpserver"
)

type bodyFunc func([]byte) (int, error)

func (f bodyFunc) Read(p []byte) (int, error) { return f(p) }

func TestRequestBodies(t *testing.T) {
	base, _, cfg, cluster, _ := fixture(t, http.NotFoundHandler())
	jar, err := cookiejar.New(nil)
	must(t, err)
	transport := &http.Transport{ExpectContinueTimeout: time.Minute}
	t.Cleanup(transport.CloseIdleConnections)
	client := http.Client{Jar: jar, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	csrf := ""
	build := func(ctx context.Context, method, path string, body io.Reader) *http.Request {
		t.Helper()
		if strings.HasPrefix(path, "/") {
			path = base + path
		}
		req, err := http.NewRequestWithContext(ctx, method, path, body)
		must(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", base)
		req.Header.Set("X-CSRF-Token", csrf)
		return req
	}
	check := func(t *testing.T, res *http.Response, status int, code string) {
		t.Helper()
		var problem gen.Problem
		if res.StatusCode != status {
			t.Errorf("status %d want %d", res.StatusCode, status)
		}
		if code != "" && (json.NewDecoder(res.Body).Decode(&problem) != nil || string(problem.Code) != code) {
			t.Errorf("problem %q want %q", problem.Code, code)
		}
	}
	call := func(t *testing.T, method, path, body string, status int, code string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		res, err := client.Do(build(ctx, method, path, strings.NewReader(body)))
		must(t, err)
		defer func() { _ = res.Body.Close() }()
		check(t, res, status, code)
		return res.Header.Get("Location")
	}
	call(t, "GET", call(t, "GET", call(t, "GET", "/v1/auth/sign-in", "", 302, ""), "", 302, ""), "", 303, "")
	site, err := url.Parse(base)
	must(t, err)
	for _, cookie := range jar.Cookies(site) {
		if cookie.Name == "csrf" {
			csrf = cookie.Value
		}
	}
	res, err := client.Do(build(t.Context(), "GET", "/v1/me", nil))
	must(t, err)
	var me gen.Me
	must(t, json.NewDecoder(res.Body).Decode(&me))
	must(t, res.Body.Close())
	root := "/v1/businesses/" + me.Businesses[0].Id.String()
	var second uuid.UUID
	must(t, cluster.Owner.QueryRow(t.Context(), "INSERT INTO businesses(name) VALUES('Other') RETURNING id").Scan(&second))
	_, err = cluster.Owner.Exec(t.Context(), "INSERT INTO business_members(business_id,user_id,role) VALUES($1,$2,'owner')", second, me.Id)
	must(t, err)
	other := "/v1/businesses/" + second.String()

	for _, path := range []string{"/products", "/availability"} {
		t.Run("stalled"+path, func(t *testing.T) {
			n := int(cluster.App.Config().MaxConns)
			waiting := make(chan struct{}, n)
			body, finish := io.Pipe()
			ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{Got100Continue: func() { waiting <- struct{}{} }})
			var group sync.WaitGroup
			defer group.Wait()
			defer func() { _ = finish.Close() }()
			for range n {
				req := build(ctx, "POST", root+path, io.NopCloser(body))
				req.Header.Set("Expect", "100-continue")
				group.Go(func() {
					res, err := client.Do(req)
					if err != nil {
						t.Error(err)
						return
					}
					defer func() { _ = res.Body.Close() }()
					check(t, res, 400, "invalid_request")
				})
			}
			deadline := time.After(3 * time.Second)
			for i := range n {
				select {
				case <-waiting:
				case <-deadline:
					t.Fatalf("%d of %d requests wait for their body", i, n)
				}
			}
			if got := cluster.App.Stat().AcquiredConns(); got != 0 {
				t.Fatalf("stalled bodies retained %d connections", got)
			}
			call(t, "GET", "/readyz", "", 200, "")
			call(t, "POST", other+"/products", `{"name":"Cable","tracking":"count"}`, 200, "")
			call(t, "GET", other+"/products", "", 200, "")
		})
	}
	t.Run("expired", func(t *testing.T) {
		service, err := auth.New(t.Context(), cfg, cluster.App, cluster.Accounts)
		must(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		req := build(ctx, "POST", root+"/products", bodyFunc(func([]byte) (int, error) {
			cancel()
			return 0, io.ErrUnexpectedEOF
		}))
		for _, cookie := range jar.Cookies(site) {
			req.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		httpserver.New(cfg, cluster.App, cluster.Accounts, service).ServeHTTP(recorder, req)
		check(t, recorder.Result(), 400, "invalid_request")
	})
	t.Run("refused", func(t *testing.T) {
		_, err := cluster.Owner.Exec(t.Context(), "UPDATE business_members SET role='read_only' WHERE business_id=$1 AND user_id=$2", second, me.Id)
		must(t, err)
		for name, body := range map[string]string{"malformed": "{", "oversized": strings.Repeat(" ", 32<<10+1)} {
			t.Run(name, func(t *testing.T) {
				call(t, "POST", other+"/products", body, 403, "forbidden")
				call(t, "POST", "/v1/businesses/"+uuid.NewString()+"/products", body, 404, "not_found")
				call(t, "POST", root+"/products", body, 400, "invalid_request")
			})
		}
	})
}
