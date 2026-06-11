package checker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gopulse/internal/models"
)

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"google.com", "https://google.com"},
		{"http://google.com", "http://google.com"},
		{"https://go.dev", "https://go.dev"},
		{"  cloudflare.com  ", "https://cloudflare.com"},
		{"", ""},
	}

	for _, tc := range tests {
		got := NormalizeURL(tc.input)
		if got != tc.expected {
			t.Errorf("NormalizeURL(%q) = %q; expected %q", tc.input, got, tc.expected)
		}
	}
}

func TestIsValidURL(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"https://google.com", true},
		{"http://github.com", true},
		{"google", false},
		{"http://", false},
		{"https://local", false},
		{"", false},
	}

	for _, tc := range tests {
		normalized := NormalizeURL(tc.input)
		got := IsValidURL(normalized)
		if got != tc.expected {
			t.Errorf("IsValidURL(%q) = %v; expected %v", tc.input, got, tc.expected)
		}
	}
}

func TestCheckURL_SuccessAndFallback(t *testing.T) {
	// 1. Test standard UP (200 OK)
	serverUP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer serverUP.Close()

	res := CheckURL(context.Background(), serverUP.URL, 2*time.Second)
	if res.Status != models.StatusUP || res.HTTPCode != 200 {
		t.Errorf("Expected UP with 200 status code, got Status=%v, Code=%d", res.Status, res.HTTPCode)
	}

	// 2. Test HEAD not allowed fallback to GET
	headAttempts := 0
	getAttempts := 0
	serverFallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			headAttempts++
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Method == http.MethodGet {
			getAttempts++
			w.WriteHeader(http.StatusOK)
			return
		}
	}))
	defer serverFallback.Close()

	resFallback := CheckURL(context.Background(), serverFallback.URL, 2*time.Second)
	if resFallback.Status != models.StatusUP || resFallback.HTTPCode != 200 {
		t.Errorf("Expected fallback success (Status=UP, Code=200), got Status=%v, Code=%d", resFallback.Status, resFallback.HTTPCode)
	}
	if headAttempts != 1 || getAttempts != 1 {
		t.Errorf("Expected 1 HEAD and 1 GET attempt, got HEAD=%d, GET=%d", headAttempts, getAttempts)
	}
}

func TestCheckURL_Timeout(t *testing.T) {
	// Setup slow server simulating a timeout delay
	serverSlow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer serverSlow.Close()

	// Run health check with a short timeout (50ms)
	res := CheckURL(context.Background(), serverSlow.URL, 50*time.Millisecond)
	if res.Status != models.StatusTIMEOUT {
		t.Errorf("Expected StatusTIMEOUT, got %v (Error: %s)", res.Status, res.ErrorMsg)
	}
}
