package api

import (
	"fmt"
	"strings"
)

// ErrorKind classifies API errors for retry/key-rotation decisions.
type ErrorKind int

const (
	ErrRetryable    ErrorKind = iota // connection error, timeout, 5xx
	ErrKeyQuota                      // 429 / "quota" in response
	ErrKeyInvalid                    // 401, 403
	ErrBadRequest                    // 422, 400 — do not retry
	ErrUnknown                       // anything else
)

// APIError carries structured error info.
type APIError struct {
	Kind       ErrorKind
	StatusCode int
	Message    string
	Err        error // underlying error (network, etc.)
}

func (e *APIError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("api error (kind=%d, status=%d): %s: %v", e.Kind, e.StatusCode, e.Message, e.Err)
	}
	return fmt.Sprintf("api error (kind=%d, status=%d): %s", e.Kind, e.StatusCode, e.Message)
}

func (e *APIError) Unwrap() error { return e.Err }

// ClassifyHTTPError determines ErrorKind from status code and body.
func ClassifyHTTPError(statusCode int, body string) *APIError {
	msg := body
	if len(msg) > 200 {
		msg = msg[:200] + "..."
	}

	switch {
	case statusCode == 401:
		return &APIError{Kind: ErrKeyInvalid, StatusCode: statusCode, Message: msg}
	case statusCode == 403:
		// Distinguish Cloudflare WAF block (retryable) from actual auth error (key invalid).
		// Cloudflare returns HTML with "Just a moment" or "Attention Required".
		// Real ElevenLabs 403 returns JSON with {"detail": ...}.
		lower := strings.ToLower(body)
		if strings.Contains(lower, "cloudflare") || strings.Contains(lower, "just a moment") ||
			strings.Contains(lower, "<!doctype html>") || strings.Contains(lower, "attention required") {
			return &APIError{Kind: ErrRetryable, StatusCode: statusCode, Message: "Cloudflare block (403) — try using a proxy"}
		}
		return &APIError{Kind: ErrKeyInvalid, StatusCode: statusCode, Message: msg}
	case statusCode == 429:
		return &APIError{Kind: ErrKeyQuota, StatusCode: statusCode, Message: msg}
	case statusCode == 400 || statusCode == 422:
		return &APIError{Kind: ErrBadRequest, StatusCode: statusCode, Message: msg}
	case statusCode >= 500 && statusCode < 600:
		return &APIError{Kind: ErrRetryable, StatusCode: statusCode, Message: msg}
	default:
		// Check for quota keywords in body.
		lower := strings.ToLower(body)
		if strings.Contains(lower, "quota") || strings.Contains(lower, "limit") {
			return &APIError{Kind: ErrKeyQuota, StatusCode: statusCode, Message: msg}
		}
		return &APIError{Kind: ErrUnknown, StatusCode: statusCode, Message: msg}
	}
}

// ClassifyNetworkError wraps a network/connection error as retryable.
func ClassifyNetworkError(err error) *APIError {
	return &APIError{Kind: ErrRetryable, StatusCode: 0, Message: "network error", Err: err}
}
