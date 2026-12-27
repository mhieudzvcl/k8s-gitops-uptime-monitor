package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	mathrand "math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/cache"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/database"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/metrics"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/model"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/singleflight"
)

// Server wires HTTP routes, dependencies, metrics, tracing, and structured logging.
type Server struct {
	store          database.Store
	cache          cache.Cache
	metrics        *metrics.Collector
	logger         *slog.Logger
	serviceName    string
	cacheTTL       time.Duration
	chaosErrorRate float64
	tracer         trace.Tracer
	statusFlight   singleflight.Group
}

// New creates a configured HTTP Server.
func New(
	store database.Store,
	redisCache cache.Cache,
	collector *metrics.Collector,
	logger *slog.Logger,
	serviceName string,
	cacheTTL time.Duration,
	chaosErrorRate float64,
) *Server {
	if serviceName == "" {
		serviceName = "monitor-api"
	}
	return &Server{
		store:          store,
		cache:          redisCache,
		metrics:        collector,
		logger:         logger,
		serviceName:    serviceName,
		cacheTTL:       cacheTTL,
		chaosErrorRate: chaosErrorRate,
		tracer:         otel.Tracer(serviceName),
	}
}

// Routes registers all REST, Kubernetes probe, and observability endpoints.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)
	mux.Handle("GET /metrics", promhttp.HandlerFor(s.metrics.Registry, promhttp.HandlerOpts{}))

	mux.HandleFunc("GET /api/v1/targets", s.handleListTargets)
	mux.HandleFunc("POST /api/v1/targets", s.handleCreateTarget)
	mux.HandleFunc("DELETE /api/v1/targets/{id}", s.handleDeleteTarget)
	mux.HandleFunc("GET /api/v1/targets/{id}/checks", s.handleListTargetChecks)
	mux.HandleFunc("GET /api/v1/status", s.handleStatusOverview)
	mux.HandleFunc("GET /api/v1/incidents", s.handleListIncidents)
	mux.HandleFunc("OPTIONS /", s.handlePreflight)

	return s.instrument(mux)
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.statusCode = code
	sr.ResponseWriter.WriteHeader(code)
}

func (s *Server) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = generateRequestID()
		}

		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID")

		ctx, span := s.tracer.Start(r.Context(), r.Method+" "+r.URL.Path,
			trace.WithAttributes(
				attribute.String("http.method", r.Method),
				attribute.String("http.route", normalizePath(r.URL.Path)),
				attribute.String("request.id", requestID),
			),
		)
		defer span.End()

		rec := &statusRecorder{ResponseWriter: w, statusCode: http.StatusOK}
		next.ServeHTTP(rec, r.WithContext(ctx))

		duration := time.Since(start)
		normPath := normalizePath(r.URL.Path)
		statusStr := strconv.Itoa(rec.statusCode)

		if normPath != "/metrics" && normPath != "/healthz" {
			s.metrics.HTTPRequestsTotal.WithLabelValues(s.serviceName, r.Method, normPath, statusStr).Inc()
			s.metrics.HTTPRequestDuration.WithLabelValues(s.serviceName, r.Method, normPath).Observe(duration.Seconds())
		}

		if rec.statusCode >= 500 {
			span.SetStatus(codes.Error, http.StatusText(rec.statusCode))
		}
		span.SetAttributes(attribute.Int("http.status_code", rec.statusCode))

		traceID := ""
		if sc := span.SpanContext(); sc.HasTraceID() {
			traceID = sc.TraceID().String()
		}

		if normPath != "/metrics" && normPath != "/healthz" {
			s.logger.Info("http request completed",
				"request_id", requestID,
				"trace_id", traceID,
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.statusCode,
				"duration_ms", float64(duration.Microseconds())/1000.0,
				"remote_addr", r.RemoteAddr,
			)
		}
	})
}

func (s *Server) handlePreflight(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// handleHealthz implements the Kubernetes liveness probe (process health only, never DB-coupled).
func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": s.serviceName,
	})
}

// handleReadyz implements the Kubernetes readiness probe (verifies DB and Redis connectivity).
func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{
		"postgres": "ok",
		"redis":    "ok",
	}
	healthy := true

	if err := s.store.Ping(r.Context()); err != nil {
		checks["postgres"] = err.Error()
		healthy = false
	}
	if s.cache != nil {
		if err := s.cache.Ping(r.Context()); err != nil {
			checks["redis"] = err.Error()
			healthy = false
		}
	} else {
		checks["redis"] = "disabled"
	}

	status := http.StatusOK
	overall := "ready"
	if !healthy {
		status = http.StatusServiceUnavailable
		overall = "not_ready"
	}

	writeJSON(w, status, map[string]any{
		"status": overall,
		"checks": checks,
	})
}

