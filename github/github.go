package github

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// AbuseRateLimitError occurs when GitHub temporarily blocks the user from making more requests.
type AbuseRateLimitError struct {
	Response         *http.Response // HTTP response that caused this error
	Message          string         `json:"message"`           // error message
	DocumentationURL string         `json:"documentation_url"` // URL of documentation
	RetryAfter       *time.Duration // RetryAfter is the duration to wait before retrying.
}

func (e *AbuseRateLimitError) Error() string {
	return fmt.Sprintf("%v %v: %d %s [%s]",
		e.Response.Request.Method, e.Response.Request.URL,
		e.Response.StatusCode, e.Message, e.DocumentationURL)
}

// ErrorResponse reports one or more errors caused by an API request.
type ErrorResponse struct {
	Response         *http.Response // HTTP response that caused this error
	Message          string         `json:"message"`           // error message
	DocumentationURL string         `json:"documentation_url"` // URL of documentation
}

func (r *ErrorResponse) Error() string {
	return fmt.Sprintf("%v %v: %d %s [%s]",
		r.Response.Request.Method, r.Response.Request.URL,
		r.Response.StatusCode, r.Message, r.DocumentationURL)
}

// RateLimitError occurs when GitHub returns a 403 Forbidden response with a rate limit remaining value of 0.
type RateLimitError struct {
	Rate     Rate           // Rate limit information
	Response *http.Response // HTTP response that caused this error
	Message  string         `json:"message"` // error message
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("%v %v: %d %s %s",
		e.Response.Request.Method, e.Response.Request.URL,
		e.Response.StatusCode, e.Message, e.Rate)
}

// Rate represents the rate limit for the current client.
type Rate struct {
	Limit     int       `json:"limit"`
	Remaining int       `json:"remaining"`
	Reset     Timestamp `json:"reset"`
}

func (r Rate) String() string {
	return fmt.Sprintf("Limit: %d, Remaining: %d, Reset: %v", r.Limit, r.Remaining, r.Reset)
}

// Timestamp represents a time.Time that can be unmarshaled from a Unix timestamp or RFC3339.
type Timestamp struct {
	time.Time
}

const (
	headerRateLimit     = "X-RateLimit-Limit"
	headerRateRemaining = "X-RateLimit-Remaining"
	headerRateReset     = "X-RateLimit-Reset"
)

// CheckResponse checks the API response for errors, and returns them if present.
func CheckResponse(r *http.Response) error {
	if c := r.StatusCode; 200 <= c && c <= 299 {
		return nil
	}

	errorResponse := &ErrorResponse{Response: r}
	data, err := io.ReadAll(r.Body)
	if err == nil && data != nil {
		json.Unmarshal(data, errorResponse)
	}

	switch r.StatusCode {
	case http.StatusForbidden:
		// If the user has exceeded a rate limit, GitHub returns a 403 Forbidden
		// response. If the remaining number of requests is 0, then it's a rate limit error.
		if r.Header.Get(headerRateRemaining) == "0" && r.Header.Get(headerRateLimit) != "" {
			return &RateLimitError{
				Rate:     parseRate(r),
				Response: r,
				Message:  errorResponse.Message,
			}
		}
		if strings.HasSuffix(r.Header.Get(headerRateLimit), "secondary-limit") ||
			strings.Contains(errorResponse.Message, "secondary rate limit") ||
			strings.Contains(errorResponse.Message, "abuse") {
			return &AbuseRateLimitError{
				Response:         r,
				Message:          errorResponse.Message,
				DocumentationURL: errorResponse.DocumentationURL,
				RetryAfter:       parseRetryAfter(r),
			}
		}
	}

	return errorResponse
}

func parseRate(r *http.Response) Rate {
	var rate Rate
	if limit := r.Header.Get(headerRateLimit); limit != "" {
		rate.Limit, _ = strconv.Atoi(limit)
	}
	if remaining := r.Header.Get(headerRateRemaining); remaining != "" {
		rate.Remaining, _ = strconv.Atoi(remaining)
	}
	if reset := r.Header.Get(headerRateReset); reset != "" {
		if formattedTime, err := strconv.ParseInt(reset, 10, 64); err == nil {
			rate.Reset = Timestamp{time.Unix(formattedTime, 0)}
		}
	}
	return rate
}

func parseRetryAfter(r *http.Response) *time.Duration {
	if r == nil {
		return nil
	}
	tryAfterStr := r.Header.Get("Retry-After")
	if tryAfterStr == "" {
		return nil
	}

	// 1. Attempt to parse as an integer (seconds)
	if seconds, err := strconv.Atoi(tryAfterStr); err == nil {
		if seconds < 0 {
			return nil
		}
		duration := time.Duration(seconds) * time.Second
		return &duration
	}

	// 2. Attempt to parse as HTTP-date
	if t, err := http.ParseTime(tryAfterStr); err == nil {
		duration := time.Until(t)
		if duration < 0 {
			duration = 0
		}
		return &duration
	}

	return nil
}