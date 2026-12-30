// SPDX-License-Identifier: Elastic-2.0
package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
)

var ErrPlan = errors.New("invalid plan")
var ErrPick = errors.New("invalid pick")

func Dates(first, last string) bool {
	a, e := time.Parse(time.DateOnly, first)
	z, f := time.Parse(time.DateOnly, last)
	return e == nil && f == nil && a.Year() > 0 && !z.Before(a)
}

// A contributor appears on the first conflicting day it covers, even if
// other reservations change the amount missing during its stay.
func appendPage(ctx context.Context, a *gen.Availability, rows []q.ConflictPageRow) error {
	if len(rows) > 100 {
		a.NextCursor = new(rows[99].Marker)
		rows = rows[:100]
	}
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.Kind == "" {
			continue
		}
		n := len(a.Issues)
		if n == 0 || string(a.Issues[n-1].Kind) != r.Kind || a.Issues[n-1].FirstDay != r.Starts || a.Issues[n-1].Number != r.Number {
			issue := gen.Issue{Kind: gen.IssueKind(r.Kind), FirstDay: r.Starts, LastDay: r.Ends, Number: r.Number, Jobs: []gen.JobSummary{}}
			if r.Kind == "shortage" {
				issue.Missing = r.Missing
			}
			a.Issues = append(a.Issues, issue)
		}
		if r.JobID != uuid.Nil {
			issue := &a.Issues[len(a.Issues)-1]
			issue.Jobs = append(issue.Jobs, gen.JobSummary{Id: r.JobID, Name: r.JobName, State: "confirmed", FirstDay: r.JobFirst, LastDay: r.JobLast})
		}
	}
	return nil
}

// Hash the inputs of paginated reports so a change beyond the visible
// page also requires review. Only one batch is live at a time.
func Digest(ctx context.Context, tx *q.Queries, b, id uuid.UUID, review gen.Review, cursor string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	if err := enc.Encode(review.Plan); err != nil {
		return "", err
	}
	args := q.ReservationsParams{BusinessID: b, ID: id, FirstDay: review.Plan.FirstDay, LastDay: review.Plan.LastDay}
	for _, a := range review.Availability {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if a.NextCursor != nil || strings.HasPrefix(cursor, a.ProductId.String()+"/") {
			a.NextCursor = nil
			args.Ids = append(args.Ids, a.ProductId)
			a.Issues = nil
		}
		if err := enc.Encode(a); err != nil {
			return "", err
		}
	}
	physical := q.PhysicalInputsParams{BusinessID: b, Excluded: id}
	for _, a := range review.Availability {
		physical.Ids = append(physical.Ids, a.ProductId)
	}
	for {
		rows, err := tx.PhysicalInputs(ctx, physical)
		if err != nil {
			return "", err
		}
		if err = enc.Encode(rows); err != nil {
			return "", err
		}
		if len(rows) < 500 {
			break
		}
		physical.ID = rows[len(rows)-1].ID
	}
	for len(args.Ids) > 0 {
		rows, err := tx.Reservations(ctx, args)
		if err != nil {
			return "", err
		}
		for _, r := range rows {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if err := enc.Encode(r); err != nil {
				return "", err
			}
			args.AfterID, args.AfterProduct = r.ID, r.ProductID
		}
		if len(rows) < 500 {
			break
		}
	}
	return hex.EncodeToString(h.Sum(nil)), ctx.Err()
}

func ValidatePackingLines(lines []gen.PackingLine) error {
	if lines == nil || len(lines) > 100 {
		return ErrPlan
	}
	seen := make(map[uuid.UUID]bool, len(lines))
	for _, line := range lines {
		if seen[line.ProductId] || line.Quantity < 1 || line.Picks == nil || line.Packed == nil {
			return ErrPlan
		}
		if len(line.Picks) > 100 || len(line.Picks) > int(line.Quantity) {
			return ErrPick
		}
		for i, pick := range line.Picks {
			if slices.Contains(line.Picks[:i], pick) {
				return ErrPick
			}
		}
		seen[line.ProductId] = true
	}
	return nil
}

