package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/database"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/metrics"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/model"
)

type memoryStore struct {
	mu           sync.RWMutex
	nextID       int64
	targets      map[int64]model.Target
	incidents    []model.Incident
	pingErr      error
	statusDelay  time.Duration
	statusCalls  atomic.Int64
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		nextID:  1,
		targets: make(map[int64]model.Target),
	}
}

func (m *memoryStore) Ping(_ context.Context) error {
	return m.pingErr
}

func (m *memoryStore) Close() {}

func (m *memoryStore) CreateTarget(_ context.Context, req model.CreateTargetRequest) (model.Target, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.targets {
		if existing.URL == req.URL {
			return model.Target{}, errors.New("duplicate key value violates unique constraint")
		}
	}

	t := model.Target{
		ID:              m.nextID,
		Name:            req.Name,
		URL:             req.URL,
		IntervalSeconds: req.IntervalSeconds,
		TimeoutSeconds:  req.TimeoutSeconds,
		Enabled:         true,
		CurrentStatus:   "UP",
		LastStatusCode:  200,
		LastLatencyMs:   42.5,
		SSLExpiryDays:   60,
		Uptime24h:       100.0,
		Uptime7d:        99.95,
		CreatedAt:       time.Now().UTC(),
	}
	m.targets[t.ID] = t
	m.nextID++
	return t, nil
}

func (m *memoryStore) ListTargets(_ context.Context) ([]model.Target, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	list := make([]model.Target, 0, len(m.targets))
	for _, t := range m.targets {
		list = append(list, t)
	}
	return list, nil
}

func (m *memoryStore) DeleteTarget(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.targets[id]; !ok {
		return database.ErrNotFound
	}
	delete(m.targets, id)
	return nil
}

func (m *memoryStore) ListIncidents(_ context.Context, _ int) ([]model.Incident, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]model.Incident(nil), m.incidents...), nil
}

func (m *memoryStore) ListTargetChecks(_ context.Context, _ int64, _ int) ([]model.LatencyPoint, error) {
	now := time.Now().UTC()
	return []model.LatencyPoint{
		{CheckedAt: now.Add(-2 * time.Minute), LatencyMs: 38.2, Status: "UP"},
		{CheckedAt: now.Add(-1 * time.Minute), LatencyMs: 42.5, Status: "UP"},
	}, nil
}

func (m *memoryStore) GetStatusOverview(ctx context.Context) (model.StatusOverview, error) {
	m.statusCalls.Add(1)
	if m.statusDelay > 0 {
		time.Sleep(m.statusDelay)
	}
	targets, _ := m.ListTargets(ctx)
	incidents, _ := m.ListIncidents(ctx, 10)
	up := 0
	down := 0
	for _, t := range targets {
		if t.CurrentStatus == "UP" {
			up++
		} else if t.CurrentStatus == "DOWN" {
			down++
		}
	}
	return model.StatusOverview{
		OverallStatus:   "OPERATIONAL",
		TotalTargets:    len(targets),
		UpTargets:       up,
		DownTargets:     down,
		AvgLatencyMs:    42.5,
		Uptime24h:       100.0,
		Uptime7d:        99.95,
		Targets:         targets,
		RecentIncidents: incidents,
		GeneratedAt:     time.Now().UTC(),
	}, nil
}

func newTestServer(store database.Store, chaosRate float64) http.Handler {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	collector := metrics.New()
	srv := New(store, nil, collector, logger, "monitor-api", 0, chaosRate)
	return srv.Routes()
}

func TestHealthzAndReadyz(t *testing.T) {
	store := newMemoryStore()
	router := newTestServer(store, 0)

	t.Run("healthz returns 200 even if DB is unhealthy", func(t *testing.T) {
		store.pingErr = errors.New("connection refused")
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("readyz returns 503 when DB is unhealthy", func(t *testing.T) {
		store.pingErr = errors.New("connection refused")
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
	})

	t.Run("readyz returns 200 when DB is healthy", func(t *testing.T) {
		store.pingErr = nil
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})
}

func TestTargetCRUDAndStatusOverview(t *testing.T) {
	store := newMemoryStore()
	router := newTestServer(store, 0)

	// Invalid payload should return 400
	badBody := bytes.NewBufferString(`{"name":"Bad","url":"ftp://example.com"}`)
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/targets", badBody)
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid URL scheme, got %d", badRec.Code)
	}

	// Valid target creation
	createBody := bytes.NewBufferString(`{"name":"GitHub API","url":"https://api.github.com","interval_seconds":30,"timeout_seconds":5}`)
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/targets", createBody)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}

	var created model.Target
	if err := json.NewDecoder(createRec.Body).Decode(&created); err != nil {
		t.Fatalf("decode created target: %v", err)
	}
	if created.ID != 1 {
		t.Fatalf("expected id 1, got %d", created.ID)
	}

	// Duplicate URL should return 409
	dupBody := bytes.NewBufferString(`{"name":"GitHub API Dup","url":"https://api.github.com"}`)
	dupReq := httptest.NewRequest(http.MethodPost, "/api/v1/targets", dupBody)
	dupRec := httptest.NewRecorder()
	router.ServeHTTP(dupRec, dupReq)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate URL, got %d", dupRec.Code)
	}

	// Status overview should include the created target
	statusReq := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	statusRec := httptest.NewRecorder()
	router.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", statusRec.Code)
	}

	var overview model.StatusOverview
	if err := json.NewDecoder(statusRec.Body).Decode(&overview); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if overview.TotalTargets != 1 || overview.OverallStatus != "OPERATIONAL" {
		t.Fatalf("unexpected overview: %+v", overview)
	}

	// Metrics endpoint should expose http_requests_total and monitor_target_up
	metricsReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metricsRec := httptest.NewRecorder()
	router.ServeHTTP(metricsRec, metricsReq)
	if metricsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /metrics, got %d", metricsRec.Code)
	}
	metricsBody := metricsRec.Body.String()
	if !strings.Contains(metricsBody, "http_requests_total") || !strings.Contains(metricsBody, "monitor_target_up") {
		t.Fatalf("expected Prometheus metrics to contain http_requests_total and monitor_target_up")
	}

	// Delete target
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/targets/1", nil)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on delete, got %d", delRec.Code)
	}
}

func TestTargetChecksAndSingleflightCoalescing(t *testing.T) {
	store := newMemoryStore()
	store.statusDelay = 60 * time.Millisecond
	router := newTestServer(store, 0)

	// Check history endpoint returns chronological latency points
	checksReq := httptest.NewRequest(http.MethodGet, "/api/v1/targets/1/checks?limit=10", nil)
	checksRec := httptest.NewRecorder()
	router.ServeHTTP(checksRec, checksReq)
	if checksRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from checks endpoint, got %d", checksRec.Code)
	}

	// 15 concurrent status requests should coalesce via singleflight
	const concurrency = 15
	var wg sync.WaitGroup
	wg.Add(concurrency)
	for i := 0; i < concurrency; i++ {
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("expected 200, got %d", rec.Code)
			}
		}()
	}
	wg.Wait()

	if calls := store.statusCalls.Load(); calls > 2 {
		t.Fatalf("expected singleflight to coalesce concurrent DB calls (<=2), got %d", calls)
	}
}

func TestChaosFaultInjection(t *testing.T) {
	store := newMemoryStore()
	router := newTestServer(store, 1.0)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 with chaos rate 1.0, got %d", rec.Code)
	}
}
