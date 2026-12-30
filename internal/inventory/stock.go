// SPDX-License-Identifier: Elastic-2.0
// Package inventory applies stock operations inside a user transaction.
package inventory

import (
	"context"
	"errors"
	"github.com/google/uuid"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
)

var (
	ErrQuantity = errors.New("invalid quantity")
	ErrArchived = errors.New("archived product")
	ErrTracking = errors.New("wrong tracking method")
	ErrNegative = errors.New("insufficient stock")
)

func Lock(ctx context.Context, tx *q.Queries, b, id uuid.UUID, kind string) error {
	p, e := tx.LockProduct(ctx, q.LockProductParams{BusinessID: b, ID: id})
	if e != nil {
		return e
	}
	if p.Tracking != kind {
		return ErrTracking
	}
	if p.ArchivedAt != nil {
		return ErrArchived
	}
	return nil
}
func Add(ctx context.Context, tx *q.Queries, b, id uuid.UUID, n int32) error {
	if n < 1 || n > 100 {
		return ErrQuantity
	}
	if _, e := tx.LockWarehouse(ctx, b); e != nil {
		return e
	}
	if e := Lock(ctx, tx, b, id, "unit"); e != nil {
		return e
	}
	next, e := tx.Allocate(ctx, q.AllocateParams{ID: b, Amount: n})
	if e != nil {
		return e
	}
	return tx.AddUnits(ctx, q.AddUnitsParams{BusinessID: b, ProductID: id, FirstNumber: next - n, LastNumber: next - 1})
}
func Change(ctx context.Context, tx *q.Queries, c q.ChangeParams) error {
	if c.Delta == 0 || c.Delta < -1000000 || c.Delta > 1000000 {
		return ErrQuantity
	}
	if e := Lock(ctx, tx, c.BusinessID, c.ProductID, "count"); e != nil {
		return e
	}
	// Use a fresh statement snapshot after waiting for the product lock.
	rows, e := tx.Products(ctx, q.ProductsParams{BusinessID: c.BusinessID, Target: &c.ProductID, PageSize: 1})
	if e != nil {
		return e
	}
	if len(rows) != 1 || rows[0].Owned+int64(c.Delta) < 0 {
		return ErrNegative
	}
	return tx.Change(ctx, c)
}
