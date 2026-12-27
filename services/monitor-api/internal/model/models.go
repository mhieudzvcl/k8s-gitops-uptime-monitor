package model

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

// Target represents a monitored HTTP/HTTPS endpoint.
type Target struct {
	ID                  int64      `json:"id"`
	Name                string     `json:"name"`
	URL                 string     `json:"url"`
	IntervalSeconds     int        `json:"interval_seconds"`
	TimeoutSeconds      int        `json:"timeout_seconds"`
	Enabled             bool       `json:"enabled"`
	CurrentStatus       string     `json:"current_status"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastStatusCode      int        `json:"last_status_code"`
	LastLatencyMs       float64    `json:"last_latency_ms"`
	SSLExpiryDays       int        `json:"ssl_expiry_days"`
	Uptime24h           float64    `json:"uptime_24h"`
	Uptime7d            float64    `json:"uptime_7d"`
	LastCheckedAt       *time.Time `json:"last_checked_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
}

// CreateTargetRequest is the payload for creating a new monitored target.
type CreateTargetRequest struct {
	Name            string `json:"name"`
	URL             string `json:"url"`
	IntervalSeconds int    `json:"interval_seconds"`
	TimeoutSeconds  int    `json:"timeout_seconds"`
}

// Validate verifies request fields and applies defaults.
func (r *CreateTargetRequest) Validate() error {
	r.Name = strings.TrimSpace(r.Name)
	r.URL = strings.TrimSpace(r.URL)

	if r.Name == "" {
		return errors.New("name is required")
	}
	if len(r.Name) > 120 {
		return errors.New("name must be 120 characters or fewer")
	}
	if r.URL == "" {
		return errors.New("url is required")
	}

	parsed, err := url.ParseRequestURI(r.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("url must be a valid http or https URL")
	}

	if r.IntervalSeconds == 0 {
		r.IntervalSeconds = 30
	}
	if r.IntervalSeconds < 10 || r.IntervalSeconds > 3600 {
		return errors.New("interval_seconds must be between 10 and 3600")
	}

	if r.TimeoutSeconds == 0 {
		r.TimeoutSeconds = 10
	}
	if r.TimeoutSeconds < 1 || r.TimeoutSeconds > 60 {
		return errors.New("timeout_seconds must be between 1 and 60")
	}

	return nil
}

// Incident represents a tracked downtime event for a target.
type Incident struct {
	ID         int64      `json:"id"`
	TargetID   int64      `json:"target_id"`
	TargetName string     `json:"target_name"`
	TargetURL  string     `json:"target_url"`
	Status     string     `json:"status"`
	Summary    string     `json:"summary"`
	StartedAt  time.Time  `json:"started_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
}

// LatencyPoint represents a single historical check point for latency graphs.
type LatencyPoint struct {
	CheckedAt time.Time `json:"checked_at"`
	LatencyMs float64   `json:"latency_ms"`
	Status    string    `json:"status"`
}

// StatusOverview is the aggregated payload returned by GET /api/v1/status.
type StatusOverview struct {
	OverallStatus   string     `json:"overall_status"`
	TotalTargets    int        `json:"total_targets"`
	UpTargets       int        `json:"up_targets"`
	DownTargets     int        `json:"down_targets"`
	AvgLatencyMs    float64    `json:"avg_latency_ms"`
	Uptime24h       float64    `json:"uptime_24h"`
	Uptime7d        float64    `json:"uptime_7d"`
	Targets         []Target   `json:"targets"`
	RecentIncidents []Incident `json:"recent_incidents"`
	GeneratedAt     time.Time  `json:"generated_at"`
}
