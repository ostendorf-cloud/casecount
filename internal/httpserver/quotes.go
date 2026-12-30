// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func validDiscount(d *gen.Discount) bool {
	if d == nil {
		return true
	}
	if strings.TrimSpace(d.Reason) == "" || !textOK(d.Reason, 1000) {
		return false
	}
	return d.AmountCents == nil && val(d.PercentPermyriad) > 0 && val(d.PercentPermyriad) <= 10000 ||
		d.PercentPermyriad == nil && val(d.AmountCents) > 0 && val(d.AmountCents) <= 10000000000
}
func discount(p *int32, a *int64, r *string) *gen.Discount {
	if r == nil {
		return nil
	}
	return &gen.Discount{PercentPermyriad: p, AmountCents: a, Reason: *r}
}

// Split at 10,000 before multiplying. Line nets round up at half a cent,
// while a document rounds the discount itself up at that boundary.
func net(raw int64, d *gen.Discount, document bool) int64 {
	if d == nil {
		return raw
	}
	if d.AmountCents != nil {
		return raw - *d.AmountCents
	}
	p := int64(*d.PercentPermyriad)
	bias := int64(4999)
	if document {
		bias = 5000
	}
	return raw - (raw/10000*p + (raw%10000*p+bias)/10000)
}
func calculate(v *gen.Quote, rows []q.RentalLinesRow) {
	var total int64
	valid := len(rows) <= 100
	for _, l := range rows {
		d := discount(l.DiscountPercentPermyriad, l.DiscountAmountCents, l.DiscountReason)
		if d != nil {
			v.Settings.Discounts = append(v.Settings.Discounts, gen.LineDiscount{ProductId: l.ProductID, Discount: *d})
		}
		if !l.Rentable {
			continue
		}
		line := gen.Rental{ProductId: l.ProductID, Name: l.Name, Quantity: l.Quantity, DayRateCents: val(l.DayRateCents), Discount: d}
		units := int64(v.Days) * int64(l.Quantity)
		if units < 1 || units > 1000000 || l.DayRateCents == nil || line.DayRateCents < 0 || line.DayRateCents > 10000000000 {
			valid = false
		} else {
			amount := net(units*line.DayRateCents, d, false)
			if amount < 0 {
				valid = false
			} else {
				line.NetCents = new(strconv.FormatInt(amount, 10))
				total += amount
			}
		}
		v.Lines = append(v.Lines, line)
	}
	total = net(total, v.Settings.Discount, true)
	if valid && len(v.Lines) > 0 && total >= 0 {
		x := strconv.FormatInt(total, 10)
		v.NetCents = &x
	}
}
func preview(ctx context.Context, tx *q.Queries, b, id uuid.UUID) (gen.Quote, string, error) {
	j, e := tx.QuoteJob(ctx, q.QuoteJobParams{BusinessID: b, ID: id})
	if e != nil {
		return gen.Quote{}, "", e
	}
	v := gen.Quote{Subject: j.Name, Days: j.Days, Lines: []gen.Rental{}, Settings: gen.QuoteSettings{
		Version: j.UpdatedAt.UTC().Format(time.RFC3339Nano), ChargeableDays: j.ChargeableDays, CustomerId: j.LocalCustomerID, Server: j.RemoteServer, BusinessId: j.RemoteBusiness, Discounts: []gen.LineDiscount{},
		Discount: discount(j.DiscountPercentPermyriad, j.DiscountAmountCents, j.DiscountReason)}}
	if j.RemoteCustomer != nil {
		v.Settings.CustomerId = j.RemoteCustomer
	}
	if j.ChargeableDays != nil {
		v.Days = *j.ChargeableDays
	}
	rows, e := tx.RentalLines(ctx, q.RentalLinesParams{BusinessID: b, JobID: id})
	if e == nil {
		calculate(&v, rows)
	}
	return v, j.State, e
}
func (s server) GetQuote(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.quote(w, r, b, id, false)
}
func (s server) PrepareQuote(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.quote(w, r, b, id, true)
}
func (s server) quote(w http.ResponseWriter, r *http.Request, b, id uuid.UUID, save bool) {
	action := view
	if save {
		action = editJob
	}
	ctx := r.Context()
	c := solobill{s.connections[b]}
	s.do(w, r, &b, action, func(tx *q.Queries, role string) (any, error) {
		if role != "owner" && role != "office" {
			return nil, errForbidden
		}
		v, _, e := preview(ctx, tx, b, id)
		if e != nil {
			return nil, e
		}
		if save {
			var input gen.QuoteSettings
			if !read(r, &input) || input.Discounts == nil || !validDiscount(input.Discount) || input.ChargeableDays != nil && *input.ChargeableDays <= 0 {
				return nil, errInvalid
			}
			if input.Version != v.Settings.Version {
				return nil, errStale
			}
			if e = saveSettings(ctx, tx, b, id, v.Settings.Discounts, input); e != nil {
				return nil, e
			}
			v, _, e = preview(ctx, tx, b, id)
			if e != nil {
				return nil, e
			}
		}
		v.Customer, e = c.selected(ctx, tx, b, v.Settings)
		if e != nil && save {
			return nil, e
		}
		h, e := tx.Attempt(ctx, q.AttemptParams{BusinessID: b, JobID: id})
		if e == nil {
			status := c.status(h, &v)
			v.Handover = &status
		} else if !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		return v, nil
	})
}
func saveSettings(ctx context.Context, tx *q.Queries, b, id uuid.UUID, old []gen.LineDiscount, input gen.QuoteSettings) error {
	p := q.SetQuoteParams{BusinessID: b, ID: id, ChargeableDays: input.ChargeableDays, RemoteServer: input.Server, RemoteBusiness: input.BusinessId}
	if input.Server == nil {
		p.LocalCustomerID = input.CustomerId
	} else {
		p.RemoteCustomer = input.CustomerId
	}
	if (input.Server == nil) != (input.BusinessId == nil) || input.Server != nil && input.CustomerId == nil {
		return errInvalid
	}
	if d := input.Discount; d != nil {
		p.DiscountReason = &d.Reason
		p.DiscountAmountCents = d.AmountCents
		p.DiscountPercentPermyriad = d.PercentPermyriad
	}
	if _, e := tx.SetQuote(ctx, p); e != nil {
		return e
	}
	for _, l := range old {
		if _, e := tx.SetDiscount(ctx, q.SetDiscountParams{BusinessID: b, JobID: id, ProductID: l.ProductId}); e != nil {
			return e
		}
	}
	seen := map[uuid.UUID]bool{}
	for _, l := range input.Discounts {
		d := l.Discount
		if seen[l.ProductId] || !validDiscount(&d) {
			return errInvalid
		}
		seen[l.ProductId] = true
		n, e := tx.SetDiscount(ctx, q.SetDiscountParams{BusinessID: b, JobID: id, ProductID: l.ProductId, DiscountReason: &d.Reason, DiscountAmountCents: d.AmountCents, DiscountPercentPermyriad: d.PercentPermyriad})
		if e != nil {
			return e
		}
		if n != 1 {
			return errInvalid
		}
	}
	return nil
}
