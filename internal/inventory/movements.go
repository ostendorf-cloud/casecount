// SPDX-License-Identifier: Elastic-2.0
package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
)

var (
	ErrMove        = errors.New("invalid movement")
	ErrStaleMove   = errors.New("movement needs review")
	ErrReuse       = errors.New("client id reused")
	ErrOutstanding = errors.New("equipment outstanding")
)

func value[T any](p *T) (v T) {
	if p != nil {
		return *p
	}
	return v
}

func Move(ctx context.Context, tx *q.Queries, b, user uuid.UUID, m gen.Move) (uuid.UUID, error) {
	if _, e := tx.LockWarehouse(ctx, b); e != nil {
		return uuid.Nil, e
	}
	payload, e := json.Marshal(m)
	if e != nil {
		return uuid.Nil, e
	}
	prior, e := tx.Receipt(ctx, q.ReceiptParams{BusinessID: b, ClientID: m.ClientId, Payload: payload})
	if e == nil {
		if !prior.Identical {
			return uuid.Nil, ErrReuse
		}
		return prior.ID, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return uuid.Nil, e
	}
	if m.ClientId == uuid.Nil || len(m.Units) == 0 || len(m.Units) > 100 || len(m.Expected) > 1001 || len(value(m.Exceptions)) > 1000 || len(value(m.Extras)) > 1000 {
		return uuid.Nil, ErrPlan
	}
	a := m.Action
	if (a == "pack") != (m.ContainerId != nil) || (a == "place" && m.LocationId == nil) ||
		(m.LocationId != nil && a != "place" && a != "return" && a != "restore" && a != "unpack") ||
		(a != "return" && m.Exceptions != nil) || (a != "checkout" && m.Extras != nil) ||
		(m.JobId == nil) != (m.JobVersion == nil) || (a != "lost" && (a == "checkout" || a == "return") != (m.JobId != nil)) {
		return uuid.Nil, ErrPlan
	}
	if m.LocationId != nil {
		if _, e = tx.Location(ctx, q.LocationParams{BusinessID: b, ID: *m.LocationId}); e != nil {
			return uuid.Nil, e
		}
	}
	remaining := map[uuid.UUID]int32{}
	if m.JobId != nil {
		j, e := tx.LockJob(ctx, q.LockJobParams{BusinessID: b, ID: *m.JobId})
		if e != nil {
			return uuid.Nil, e
		}
		if j.UpdatedAt.UTC().Format(time.RFC3339Nano) != *m.JobVersion {
			return uuid.Nil, ErrStaleMove
		}
		if j.State != "confirmed" {
			return uuid.Nil, ErrMove
		}
		lines, e := tx.Lines(ctx, q.LinesParams{BusinessID: b, JobID: j.ID})
		if e != nil {
			return uuid.Nil, e
		}
		for _, l := range lines {
			remaining[l.ProductID] = l.Quantity
		}
		out, e := tx.Outstanding(ctx, q.OutstandingParams{BusinessID: b, JobID: m.JobId})
		if e != nil {
			return uuid.Nil, e
		}
		for _, o := range out {
			remaining[o.ProductID] -= o.Amount
		}
	}
	tree, e := loadContainment(ctx, tx, b)
	if e != nil {
		return uuid.Nil, e
	}
	affected, e := tree.descendants(m.Units, 1000)
	// A valid review covers at most 1,000 members plus the packing target.
	if errors.Is(e, ErrPlan) && len(m.Expected) > 0 && (len(m.Expected) <= 1000 || m.ContainerId != nil) {
		return uuid.Nil, ErrStaleMove
	}
	if e != nil {
		return uuid.Nil, e
	}
	if m.ContainerId != nil {
		// A target inside the expanded selection would become its own ancestor.
		if slices.Contains(affected, *m.ContainerId) {
			return uuid.Nil, ErrMove
		}
		affected = append(affected, *m.ContainerId)
	}
	args := q.PositionsParams{BusinessID: b, Ids: affected, PageSize: 1001}
	rows, e := tx.Positions(ctx, args)
	if e != nil {
		return uuid.Nil, e
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ProductID)
	}
	if _, e = tx.LockTypes(ctx, q.LockTypesParams{BusinessID: b, Ids: ids}); e != nil {
		return uuid.Nil, e
	}
	rows, e = tx.Positions(ctx, args)
	if e != nil {
		return uuid.Nil, e
	}
	events, e := expand(m, rows, remaining)
	if e != nil {
		return uuid.Nil, e
	}
	id, e := tx.AcceptMove(ctx, q.AcceptMoveParams{BusinessID: b, ClientID: m.ClientId, CreatedBy: &user, Action: string(a), Request: payload})
	if e != nil {
		return uuid.Nil, e
	}
	for _, v := range events {
		v.BusinessID = b
		v.MovementID = id
		if e = tx.RecordMove(ctx, v); e != nil {
			return uuid.Nil, e
		}
		if v.Outcome == "defective" || a == "sold" || a == "lost" {
			state := "retired"
			if v.Outcome == "defective" {
				state = "defective"
			}
			if _, e = tx.EditUnit(ctx, q.EditUnitParams{BusinessID: b, ID: v.UnitID, State: &state}); e != nil {
				return uuid.Nil, e
			}
		}
	}
	return id, nil
}

