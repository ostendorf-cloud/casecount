// SPDX-License-Identifier: Elastic-2.0
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostendorf-cloud/accounts-go"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
)

type invitation struct {
	Business uuid.UUID `json:"business"`
	Role     gen.Role  `json:"role"`
	Binding  uuid.UUID `json:"binding"`
}

type scopeKey struct{}
type scope struct {
	actor    uuid.UUID
	business string
}
type appliedKey struct{}
type grantResult struct {
	applied  bool
	mismatch bool
}
type revokeKey struct{}

func authorize(ctx context.Context, a accounts.Account, op string, v *accounts.ManagedInvitation) bool {
	locked, ok := ctx.Value(scopeKey{}).(scope)
	if !ok || a.ID != locked.actor || v == nil || v.Scope == nil || *v.Scope != locked.business {
		return false
	}
	if v.Id == uuid.Nil && op != "create" {
		return op == "list" || op == "revoke"
	}
	if op == "revoke" {
		check, ok := ctx.Value(revokeKey{}).(func() bool)
		if !ok || !check() || v.Uses > 0 {
			return false
		}
	}
	var payload invitation
	return (op == "list" || op == "revoke" || op == "create") && json.Unmarshal(v.Payload, &payload) == nil && payload.Business.String() == locked.business && payload.Role.Valid() && v.MaxUses == 1 && ((v.Email == nil) == (payload.Binding != uuid.Nil))
}

func apply(ctx context.Context, tx pgx.Tx, a accounts.Acceptance) error {
	var v invitation
	if json.Unmarshal(a.Payload, &v) != nil || !v.Role.Valid() || v.Business == uuid.Nil {
		return accounts.ErrInvalid
	}
	err := q.New(tx).GrantInvitation(ctx, q.GrantInvitationParams{Invitation: a.InvitationID, Person: a.AccountID, Business: v.Business, MemberRole: string(v.Role), Binding: v.Binding})
	// accounts-go hides Apply errors after rollback. Preserve only the known refusal.
	if result, ok := ctx.Value(appliedKey{}).(*grantResult); ok {
		var pg *pgconn.PgError
		result.applied = err == nil
		result.mismatch = errors.As(err, &pg) && pg.Code == "CC001"
	}
	return err
}

func (s *Service) configure(ctx context.Context, p *pgxpool.Pool) error {
	var err error
	s.service, err = s.service.WithDeletion(accounts.DeletionConfig{
		Check: func(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
			ok, e := q.New(tx).CanDelete(ctx, id)
			if e != nil {
				return e
			}
			if !ok {
				return accounts.DeletionRefusal("last_owner")
			}
			return nil
		},
		Cleanup: func(ctx context.Context, id uuid.UUID, _ time.Time) (bool, error) {
			e := pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error { return q.New(tx).CleanupAccount(ctx, id) })
			return e == nil, e
		},
	})
	if err != nil {
		return err
	}
	s.service, err = s.service.WithInvitations(accounts.InvitationConfig{Scoped: true, Destination: s.cfg.Public + "/en-US/join", Authorize: authorize, Apply: apply})
	if err != nil {
		return err
	}
	s.service, err = s.service.WithSignInPolicy(accounts.SignInPolicy{SignupMode: accounts.SignupInvitationOnly})
	if err != nil || s.prefix == "" {
		return err
	}
	s.service, err = s.service.WithProfiles(func(context.Context, accounts.Account, uuid.UUID) bool { return false })
	if err != nil {
		return err
	}
	s.service, err = s.service.WithOIDC(ctx, "__Host-provider", accounts.OIDCProvider{ID: "crew", TrustEmail: true, Issuer: s.cfg.Issuer, ClientID: s.cfg.Client, ClientSecret: string(s.cfg.ClientSecret), AuthMethod: "client_secret_basic", RedirectURI: s.cfg.Public + "/v1/oidc/crew/callback"})
	return err
}
func (s *Service) Cleanup(ctx context.Context) error { return s.service.RunPendingDeletions(ctx) }

