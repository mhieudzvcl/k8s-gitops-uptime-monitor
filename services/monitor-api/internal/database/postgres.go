package database

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/model"
)

// ErrNotFound is returned when a requested resource does not exist.
var ErrNotFound = errors.New("resource not found")

// Store defines persistence operations required by monitor-api handlers.
type Store interface {
	Ping(ctx context.Context) error
	CreateTarget(ctx context.Context, req model.CreateTargetRequest) (model.Target, error)
	ListTargets(ctx context.Context) ([]model.Target, error)
	DeleteTarget(ctx context.Context, id int64) error
	ListTargetChecks(ctx context.Context, targetID int64, limit int) ([]model.LatencyPoint, error)
	GetStatusOverview(ctx context.Context) (model.StatusOverview, error)
	ListIncidents(ctx context.Context, limit int) ([]model.Incident, error)
	Close()
}

// PostgresStore implements Store using pgxpool.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore connects to PostgreSQL, verifies connectivity, and ensures schema exists.
func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 25
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	store := &PostgresStore{pool: pool}
	if err := store.migrate(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("run schema migration: %w", err)
	}

	return store, nil
}

func (s *PostgresStore) migrate(ctx context.Context) error {
	schema := `
CREATE TABLE IF NOT EXISTS targets (
	id BIGSERIAL PRIMARY KEY,
	name VARCHAR(120) NOT NULL,
	url TEXT NOT NULL UNIQUE,
	interval_seconds INT NOT NULL DEFAULT 30,
	timeout_seconds INT NOT NULL DEFAULT 10,
	enabled BOOLEAN NOT NULL DEFAULT TRUE,
	current_status VARCHAR(16) NOT NULL DEFAULT 'UNKNOWN',
	consecutive_failures INT NOT NULL DEFAULT 0,
	last_status_code INT NOT NULL DEFAULT 0,
	last_latency_ms DOUBLE PRECISION NOT NULL DEFAULT 0,
	ssl_expiry_days INT NOT NULL DEFAULT -1,
	last_checked_at TIMESTAMPTZ,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS check_results (
	id BIGSERIAL PRIMARY KEY,
	target_id BIGINT NOT NULL REFERENCES targets(id) ON DELETE CASCADE,
	status VARCHAR(16) NOT NULL,
	status_code INT NOT NULL DEFAULT 0,
	latency_ms DOUBLE PRECISION NOT NULL DEFAULT 0,
	ssl_expiry_days INT NOT NULL DEFAULT -1,
	error_message TEXT NOT NULL DEFAULT '',
	checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_check_results_target_checked_at
	ON check_results (target_id, checked_at DESC);

CREATE TABLE IF NOT EXISTS incidents (
	id BIGSERIAL PRIMARY KEY,
	target_id BIGINT NOT NULL REFERENCES targets(id) ON DELETE CASCADE,
	status VARCHAR(16) NOT NULL DEFAULT 'OPEN',
	summary TEXT NOT NULL,
	started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	resolved_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_incidents_started_at
	ON incidents (started_at DESC);
`
	_, err := s.pool.Exec(ctx, schema)
	return err
}

func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *PostgresStore) Close() {
	s.pool.Close()
}

func (s *PostgresStore) CreateTarget(ctx context.Context, req model.CreateTargetRequest) (model.Target, error) {
	var t model.Target
	err := s.pool.QueryRow(ctx, `
		INSERT INTO targets (name, url, interval_seconds, timeout_seconds)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, url, interval_seconds, timeout_seconds, enabled,
		          current_status, consecutive_failures, last_status_code,
		          last_latency_ms, ssl_expiry_days, last_checked_at, created_at
	`, req.Name, req.URL, req.IntervalSeconds, req.TimeoutSeconds).Scan(
		&t.ID, &t.Name, &t.URL, &t.IntervalSeconds, &t.TimeoutSeconds, &t.Enabled,
		&t.CurrentStatus, &t.ConsecutiveFailures, &t.LastStatusCode,
		&t.LastLatencyMs, &t.SSLExpiryDays, &t.LastCheckedAt, &t.CreatedAt,
	)
	if err != nil {
		return model.Target{}, err
	}
	t.Uptime24h = 100.0
	t.Uptime7d = 100.0
	return t, nil
}

