package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const maxResponseBytes = 10 << 20 // 10 MiB safety cap

// UpstreamError represents a failure calling a downstream microservice.
type UpstreamError struct {
	Service    string
	StatusCode int
	Errors     []string
	Err        error
}

func (e *UpstreamError) Error() string {
	if e.StatusCode > 0 {
		if len(e.Errors) > 0 {
			return fmt.Sprintf("%s returned status %d: %s", e.Service, e.StatusCode, strings.Join(e.Errors, "; "))
		}
		return fmt.Sprintf("%s returned status %d", e.Service, e.StatusCode)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s request failed: %v", e.Service, e.Err)
	}
	return fmt.Sprintf("%s request failed", e.Service)
}

func (e *UpstreamError) Unwrap() error {
	return e.Err
}

// IsNotFound reports whether err is a 404 UpstreamError.
func IsNotFound(err error) bool {
	var uerr *UpstreamError
	return errors.As(err, &uerr) && uerr.StatusCode == http.StatusNotFound
}

// NewHTTPClient builds an HTTP client with sensible connection pooling and timeout settings.
func NewHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 20,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

// parseErrorPayload extracts error strings from downstream JSON error responses.
// Supports both {"errors": "msg"} (as returned by listing_service.py GET)
// and {"errors": ["msg1", "msg2"]} (as returned by POST endpoints and user-service).
func parseErrorPayload(body []byte) []string {
	var raw struct {
		Errors json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal(body, &raw); err != nil || len(raw.Errors) == 0 {
		return nil
	}

	var list []string
	if err := json.Unmarshal(raw.Errors, &list); err == nil && len(list) > 0 {
		return list
	}

	var single string
	if err := json.Unmarshal(raw.Errors, &single); err == nil && single != "" {
		return []string{single}
	}

	return nil
}
