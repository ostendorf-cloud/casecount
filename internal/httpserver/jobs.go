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
