// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
)

var errLastOwner = errors.New("last owner")

func (s server) ListMembers(w http.ResponseWriter, r *http.Request, b uuid.UUID, p gen.ListMembersParams) {
	s.do(w, r, &b, manage, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		rows, e := tx.Members(r.Context(), q.MembersParams{Business: b, AfterID: after})
		if e != nil {
			return nil, e
		}
		members := make([]gen.Member, len(rows))
		for i, row := range rows {
			if e = json.Unmarshal(row, &members[i]); e != nil {
				return nil, e
			}
		}
		return page(members, n, func(m gen.Member) uuid.UUID { return m.Id }, nil)
	})
}
func (s server) ChangeRole(w http.ResponseWriter, r *http.Request, b, user uuid.UUID) {
	var v gen.RoleChange
	if !read(r, &v) || !v.Role.Valid() {
		fail(w, errInvalid)
		return
	}
	s.changeMember(w, r, b, user, manage, string(v.Role))
}
func (s server) RemoveMember(w http.ResponseWriter, r *http.Request, b, user uuid.UUID) {
	s.changeMember(w, r, b, user, manage, "")
}
func (s server) LeaveBusiness(w http.ResponseWriter, r *http.Request, b uuid.UUID) {
	s.changeMember(w, r, b, person(r).ID, leave, "")
}
func (s server) changeMember(w http.ResponseWriter, r *http.Request, b, user uuid.UUID, action permission, role string) {
	s.do(w, r, &b, action, func(tx *q.Queries, _ string) (any, error) {
		status, e := tx.MembershipChange(r.Context(), q.MembershipChangeParams{Business: b, Person: user, NewRole: role})
		if e != nil {
			return nil, e
		}
		switch status {
		case "ok":
			return nil, nil
		case "last_owner":
			return nil, errLastOwner
		case "missing":
			return nil, pgx.ErrNoRows
		default:
			return nil, errForbidden
		}
	})
}
