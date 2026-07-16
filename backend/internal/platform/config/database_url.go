package config

import (
	"net/url"
	"strings"
)

// NormalizeDatabaseURLForPgx acrescenta sslmode=disable quando a ligação é a um
// host típico de desenvolvimento local e sslmode não está definido.
//
// O driver pgx v5 tende a negociar SSL; o PostGIS/Postgres do docker-compose não
// serve TLS na 5432 → "tls error: EOF" / "unexpected EOF" sem este parâmetro.
func NormalizeDatabaseURLForPgx(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return raw
	}
	if strings.Contains(strings.ToLower(u.RawQuery), "sslmode=") {
		return raw
	}
	host := strings.ToLower(u.Hostname())
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if !local {
		return raw
	}
	q := u.Query()
	if q.Get("sslmode") != "" {
		return raw
	}
	q.Set("sslmode", "disable")
	u.RawQuery = q.Encode()
	return u.String()
}
