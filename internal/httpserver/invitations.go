// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/ostendorf-cloud/accounts-go"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/auth"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
)

func (s server) InviteMember(w http.ResponseWriter, r *http.Request, b uuid.UUID) {
	s.do(w, r, &b, manage, func(tx *q.Queries, _ string) (any, error) {
		var v gen.Invite
		if !read(r, &v) || !v.Role.Valid() {
			return nil, errInvalid
		}
		binding, e := tx.Recipient(r.Context(), q.RecipientParams{Business: b, Address: strings.TrimSpace(string(v.Email))})
		if e != nil {
			return nil, e
		}
		link, e := s.auth.Invite(r, person(r).ID, b, v, binding)
		if e != nil {
			return nil, errInvalid
		}
		return gen.Link{Url: link}, nil
	})
}
func (s server) RevokeInvitation(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.do(w, r, &b, manage, func(_ *q.Queries, _ string) (any, error) {
		return nil, s.auth.Revoke(r, person(r).ID, b, id)
	})
}
func (s server) ListInvitations(w http.ResponseWriter, r *http.Request, b uuid.UUID, p gen.ListInvitationsParams) {
	s.do(w, r, &b, manage, func(_ *q.Queries, _ string) (any, error) {
		result, e := s.auth.Invitations(r, person(r).ID, b, val(p.Cursor))
		if e != nil {
			return nil, errCursor
		}
		items := make([]any, 0, len(result.Items))
		for _, i := range result.Items {
			item := map[string]any{"id": i.Id, "role": i.Purpose, "expires_at": i.ExpiresAt}
			if i.Email != nil {
				item["email"] = *i.Email
			}
			items = append(items, item)
		}
		out := map[string]any{"items": items}
		if result.NextCursor != "" {
			out["next_cursor"] = result.NextCursor
		}
		return out, nil
	})
}

func beginFlow(w http.ResponseWriter, r *http.Request, s *auth.Service, deleting bool) {
	var v struct {
		Proof string `json:"proof"`
	}
	if !deleting && (!read(r, &v) || v.Proof == "" || len(v.Proof) > 128) {
		fail(w, errInvalid)
		return
	}
	target, e := s.Begin(w, r, v.Proof, deleting)
	if e != nil {
		problem(w, 403, "forbidden")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(gen.Link{Url: target})
}

func confirmFlow(w http.ResponseWriter, r *http.Request, s *auth.Service, deleting bool) {
	var v struct {
		Confirm bool `json:"confirm"`
	}
	if !read(r, &v) || !v.Confirm {
		fail(w, errInvalid)
		return
	}
	e := s.Confirm(w, r, deleting)
	if errors.Is(e, accounts.DeletionRefusal("last_owner")) {
		fail(w, errLastOwner)
		return
	}
	if e != nil {
		problem(w, 403, "forbidden")
		return
	}
	w.WriteHeader(204)
}
