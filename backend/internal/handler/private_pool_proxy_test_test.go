package handler

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestSanitizePrivatePoolProxyTestResultHidesFailureDetails(t *testing.T) {
	result := &service.ProxyTestResult{
		Success:     false,
		Message:     "proxy connection failed: http://user:secret@proxy.example:8080",
		LatencyMs:   42,
		IPAddress:   "203.0.113.10",
		City:        "Example City",
		Region:      "Example Region",
		Country:     "Example Country",
		CountryCode: "EX",
	}

	got := sanitizePrivatePoolProxyTestResult(result)
	if got.Message != "Proxy test failed" {
		t.Fatalf("failure message = %q, want generic message", got.Message)
	}
	if got.IPAddress != "" || got.City != "" || got.Region != "" || got.Country != "" || got.CountryCode != "" {
		t.Fatalf("failure result leaked exit information: %+v", got)
	}
	if got.LatencyMs != 42 {
		t.Fatalf("latency = %d, want 42", got.LatencyMs)
	}
	if result.Message == got.Message {
		t.Fatal("sanitizer unexpectedly mutated the shared admin service result")
	}
}

func TestSanitizePrivatePoolProxyTestResultPreservesSuccess(t *testing.T) {
	result := &service.ProxyTestResult{
		Success:     true,
		Message:     "Proxy is accessible",
		LatencyMs:   42,
		IPAddress:   "203.0.113.10",
		City:        "Example City",
		Region:      "Example Region",
		Country:     "Example Country",
		CountryCode: "EX",
	}

	got := sanitizePrivatePoolProxyTestResult(result)
	if *got != *result {
		t.Fatalf("successful result changed: got %+v, want %+v", got, result)
	}
}
