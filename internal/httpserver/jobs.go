// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/casecount/internal/inventory"
)

type warning struct{ review gen.Review }

func (*warning) Error() string { return "reservation conflict" }

var errStale = errors.New("stale job")

func (s server) ListJobs(w http.ResponseWriter, r *http.Request, b uuid.UUID, p gen.ListJobsParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		after, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		rows, e := tx.Jobs(r.Context(), q.JobsParams{BusinessID: b, ID: after, Limit: n + 1})
		return page(rows, n, func(v q.JobsRow) uuid.UUID { return v.ID }, e)
	})
}
func (s server) CreateJob(w http.ResponseWriter, r *http.Request, b uuid.UUID) {
	s.job(w, r, b, nil, false, "")
}
func (s server) EditJob(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.job(w, r, b, &id, false, "")
}
func (s server) GetJob(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.job(w, r, b, &id, false, "")
}
func (s server) PreviewJob(w http.ResponseWriter, r *http.Request, b, id uuid.UUID, params gen.PreviewJobParams) {
	s.job(w, r, b, &id, true, val(params.Cursor))
}

var acknowledgmentDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)

var conflictCursor = regexp.MustCompile(`^[a-f0-9-]{36}/(duplicate|shortage|retired|defective|service|out|missing|overdue)/[0-9]{1,10}/[0-9]{4}-[0-9]{2}-[0-9]{2}/([a-f0-9-]{36})?$`)

func (s server) job(w http.ResponseWriter, r *http.Request, b uuid.UUID, key *uuid.UUID, preview bool, cursor string) {
	if cursor != "" && !conflictCursor.MatchString(cursor) {
		fail(w, errCursor)
		return
	}
	var input struct {
		gen.Submission
		// Preserve explicit null so it cannot pass as an omitted digest.
		Digest json.RawMessage `json:"acknowledge_digest"`
	}
	reading := r.Method == http.MethodGet || r.Method == http.MethodHead
	if !reading {
		var body any = &input
		if preview || key == nil {
			body = &input.Plan
		}
		if !read(r, body) {
			fail(w, errInvalid)
			return
		}
		if input.Digest != nil {
			if err := json.Unmarshal(input.Digest, &input.AcknowledgeDigest); err != nil || !acknowledgmentDigest.MatchString(val(input.AcknowledgeDigest)) {
				fail(w, errInvalid)
				return
			}
		}
		p := input.Plan
		if !fields(&p.Name, p.Place, nil, p.Note) || !inventory.Dates(p.FirstDay, p.LastDay) {
			fail(w, errInvalid)
			return
		}
		if (p.State != gen.PlanStateDraft && p.State != gen.PlanStateConfirmed && p.State != gen.PlanStateCanceled) ||
			(key == nil && p.State != gen.PlanStateDraft) {
			fail(w, errInvalid)
			return
		}
		if err := inventory.ValidatePackingLines(p.Lines); err != nil {
			fail(w, err)
			return
		}
	}
	ctx := r.Context()
	action := editJob
	if reading || preview {
		action = view
	}
	s.do(w, r, &b, action, func(tx *q.Queries, role string) (any, error) {
		id := val(key)
		var old gen.Plan
		var saved []q.LinesRow
		if key != nil {
			j, e := tx.LockJob(ctx, q.LockJobParams{BusinessID: b, ID: id})
			if e != nil {
				return nil, e
			}
			lines, e := tx.Lines(ctx, q.LinesParams{BusinessID: b, JobID: id})
			if e != nil {
				return nil, e
			}
			saved = lines
			version := j.UpdatedAt.UTC().Format(time.RFC3339Nano)
			old = gen.Plan{Name: j.Name, Note: &j.Note, Place: &j.Place, Version: &version, FirstDay: j.FirstDay, LastDay: j.LastDay, State: gen.PlanState(j.State), Lines: []gen.PackingLine{}}
			for _, l := range lines {
				old.Lines = append(old.Lines, gen.PackingLine{ProductId: l.ProductID, Quantity: l.Quantity, Packed: &l.Packed, Picks: l.Picks})
			}
		}
		p := input.Plan
		if reading {
			p = old
		}
		if val(p.Version) != val(old.Version) {
			return nil, errStale
		}
		changes := inventory.ComparePlans(old, p)
		if !reading && !preview && !changes.Allowed(role) {
			return nil, errForbidden
		}
		if old.State == "canceled" && p.State == "confirmed" || old.State == "confirmed" && p.State == "draft" {
			return nil, errInvalid
		}
		if key != nil && changes.NeedsReview() {
			out, e := tx.Outstanding(ctx, q.OutstandingParams{BusinessID: b, JobID: key})
			if e != nil {
				return nil, e
			}
			if len(out) > 0 {
				return nil, inventory.ErrOutstanding
			}
		}
		var ids []uuid.UUID
		for _, l := range slices.Concat(old.Lines, p.Lines) {
			ids = append(ids, l.ProductId)
		}
		if _, e := tx.LockTypes(ctx, q.LockTypesParams{BusinessID: b, Ids: ids}); e != nil {
			return nil, e
		}
		figures, e := inventory.Assess(ctx, tx, b, id, p, old.Lines, false, cursor)
		if e != nil {
			return nil, e
		}
		review := gen.Review{Plan: p, Availability: figures}
		if preview {
			if cursor != "" && p.State == "confirmed" {
				digest, err := inventory.Digest(ctx, tx, b, id, review, cursor)
				if err != nil {
					return nil, err
				}
				review.Digest = &digest
			}
			return review, nil
		}
		if reading {
			return gen.Job{Id: id, Review: review}, nil
		}
		if p.State == "confirmed" && changes.NeedsReview() && inventory.Conflicts(figures) {
			digest, err := inventory.Digest(ctx, tx, b, id, review, cursor)
			if err != nil {
				return nil, err
			}
			if val(input.AcknowledgeDigest) != digest {
				review.Digest = &digest
				return nil, &warning{review}
			}
		}
		var updated time.Time
		if key == nil {
			j, e := tx.NewJob(ctx, q.NewJobParams{BusinessID: b, Name: p.Name, Note: val(p.Note), Place: val(p.Place), State: string(p.State), FirstDay: p.FirstDay, LastDay: p.LastDay})
			if e != nil {
				return nil, e
			}
			id, updated = j.ID, j.UpdatedAt
		} else {
			updated, e = tx.SaveJob(ctx, q.SaveJobParams{BusinessID: b, ID: id, Name: p.Name, Note: val(p.Note), Place: val(p.Place), State: string(p.State), FirstDay: p.FirstDay, LastDay: p.LastDay})
			if e != nil {
				return nil, e
			}
			if e = tx.ClearLines(ctx, q.ClearLinesParams{BusinessID: b, JobID: id}); e != nil {
				return nil, e
			}
		}
		data, e := json.Marshal(p.Lines)
		if e != nil {
			return nil, e
		}
		if e = tx.WriteLines(ctx, q.WriteLinesParams{BusinessID: b, JobID: id, Lines: data}); e != nil {
			return nil, e
		}
		var kept []gen.LineDiscount
		for _, l := range saved {
			if d := discount(l.DiscountPercentPermyriad, l.DiscountAmountCents, l.DiscountReason); d != nil {
				kept = append(kept, gen.LineDiscount{ProductId: l.ProductID, Discount: *d})
			}
		}
		if len(kept) > 0 {
			if _, e = writeDiscounts(ctx, tx, b, id, kept); e != nil {
				return nil, e
			}
		}
		version := updated.UTC().Format(time.RFC3339Nano)
		review.Plan.Version = &version
		return gen.Job{Id: id, Review: review}, nil
	})
}

