// SPDX-License-Identifier: Elastic-2.0
package main

import (
	"fmt"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/oidcstub"
	"net/http"
	"os"
	"strings"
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
	origin := config.Value("PUBLIC_URL", "http://127.0.0.1:3000")
	issuer := config.Value("OIDC_ISSUER", "http://127.0.0.1:8081")
	s, e := oidcstub.New(oidcstub.Options{Issuer: issuer, ClientID: config.Value("OIDC_CLIENT_ID", "casecount"), ClientSecret: string(secret), RedirectURLs: []string{origin + "/v1/auth/callback", origin + "/v1/oidc/crew/callback"}, Claims: map[string]any{"email": "crew@example.org", "name": "Demo", "sub": "demo", "email_verified": true}})
	if e != nil {
		panic(e)
	}
	srv := http.Server{Addr: config.Value("STUB_ADDR", "127.0.0.1:8081"), Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	if strings.HasPrefix(issuer, "https://") {
		e = srv.ListenAndServeTLS("/tls/local.pem", "/tls/local.key")
	} else {
		e = srv.ListenAndServe()
	}
	if e != nil {
		os.Exit(1)
	}
}
