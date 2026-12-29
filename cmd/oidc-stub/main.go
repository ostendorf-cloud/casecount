// SPDX-License-Identifier: Elastic-2.0
package main

import (
	"fmt"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/oidcstub"
	"net/http"
	"os"
	"time"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Println(version)
		return
	}
	secret, e := config.ReadSecret("OIDC_CLIENT_SECRET")
	if e != nil {
		panic(e)
	}
	s, e := oidcstub.New(oidcstub.Options{Issuer: config.Value("OIDC_ISSUER", "http://127.0.0.1:8081"), ClientID: config.Value("OIDC_CLIENT_ID", "casecount"), ClientSecret: string(secret), RedirectURLs: []string{config.Value("PUBLIC_URL", "http://127.0.0.1:3000") + "/v1/auth/callback"}, Claims: map[string]any{"email": "crew@example.org", "name": "Demo", "sub": "demo", "email_verified": true}})
	if e != nil {
		panic(e)
	}
	srv := http.Server{Addr: config.Value("STUB_ADDR", "127.0.0.1:8081"), Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	if srv.ListenAndServe() != nil {
		os.Exit(1)
	}
}
