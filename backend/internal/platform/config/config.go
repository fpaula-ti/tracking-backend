package config

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

// Config holds all runtime configuration loaded from environment variables.
// Use Load() at startup; pass *Config down via dependency injection.
type Config struct {
	// Server
	Port        string
	Environment string // "development" | "staging" | "production"

	// PostgreSQL
	DatabaseURL string

	// TelemetryMinPointIntervalMs minimum gap between ACCEPTED ingest points per (tenant, vehicle),
	// using device recorded_at (RN-11.7). Default 9000 aligns with nominal ~10s with −10% margin (9–11 s).
	TelemetryMinPointIntervalMs int
	// TelemetryRetentionMonths grace window for dropping empty monthly partitions (archiver owns data retention).
	TelemetryRetentionMonths int

	// MonitoringStaleGPSSeconds defines max age for last GPS accepted as fresh (RN-10.1, module 10).
	MonitoringStaleGPSSeconds int
	// MonitoringStreamIntervalSec tick interval for SSE live-stream snapshots (RN-10.6).
	MonitoringStreamIntervalSec int

	// JWT (backend-signed tokens for drivers and passengers)
	// JWTSigningKeys holds current/previous HMAC secrets for backend-issued JWTs.
	// Required in all environments; loaded from JWT_SIGNING_KEYS_JSON (preferred) or JWT_SIGNING_KEY (legacy).
	JWTSigningKeys JWTSigningKeys

	// AWS Cognito (office/admin users — module 02)
	// Leave empty in local dev; backend falls back to HMAC-only validation.
	CognitoUserPoolID string
	CognitoClientID   string

	// AWS
	AWSRegion      string
	AWSEndpointURL string // optional — LocalStack (e.g. http://localhost:4566)

	// External services
	OSRMBaseURL       string // routing engine (module 08)
	OSRMTimeoutSec    int
	OSRMMaxRetries    int
	GoogleMapsAPIKey  string // Geocoding API (module 07 pickup address)

	// HTTP security — docs/10-seguranca.md §8.3
	// AllowedOrigins is an explicit allowlist for CORS; never "*" in production.
	AllowedOrigins []string

	// Observability — structured logging (docs/arquitetura/observabilidade.md)
	LogLevel      string  // LOG_LEVEL: debug|info|warn|error (default info)
	LogSampleRate float64 // LOG_SAMPLE_RATE: INFO sampling in production, 0..1 (default 0.05)

	// OpenTelemetry traces (optional — empty endpoint disables export)
	OTELExporterOTLPEndpoint string
	OTELServiceName            string
	OTELTracesSamplerArg       float64
}

type JWTSigningKeys struct {
	Current  string
	Previous string
}

// Load reads configuration from environment variables.
// Calls log.Fatal for required variables that are not set.
func Load() *Config {
	env := getEnv("ENV", "development")
	return &Config{
		Port:                        getEnv("PORT", "8080"),
		Environment:                 env,
		DatabaseURL:                 NormalizeDatabaseURLForPgx(mustEnv("DATABASE_URL")),
		TelemetryMinPointIntervalMs: parseTelemetryMinPointIntervalMs(),
		TelemetryRetentionMonths:    parseTelemetryRetentionMonths(),
		MonitoringStaleGPSSeconds:   parseMonitoringStaleGPSSecs(),
		MonitoringStreamIntervalSec:   parseMonitoringStreamIntervalSec(),
		JWTSigningKeys:              mustJWTSigningKeys(env),
		CognitoUserPoolID:           getEnv("COGNITO_USER_POOL_ID", ""),
		CognitoClientID:             getEnv("COGNITO_CLIENT_ID", ""),
		AWSRegion:                   getEnv("AWS_REGION", "us-east-1"),
		AWSEndpointURL:              trimTrailingInlineComment(getEnv("AWS_ENDPOINT_URL", "")),
		OSRMBaseURL:                 defaultOSRMBaseURL(env),
		OSRMTimeoutSec:              parseOSRMTimeoutSec(),
		OSRMMaxRetries:              parseOSRMMaxRetries(),
		GoogleMapsAPIKey:            getEnv("GOOGLE_MAPS_API_KEY", ""),
		AllowedOrigins:              parseAllowedOrigins(env),
		LogLevel:                    getEnv("LOG_LEVEL", "info"),
		LogSampleRate:               parseLogSampleRate(),
		OTELExporterOTLPEndpoint:    trimTrailingInlineComment(getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "")),
		OTELServiceName:             getEnv("OTEL_SERVICE_NAME", "tracking-api"),
		OTELTracesSamplerArg:        parseOTELTracesSamplerArg(env),
	}
}

