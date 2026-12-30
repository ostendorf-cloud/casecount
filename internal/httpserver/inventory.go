// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/casecount/internal/inventory"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

func read(r *http.Request, v any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}
func val[T any](p *T) (v T) {
	if p != nil {
		return *p
	}
	return v
}
func textOK(s string, max int) bool {
	return utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}
func kindOK(k string) bool { return k == "unit" || k == "count" }
func fields(name, maker, category, desc *string) bool {
	return (name == nil || strings.TrimSpace(*name) != "" && textOK(*name, 120)) && textOK(val(maker), 120) && textOK(val(category), 120) && textOK(val(desc), 2000)
}
func bounds(cur *string, limit *int32) (uuid.UUID, int32, error) {
	n := int32(50)
	if limit != nil {
		n = *limit
	}
	if n < 1 || n > 100 {
		return uuid.Nil, 0, errInvalid
	}
	var id uuid.UUID
	if cur != nil {
		v, e := uuid.Parse(*cur)
		if e != nil || v.Version() != 7 || v.String() != *cur {
			return id, 0, errCursor
		}
		id = v
	}
	return id, n, nil
}
func page[T any](rows []T, n int32, key func(T) uuid.UUID, e error) (any, error) {
	if e != nil {
		return nil, e
	}
	out := map[string]any{"items": rows}
	if len(rows) > int(n) {
		out["next_cursor"] = key(rows[n-1])
		out["items"] = rows[:n]
	}
	return out, nil
}
func detail(ctx context.Context, tx *q.Queries, b, id uuid.UUID) (any, error) {
	rows, e := tx.Products(ctx, q.ProductsParams{BusinessID: b, Target: &id, PageSize: 1})
	if e != nil {
		return nil, e
	}
	if len(rows) == 0 {
		return nil, pgx.ErrNoRows
	}
	return rows[0], nil
}
func (s server) ListProducts(w http.ResponseWriter, r *http.Request, b uuid.UUID, p gen.ListProductsParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		k := string(val(p.Tracking))
		if p.Tracking != nil && !kindOK(k) || !textOK(val(p.Q), 120) {
			return nil, errInvalid
		}
		rows, e := tx.Products(r.Context(), q.ProductsParams{BusinessID: b, Search: val(p.Q), Kind: k, Archived: val(p.Archived), AfterID: after, PageSize: n + 1})
		return page(rows, n, func(v q.ProductsRow) uuid.UUID { return v.ID }, e)
	})
}
func (s server) GetProduct(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) { return detail(r.Context(), tx, b, id) })
}
func (s server) CreateProduct(w http.ResponseWriter, r *http.Request, b uuid.UUID) {
	s.do(w, r, &b, equipment, func(tx *q.Queries, _ string) (any, error) {
		var v gen.NewProduct
		if !read(r, &v) || !fields(&v.Name, v.Manufacturer, v.Category, v.Description) || !kindOK(string(v.Tracking)) {
			return nil, errInvalid
		}
		id, e := tx.CreateProduct(r.Context(), q.CreateProductParams{BusinessID: b, Rentable: val(v.Rentable), DayRateCents: v.DayRateCents, Name: strings.TrimSpace(v.Name), Manufacturer: val(v.Manufacturer), Category: val(v.Category), Description: val(v.Description), Tracking: string(v.Tracking)})
		if e != nil {
			return nil, e
		}
		return detail(r.Context(), tx, b, id)
	})
}
func (s server) EditProduct(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.do(w, r, &b, equipment, func(tx *q.Queries, _ string) (any, error) {
		var v gen.ProductEdit
		if !read(r, &v) || v == (gen.ProductEdit{}) || !fields(v.Name, v.Manufacturer, v.Category, v.Description) || v.Tracking != nil && !kindOK(string(*v.Tracking)) {
			return nil, errInvalid
		}
		e := tx.EditProduct(r.Context(), q.EditProductParams{BusinessID: b, Rentable: v.Rentable, DayRateCents: v.DayRateCents, ID: id, Name: v.Name, Manufacturer: v.Manufacturer, Category: v.Category, Description: v.Description, Tracking: (*string)(v.Tracking)})
		if e != nil {
			return nil, e
		}
		return detail(r.Context(), tx, b, id)
	})
}
func (s server) archive(w http.ResponseWriter, r *http.Request, b, id uuid.UUID, on bool) {
	s.do(w, r, &b, equipment, func(tx *q.Queries, _ string) (any, error) {
		if _, e := tx.LockProduct(r.Context(), q.LockProductParams{BusinessID: b, ID: id}); e != nil {
			return nil, e
		}
		return nil, tx.Archive(r.Context(), q.ArchiveParams{BusinessID: b, ID: id, Archive: on})
	})
}
func (s server) ArchiveProduct(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.archive(w, r, b, id, true)
}
func (s server) RestoreProduct(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.archive(w, r, b, id, false)
}
func (s server) AddUnits(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.do(w, r, &b, equipment, func(tx *q.Queries, _ string) (any, error) {
		var v gen.UnitBatch
		if !read(r, &v) {
			return nil, errInvalid
		}
		return impact(r, tx, b, id, v.ImpactFrom, inventory.Add(r.Context(), tx, b, id, v.Quantity))
	})
}
func (s server) EditUnit(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.do(w, r, &b, equipment, func(tx *q.Queries, _ string) (any, error) {
		var v gen.UnitEdit
		if !read(r, &v) || (v.Note == nil && v.SerialNumber == nil && v.State == nil) || !textOK(val(v.Note), 1000) || !textOK(val(v.SerialNumber), 120) {
			return nil, errInvalid
		}
		if v.State != nil && *v.State != "ready" && *v.State != "defective" && *v.State != "retired" {
			return nil, errInvalid
		}
		if v.State != nil {
			rows, e := tx.Positions(r.Context(), q.PositionsParams{BusinessID: b, Ids: []uuid.UUID{id}, PageSize: 1})
			if e != nil {
				return nil, e
			}
			if len(rows) == 0 {
				return nil, pgx.ErrNoRows
			}
			u := rows[0]
			occupied, e := tx.HasContents(r.Context(), q.HasContentsParams{BusinessID: b, ParentID: &id})
			if e != nil {
				return nil, e
			}
			if *v.State == "retired" && (occupied || (u.State != "retired" && (u.Destination != "warehouse" || u.ParentID != nil))) {
				return nil, inventory.ErrMove
			}
			if *v.State != "retired" && (u.Destination == "lost" || u.Destination == "sold") {
				return nil, inventory.ErrMove
			}
		}
		// A packing pick also takes a unit key lock after locking the product.
		if _, err := tx.LockUnitProduct(r.Context(), q.LockUnitProductParams{BusinessID: b, ID: id}); err != nil {
			return nil, err
		}
		unit, err := tx.LockUnit(r.Context(), q.LockUnitParams{BusinessID: b, ID: id})
		if err != nil {
			return nil, err
		}
		if v.State != nil && *v.State != "retired" && unit.State == "retired" && unit.ArchivedAt != nil {
			return nil, inventory.ErrArchived
		}
		product, e := tx.EditUnit(r.Context(), q.EditUnitParams{BusinessID: b, ID: id, SerialNumber: v.SerialNumber, Note: v.Note, State: (*string)(v.State)})
		return impact(r, tx, b, product, v.ImpactFrom, e)
	})
}
func (s server) ChangeStock(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.do(w, r, &b, equipment, func(tx *q.Queries, _ string) (any, error) {
		var v gen.NewChange
		if !read(r, &v) || !textOK(val(v.Note), 1000) || v.Reason != "purchase" && v.Reason != "loss" && v.Reason != "correction" {
			return nil, errInvalid
		}
		return impact(r, tx, b, id, v.ImpactFrom, inventory.Change(r.Context(), tx, q.ChangeParams{BusinessID: b, ProductID: id, CreatedBy: person(r).ID, Delta: v.Delta, Note: val(v.Note), Reason: string(v.Reason)}))
	})
}
func (s server) ListUnits(w http.ResponseWriter, r *http.Request, b, id uuid.UUID, p gen.ListUnitsParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		product, e := tx.LockProduct(r.Context(), q.LockProductParams{BusinessID: b, ID: id})
		if e != nil {
			return nil, e
		}
		if product.Tracking != "unit" {
			return nil, inventory.ErrTracking
		}
		rows, e := tx.Units(r.Context(), q.UnitsParams{BusinessID: b, ProductID: id, ID: after, Limit: n + 1})
		return page(rows, n, func(v q.UnitsRow) uuid.UUID { return v.ID }, e)
	})
}
func (s server) ListChanges(w http.ResponseWriter, r *http.Request, b, id uuid.UUID, p gen.ListChangesParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		product, e := tx.LockProduct(r.Context(), q.LockProductParams{BusinessID: b, ID: id})
		if e != nil {
			return nil, e
		}
		if product.Tracking != "count" {
			return nil, inventory.ErrTracking
		}
		rows, e := tx.Changes(r.Context(), q.ChangesParams{BusinessID: b, ProductID: id, ID: after, Limit: n + 1})
		return page(rows, n, func(v q.ChangesRow) uuid.UUID { return v.ID }, e)
	})
}
