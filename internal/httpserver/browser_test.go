// SPDX-License-Identifier: Elastic-2.0
//go:build browser

package httpserver_test

import (
	"encoding/pem"
	"net"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestBrowser(t *testing.T) {
	// Separate fixtures keep the OIDC round trips within the per-client rate limit.
	t.Run("warehouse", func(t *testing.T) { browser(t, "--grep-invert", "@deletion|@movement") })
	t.Run("movements", func(t *testing.T) { browser(t, "--grep", "@movement") })
	for _, locale := range []string{"en-US", "de-DE"} {
		t.Run("deletion/"+locale, func(t *testing.T) { browser(t, "--grep", "@deletion-"+locale) })
	}
}

func browser(t *testing.T, filter, tag string) {
	t.Helper()
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	must(t, e)
	addr := ln.Addr().String()
	target, e := url.Parse("http://" + addr)
	must(t, e)
	srv, _, _, _ := tlsFixture(t, httputil.NewSingleHostReverseProxy(target))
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
	cmd := exec.CommandContext(t.Context(), "pnpm", "exec", "playwright", "test", "e2e", filter, tag, "--reporter=line", "--timeout=25000")
	cmd.Dir = "../../apps/app"
	cmd.Env = append(os.Environ(), "CASECOUNT_TEST_URL="+base, "CASECOUNT_TEST_HOME="+home, "NODE_EXTRA_CA_CERTS="+ca)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	must(t, cmd.Run())
}
