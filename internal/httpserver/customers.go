// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/config"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var errSource = errors.New("customer source unavailable")
var errQuote = errors.New("invalid quote")
var errRetry = errors.New("retry unavailable")

type solobill struct{ config.Connection }

func (s solobill) request(ctx context.Context, path string, key uuid.UUID, data []byte, out any) int {
	method := "GET"
	if data != nil {
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, s.Server+"/v1/businesses/"+s.Business.String()+path, bytes.NewReader(data))
	if e != nil {
		return 0
	}
	req.Header.Set("Authorization", "Bearer "+string(s.Credential))
	if data != nil {
		req.Header.Set("Idempotency-Key", key.String())
		req.Header.Set("Content-Type", "application/json")
		req.GetBody = nil
	}
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return 0
	}
	defer func() { _ = res.Body.Close() }()
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out) != nil {
		return 0
	}
	return res.StatusCode
}

type contact struct {
	gen.Customer
	Archived *bool `json:"archived"`
}

func (s server) ListCustomers(w http.ResponseWriter, r *http.Request, b uuid.UUID, p gen.ListCustomersParams) {
	s.do(w, r, &b, view, func(tx *q.Queries, role string) (any, error) {
		if role != "office" && role != "owner" {
			return nil, errForbidden
		}
		c := s.connections[b]
		out := gen.CustomerPage{Items: []gen.Customer{}}
		if c.Server != "" {
			return func() (any, error) {
				_, n, e := bounds(nil, p.Limit)
				if e != nil || val(p.Search) != "" || len(val(p.Cursor)) > 512 {
					return nil, errInvalid
				}
				var page struct {
					Items []contact
					Next  string `json:"next_cursor"`
				}
				path := "/customers?limit=" + strconv.Itoa(int(n))
				if p.Cursor != nil {
					path += "&cursor=" + url.QueryEscape(*p.Cursor)
				}
				if (solobill{c}).request(r.Context(), path, uuid.Nil, nil, &page) != 200 || page.Items == nil {
					return nil, errSource
				}
				out.Server = &c.Server
				out.BusinessId = &c.Business
				out.NextCursor = page.Next
				for _, v := range page.Items {
					if v.Archived != nil && !*v.Archived {
						out.Items = append(out.Items, v.Customer)
					}
				}
				return out, nil
			}, nil
		}
		id, n, e := bounds(p.Cursor, p.Limit)
		if e != nil {
			return nil, e
		}
		rows, e := tx.Customers(r.Context(), q.CustomersParams{BusinessID: b, ID: id, Limit: n + 1, Search: val(p.Search)})
		if e != nil {
			return nil, e
		}
		if len(rows) > int(n) {
			out.NextCursor = rows[n-1].ID.String()
			rows = rows[:n]
		}
		for _, v := range rows {
			out.Items = append(out.Items, gen.Customer{Id: v.ID, Name: v.Name, Address: v.Address, Email: v.Email})
		}
		return out, nil
	})
}
func (s server) CreateCustomer(w http.ResponseWriter, r *http.Request, b uuid.UUID) {
	s.customer(w, r, b, nil)
}
func (s server) EditCustomer(w http.ResponseWriter, r *http.Request, b, id uuid.UUID) {
	s.customer(w, r, b, &id)
}
func (s server) customer(w http.ResponseWriter, r *http.Request, b uuid.UUID, id *uuid.UUID) {
	s.do(w, r, &b, editJob, func(tx *q.Queries, role string) (any, error) {
		if role == "warehouse" || s.connections[b].Server != "" {
			return nil, errForbidden
		}
		var v gen.CustomerInput
		if !read(r, &v) || strings.TrimSpace(v.Name) == "" || !textOK(v.Name, 200) || !textOK(val(v.Address), 1000) || !textOK(val(v.Email), 254) {
			return nil, errInvalid
		}
		if id == nil {
			row, e := tx.NewCustomer(r.Context(), q.NewCustomerParams{BusinessID: b, Name: v.Name, Address: v.Address, Email: v.Email})
			return gen.Customer{Id: row.ID, Name: row.Name, Address: row.Address, Email: row.Email}, e
		}
		row, e := tx.EditCustomer(r.Context(), q.EditCustomerParams{BusinessID: b, ID: *id, Name: v.Name, Address: v.Address, Email: v.Email})
		return gen.Customer{Id: row.ID, Name: row.Name, Address: row.Address, Email: row.Email}, e
	})
}
func (s solobill) lookup(ctx context.Context, v gen.QuoteSettings) (*gen.Customer, error) {
	if v.CustomerId == nil {
		if v.Server != nil || v.BusinessId != nil {
			return nil, errInvalid
		}
		return nil, nil
	}
	if s.Server == "" {
		if v.Server != nil || v.BusinessId != nil {
			return nil, errStale
		}
		return nil, nil
	}
	if val(v.Server) != s.Server || val(v.BusinessId) != s.Business {
		return nil, errStale
	}
	var customer contact
	if s.request(ctx, "/customers/"+v.CustomerId.String(), uuid.Nil, nil, &customer) != 200 || customer.Archived == nil || *customer.Archived || customer.Id != *v.CustomerId {
		return nil, errSource
	}
	return &customer.Customer, nil
}

func (s solobill) checkBinding(v gen.QuoteSettings, customer *gen.Customer) error {
	if v.CustomerId == nil && v.Server == nil && v.BusinessId == nil && customer == nil {
		return nil
	}
	if customer == nil || v.CustomerId == nil || *v.CustomerId != customer.Id || val(v.Server) != s.Server || val(v.BusinessId) != s.Business {
		return errStale
	}
	return nil
}
