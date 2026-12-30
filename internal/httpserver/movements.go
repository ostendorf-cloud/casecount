// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/casecount/internal/inventory"
	"net/http"
	"strings"
)

func (s server) MoveUnits(w http.ResponseWriter, r *http.Request, b uuid.UUID) {
	s.do(w, r, &b, equipment, func(tx *q.Queries, _ string) (any, error) {
		var m gen.Move
		if !read(r, &m) {
			return nil, errInvalid
		}
		id, e := inventory.Move(r.Context(), tx, b, person(r).ID, m)
		if e != nil {
			base := "/v1/businesses/" + b.String()
			w.Header().Add("Link", "<"+base+"/positions>; rel=collection")
			if m.JobId != nil {
				w.Header().Add("Link", "<"+base+"/jobs/"+m.JobId.String()+">; rel=related")
			}
		}
		return gen.Receipt{Id: id}, e
	})
}
func (s server) CreateLocation(w http.ResponseWriter, r *http.Request, b uuid.UUID) {
	s.do(w, r, &b, equipment, func(tx *q.Queries, _ string) (any, error) {
		var v gen.LocationInput
		if !read(r, &v) || !fields(&v.Name, nil, nil, nil) {
			return nil, errInvalid
		}
		return tx.AddLocation(r.Context(), q.AddLocationParams{BusinessID: b, Name: strings.TrimSpace(v.Name)})
	})
}
func (s server) DesignateContainer(w http.ResponseWriter, r *http.Request, b uuid.UUID) {
	s.do(w, r, &b, equipment, func(tx *q.Queries, _ string) (any, error) {
		var v gen.Container
		if !read(r, &v) || (v.Kind != "case" && v.Kind != "rack") {
			return nil, errInvalid
		}
		rows, e := tx.Positions(r.Context(), q.PositionsParams{BusinessID: b, Target: &v.UnitId, PageSize: 1})
		if e != nil {
			return nil, e
		}
		if len(rows) != 1 || rows[0].Destination != "warehouse" || rows[0].State == "retired" {
			return nil, inventory.ErrMove
		}
		return tx.Designate(r.Context(), q.DesignateParams{BusinessID: b, UnitID: v.UnitId, Kind: string(v.Kind)})
	})
}
func (s server) ListLocations(w http.ResponseWriter, r *http.Request, b uuid.UUID, p gen.ListLocationsParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		args := q.LocationsParams{BusinessID: b, ID: after, Limit: n + 1}

		rows, e := tx.Locations(r.Context(), args)
		return page(rows, n, func(u q.LocationsRow) uuid.UUID { return u.ID }, e)
	})
}
func (s server) ListContainers(w http.ResponseWriter, r *http.Request, b uuid.UUID, p gen.ListContainersParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		args := q.ContainersParams{BusinessID: b, UnitID: after, Limit: n + 1}

		rows, e := tx.Containers(r.Context(), args)
		return page(rows, n, func(u q.ContainersRow) uuid.UUID { return u.UnitID }, e)
	})
}
func (s server) History(w http.ResponseWriter, r *http.Request, b uuid.UUID, id uuid.UUID, p gen.HistoryParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		args := q.HistoryParams{BusinessID: b, ID: after, Limit: n + 1, UnitID: id}

		rows, e := tx.History(r.Context(), args)
		return page(rows, n, func(u q.HistoryRow) uuid.UUID { return u.ID }, e)
	})
}
func (s server) Positions(w http.ResponseWriter, r *http.Request, b uuid.UUID, p gen.PositionsParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		args := q.PositionsParams{BusinessID: b, AfterID: after, PageSize: n + 1, Target: p.Root, AllUnits: p.Root == nil}
		if p.Root != nil {
			args.Roots = []uuid.UUID{*p.Root}
		}
		rows, e := tx.Positions(r.Context(), args)
		return page(rows, n, func(u q.PositionsRow) uuid.UUID { return u.ID }, e)
	})
}
func (s server) Handover(w http.ResponseWriter, r *http.Request, b uuid.UUID, id uuid.UUID, p gen.HandoverParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		args := q.PositionsParams{BusinessID: b, AfterID: after, PageSize: n + 1, AllUnits: true, Job: &id}

		rows, e := tx.Positions(r.Context(), args)
		return page(rows, n, func(u q.PositionsRow) uuid.UUID { return u.ID }, e)
	})
}