func figures(r *http.Request, tx *q.Queries, b uuid.UUID, v gen.Period, cursor string) (gen.Figures, error) {
	if len(v.Products) == 0 || len(v.Products) > 100 {
		return gen.Figures{}, errInvalid
	}
	if _, e := tx.LockTypes(r.Context(), q.LockTypesParams{BusinessID: b, Ids: v.Products}); e != nil {
		return gen.Figures{}, e
	}
	p := gen.Plan{FirstDay: v.FirstDay, LastDay: v.LastDay}
	for _, id := range v.Products {
		p.Lines = append(p.Lines, gen.PackingLine{ProductId: id})
	}
	rows, e := inventory.Assess(r.Context(), tx, b, uuid.Nil, p, nil, true, cursor)
	return gen.Figures{Items: rows}, e
}
func (s server) Availability(w http.ResponseWriter, r *http.Request, b uuid.UUID, params gen.AvailabilityParams) {
	cursor := val(params.Cursor)
	if cursor != "" && !conflictCursor.MatchString(cursor) {
		fail(w, errCursor)
		return
	}
	s.do(w, r, &b, view, func(tx *q.Queries, _ string) (any, error) {
		var v gen.Period
		if !read(r, &v) {
			return nil, errInvalid
		}
		return figures(r, tx, b, v, cursor)
	})
}
func impact(r *http.Request, tx *q.Queries, b, id uuid.UUID, from *string, e error) (any, error) {
	if e != nil {
		return nil, e
	}
	day := time.Now().UTC().Format(time.DateOnly)
	if from != nil {
		if !inventory.Dates(*from, *from) {
			return nil, errInvalid
		}
		day = *from
	}
	result, e := figures(r, tx, b, gen.Period{Products: []uuid.UUID{id}, FirstDay: day, LastDay: "9999-12-31"}, "")
	if e != nil || !inventory.Conflicts(result.Items) {
		return nil, e
	}
	return result, nil
}