func (s *PostgresStore) ListTargets(ctx context.Context) ([]model.Target, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			t.id, t.name, t.url, t.interval_seconds, t.timeout_seconds, t.enabled,
			t.current_status, t.consecutive_failures, t.last_status_code,
			t.last_latency_ms, t.ssl_expiry_days, t.last_checked_at, t.created_at,
			COALESCE((
				SELECT ROUND(100.0 * SUM(CASE WHEN cr.status = 'UP' THEN 1 ELSE 0 END) / NULLIF(COUNT(*), 0), 2)
				FROM check_results cr
				WHERE cr.target_id = t.id AND cr.checked_at >= NOW() - INTERVAL '24 hours'
			), 100.0) AS uptime_24h,
			COALESCE((
				SELECT ROUND(100.0 * SUM(CASE WHEN cr.status = 'UP' THEN 1 ELSE 0 END) / NULLIF(COUNT(*), 0), 2)
				FROM check_results cr
				WHERE cr.target_id = t.id AND cr.checked_at >= NOW() - INTERVAL '7 days'
			), 100.0) AS uptime_7d
		FROM targets t
		ORDER BY t.id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	targets := make([]model.Target, 0)
	for rows.Next() {
		var t model.Target
		if err := rows.Scan(
			&t.ID, &t.Name, &t.URL, &t.IntervalSeconds, &t.TimeoutSeconds, &t.Enabled,
			&t.CurrentStatus, &t.ConsecutiveFailures, &t.LastStatusCode,
			&t.LastLatencyMs, &t.SSLExpiryDays, &t.LastCheckedAt, &t.CreatedAt,
			&t.Uptime24h, &t.Uptime7d,
		); err != nil {
			return nil, err
		}
		targets = append(targets, t)
	}
	return targets, rows.Err()
}

func (s *PostgresStore) DeleteTarget(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM targets WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListTargetChecks(ctx context.Context, targetID int64, limit int) ([]model.LatencyPoint, error) {
	if limit <= 0 || limit > 120 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT checked_at, latency_ms, status
		FROM check_results
		WHERE target_id = $1
		ORDER BY checked_at DESC
		LIMIT $2
	`, targetID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	points := make([]model.LatencyPoint, 0)
	for rows.Next() {
		var pt model.LatencyPoint
		if err := rows.Scan(&pt.CheckedAt, &pt.LatencyMs, &pt.Status); err != nil {
			return nil, err
		}
		points = append(points, pt)
	}
	// Reverse to chronological order for sparkline charts
	for i, j := 0, len(points)-1; i < j; i, j = i+1, j-1 {
		points[i], points[j] = points[j], points[i]
	}
	return points, rows.Err()
}

func (s *PostgresStore) ListIncidents(ctx context.Context, limit int) ([]model.Incident, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.target_id, t.name, t.url, i.status, i.summary, i.started_at, i.resolved_at
		FROM incidents i
		INNER JOIN targets t ON t.id = i.target_id
		ORDER BY i.started_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	incidents := make([]model.Incident, 0)
	for rows.Next() {
		var inc model.Incident
		if err := rows.Scan(
			&inc.ID, &inc.TargetID, &inc.TargetName, &inc.TargetURL,
			&inc.Status, &inc.Summary, &inc.StartedAt, &inc.ResolvedAt,
		); err != nil {
			return nil, err
		}
		incidents = append(incidents, inc)
	}
	return incidents, rows.Err()
}

func (s *PostgresStore) GetStatusOverview(ctx context.Context) (model.StatusOverview, error) {
	targets, err := s.ListTargets(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return model.StatusOverview{}, err
	}

	incidents, err := s.ListIncidents(ctx, 10)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return model.StatusOverview{}, err
	}

	var upCount, downCount int
	var latencySum, uptime24Sum, uptime7Sum float64
	var latencySamples int

	for _, t := range targets {
		switch t.CurrentStatus {
		case "UP":
			upCount++
		case "DOWN":
			downCount++
		}
		if t.LastLatencyMs > 0 {
			latencySum += t.LastLatencyMs
			latencySamples++
		}
		uptime24Sum += t.Uptime24h
		uptime7Sum += t.Uptime7d
	}

	overall := "OPERATIONAL"
	if downCount > 0 && downCount < len(targets) {
		overall = "DEGRADED"
	} else if len(targets) > 0 && downCount == len(targets) {
		overall = "MAJOR_OUTAGE"
	}

	avgLatency := 0.0
	if latencySamples > 0 {
		avgLatency = math.Round((latencySum/float64(latencySamples))*100) / 100
	}

	avgUptime24 := 100.0
	avgUptime7 := 100.0
	if len(targets) > 0 {
		avgUptime24 = math.Round((uptime24Sum/float64(len(targets)))*100) / 100
		avgUptime7 = math.Round((uptime7Sum/float64(len(targets)))*100) / 100
	}

	return model.StatusOverview{
		OverallStatus:   overall,
		TotalTargets:    len(targets),
		UpTargets:       upCount,
		DownTargets:     downCount,
		AvgLatencyMs:    avgLatency,
		Uptime24h:       avgUptime24,
		Uptime7d:        avgUptime7,
		Targets:         targets,
		RecentIncidents: incidents,
		GeneratedAt:     time.Now().UTC(),
	}, nil
}
