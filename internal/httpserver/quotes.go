// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"context"
	"encoding/json"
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
func quoteSettings(j q.QuoteJobRow) gen.QuoteSettings {
	settings := gen.QuoteSettings{
		Version: j.UpdatedAt.UTC().Format(time.RFC3339Nano), ChargeableDays: j.ChargeableDays, CustomerId: j.LocalCustomerID, Server: j.RemoteServer, BusinessId: j.RemoteBusiness, Discounts: []gen.LineDiscount{},
		Discount: discount(j.DiscountPercentPermyriad, j.DiscountAmountCents, j.DiscountReason)}
	if j.RemoteCustomer != nil {
		settings.CustomerId = j.RemoteCustomer
	}
	return settings
}

// Read only the job before contacting Solobill. The write transaction
// checks access again and rebuilds the preview under lock.
func (s server) quoteSource(r *http.Request, b, id uuid.UUID, send bool) (gen.QuoteSettings, *gen.Handover, error) {
	ctx := r.Context()
	var settings gen.QuoteSettings
	var status *gen.Handover
	_, err := s.transaction(r, &b, view, func(tx *q.Queries, role string) (any, error) {
		if role != "owner" && role != "office" {
			return nil, errForbidden
		}
		if send {
			h, err := tx.Attempt(ctx, q.AttemptParams{BusinessID: b, JobID: id})
			if err == nil && h.State != "rejected" {
				status = new(solobill{s.connections[b]}.status(h, nil))
				return nil, nil
			}
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
		}
		job, err := tx.QuoteJob(ctx, q.QuoteJobParams{BusinessID: b, ID: id})
		if err != nil {
			return nil, err
		}
		if send && (job.State != "confirmed" || s.connections[b].Server == "") {
			return nil, errQuote
		}
		settings = quoteSettings(job)
		return nil, nil
	})
	return settings, status, err
}

func preview(ctx context.Context, tx *q.Queries, b, id uuid.UUID) (gen.Quote, string, error) {
	j, e := tx.QuoteJob(ctx, q.QuoteJobParams{BusinessID: b, ID: id})
	if e != nil {
		return gen.Quote{}, "", e
	}
	v := gen.Quote{Subject: j.Name, Days: j.Days, Lines: []gen.Rental{}, Settings: quoteSettings(j)}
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
	var input gen.QuoteSettings
	var customer *gen.Customer
	if save {
		settings, _, err := s.quoteSource(r, b, id, false)
		if err != nil {
			fail(w, err)
			return
		}
		if !read(r, &input) || input.Discounts == nil || !validDiscount(input.Discount) || input.ChargeableDays != nil && *input.ChargeableDays <= 0 {
			fail(w, errInvalid)
			return
		}
		if input.Version != settings.Version {
			fail(w, errStale)
			return
		}
		customer, err = c.lookup(ctx, input)
		if err != nil {
			fail(w, err)
			return
		}
	}
	s.do(w, r, &b, action, func(tx *q.Queries, role string) (any, error) {
		if role != "owner" && role != "office" {
			return nil, errForbidden
		}
		v, _, e := preview(ctx, tx, b, id)
		if e != nil {
			return nil, e
		}
		if save {
			if input.Version != v.Settings.Version {
				return nil, errStale
			}
			if e = saveSettings(ctx, tx, b, id, input); e != nil {
				return nil, e
			}
			v, _, e = preview(ctx, tx, b, id)
			if e != nil {
				return nil, e
			}
		}
		if c.Server == "" {
			if v.Settings.CustomerId != nil && v.Settings.Server == nil {
				row, err := tx.Customer(ctx, q.CustomerParams{BusinessID: b, ID: *v.Settings.CustomerId})
				if err != nil {
					return nil, err
				}
				v.Customer = &gen.Customer{Id: row.ID, Name: row.Name, Address: row.Address, Email: row.Email}
			}
		} else if save {
			if err := c.checkBinding(v.Settings, customer); err != nil {
				return nil, err
			}
			v.Customer = customer
		}
		h, e := tx.Attempt(ctx, q.AttemptParams{BusinessID: b, JobID: id})
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		return func() (any, error) {
			if !save && c.Server != "" {
				v.Customer, _ = c.lookup(ctx, v.Settings)
			}
			if e == nil {
				status := c.status(h, &v)
				v.Handover = &status
			}
			return v, nil
		}, nil
	})
}
func saveSettings(ctx context.Context, tx *q.Queries, b, id uuid.UUID, input gen.QuoteSettings) error {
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
	seen := map[uuid.UUID]bool{}
	for _, l := range input.Discounts {
		if seen[l.ProductId] || !validDiscount(&l.Discount) {
			return errInvalid
		}
		seen[l.ProductId] = true
	}
	n, e := writeDiscounts(ctx, tx, b, id, input.Discounts)
	if e != nil {
		return e
	}
	if n != int64(len(input.Discounts)) {
		return errInvalid
	}
	return nil
}
func writeDiscounts(ctx context.Context, tx *q.Queries, b, id uuid.UUID, discounts []gen.LineDiscount) (int64, error) {
	data, e := json.Marshal(discounts)
	if e != nil {
		return 0, e
	}
	return tx.SetDiscounts(ctx, q.SetDiscountsParams{BusinessID: b, JobID: id, Discounts: data})
}
