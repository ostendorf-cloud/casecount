// SPDX-License-Identifier: Elastic-2.0
//go:build browser

package httpserver_test

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestBrowser(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	must(t, e)
	addr := ln.Addr().String()
	target, e := url.Parse("http://" + addr)
	must(t, e)
	base, _, _, _ := fixture(t, httputil.NewSingleHostReverseProxy(target))
	must(t, ln.Close())
	server := exec.CommandContext(t.Context(), "static-server", "serve", "--manifest", "../../build/app/static-server.yaml", "--listen", addr, "--var", "api_url="+base, "--var", "imprint_url=https://example.org/imprint", "--var", "privacy_url=https://example.org/privacy", "../../apps/app/.output/public")
	server.Stderr = os.Stderr
	must(t, server.Start())
	t.Cleanup(func() { _ = server.Process.Kill(); _ = server.Wait() })
	deadline := time.Now().Add(10 * time.Second)
	for {
		res, e := http.Get(base + "/config.json")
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
	cmd := exec.CommandContext(t.Context(), "pnpm", "exec", "playwright", "test", "e2e", "--reporter=line", "--timeout=25000")
	cmd.Dir = "../../apps/app"
	cmd.Env = append(os.Environ(), "CASECOUNT_TEST_URL="+base)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	must(t, cmd.Run())
}
