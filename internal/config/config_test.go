// SPDX-License-Identifier: Elastic-2.0
package config_test

import (
	"crypto/rand"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"testing"
)

func TestLoopback(t *testing.T) {
	for _, key := range []string{"DATABASE_URL", "ACCOUNTS_DATABASE_URL", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET"} {
		t.Setenv("CASECOUNT_"+key, rand.Text())
		t.Setenv("CASECOUNT_"+key+"_FILE", "")
	}
	t.Setenv("CASECOUNT_ALLOWED_EMAILS", "team@example.org")
	t.Setenv("CASECOUNT_OIDC_ISSUER", "http://127.0.0.1:8081")
	for _, origin := range []string{"https://example.org", "http://example.org", "http://127.0.0.1:3000"} {
		t.Setenv("CASECOUNT_PUBLIC_URL", origin)
		_, e := config.Load(false)
		if (e == nil) != (origin == "http://127.0.0.1:3000") {
			t.Fatalf("unexpected result for %s", origin)
		}
	}
	for _, tc := range []struct{ name, want string }{{"", "Keycloak"}, {"Crew ID", "Crew ID"}} {
		t.Run(tc.want, func(t *testing.T) {
			t.Setenv("CASECOUNT_PUBLIC_URL", "http://127.0.0.1:3000")
			t.Setenv("CASECOUNT_OIDC_NAME", tc.name)
			cfg, err := config.Load(false)
			if err != nil || cfg.Provider != tc.want {
				t.Fatalf("provider = %q, want %q, error = %v", cfg.Provider, tc.want, err)
			}
		})
	}
}