func (s *Service) Invite(r *http.Request, owner, b uuid.UUID, v gen.Invite, binding uuid.UUID) (string, error) {
	if s.prefix == "" {
		return "", accounts.ErrForbidden
	}
	ctx := context.WithValue(r.Context(), scopeKey{}, scope{owner, b.String()})
	payload, err := json.Marshal(invitation{b, v.Role, binding})
	if err != nil {
		return "", err
	}
	in := accounts.InvitationInput{Scope: new(b.String()), Delivery: "link", Purpose: string(v.Role), Inviter: "Casecount", Payload: payload, ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour)}
	if binding == uuid.Nil {
		in.Email = new(string(v.Email))
	}
	out, e := s.service.CreateInvitation(ctx, s.value(r, "session"), r.Header.Get("X-CSRF-Token"), in)
	if e != nil {
		return "", e
	}
	return *out.Link, nil
}
func (s *Service) Revoke(r *http.Request, owner, b, id uuid.UUID, tx *q.Queries) error {
	ctx := context.WithValue(r.Context(), scopeKey{}, scope{owner, b.String()})
	// accounts-go calls Authorize with the concrete invitation after locking it.
	// Keep the business locked through commit, in the same order as acceptance.
	// Never wait here since other owner requests can hold the business while acquiring the account.
	var checkErr error
	ctx = context.WithValue(ctx, revokeKey{}, func() bool {
		if _, checkErr = tx.TryLockBusiness(r.Context(), b); checkErr != nil {
			return false
		}
		var role string
		role, checkErr = tx.Business(r.Context(), b)
		return checkErr == nil && role == "owner"
	})
	err := s.service.RevokeScopedInvitation(ctx, s.value(r, "session"), r.Header.Get("X-CSRF-Token"), b.String(), id)
	if checkErr != nil {
		return checkErr
	}
	return err
}
func (s *Service) Invitations(r *http.Request, owner, b uuid.UUID, cursor string, limit int32) (accounts.InvitationPage, error) {
	ctx := context.WithValue(r.Context(), scopeKey{}, scope{owner, b.String()})
	return s.service.ListScopedInvitations(ctx, s.value(r, "session"), b.String(), "open", limit, cursor)
}

func (s *Service) Begin(w http.ResponseWriter, r *http.Request, proof string, deleting bool) (string, error) {
	if s.prefix == "" {
		return "", accounts.ErrForbidden
	}
	var start accounts.OIDCStart
	var err error
	if deleting {
		start, err = s.service.StartDeletionOIDC(r.Context(), "crew", s.value(r, "session"), r.Header.Get("X-CSRF-Token"))
	} else {
		start, err = s.service.StartOIDCInvited(r.Context(), "crew", accounts.InvitedSignup{Token: proof})
	}
	if err != nil {
		return "", err
	}
	s.cookie(w, "provider", start.Browser, 300)
	return start.URL, nil
}

func (s *Service) Complete(w http.ResponseWriter, r *http.Request) (string, error) {
	s.cookie(w, "provider", "", -1)
	args := r.URL.Query()
	var result grantResult
	g, err := s.service.CompleteOIDC(context.WithValue(r.Context(), appliedKey{}, &result), "crew", s.value(r, "provider"), args.Get("state"), args.Get("code"))
	var challenge *accounts.DeletionChallenge
	if errors.As(err, &challenge) {
		s.cookie(w, "deletion", challenge.Challenge, 300)
		return "/en-US/account?confirm=1", nil
	}
	if err != nil {
		return "", err
	}
	target := "/en-US/join?confirm=1"
	if result.applied {
		target = "/"
	}
	return target, s.service.SetSessionCookies(w, s.cfg.Public, s.prefix+"session", s.prefix+"csrf", g)
}
func (s *Service) Confirm(w http.ResponseWriter, r *http.Request, deleting bool) error {
	token, csrf := s.value(r, "session"), r.Header.Get("X-CSRF-Token")
	if !deleting {
		var result grantResult
		ctx := context.WithValue(r.Context(), appliedKey{}, &result)
		err := s.service.AcceptInvitation(ctx, token, csrf, accounts.InvitedSignup{})
		if err != nil && result.mismatch {
			return accounts.ErrForbidden
		}
		return err
	}
	s.cookie(w, "deletion", "", -1)
	outcome, err := s.service.DeleteAccount(r.Context(), token, csrf, accounts.DeletionProof{Challenge: s.value(r, "deletion")})
	if err != nil {
		return err
	}
	if outcome != accounts.DeletionAccepted {
		return accounts.ErrForbidden
	}
	s.cookie(w, "session", "", -1)
	s.cookie(w, "csrf", "", -1)
	return nil
}
