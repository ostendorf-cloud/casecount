// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/db"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"net/http"
	"reflect"
	"strings"
)

type snapshot struct {
	Review  [32]byte
	Net     string
	Payload json.RawMessage
}

func fingerprint(v gen.Quote) [32]byte {
	data, _ := json.Marshal(v)
	return sha256.Sum256(data)
}

func payload(v gen.Quote, in gen.SendQuote) ([]byte, error) {
	if v.NetCents == nil || v.Customer == nil || v.Settings.Server == nil || !in.VatRatePermyriad.Valid() || in.Overrides == nil {
		return nil, errQuote
	}
	tax := val(in.TaxCase)
	if in.TaxCase == nil {
		tax = "domestic"
	}
	switch tax {
	case "domestic", "reverse_charge", "eu_service", "third_country_service", "exempt":
	default:
		return nil, errQuote
	}
	reason := val(in.TaxExemptionReason)
	if !textOK(reason, 1000) || (tax == "exempt") != (strings.TrimSpace(reason) != "") || tax != "domestic" && in.VatRatePermyriad != 0 {
		return nil, errQuote
	}
	rates := map[uuid.UUID]int32{}
	for _, o := range in.Overrides {
		if _, ok := rates[o.ProductId]; ok || !o.VatRatePermyriad.Valid() {
			return nil, errQuote
		}
		rates[o.ProductId] = int32(o.VatRatePermyriad)
	}
	var lines []map[string]any
	for _, l := range v.Lines {
		rate, ok := rates[l.ProductId]
		if !ok {
			rate = int32(in.VatRatePermyriad)
		}
		delete(rates, l.ProductId)
		if (rate == 0) != (in.VatRatePermyriad == 0) {
			return nil, errQuote
		}
		line := map[string]any{"description": l.Name, "unit": "day", "unit_price_cents": l.DayRateCents, "quantity_thousandths": int64(l.Quantity) * int64(v.Days) * 1000, "vat_rate_permyriad": rate}
		if l.Discount != nil {
			line["discount"] = l.Discount
		}
		lines = append(lines, line)
	}
	if len(rates) > 0 {
		return nil, errQuote
	}
	body := map[string]any{"customer_id": v.Customer.Id, "subject": v.Subject, "lines": lines, "tax_case": tax}
	if tax == "exempt" {
		body["tax_exemption_reason"] = reason
	}
	if v.Settings.Discount != nil {
		body["discount"] = v.Settings.Discount
	}
	return json.Marshal(body)
}
func (c solobill) status(h q.QuoteHandover, v *gen.Quote) gen.Handover {
	var saved snapshot
	_ = json.Unmarshal(h.Snapshot, &saved)
	out := gen.Handover{State: gen.HandoverState(h.State), Detail: h.Detail, SavedNetCents: saved.Net, Changed: v != nil && fingerprint(*v) != saved.Review}
	if h.RemoteQuote != nil {
		link := h.Destination + "/de-DE/businesses/" + h.RemoteBusiness.String() + "/quotes/" + h.RemoteQuote.String()
		out.ReviewUrl = &link
	}
	out.Retry = (h.State == "pending" || h.State == "uncertain") && c.Server == h.Destination && c.Business == h.RemoteBusiness && val(h.Detail) != "quote_gone"
	return out
}
func (s server) SendQuote(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.handover(w, r, b, id, false)
}
func (s server) RetryQuote(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.handover(w, r, b, id, true)
}
func (s server) handover(w http.ResponseWriter, r *http.Request, b, id uuid.UUID, retry bool) {
	ctx := r.Context()
	c := solobill{s.connections[b]}
	var in struct {
		gen.SendQuote
		Rate *gen.SendQuoteVatRatePermyriad `json:"vat_rate_permyriad"`
	}
	var customer *gen.Customer
	if !retry {
		settings, status, err := s.quoteSource(r, b, id, true)
		if err != nil || status != nil {
			respond(w, status, err)
			return
		}
		if !read(r, &in) || in.Rate == nil {
			fail(w, errInvalid)
			return
		}
		in.VatRatePermyriad = *in.Rate
		customer, err = c.lookup(ctx, settings)
		if err != nil {
			fail(w, err)
			return
		}
	}
	s.do(w, r, &b, editJob, func(tx *q.Queries, role string) (any, error) {
		if role == "warehouse" {
			return nil, errForbidden
		}
		h, e := tx.Attempt(ctx, q.AttemptParams{BusinessID: b, JobID: id})
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		if e == nil && h.State != "rejected" {
			status := c.status(h, nil)
			if !retry || h.State == "succeeded" {
				return status, nil
			}
			// Once a replay starts, a rejection cannot rule out an earlier delivery.
			if h.State == "pending" && status.Retry {
				if e = tx.FinishQuote(ctx, q.FinishQuoteParams{BusinessID: b, JobID: id, RequestKey: h.RequestKey, State: "uncertain"}); e != nil {
					return nil, e
				}
			}
			if !status.Retry {
				return nil, errRetry
			}
		} else {
			if retry {
				return nil, errRetry
			}
			v, state, e := preview(ctx, tx, b, id)
			if e != nil {
				return nil, e
			}
			if state != "confirmed" || c.Server == "" {
				return nil, errQuote
			}
			v.Customer = customer
			if e = c.checkBinding(v.Settings, customer); e != nil {
				return nil, e
			}
			in.Review.Handover = nil
			if !reflect.DeepEqual(v, in.Review) {
				return nil, errStale
			}
			data, e := payload(v, in.SendQuote)
			if e != nil {
				return nil, e
			}
			key, e := uuid.NewV7()
			if e != nil {
				return nil, e
			}
			snap, e := json.Marshal(snapshot{Review: fingerprint(v), Net: *v.NetCents, Payload: data})
			if e != nil {
				return nil, e
			}
			h, e = tx.ReserveQuote(ctx, q.ReserveQuoteParams{BusinessID: b, JobID: id, Destination: c.Server, RemoteBusiness: c.Business, RequestKey: key, Snapshot: snap})
			if e != nil {
				return nil, e
			}
		}
		return func() (any, error) { return s.deliver(ctx, person(r).ID, c, h) }, nil
	})
}
func (s server) deliver(ctx context.Context, user uuid.UUID, c solobill, h q.QuoteHandover) (any, error) {
	var saved snapshot
	if json.Unmarshal(h.Snapshot, &saved) != nil || len(saved.Payload) == 0 {
		return nil, errRetry
	}
	var response struct {
		ID   uuid.UUID `json:"quote_id"`
		Code string    `json:"code"`
	}
	code := c.request(ctx, "/quotes", h.RequestKey, saved.Payload, &response)
	update := q.FinishQuoteParams{BusinessID: h.BusinessID, JobID: h.JobID, RequestKey: h.RequestKey, State: "uncertain"}
	switch {
	case code == 200 && response.ID != uuid.Nil:
		update.State = "succeeded"
		update.RemoteQuote = &response.ID
	case code == 400 && (response.Code == "invalid_request" || response.Code == "validation_failed" || response.Code == "vat_regime_missing") || code == 409 && response.Code == "archived":
		update.State = "rejected"
		update.Detail = &response.Code
	case code == 410 && response.Code == "quote_gone":
		update.Detail = &response.Code
	}
	e := db.InUserTx(ctx, s.pool, user, func(tx *q.Queries) error {
		if _, err := tx.LockBusiness(ctx, h.BusinessID); err != nil {
			return err
		}
		role, err := tx.Business(ctx, h.BusinessID)
		if err != nil {
			return err
		}
		if role != "owner" && role != "office" {
			return errForbidden
		}
		if err = tx.FinishQuote(ctx, update); err != nil {
			return err
		}
		h, err = tx.Attempt(ctx, q.AttemptParams{BusinessID: h.BusinessID, JobID: h.JobID})
		return err
	})
	return c.status(h, nil), e
}
