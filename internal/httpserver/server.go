// SPDX-License-Identifier: Elastic-2.0
// Package httpserver serves the same-origin warehouse API.
package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostendorf-cloud/accounts-go"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/auth"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/db"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/casecount/internal/inventory"

	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

type server struct {
	connections map[uuid.UUID]config.Connection
	pool        *pgxpool.Pool
	auth        *auth.Service
}
type principal struct{}

const sendQuote = "POST /v1/businesses/{business_id}/jobs/{job_id}/quote/send"

func person(r *http.Request) accounts.Account {
	return r.Context().Value(principal{}).(accounts.Account)
}
func New(c config.Config, p, a *pgxpool.Pool, s *auth.Service) http.Handler {
	mux := http.NewServeMux()
	gen.HandlerWithOptions(server{c.Solobill, p, s}, gen.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) { fail(w, errInvalid) }})
	mux.HandleFunc("POST /v1/auth/sign-out", func(w http.ResponseWriter, r *http.Request) {
		if s.Logout(w, r) != nil {
			problem(w, 403, "forbidden")
			return
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /v1/account/deletion/start", func(w http.ResponseWriter, r *http.Request) { beginFlow(w, r, s, true) })
	mux.HandleFunc("POST /v1/account/deletion/confirm", func(w http.ResponseWriter, r *http.Request) { confirmFlow(w, r, s, true) })
	mux.HandleFunc("POST /v1/invitation/accept", func(w http.ResponseWriter, r *http.Request) { confirmFlow(w, r, s, false) })
	publicMethods := map[string]string{"/v1/invitation/start": "POST", "/v1/oidc/crew/callback": "GET"}
	limiter := auth.NewLimiter(30, time.Minute, time.Now)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if !slices.Contains(c.Hosts, strings.ToLower(r.Host)) {
			problem(w, 403, "forbidden")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		if strings.Contains(r.URL.Path, "/invitation") || strings.HasPrefix(r.URL.Path, "/v1/account/") || strings.HasPrefix(r.URL.Path, "/v1/oidc/") {
			if ok, _ := limiter.Allow(auth.ClientKey(r, c.ProxyHeader)); !ok {
				problem(w, 429, "forbidden")
				return
			}
		}
		if method, public := publicMethods[r.URL.Path]; public {
			if r.Method != method {
				w.Header().Set("Allow", method)
				problem(w, 405, "method_not_allowed")
				return
			}
			if method == "POST" {
				if r.Header.Get("Origin") != c.Public {
					fail(w, errForbidden)
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, 4096)
				beginFlow(w, r, s, false)
				return
			}
			target, e := s.Complete(w, r)
			if e != nil {
				problem(w, 401, "unauthorized")
				return
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		}
		if r.Method == "GET" {
			switch r.URL.Path {
			case "/healthz":
				w.WriteHeader(200)
				return
			case "/readyz":
				if p.Ping(ctx) != nil || a.Ping(ctx) != nil {
					w.WriteHeader(503)
				} else {
					w.WriteHeader(200)
				}
				return
			case "/v1/auth/sign-in", "/v1/auth/callback":
				if ok, _ := limiter.Allow(auth.ClientKey(r, c.ProxyHeader)); !ok {
					problem(w, 429, "forbidden")
					return
				}
				if r.URL.Path == "/v1/auth/sign-in" {
					s.Start(w, r)
					return
				}
				if e := s.Finish(w, r); e != nil {
					problem(w, 401, "unauthorized")
					return
				}
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
		user, e := s.Current(r)
		if e != nil {
			var provider *string
			if r.Method == "GET" && r.URL.Path == "/v1/me" {
				provider = &c.Provider
			}
			writeProblem(w, 401, "unauthorized", provider)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && !s.WriteAllowed(r) {
			problem(w, 403, "forbidden")
			return
		}
		_, pattern := mux.Handler(r)
		if pattern == "" {
			var methods []string
			for _, method := range []string{"GET", "HEAD", "POST", "PATCH", "DELETE"} {
				probe := r.Clone(ctx)
				probe.Method = method
				if _, match := mux.Handler(probe); match != "" {
					methods = append(methods, method)
				}
			}
			if len(methods) > 0 {
				w.Header().Set("Allow", strings.Join(methods, ", "))
				problem(w, 405, "method_not_allowed")
			} else {
				problem(w, 404, "not_found")
			}
			return
		}
		limit := int64(32 << 10)
		switch pattern {
		case sendQuote:
			limit = 3 << 20
		case "POST /v1/businesses/{business_id}/jobs/{job_id}/quote", "POST /v1/businesses/{business_id}/jobs",
			"POST /v1/businesses/{business_id}/movements",
			"PATCH /v1/businesses/{business_id}/jobs/{job_id}",
			"POST /v1/businesses/{business_id}/jobs/{job_id}/preview":
			limit = 512 << 10
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		// The handler for sending a quote checks the role before it reads its larger body, outside a transaction.
		if r.Method != "GET" && r.Method != "HEAD" && pattern != sendQuote {
			// Handlers read inside a transaction, which must not wait for the client.
			data, e := io.ReadAll(r.Body)
			if e != nil && ctx.Err() != nil {
				fail(w, errInvalid)
				return
			}
			// MaxBytesReader repeats its error, so the handler still reports a failed read after the permission check.
			r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data), r.Body))
		}
		mux.ServeHTTP(w, r.WithContext(context.WithValue(ctx, principal{}, user)))
	})
}

var errInvalid = errors.New("invalid request")
var errCursor = errors.New("bad cursor")

func problem(w http.ResponseWriter, n int, code gen.ProblemCode) {
	writeProblem(w, n, code, nil)
}
func writeProblem(w http.ResponseWriter, n int, code gen.ProblemCode, provider *string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(n)
	_ = json.NewEncoder(w).Encode(gen.Problem{Provider: provider, Status: int32(n), Code: code, Detail: strings.ReplaceAll(string(code), "_", " ")})
}
func fail(w http.ResponseWriter, e error) {
	var pg *pgconn.PgError
	var warning *warning
	var refusal accounts.InvitationError
	switch {
	case errors.Is(e, accounts.ErrUnauthorized):
		problem(w, 401, "unauthorized")
	case errors.Is(e, accounts.ErrLimited):
		problem(w, 429, "forbidden")
	case errors.Is(e, accounts.ErrConflict), errors.As(e, &pg) && (pg.Code == "55P03" || pg.Code == "CC002"):
		problem(w, 409, "conflict")
	case errors.Is(e, accounts.ErrForbidden), errors.Is(e, accounts.ErrFreshAuthenticationRequired), errors.As(e, &refusal):
		problem(w, 403, "forbidden")
	case errors.Is(e, errLastOwner):
		problem(w, 409, "last_owner")
	case errors.Is(e, errForbidden):
		problem(w, 403, "forbidden")
	case errors.Is(e, pgx.ErrNoRows):
		problem(w, 404, "not_found")
	case errors.As(e, &warning):
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(409)
		_ = json.NewEncoder(w).Encode(gen.Problem{Status: 409, Code: "reservation_conflict", Detail: "Review the conflicts before confirming.", Review: &warning.review})
	case errors.Is(e, inventory.ErrMove):
		problem(w, 409, "invalid_move")
	case errors.Is(e, inventory.ErrStaleMove):
		problem(w, 409, "stale_move")
	case errors.Is(e, inventory.ErrReuse):
		problem(w, 409, "reused_id")
	case errors.Is(e, inventory.ErrOutstanding):
		problem(w, 409, "outstanding")
	case errors.As(e, &pg) && pg.Code == "23505":
		problem(w, 409, "conflict")

	case errors.Is(e, errSource):
		problem(w, 503, "source_unavailable")
	case errors.Is(e, errRetry):
		problem(w, 409, "retry_unavailable")
	case errors.Is(e, errQuote):
		problem(w, 400, "invalid_quote")
	case errors.As(e, &pg) && pg.ConstraintName == "rental_price":
		problem(w, 400, "invalid_request")
	case errors.Is(e, errStale):
		problem(w, 409, "stale_job")
	case errors.Is(e, inventory.ErrPick):
		problem(w, 400, "invalid_pick")
	case errors.Is(e, errInvalid), errors.Is(e, inventory.ErrPlan):
		problem(w, 400, "invalid_request")
	case errors.Is(e, errCursor):
		problem(w, 400, "invalid_cursor")
	case errors.Is(e, inventory.ErrQuantity):
		problem(w, 400, "invalid_quantity")
	case errors.Is(e, inventory.ErrNegative):
		problem(w, 409, "insufficient_stock")
	case errors.Is(e, inventory.ErrTracking):
		problem(w, 409, "wrong_tracking")
	case errors.Is(e, inventory.ErrArchived):
		problem(w, 409, "archived")
	case errors.As(e, &pg) && pg.Code == "23503":
		problem(w, 409, "conflict")
	default:
		problem(w, 500, "internal_error")
	}
}

type permission int

const (
	self permission = iota + 1
	view
	equipment
	editJob
	manage
	revoke
	leave
)

var errForbidden = errors.New("forbidden")

func permits(action permission, role string) bool {
	if action == leave {
		return gen.Role(role).Valid()
	}
	switch role {
	case "owner":
		return action == view || action == equipment || action == editJob || action == manage || action == revoke
	case "warehouse":
		return action == view || action == equipment || action == editJob
	case "office":
		return action == view || action == editJob
	case "read_only":
		return action == view
	}
	return false
}
func (s server) do(w http.ResponseWriter, r *http.Request, b *uuid.UUID, action permission, fn func(*q.Queries, string) (any, error)) {
	result, e := s.transaction(r, b, action, fn)
	respond(w, result, e)
}

func (s server) transaction(r *http.Request, b *uuid.UUID, action permission, fn func(*q.Queries, string) (any, error)) (any, error) {
	ctx := r.Context()
	var result any
	e := db.InUserTx(ctx, s.pool, person(r).ID, func(tx *q.Queries) error {
		var role string
		var err error
		if b != nil {
			if action != view && action != revoke {
				if _, err = tx.LockBusiness(ctx, *b); err != nil {
					return err
				}
			}
			role, err = tx.Business(ctx, *b)
			if err != nil {
				return err
			}
			if !permits(action, role) {
				return errForbidden
			}
		} else if action != self {
			return errForbidden
		}
		result, err = fn(tx, role)
		return err
	})
	return result, e
}

func respond(w http.ResponseWriter, result any, e error) {
	if e != nil {
		fail(w, e)
		return
	}
	if after, ok := result.(func() (any, error)); ok {
		result, e = after()
		if e != nil {
			fail(w, e)
			return
		}
	}
	if result == nil {
		w.WriteHeader(204)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
func (s server) CurrentUser(w http.ResponseWriter, r *http.Request) {
	s.do(w, r, nil, self, func(tx *q.Queries, _ string) (any, error) {
		u := person(r)
		name, e := tx.UserName(r.Context(), u.ID)
		if e != nil {
			return nil, e
		}
		rows, e := tx.Businesses(r.Context())
		return map[string]any{"businesses": rows, "id": u.ID, "email": u.Email, "name": name}, e
	})
}
