package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/probe-worker/internal/prober"
)

// Target represents an enabled target scheduled for probing.
type Target struct {
	ID                  int64
	Name                string
	URL                 string
	TimeoutSeconds      int
	CurrentStatus       string
	ConsecutiveFailures int
}

// Transition reports whether a target crossed into DOWN or recovered to UP.
type Transition struct {
	StateChanged bool
	NewState     string // DOWN or RESOLVED
	Reason       string
}

// PostgresStore manages target retrieval, check result recording, and incident transitions.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore connects to PostgreSQL using pgxpool.
func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 15
	cfg.MinConns = 2

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return &PostgresStore{pool: pool}, nil
}

func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *PostgresStore) Close() {
	s.pool.Close()
}

// ListEnabledTargets returns all enabled targets to probe.
func (s *PostgresStore) ListEnabledTargets(ctx context.Context) ([]Target, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, url, timeout_seconds, current_status, consecutive_failures
		FROM targets
		WHERE enabled = TRUE
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	targets := make([]Target, 0)
	for rows.Next() {
		var t Target
		if err := rows.Scan(&t.ID, &t.Name, &t.URL, &t.TimeoutSeconds, &t.CurrentStatus, &t.ConsecutiveFailures); err != nil {
			return nil, err
		}
		targets = append(targets, t)
	}
	return targets, rows.Err()
}

// RecordCheck saves a probe result, updates target status, and manages incident lifecycles.
func (s *PostgresStore) RecordCheck(ctx context.Context, target Target, res prober.Result, failureThreshold int) (Transition, error) {
	if failureThreshold < 1 {
		failureThreshold = 3
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Transition{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO check_results (target_id, status, status_code, latency_ms, ssl_expiry_days, error_message, checked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, target.ID, res.Status, res.StatusCode, res.LatencyMs, res.SSLExpiryDays, res.ErrorMessage, res.CheckedAt)
	if err != nil {
		return Transition{}, err
	}

	nextFailures := 0
	nextStatus := target.CurrentStatus
	var transition Transition

	if res.Status == "UP" {
		nextFailures = 0
		if target.CurrentStatus == "DOWN" {
			transition = Transition{
				StateChanged: true,
				NewState:     "RESOLVED",
				Reason:       fmt.Sprintf("Target recovered with HTTP %d (%.2f ms)", res.StatusCode, res.LatencyMs),
			}
			_, err = tx.Exec(ctx, `
				UPDATE incidents
				SET status = 'RESOLVED', resolved_at = $1
				WHERE target_id = $2 AND status = 'OPEN'
			`, time.Now().UTC(), target.ID)
			if err != nil {
				return Transition{}, err
			}
		}
		nextStatus = "UP"
	} else {
		nextFailures = target.ConsecutiveFailures + 1
		if nextFailures >= failureThreshold {
			nextStatus = "DOWN"
			if target.CurrentStatus != "DOWN" {
				reason := fmt.Sprintf("Failed %d consecutive probes: %s", nextFailures, res.ErrorMessage)
				transition = Transition{
					StateChanged: true,
					NewState:     "DOWN",
					Reason:       reason,
				}
				_, err = tx.Exec(ctx, `
					INSERT INTO incidents (target_id, status, summary, started_at)
					VALUES ($1, 'OPEN', $2, $3)
				`, target.ID, reason, res.CheckedAt)
				if err != nil {
					return Transition{}, err
				}
			}
		} else if nextStatus == "UNKNOWN" {
			nextStatus = "DEGRADED"
		}
	}

	_, err = tx.Exec(ctx, `
		UPDATE targets
		SET current_status = $1,
		    consecutive_failures = $2,
		    last_status_code = $3,
		    last_latency_ms = $4,
		    ssl_expiry_days = $5,
		    last_checked_at = $6
		WHERE id = $7
	`, nextStatus, nextFailures, res.StatusCode, res.LatencyMs, res.SSLExpiryDays, res.CheckedAt, target.ID)
	if err != nil {
		return Transition{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Transition{}, err
	}
	return transition, nil
}
