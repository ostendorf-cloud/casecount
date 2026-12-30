// SPDX-License-Identifier: Elastic-2.0
// Package auth verifies OIDC identities before granting accounts-go sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostendorf-cloud/accounts-go"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/db"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"golang.org/x/oauth2"
	"net/http"

	"strings"
	"time"
)

type clock struct{}

func (clock) Now() time.Time { return time.Now() }

type Service struct {
	cfg      config.Config
	app      *pgxpool.Pool
	store    accounts.Store
	service  *accounts.Service
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	prefix   string
}

func New(ctx context.Context, c config.Config, app, account *pgxpool.Pool) (*Service, error) {
	store, e := db.Accounts().NewPostgres(account)
	if e != nil {
		return nil, e
	}
	s := &Service{cfg: c, app: app, store: store, prefix: "__Host-"}
	if strings.HasPrefix(c.Public, "http://") {
		s.prefix = ""
	}
	s.service, e = accounts.New(accounts.Config{Store: store, Clock: clock{}, Lifetime: 12 * time.Hour, AllowLoopbackHTTP: c.Local,
		Admit: func(ctx context.Context, _ accounts.Account) bool {
			verified, provider := accounts.ProviderEmailVerified(ctx)
			return !provider || verified
		}, Allow: func(context.Context, string) bool { return true }})
	if e != nil {
		return nil, e
	}
	e = s.configure(ctx, account)
	if e != nil {
		return nil, e
	}
	p, e := oidc.NewProvider(ctx, c.Issuer)
	if e != nil {
		return nil, e
	}
	s.verifier = p.Verifier(&oidc.Config{ClientID: c.Client})
	s.oauth = oauth2.Config{ClientID: c.Client, ClientSecret: string(c.ClientSecret), Endpoint: p.Endpoint(), RedirectURL: c.Public + "/v1/auth/callback", Scopes: []string{"openid", "email", "profile"}}
	return s, nil
}

func (s *Service) cookie(w http.ResponseWriter, key, v string, age int) {
	http.SetCookie(w, &http.Cookie{Name: s.prefix + key, Value: v, MaxAge: age, Secure: s.prefix != "", HttpOnly: true, Path: "/", SameSite: http.SameSiteLaxMode})
}
func (s *Service) value(r *http.Request, k string) string {
	c, e := r.Cookie(s.prefix + k)
	if e != nil {
		return ""
	}
	return c.Value
}
func (s *Service) Start(w http.ResponseWriter, r *http.Request) {
	state, nonce, verifier := rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	s.cookie(w, "attempt", strings.Join([]string{state, nonce, verifier}, "."), 300)
	http.Redirect(w, r, s.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), http.StatusFound)
}
func (s *Service) Finish(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	args := r.URL.Query()
	parts := strings.Split(s.value(r, "attempt"), ".")
	s.cookie(w, "attempt", "", -1)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || args.Get("code") == "" || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(args.Get("state"))) != 1 {
		return accounts.ErrUnauthorized
	}
	// The authorization code is single use.
	tok, e := s.oauth.Exchange(ctx, args.Get("code"), oauth2.VerifierOption(parts[2]))
	if e != nil {
		return e
	}
	raw, _ := tok.Extra("id_token").(string)
	id, e := s.verifier.Verify(ctx, raw)
	if e != nil {
		return e
	}
	var claims struct {
		Email, Name string
		Verified    bool   `json:"email_verified"`
		Party       string `json:"azp"`
	}
	if id.Nonce != parts[1] || id.Claims(&claims) != nil || !claims.Verified || (claims.Party != "" || len(id.Audience) > 1) && claims.Party != s.cfg.Client {
		return accounts.ErrUnauthorized
	}
	pending, e := q.New(s.app).Pending(ctx, claims.Email)
	if e != nil {
		return e
	}
	grant, e := s.service.SignInVerifiedIdentity(ctx, accounts.VerifiedIdentity{Identity: accounts.Identity{Issuer: id.Issuer, Subject: id.Subject}, Email: claims.Email, AllowSignup: pending})
	if e != nil {
		return e
	}
	if !strings.EqualFold(grant.Account.Email, claims.Email) {
		return errors.New("identity address changed")
	}
	if e = q.New(s.app).SignIn(ctx, q.SignInParams{Person: grant.Account.ID, Address: claims.Email, DisplayName: claims.Name}); e != nil {
		return e
	}
	return s.service.SetSessionCookies(w, s.cfg.Public, s.prefix+"session", s.prefix+"csrf", grant)
}
func (s *Service) Current(r *http.Request) (accounts.Account, error) {
	return s.service.Current(r.Context(), s.value(r, "session"))
}
func (s *Service) WriteAllowed(r *http.Request) bool {
	if r.Header.Get("Origin") != s.cfg.Public {
		return false
	}
	_, expected, e := s.store.Active(r.Context(), sha256.Sum256([]byte(s.value(r, "session"))), time.Now())
	got := sha256.Sum256([]byte(r.Header.Get("X-CSRF-Token")))
	return e == nil && subtle.ConstantTimeCompare(expected[:], got[:]) == 1
}
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) error {
	if e := s.service.Logout(r.Context(), s.value(r, "session"), r.Header.Get("X-CSRF-Token")); e != nil {
		return e
	}
	s.cookie(w, "session", "", -1)
	s.cookie(w, "csrf", "", -1)
	return nil
}