// IsProduction reports whether the current environment is production.
func (c *Config) IsProduction() bool {
	return strings.EqualFold(c.Environment, "production")
}

// IsDevelopment reports whether the current environment is local development (ENV=development).
func (c *Config) IsDevelopment() bool {
	return strings.EqualFold(c.Environment, "development")
}

func mustJWTSigningKeys(env string) JWTSigningKeys {
	// Preferred: JSON blob to support kid rotation:
	//   JWT_SIGNING_KEYS_JSON={"current":"...","previous":"..."}
	if raw := strings.TrimSpace(os.Getenv("JWT_SIGNING_KEYS_JSON")); raw != "" {
		var parsed struct {
			Current  string `json:"current"`
			Previous string `json:"previous"`
		}
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			log.Fatalf("JWT_SIGNING_KEYS_JSON invalid JSON: %v", err)
		}
		keys := JWTSigningKeys{Current: strings.TrimSpace(parsed.Current), Previous: strings.TrimSpace(parsed.Previous)}
		if err := validateJWTSigningKeys(keys); err != nil {
			log.Fatalf("JWT signing keys invalid: %v", err)
		}
		return keys
	}

	// Legacy: single key (no rotation).
	key := strings.TrimSpace(mustEnv("JWT_SIGNING_KEY"))
	keys := JWTSigningKeys{Current: key}
	if err := validateJWTSigningKeys(keys); err != nil {
		log.Fatalf("JWT signing keys invalid: %v", err)
	}
	return keys
}

func validateJWTSigningKeys(keys JWTSigningKeys) error {
	if keys.Current == "" {
		return fmt.Errorf("JWT signing key is required (set JWT_SIGNING_KEYS_JSON or JWT_SIGNING_KEY)")
	}
	if keys.Current == "replace-with-actual-key" || keys.Current == "changeme" {
		return fmt.Errorf("JWT signing key must not be a placeholder value")
	}
	if keys.Previous != "" && (keys.Previous == "replace-with-actual-key" || keys.Previous == "changeme") {
		return fmt.Errorf("JWT previous signing key must not be a placeholder value")
	}
	if keys.Previous != "" && keys.Previous == keys.Current {
		return fmt.Errorf("JWT previous signing key must differ from current")
	}
	return nil
}

// CognitoIssuer returns the expected `iss` claim for tokens issued by the
// configured Cognito user pool, or empty when Cognito is not configured.
func (c *Config) CognitoIssuer() string {
	if c.CognitoUserPoolID == "" || c.AWSRegion == "" {
		return ""
	}
	return fmt.Sprintf("https://cognito-idp.%s.amazonaws.com/%s", c.AWSRegion, c.CognitoUserPoolID)
}

// CognitoJWKSURL returns the JWKS endpoint for the configured Cognito user pool,
// or empty when Cognito is not configured.
func (c *Config) CognitoJWKSURL() string {
	iss := c.CognitoIssuer()
	if iss == "" {
		return ""
	}
	return iss + "/.well-known/jwks.json"
}

