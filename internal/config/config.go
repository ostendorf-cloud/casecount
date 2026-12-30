// SPDX-License-Identifier: Elastic-2.0
// Package config validates settings before a server starts.
package config

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"log/slog"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"
)

type Secret string

func (Secret) String() string { return "[redacted]" }

type Connection struct {
	Local      uuid.UUID `json:"local"`
	Server     string    `json:"server"`
	Business   uuid.UUID `json:"business"`
	Credential Secret    `json:"credential"`
}

func connections(raw Secret) (map[uuid.UUID]Connection, error) {
	var entries []Connection
	invalid := errors.New("invalid Solobill settings")
	if json.Unmarshal([]byte(raw), &entries) != nil || len(entries) == 0 {
		return nil, invalid
	}
	out := map[uuid.UUID]Connection{}
	for _, c := range entries {
		u, e := url.Parse(c.Server)
		if e != nil || !valid(u) || u.Path != "" || c.Server != u.Scheme+"://"+u.Host || c.Local == uuid.Nil || c.Business == uuid.Nil || out[c.Local].Server != "" || c.Credential == "" || strings.IndexFunc(string(c.Credential), func(r rune) bool { return r <= 32 || r >= 127 }) >= 0 {
			return nil, invalid
		}
		out[c.Local] = c
	}
	return out, nil
}

type Config struct {
	Solobill                                                                 map[uuid.UUID]Connection
	Public, Issuer, Provider, Client, Listen, Metrics, ProxyHeader, Business string
	Database, AccountDB, MigrationDB, ClientSecret                           Secret
	OwnerEmail                                                               string
	Hosts                                                                    []string
	Timeout, Drain                                                           time.Duration
	Level                                                                    slog.Level
	Local                                                                    bool
}

func Value(key, fallback string) string {
	if v := os.Getenv("CASECOUNT_" + key); v != "" {
		return v
	}
	return fallback
}
func ReadSecret(key string) (Secret, error) {
	value, file := Value(key, ""), Value(key+"_FILE", "")
	if file != "" {
		if value != "" {
			return "", errors.New("set only one source for " + key)
		}
		data, e := os.ReadFile(file)
		if e != nil {
			return "", errors.New("cannot read " + key)
		}
		value = strings.TrimSpace(string(data))
	}
	if value == "" {
		return "", errors.New("missing " + key)
	}
	return Secret(value), nil
}
func loop(u *url.URL) bool {
	return u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
}
func valid(u *url.URL) bool {
	return u != nil && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && (u.Scheme == "https" || u.Scheme == "http" && loop(u))
}
func list(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, strings.ToLower(v))
		}
	}
	return out
}
func Load(migrate bool) (Config, error) {
	var c Config
	var e error
	if migrate {
		c.Business = strings.TrimSpace(Value("BUSINESS_NAME", ""))
		if c.Business == "" {
			return c, errors.New("missing business name")
		}
		raw := strings.TrimSpace(Value("OWNER_EMAIL", ""))
		for _, r := range raw {
			if r > unicode.MaxASCII && unicode.ToLower(r) <= unicode.MaxASCII {
				return c, errors.New("invalid owner email")
			}
		}
		c.OwnerEmail = strings.ToLower(raw)
		_, domain, _ := strings.Cut(c.OwnerEmail, "@")
		a, err := mail.ParseAddress(c.OwnerEmail)
		if err != nil || len(c.OwnerEmail) > 254 || a.Address != c.OwnerEmail || !strings.Contains(domain, ".") || strings.ContainsAny(c.OwnerEmail, ", <>") {
			return c, errors.New("invalid owner email")
		}
		c.MigrationDB, e = ReadSecret("MIGRATE_DATABASE_URL")
		return c, e
	}
	c.Public = Value("PUBLIC_URL", "")
	c.Issuer = Value("OIDC_ISSUER", "")
	origin, e := url.Parse(c.Public)
	if e != nil || !valid(origin) || origin.Path != "" {
		return c, errors.New("invalid public origin")
	}
	c.Local = loop(origin)
	issuer, e := url.Parse(c.Issuer)
	if e != nil || !valid(issuer) || issuer.Scheme == "http" && !c.Local {
		return c, errors.New("invalid issuer")
	}
	c.Hosts = list(Value("ALLOWED_HOSTS", origin.Host))

	c.Client = Value("OIDC_CLIENT_ID", "")
	c.Provider = Value("OIDC_NAME", "Keycloak")
	if len(c.Hosts) == 0 || c.Client == "" {
		return c, errors.New("missing hosts or client ID")
	}
	if c.ClientSecret, e = ReadSecret("OIDC_CLIENT_SECRET"); e != nil {
		return c, e
	}
	if c.Database, e = ReadSecret("DATABASE_URL"); e != nil {
		return c, e
	}
	if c.AccountDB, e = ReadSecret("ACCOUNTS_DATABASE_URL"); e != nil {
		return c, e
	}
	c.Listen = Value("LISTEN_ADDR", ":8080")
	c.Metrics = Value("METRICS_ADDR", ":9090")
	c.ProxyHeader = Value("TRUSTED_PROXY_HEADER", "")
	if e = c.Level.UnmarshalText([]byte(Value("LOG_LEVEL", "info"))); e != nil {
		return c, errors.New("invalid log level")
	}
	c.Timeout, e = time.ParseDuration(Value("SHUTDOWN_TIMEOUT", "15s"))
	if e != nil || c.Timeout <= 0 {
		return c, errors.New("invalid shutdown timeout")
	}
	c.Drain, e = time.ParseDuration(Value("SHUTDOWN_DRAIN_DELAY", "0s"))
	if e != nil || c.Drain < 0 {
		return c, errors.New("invalid drain delay")
	}
	if os.Getenv("CASECOUNT_SOLOBILL") != "" || os.Getenv("CASECOUNT_SOLOBILL_FILE") != "" {
		raw, err := ReadSecret("SOLOBILL")
		if err != nil {
			return c, err
		}
		c.Solobill, e = connections(raw)
	}
	return c, e
}
