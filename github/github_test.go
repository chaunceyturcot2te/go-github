package github

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCheckResponse_abuseRateLimit_retryAfter(t *testing.T) {
	// 1. Integer seconds
	res := &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     http.Header{"Retry-After": []string{"60"}},
		Request:    &http.Request{Method: http.MethodGet},
		Body:       io.NopCloser(strings.NewReader(`{"message": "You have triggered an abuse detection mechanism."}`)),
	}
	err := CheckResponse(res)
	abuseErr, ok := err.(*AbuseRateLimitError)
	if !ok {
		t.Fatalf("Expected AbuseRateLimitError, got %T", err)
	}
	if abuseErr.RetryAfter == nil {
		t.Fatal("Expected RetryAfter to be set, got nil")
	}
	if *abuseErr.RetryAfter != 60*time.Second {
		t.Errorf("Expected RetryAfter to be 60s, got %v", *abuseErr.RetryAfter)
	}

	// 2. HTTP-date
	futureTime := time.Now().Add(5 * time.Minute).UTC()
	dateStr := futureTime.Format(time.RFC1123)
	res = &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     http.Header{"Retry-After": []string{dateStr}},
		Request:    &http.Request{Method: http.MethodGet},
		Body:       io.NopCloser(strings.NewReader(`{"message": "You have triggered an abuse detection mechanism."}`)),
	}
	err = CheckResponse(res)
	abuseErr, ok = err.(*AbuseRateLimitError)
	if !ok {
		t.Fatalf("Expected AbuseRateLimitError, got %T", err)
	}
	if abuseErr.RetryAfter == nil {
		t.Fatal("Expected RetryAfter to be set, got nil")
	}
	// Since time.Until is relative, we check if it's approximately 5 minutes (e.g. between 4m50s and 5m10s)
	diff := *abuseErr.RetryAfter - 5*time.Minute
	if diff < -10*time.Second || diff > 10*time.Second {
		t.Errorf("Expected RetryAfter to be approximately 5m, got %v", *abuseErr.RetryAfter)
	}

	// 3. Missing/Invalid
	res = &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     http.Header{"Retry-After": []string{"invalid"}},
		Request:    &http.Request{Method: http.MethodGet},
		Body:       io.NopCloser(strings.NewReader(`{"message": "You have triggered an abuse detection mechanism."}`)),
	}
	err = CheckResponse(res)
	abuseErr, ok = err.(*AbuseRateLimitError)
	if !ok {
		t.Fatalf("Expected AbuseRateLimitError, got %T", err)
	}
	if abuseErr.RetryAfter != nil {
		t.Errorf("Expected RetryAfter to be nil for invalid header, got %v", *abuseErr.RetryAfter)
	}
}