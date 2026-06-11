package models

import "time"

// Status represents the health status of a URL.
type Status string

const (
	StatusUP      Status = "UP"
	StatusDOWN    Status = "DOWN"
	StatusTIMEOUT Status = "TIMEOUT"
	StatusINVALID Status = "INVALID"
)

// CheckResult holds the details of a completed URL check.
type CheckResult struct {
	URL            string        `json:"url"` // Normalized/checked URL
	InputURL       string        `json:"input_url"`
	Status         Status        `json:"status"`
	HTTPCode       int           `json:"http_code"`
	ResponseTime   time.Duration `json:"-"`
	ResponseTimeMS int64         `json:"response_time_ms"`
	ErrorMsg       string        `json:"error_msg,omitempty"`
}