func (s *Server) handleListTargets(w http.ResponseWriter, r *http.Request) {
	targets, err := s.store.ListTargets(r.Context())
	if err != nil {
		s.logger.Error("failed to list targets", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load targets")
		return
	}

	s.syncTargetMetrics(targets)
	writeJSON(w, http.StatusOK, map[string]any{
		"targets": targets,
		"count":   len(targets),
	})
}

func (s *Server) handleCreateTarget(w http.ResponseWriter, r *http.Request) {
	var req model.CreateTargetRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	target, err := s.store.CreateTarget(r.Context(), req)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "target URL already exists")
			return
		}
		s.logger.Error("failed to create target", "error", err, "url", req.URL)
		writeError(w, http.StatusInternalServerError, "failed to create target")
		return
	}

	if s.cache != nil {
		_ = s.cache.InvalidateStatusOverview(r.Context())
		_ = s.cache.NotifyTargetsUpdated(r.Context())
	}

	writeJSON(w, http.StatusCreated, target)
}

func (s *Server) handleDeleteTarget(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid target id")
		return
	}

	if err := s.store.DeleteTarget(r.Context(), id); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "target not found")
			return
		}
		s.logger.Error("failed to delete target", "error", err, "id", id)
		writeError(w, http.StatusInternalServerError, "failed to delete target")
		return
	}

	if s.cache != nil {
		_ = s.cache.InvalidateStatusOverview(r.Context())
		_ = s.cache.NotifyTargetsUpdated(r.Context())
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListTargetChecks(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid target id")
		return
	}

	limit := 30
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, parseErr := strconv.Atoi(raw); parseErr == nil && parsed > 0 && parsed <= 120 {
			limit = parsed
		}
	}

	checks, err := s.store.ListTargetChecks(r.Context(), id, limit)
	if err != nil {
		s.logger.Error("failed to list target checks", "error", err, "target_id", id)
		writeError(w, http.StatusInternalServerError, "failed to load check history")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"target_id": id,
		"checks":    checks,
		"count":     len(checks),
	})
}

func (s *Server) handleStatusOverview(w http.ResponseWriter, r *http.Request) {
	// Optional fault injection for Canary auto-rollback demonstrations.
	if s.chaosErrorRate > 0 && mathrand.Float64() < s.chaosErrorRate {
		writeError(w, http.StatusInternalServerError, "injected canary fault for rollout verification")
		return
	}

	if s.cache != nil {
		if cached, err := s.cache.GetStatusOverview(r.Context()); err == nil && cached != nil {
			w.Header().Set("X-Cache", "HIT")
			writeJSON(w, http.StatusOK, cached)
			return
		}
	}

	// Singleflight coalesces concurrent cache-miss queries to prevent PostgreSQL cache stampedes.
	result, err, shared := s.statusFlight.Do("status-overview", func() (any, error) {
		overview, dbErr := s.store.GetStatusOverview(r.Context())
		if dbErr != nil {
			return nil, dbErr
		}
		s.syncTargetMetrics(overview.Targets)
		if s.cache != nil && s.cacheTTL > 0 {
			_ = s.cache.SetStatusOverview(r.Context(), overview, s.cacheTTL)
		}
		return overview, nil
	})
	if err != nil {
		s.logger.Error("failed to compute status overview", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to compute status overview")
		return
	}

	overview := result.(model.StatusOverview)
	if shared {
		w.Header().Set("X-Cache", "COALESCED")
	} else {
		w.Header().Set("X-Cache", "MISS")
	}
	writeJSON(w, http.StatusOK, overview)
}

func (s *Server) handleListIncidents(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	incidents, err := s.store.ListIncidents(r.Context(), limit)
	if err != nil {
		s.logger.Error("failed to list incidents", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load incidents")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"incidents": incidents,
		"count":     len(incidents),
	})
}

func (s *Server) syncTargetMetrics(targets []model.Target) {
	active := 0
	for _, t := range targets {
		if t.Enabled {
			active++
		}
		val := 0.0
		if t.CurrentStatus == "UP" {
			val = 1.0
		}
		s.metrics.MonitorTargetUp.WithLabelValues(t.Name, t.URL).Set(val)
	}
	s.metrics.ActiveTargetsTotal.Set(float64(active))
}

func normalizePath(path string) string {
	if strings.HasPrefix(path, "/api/v1/targets/") {
		if strings.HasSuffix(path, "/checks") {
			return "/api/v1/targets/{id}/checks"
		}
		return "/api/v1/targets/{id}"
	}
	return path
}

func generateRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
