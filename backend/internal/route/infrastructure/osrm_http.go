package infrastructure

import (
	"net/http"
	"time"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
)

// NewOSRMHTTPClient builds an HTTP client for OSRM with timeout from config.
func NewOSRMHTTPClient(cfg *config.Config) *http.Client {
	timeout := time.Duration(cfg.OSRMTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &http.Client{Timeout: timeout}
}

// osrmDoGET performs GET with retries on 5xx or transport errors (not on 4xx).
func osrmDoGET(client *http.Client, maxRetries int, req *http.Request) (*http.Response, error) {
	if maxRetries < 0 {
		maxRetries = 0
	}
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 && req.Body != nil {
			break
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode < 500 {
			return resp, nil
		}
		_ = resp.Body.Close()
		lastErr = &osrmHTTPStatusError{code: resp.StatusCode}
	}
	if lastErr == nil {
		lastErr = &osrmHTTPStatusError{code: 503}
	}
	return nil, lastErr
}

type osrmHTTPStatusError struct {
	code int
}

func (e *osrmHTTPStatusError) Error() string {
	return "OSRM status " + http.StatusText(e.code)
}
