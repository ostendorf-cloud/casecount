// SPDX-License-Identifier: Elastic-2.0
//go:build browser

package httpserver_test

import (
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/db/dbtest"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestBrowser(t *testing.T) {
	// Separate fixtures keep the OIDC round trips within the per-client rate limit.
	t.Run("warehouse", func(t *testing.T) { browser(t, "--grep-invert", "@deletion|@movement|@quote|@preferences") })
	t.Run("movements", func(t *testing.T) { browser(t, "--grep", "@movement") })

	t.Run("preferences", func(t *testing.T) { browser(t, "--grep", "@preferences") })
	t.Run("quote", func(t *testing.T) { browser(t, "--grep", "@quote") })
	for _, locale := range []string{"en-US", "de-DE"} {
		t.Run("deletion/"+locale, func(t *testing.T) { browser(t, "--grep", "@deletion-"+locale) })
	}
}

func TestLayout(t *testing.T) {
	runBrowser(t, "layout", "--timeout=240000")
}

func browser(t *testing.T, filter, tag string) {
	t.Helper()
	runBrowser(t, "warehouse", "--timeout=25000", filter, tag)
}

func runBrowser(t *testing.T, spec string, args ...string) {
	t.Helper()
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	must(t, e)
	addr := ln.Addr().String()
	target, e := url.Parse("http://" + addr)
	must(t, e)
	srv, _, _, _ := tlsFixture(t, httputil.NewSingleHostReverseProxy(target), func(cfg *config.Config, cluster dbtest.Cluster) {
		if spec == "layout" || slices.Contains(args, "@quote") {
			quoteFixture(t, cfg, cluster)
		}
	})
	base := srv.URL
	home := t.TempDir()
	nss := filepath.Join(home, ".pki", "nssdb")
	must(t, os.MkdirAll(nss, 0700))
	cert := filepath.Join(home, "fixture.der")
	ca := filepath.Join(home, "fixture.pem")
	must(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0600))
	must(t, os.WriteFile(cert, srv.Certificate().Raw, 0600))
	must(t, exec.CommandContext(t.Context(), "certutil", "-N", "-d", "sql:"+nss, "--empty-password").Run())
	must(t, exec.CommandContext(t.Context(), "certutil", "-A", "-d", "sql:"+nss, "-n", "Casecount fixture", "-t", "C,,", "-i", cert).Run())
	must(t, ln.Close())
	server := exec.CommandContext(t.Context(), "static-server", "serve", "--manifest", "../../build/app/static-server.yaml", "--listen", addr, "--var", "api_url="+base, "--var", "imprint_url=https://example.org/imprint", "--var", "privacy_url=https://example.org/privacy", "../../apps/app/.output/public")
	server.Stderr = os.Stderr
	must(t, server.Start())
	t.Cleanup(func() { _ = server.Process.Kill(); _ = server.Wait() })
	deadline := time.Now().Add(10 * time.Second)
	for {
		res, e := srv.Client().Get(base + "/config.json")
		if e == nil {
			_ = res.Body.Close()
			if res.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("static server unavailable")
		}
		time.Sleep(50 * time.Millisecond)
	}
	cmd := exec.CommandContext(t.Context(), "pnpm", append([]string{"exec", "playwright", "test", "e2e/" + spec + ".spec.ts", "--reporter=line"}, args...)...)
	cmd.Dir = "../../apps/app"
	cmd.Env = append(os.Environ(), "CASECOUNT_SPEC="+spec, "CASECOUNT_TEST_URL="+base, "CASECOUNT_TEST_HOME="+home, "NODE_EXTRA_CA_CERTS="+ca)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	must(t, cmd.Run())
}

func quoteFixture(t *testing.T, cfg *config.Config, c dbtest.Cluster) {
	t.Helper()
	var b uuid.UUID
	must(t, c.Owner.QueryRow(t.Context(), "SELECT id FROM businesses LIMIT 1").Scan(&b))
	customer := uuid.Must(uuid.NewV7())
	contact := map[string]any{"id": customer, "name": "Demo", "archived": false}
	var mu sync.Mutex
	attempts := map[string]string{}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/businesses/" + b.String() + "/customers":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{contact}, "next_cursor": ""})
		case "/v1/businesses/" + b.String() + "/customers/" + customer.String():
			_ = json.NewEncoder(w).Encode(contact)
		case "/v1/businesses/" + b.String() + "/quotes":
			data, _ := io.ReadAll(r.Body)
			key := r.Header.Get("Idempotency-Key")
			mu.Lock()
			defer mu.Unlock()
			if attempts[key] == "" {
				attempts[key] = string(data)
				panic(http.ErrAbortHandler)
			}
			if attempts[key] != string(data) {
				t.Error("draft changed on retry")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"quote_id": key})
		default:
			t.Error("unexpected Solobill request")
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(remote.Close)
	cfg.Solobill = map[uuid.UUID]config.Connection{b: {Business: b, Server: remote.URL, Credential: config.Secret(rand.Text())}}
}