// parseAllowedOrigins reads CORS_ALLOWED_ORIGINS as a comma-separated allowlist.
// In non-production, falls back to common localhost dev origins when unset.
// In production, aborts if the allowlist is missing or contains a wildcard.
func parseAllowedOrigins(env string) []string {
	raw := os.Getenv("CORS_ALLOWED_ORIGINS")
	prod := strings.EqualFold(env, "production")

	if raw == "" {
		if prod {
			log.Fatalf("CORS_ALLOWED_ORIGINS must be set in production (docs/10-seguranca.md §8.3)")
		}
		return []string{
			"http://localhost:3000",
			"http://localhost:5173",
			"http://127.0.0.1:3000",
			"http://127.0.0.1:5173",
		}
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		o := strings.TrimSpace(p)
		if o == "" {
			continue
		}
		if o == "*" && prod {
			log.Fatalf("CORS_ALLOWED_ORIGINS wildcard not allowed in production")
		}
		out = append(out, o)
	}
	if len(out) == 0 && prod {
		log.Fatalf("CORS_ALLOWED_ORIGINS must contain at least one origin in production")
	}
	return out
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("required environment variable %q is not set", key)
	}
	return v
}

func parseTelemetryMinPointIntervalMs() int {
	raw := strings.TrimSpace(getEnv("TELEMETRY_MIN_POINT_INTERVAL_MS", "9000"))
	v, err := strconv.Atoi(raw)
	if err != nil {
		log.Fatalf("TELEMETRY_MIN_POINT_INTERVAL_MS: invalid integer: %v", err)
	}
	const minMs, maxMs = 1000, 120_000 // 1s … 120s
	if v < minMs || v > maxMs {
		log.Fatalf("TELEMETRY_MIN_POINT_INTERVAL_MS=%d outside [%d,%d]", v, minMs, maxMs)
	}
	return v
}

func defaultOSRMBaseURL(env string) string {
	if v := strings.TrimSpace(os.Getenv("OSRM_BASE_URL")); v != "" {
		return v
	}
	if strings.EqualFold(env, "development") {
		return "http://localhost:5000"
	}
	return "http://router.project-osrm.org"
}

func parseOSRMTimeoutSec() int {
	raw := strings.TrimSpace(getEnv("OSRM_TIMEOUT_SEC", "30"))
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 || v > 300 {
		return 30
	}
	return v
}

func parseOSRMMaxRetries() int {
	raw := strings.TrimSpace(getEnv("OSRM_MAX_RETRIES", "1"))
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 || v > 5 {
		return 1
	}
	return v
}

func parseMonitoringStaleGPSSecs() int {
	raw := strings.TrimSpace(getEnv("MONITORING_STALE_GPS_SEC", "120"))
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 || v > 86400 {
		return 120
	}
	return v
}

func parseTelemetryRetentionMonths() int {
	raw := strings.TrimSpace(getEnv("TELEMETRY_RETENTION_MONTHS", "6"))
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 || v > 120 {
		return 6
	}
	return v
}

func parseMonitoringStreamIntervalSec() int {
	raw := strings.TrimSpace(getEnv("MONITORING_STREAM_INTERVAL_SEC", "10"))
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 || v > 300 {
		return 10
	}
	return v
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// trimTrailingInlineComment removes a trailing " # ..." suffix.
// os.Getenv does not parse shell/.env comments; copying .env.example lines such as
//   DYNAMODB_ENDPOINT=http://localhost:8000   # note
// leaves the comment inside the value and breaks AWS SDK URL parsing.
func trimTrailingInlineComment(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.Index(v, " #"); i >= 0 {
		return strings.TrimSpace(v[:i])
	}
	return v
}

func parseOTELTracesSamplerArg(env string) float64 {
	defaultRatio := 1.0
	if strings.EqualFold(env, "production") {
		defaultRatio = 0.05
	}
	raw := strings.TrimSpace(getEnv("OTEL_TRACES_SAMPLER_ARG", fmt.Sprintf("%g", defaultRatio)))
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		log.Fatalf("OTEL_TRACES_SAMPLER_ARG: invalid float: %v", err)
	}
	if v < 0 || v > 1 {
		log.Fatalf("OTEL_TRACES_SAMPLER_ARG=%v outside [0,1]", v)
	}
	return v
}

func parseLogSampleRate() float64 {
	raw := strings.TrimSpace(getEnv("LOG_SAMPLE_RATE", "0.05"))
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		log.Fatalf("LOG_SAMPLE_RATE: invalid float: %v", err)
	}
	if v < 0 || v > 1 {
		log.Fatalf("LOG_SAMPLE_RATE=%v outside [0,1]", v)
	}
	return v
}
