// SPDX-License-Identifier: Elastic-2.0
package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostendorf-cloud/casecount/internal/auth"
	"github.com/ostendorf-cloud/casecount/internal/config"
	"github.com/ostendorf-cloud/casecount/internal/db"
	"github.com/ostendorf-cloud/casecount/internal/httpserver"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) != 2 || run(ctx, os.Args[1]) != nil {
		slog.ErrorContext(ctx, "casecount command failed", "usage", "casecount serve|migrate|healthcheck|version")
		os.Exit(1)
	}
}
func run(ctx context.Context, cmd string) error {
	switch cmd {
	case "version", "--version":
		fmt.Println(version)
		return nil
	case "healthcheck":
		_, port, e := net.SplitHostPort(config.Value("LISTEN_ADDR", ":8080"))
		if e != nil {
			return e
		}
		req, e := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+port+"/readyz", nil)
		if e != nil {
			return e
		}
		public, e := url.Parse(config.Value("PUBLIC_URL", ""))
		if e != nil {
			return e
		}
		req.Host = strings.TrimSpace(strings.Split(config.Value("ALLOWED_HOSTS", public.Host), ",")[0])
		res, e := (&http.Client{Timeout: 3 * time.Second}).Do(req)
		if e != nil {
			return e
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode != 200 {
			return errors.New("unavailable")
		}
		return nil
	case "serve", "migrate":
	default:
		return errors.New("unknown command")
	}
	c, e := config.Load(cmd == "migrate")
	if e != nil {
		slog.ErrorContext(ctx, "settings", "error", e)
		return e
	}
	if cmd == "migrate" {
		p, e := pgxpool.New(ctx, string(c.MigrationDB))
		if e != nil {
			return e
		}
		defer p.Close()
		return db.Migrate(ctx, p, c.Business, c.OwnerEmail, false)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: c.Level})))
	app, e := pgxpool.New(ctx, string(c.Database))
	if e != nil {
		return e
	}
	defer app.Close()
	a, e := pgxpool.New(ctx, string(c.AccountDB))
	if e != nil {
		return e
	}
	defer a.Close()
	if e = db.CheckRole(ctx, app, "casecount_app"); e != nil {
		return e
	}
	if e = db.CheckRole(ctx, a, "casecount_accounts"); e != nil {
		return e
	}
	start, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	service, e := auth.New(start, c, app, a)
	if e != nil {
		return e
	}
	worker, stop := context.WithCancel(ctx)
	finished := make(chan struct{})
	defer func() { stop(); <-finished }()
	go func() {
		defer close(finished)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			if err := service.Cleanup(worker); err != nil && worker.Err() == nil {
				slog.ErrorContext(worker, "pending account cleanup failed")
			}
			select {
			case <-worker.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	metrics := http.NewServeMux()
	metrics.Handle("GET /metrics", promhttp.Handler())
	api := httpserver.New(c, app, a, service)
	servers := []*http.Server{{Addr: c.Listen, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/readyz" && ctx.Err() != nil {
			w.WriteHeader(503)
			return
		}
		api.ServeHTTP(w, r)
	})}, {Addr: c.Metrics, Handler: metrics}}
	ch := make(chan error, 2)
	for _, srv := range servers {
		srv.ReadHeaderTimeout = 5 * time.Second
		srv.ReadTimeout = 20 * time.Second
		srv.WriteTimeout = 30 * time.Second
		srv.IdleTimeout = time.Minute
		go func() { ch <- srv.ListenAndServe() }()
	}
	select {
	case e = <-ch:
	case <-ctx.Done():
		time.Sleep(c.Drain)
	}
	end, done := context.WithTimeout(context.Background(), c.Timeout)
	defer done()
	for _, srv := range servers {
		e = errors.Join(e, srv.Shutdown(end))
	}
	return e
}