func Assess(ctx context.Context, tx *q.Queries, b, id uuid.UUID, p gen.Plan, old []gen.PackingLine, equipment bool, cursor string) ([]gen.Availability, error) {
	if !Dates(p.FirstDay, p.LastDay) || len(p.Lines) > 100 {
		return nil, ErrPlan
	}
	if len(p.Lines) == 0 {
		return []gen.Availability{}, nil
	}
	var ids, picks []uuid.UUID
	previous := map[uuid.UUID][]uuid.UUID{}
	for _, l := range old {
		previous[l.ProductId] = l.Picks
	}
	for _, l := range p.Lines {
		if equipment && slices.Contains(ids, l.ProductId) {
			return nil, ErrPlan
		}
		ids = append(ids, l.ProductId)
		picks = append(picks, l.Picks...)
	}
	products, e := tx.Products(ctx, q.ProductsParams{BusinessID: b, Ids: ids, PageSize: 100})
	if e != nil {
		return nil, e
	}
	if len(products) != len(ids) {
		return nil, pgx.ErrNoRows
	}
	units, e := tx.PickDetails(ctx, q.PickDetailsParams{BusinessID: b, Ids: picks})
	if e != nil {
		return nil, e
	}
	byID := map[uuid.UUID]q.PickDetailsRow{}
	for _, u := range units {
		byID[u.ID] = u
	}
	type capacity struct {
		ID       uuid.UUID `json:"id"`
		Capacity int64     `json:"capacity"`
	}
	var limits []capacity
	result := []gen.Availability{}
	for _, product := range products {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := p.Lines[slices.Index(ids, product.ID)]
		prior, exists := previous[product.ID]
		if !equipment && !exists && product.ArchivedAt != nil {
			return nil, ErrArchived
		}
		a := gen.Availability{ProductId: product.ID, Name: product.Name, Tracking: product.Tracking, Free: product.Usable, Requested: line.Quantity, Issues: []gen.Issue{}, Selected: []gen.SelectedUnit{}}
		for _, key := range line.Picks {
			u, ok := byID[key]
			if !ok {
				return nil, pgx.ErrNoRows
			}
			if product.Tracking != "unit" || u.ProductID != product.ID {
				return nil, ErrPick
			}
			if u.State != "ready" {
				if !slices.Contains(prior, key) {
					return nil, ErrPick
				}
				if !strings.HasPrefix(cursor, product.ID.String()+"/") {
					a.Issues = append(a.Issues, gen.Issue{Kind: gen.IssueKind(u.State), FirstDay: p.FirstDay, LastDay: p.LastDay, Number: u.Number, Jobs: []gen.JobSummary{}})
				}
			}
			a.Selected = append(a.Selected, gen.SelectedUnit{Id: key, Number: u.Number, State: u.State})
		}
		limits = append(limits, capacity{product.ID, a.Free - int64(a.Requested)})
		result = append(result, a)
	}
	data, e := json.Marshal(limits)
	if e != nil {
		return nil, e
	}
	rows, e := tx.ConflictPage(ctx, q.ConflictPageParams{BusinessID: b, Excluded: id, Capacities: data, FirstDay: p.FirstDay, LastDay: p.LastDay, Equipment: equipment, Picks: picks, CursorKey: cursor})
	if e != nil {
		return nil, e
	}
	for i := range result {
		a := &result[i]
		if len(rows) == 0 || rows[0].ProductID != a.ProductId {
			return nil, ErrPlan
		}
		a.Free -= rows[0].Peak
		n := 1
		for n < len(rows) && rows[n].ProductID == a.ProductId {
			n++
		}
		if e := appendPage(ctx, a, rows[:n]); e != nil {
			return nil, e
		}
		rows = rows[n:]
	}
	return result, ctx.Err()
}

func Conflicts(rows []gen.Availability) bool {
	for _, r := range rows {
		if len(r.Issues) > 0 {
			return true
		}
	}
	return false
}