func expand(m gen.Move, rows []q.PositionsRow, remaining map[uuid.UUID]int32) ([]q.RecordMoveParams, error) {
	expected := map[uuid.UUID]string{}
	for _, v := range m.Expected {
		expected[v.Id] = v.Version
	}
	if len(rows) != len(expected) || len(rows) != len(m.Expected) {
		return nil, ErrStaleMove
	}
	members := map[uuid.UUID]bool{}
	location := m.LocationId
	for _, u := range rows {
		if expected[u.ID] != u.Version {
			return nil, ErrStaleMove
		}
		if u.ID == value(m.ContainerId) {
			if u.Kind == "" || u.Destination != "warehouse" || u.State == "retired" {
				return nil, ErrMove
			}
			location = u.LocationID
		} else {
			members[u.ID] = true
		}
	}
	if m.ContainerId != nil && expected[*m.ContainerId] == "" {
		return nil, ErrMove
	}
	if len(members) > 1000 {
		return nil, ErrPlan
	}
	for i, id := range m.Units {
		if !members[id] || slices.Contains(m.Units[:i], id) {
			return nil, ErrMove
		}
	}
	exceptions := map[uuid.UUID]string{}
	for _, x := range value(m.Exceptions) {
		if !members[x.Id] || exceptions[x.Id] != "" || (x.Outcome != "defective" && x.Outcome != "missing") {
			return nil, ErrPlan
		}
		exceptions[x.Id] = string(x.Outcome)
	}
	var events []q.RecordMoveParams
	var extras []uuid.UUID
	for _, u := range rows {
		if !members[u.ID] {
			continue
		}
		v := q.RecordMoveParams{UnitID: u.ID, Revision: u.Revision + 1, Destination: "warehouse", Outcome: "none", LocationID: location, JobID: m.JobId}
		if members[value(u.ParentID)] {
			v.ParentID = u.ParentID
		} else {
			v.ParentID = m.ContainerId
		}
		if u.State == "retired" {
			return nil, ErrMove
		}
		switch m.Action {
		case "return":
			if (u.Destination != "out" && u.Destination != "missing") || value(u.JobID) != value(m.JobId) {
				return nil, ErrMove
			}
			v.Outcome = "returned"
			if exceptions[u.ID] == "defective" {
				v.Outcome = "defective"
			}
			if exceptions[u.ID] == "missing" {
				v.Destination = "missing"
				v.Outcome = "missing"
				v.LocationID = nil
				v.ParentID = nil
			} else if exceptions[value(u.ParentID)] == "missing" {
				v.ParentID = nil
			}
		case "restore":
			if u.Destination != "service" {
				return nil, ErrMove
			}
		case "lost":
			if m.JobId != nil {
				if (u.Destination != "out" && u.Destination != "missing") || value(u.JobID) != *m.JobId {
					return nil, ErrMove
				}
				v.Outcome = "lost"
			} else if u.Destination != "warehouse" && u.Destination != "service" {
				return nil, ErrMove
			}
			v.Destination = "lost"
			v.ParentID = nil
		default:
			if u.Destination != "warehouse" {
				return nil, ErrMove
			}
			switch m.Action {
			case "checkout":
				if u.State != "ready" {
					return nil, ErrMove
				}
				v.Destination = "out"
				remaining[u.ProductID]--
				if remaining[u.ProductID] < 0 {
					extras = append(extras, u.ID)
				}
			case "service":
				v.Destination = "service"
			case "sold":
				v.Destination = "sold"
				v.ParentID = nil
			case "unpack":
				if u.ParentID == nil {
					return nil, ErrMove
				}
				if location == nil {
					v.LocationID = u.LocationID
				}
			case "place", "pack":
			default:
				return nil, ErrPlan
			}
		}
		events = append(events, v)
	}
	if !slices.Equal(extras, value(m.Extras)) {
		return nil, ErrStaleMove
	}
	return events, nil
}
