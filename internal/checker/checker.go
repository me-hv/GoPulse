package checker

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gopulse/internal/models"
)

// Shared HTTP transport and client to reuse TCP connections and avoid file descriptor exhaustion.
var sharedTransport = &http.Transport{
	MaxIdleConns:        500,
	MaxIdleConnsPerHost: 50,
	IdleConnTimeout:     30 * time.Second,
}

var httpClient = &http.Client{
	Transport: sharedTransport,
}

// NormalizeURL ensures the URL has a scheme (defaults to https://).
func NormalizeURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return "https://" + trimmed
	}
	return trimmed
}

// IsValidURL does structural validation of a normalized URL.
func IsValidURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	// Must have a valid host containing at least one dot.
	return u.Host != "" && strings.Contains(u.Host, ".")
}

// CheckURL checks the status of a URL. It sends a HEAD request first, and falls back to a GET request if needed.
func CheckURL(ctx context.Context, inputURL string, timeout time.Duration) models.CheckResult {
	normalized := NormalizeURL(inputURL)
	res := models.CheckResult{
		InputURL:   inputURL,
		URL:        normalized,
		Status:     models.StatusDOWN,
	}

	if normalized == "" || !IsValidURL(normalized) {
		res.Status = models.StatusINVALID
		return res
	}

	// Create request-specific context with timeout if configured.
	reqCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	startTime := time.Now()

	// 1. Try HEAD request first.
	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, normalized, nil)
	var resp *http.Response
	if err == nil {
		resp, err = httpClient.Do(req)
	}

	// 2. Determine if GET fallback is required.
	useFallback := false
	if err != nil {
		// Only fallback if the context hasn't timed out or been canceled.
		if reqCtx.Err() == nil {
			useFallback = true
		}
	} else if resp != nil {
		// Fallback to GET if HEAD was not allowed, forbidden, or errored.
		if resp.StatusCode >= 400 {
			useFallback = true
		}
		resp.Body.Close()
	}

	// 3. Fallback to GET request if needed.
	if useFallback && reqCtx.Err() == nil {
		req, err = http.NewRequestWithContext(reqCtx, http.MethodGet, normalized, nil)
		if err == nil {
			resp, err = httpClient.Do(req)
		}
	}

	duration := time.Since(startTime)
	res.ResponseTime = duration
	res.ResponseTimeMS = duration.Milliseconds()

	if err != nil {
		// Differentiate timeout vs connection failure.
		if reqCtx.Err() == context.DeadlineExceeded || strings.Contains(err.Error(), "timeout") || strings.Contains(err.Error(), "Client.Timeout exceeded") || strings.Contains(err.Error(), "deadline exceeded") {
			res.Status = models.StatusTIMEOUT
		} else {
			res.Status = models.StatusDOWN
		}
		res.ErrorMsg = err.Error()
		return res
	}

	if resp != nil {
		defer resp.Body.Close()
		res.HTTPCode = resp.StatusCode
		if resp.StatusCode >= 200 && resp.StatusCode <= 399 {
			res.Status = models.StatusUP
		} else {
			res.Status = models.StatusDOWN
		}
	}

	return res
}
