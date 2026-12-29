// SPDX-License-Identifier: Elastic-2.0
package inventory

import (
	"context"
	"errors"
	"maps"
	"slices"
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

func shift(day string, n int) string {
	t, _ := time.Parse(time.DateOnly, day)
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

type change struct {
	row   q.ReservationsRow
	start bool
}

// Apply all starts and departures together before measuring a constant interval.
func measure(a *gen.Availability, first, last string, rows []q.ReservationsRow, equipment bool) {
	events := map[string][]change{first: nil}
	for _, r := range rows {
		d := max(first, r.JFirstDay)
		events[d] = append(events[d], change{r, true})
		if r.JLastDay < last {
			d = shift(r.JLastDay, 1)
			events[d] = append(events[d], change{r, false})
		}
	}
	days := slices.Sorted(maps.Keys(events))
	active := map[uuid.UUID]q.ReservationsRow{}
	usable := a.Free
	var total int64
	for i, d := range days {
		for _, c := range events[d] {
			if c.start {
				active[c.row.ID] = c.row
				total += int64(c.row.Quantity)
			} else {
				delete(active, c.row.ID)
				total -= int64(c.row.Quantity)
			}
		}
		end := last
		if i+1 < len(days) {
			end = shift(days[i+1], -1)
		}
		a.Free = min(a.Free, usable-total)
		missing := total + int64(a.Requested) - usable
		if missing <= 0 && !equipment && len(a.Selected) == 0 {
			continue
		}
		jobs := []gen.JobSummary{}
		picked := map[int32][]gen.JobSummary{}
		states := map[int32]string{}
		for _, id := range slices.SortedFunc(maps.Keys(active), compareID) {
			r := active[id]
			j := gen.JobSummary{Id: id, Name: r.Name, State: "confirmed", FirstDay: r.JFirstDay, LastDay: r.JLastDay}
			jobs = append(jobs, j)
			for k, n := range r.Numbers {
				picked[n] = append(picked[n], j)
				states[n] = r.Conditions[k]
			}
		}
		add := func(kind gen.IssueKind, n int32, amount int64, others []gen.JobSummary) {
			a.Issues = append(a.Issues, gen.Issue{Kind: kind, FirstDay: d, LastDay: end, Missing: amount, Number: n, Jobs: others})
		}
		if missing > 0 {
			add("shortage", 0, missing, jobs)
		}
		if equipment {
			for _, n := range slices.Sorted(maps.Keys(picked)) {
				if len(picked[n]) > 1 {
					add("duplicate", n, 0, picked[n])
				}
				if states[n] != "ready" {
					add(gen.IssueKind(states[n]), n, 0, picked[n])
				}
			}
		} else {
			for _, u := range a.Selected {
				if len(picked[u.Number]) > 0 {
					add("duplicate", u.Number, 0, picked[u.Number])
				}
			}
		}
	}
}
func compareID(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) }

func Assess(ctx context.Context, tx *q.Queries, b, id uuid.UUID, p gen.Plan, old []gen.PackingLine, equipment bool) ([]gen.Availability, error) {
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
		if slices.Contains(ids, l.ProductId) || (!equipment && (l.Quantity < 1 || l.Picks == nil)) {
			return nil, ErrPlan
		}
		if len(l.Picks) > 100 || len(l.Picks) > int(l.Quantity) {
			return nil, ErrPick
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
	bookings := map[uuid.UUID][]q.ReservationsRow{}
	args := q.ReservationsParams{BusinessID: b, ID: id, Ids: ids, FirstDay: p.FirstDay, LastDay: p.LastDay}
	for {
		rows, e := tx.Reservations(ctx, args)
		if e != nil {
			return nil, e
		}
		for _, r := range rows {
			bookings[r.ProductID] = append(bookings[r.ProductID], r)
			args.AfterID = r.LineID
		}
		if len(rows) < 500 {
			break
		}
	}
	result := []gen.Availability{}
	for _, product := range products {
		line := p.Lines[slices.Index(ids, product.ID)]
		prior, exists := previous[product.ID]
		if !equipment && !exists && product.ArchivedAt != nil {
			return nil, ErrArchived
		}
		a := gen.Availability{ProductId: product.ID, Name: product.Name, Tracking: product.Tracking, Free: product.Usable, Requested: line.Quantity, Issues: []gen.Issue{}, Selected: []gen.SelectedUnit{}}
		for i, key := range line.Picks {
			u, ok := byID[key]
			if !ok {
				return nil, pgx.ErrNoRows
			}
			if product.Tracking != "unit" || u.ProductID != product.ID || slices.Contains(line.Picks[:i], key) {
				return nil, ErrPick
			}
			if u.State != "ready" {
				if !slices.Contains(prior, key) {
					return nil, ErrPick
				}
				a.Issues = append(a.Issues, gen.Issue{Kind: gen.IssueKind(u.State), FirstDay: p.FirstDay, LastDay: p.LastDay, Number: u.Number, Jobs: []gen.JobSummary{}})
			}
			a.Selected = append(a.Selected, gen.SelectedUnit{Id: key, Number: u.Number, State: u.State})
		}
		measure(&a, p.FirstDay, p.LastDay, bookings[product.ID], equipment)
		result = append(result, a)
	}
	return result, nil
}

func Conflicts(rows []gen.Availability) bool {
	for _, r := range rows {
		if len(r.Issues) > 0 {
			return true
		}
	}
	return false
}
