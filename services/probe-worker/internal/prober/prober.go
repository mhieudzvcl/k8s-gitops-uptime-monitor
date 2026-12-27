package prober

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"
)

// Result contains the outcome of a single HTTP/TLS health probe.
type Result struct {
	Status        string
	StatusCode    int
	LatencyMs     float64
	SSLExpiryDays int
	ErrorMessage  string
	CheckedAt     time.Time
}

// Prober performs HTTP availability, latency, and TLS certificate checks.
type Prober struct {
	client *http.Client
}

// New creates a Prober with a tuned HTTP transport.
func New(client *http.Client) *Prober {
	if client == nil {
		client = &http.Client{
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     30 * time.Second,
			},
		}
	}
	return &Prober{client: client}
}

// Check executes an HTTP GET request against targetURL with the provided timeout.
func (p *Prober) Check(ctx context.Context, targetURL string, timeout time.Duration) Result {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	checkedAt := time.Now().UTC()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return Result{
			Status:        "DOWN",
			SSLExpiryDays: -1,
			ErrorMessage:  fmt.Sprintf("invalid request: %v", err),
			CheckedAt:     checkedAt,
		}
	}
	req.Header.Set("User-Agent", "PulseGuard-ProbeWorker/1.0")

	start := time.Now()
	resp, err := p.client.Do(req)
	latencyMs := math.Round(float64(time.Since(start).Microseconds())/10.0) / 100.0
	if err != nil {
		return Result{
			Status:        "DOWN",
			LatencyMs:     latencyMs,
			SSLExpiryDays: -1,
			ErrorMessage:  err.Error(),
			CheckedAt:     checkedAt,
		}
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	sslDays := -1
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		notAfter := resp.TLS.PeerCertificates[0].NotAfter
		sslDays = int(math.Floor(time.Until(notAfter).Hours() / 24.0))
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return Result{
			Status:        "UP",
			StatusCode:    resp.StatusCode,
			LatencyMs:     latencyMs,
			SSLExpiryDays: sslDays,
			CheckedAt:     checkedAt,
		}
	}

	return Result{
		Status:        "DOWN",
		StatusCode:    resp.StatusCode,
		LatencyMs:     latencyMs,
		SSLExpiryDays: sslDays,
		ErrorMessage:  fmt.Sprintf("unexpected HTTP status %d", resp.StatusCode),
		CheckedAt:     checkedAt,
	}
}
