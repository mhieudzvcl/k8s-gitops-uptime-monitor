package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/probe-worker/internal/config"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/probe-worker/internal/metrics"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/probe-worker/internal/notifier"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/probe-worker/internal/prober"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/probe-worker/internal/store"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

const (
	statusCacheKey        = "pulseguard:status:overview"
	targetsUpdatedChannel = "pulseguard:targets:updated"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg := config.Load()

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelStartup()

	db, err := store.NewPostgresStore(startupCtx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	var redisClient *redis.Client
	if cfg.RedisAddr != "" {
		rc := redis.NewClient(&redis.Options{
			Addr:        cfg.RedisAddr,
			Password:    cfg.RedisPassword,
			DialTimeout: 3 * time.Second,
		})
		if pingErr := rc.Ping(startupCtx).Err(); pingErr != nil {
			logger.Warn("redis unavailable at startup, continuing without pub-sub", "error", pingErr)
			_ = rc.Close()
		} else {
			redisClient = rc
			defer func() { _ = rc.Close() }()
		}
	}

	collector := metrics.New()
	httpProber := prober.New(nil)
	alertNotifier := notifier.New(cfg.TelegramBotToken, cfg.TelegramChatID, cfg.SlackWebhookURL, logger)

	// Start internal HTTP server for K8s probes & Prometheus scraping
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "probe-worker"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := db.Ping(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "not_ready", "error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
	})
	mux.Handle("GET /metrics", promhttp.HandlerFor(collector.Registry, promhttp.HandlerOpts{}))

	opsServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("probe-worker metrics server listening", "port", cfg.Port)
		if serveErr := opsServer.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Error("metrics server failed", "error", serveErr)
		}
	}()

	runCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	triggerCh := make(chan struct{}, 1)
	if redisClient != nil {
		go listenForTargetUpdates(runCtx, redisClient, triggerCh, logger)
	}

	runSweep := func() {
		targets, listErr := db.ListEnabledTargets(runCtx)
		if listErr != nil {
			logger.Error("failed to fetch targets for probe sweep", "error", listErr)
			return
		}
		if len(targets) == 0 {
			return
		}

		sem := make(chan struct{}, cfg.MaxConcurrency)
		var wg sync.WaitGroup

		for _, t := range targets {
			wg.Add(1)
			go func(target store.Target) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				timeout := time.Duration(target.TimeoutSeconds) * time.Second
				res := httpProber.Check(runCtx, target.URL, timeout)

				upVal := 0.0
				if res.Status == "UP" {
					upVal = 1.0
				}
				collector.TargetUp.WithLabelValues(target.Name, target.URL).Set(upVal)
				collector.TargetLatency.WithLabelValues(target.Name, target.URL).Set(res.LatencyMs)
				collector.SSLExpiryDays.WithLabelValues(target.Name, target.URL).Set(float64(res.SSLExpiryDays))
				collector.ProbeRunsTotal.WithLabelValues(res.Status).Inc()

				transition, recErr := db.RecordCheck(runCtx, target, res, cfg.FailureThreshold)
				if recErr != nil {
					logger.Error("failed to record probe result", "target", target.Name, "error", recErr)
					return
				}

				logger.Info("probe completed",
					"target", target.Name,
					"url", target.URL,
					"status", res.Status,
					"status_code", res.StatusCode,
					"latency_ms", res.LatencyMs,
					"ssl_expiry_days", res.SSLExpiryDays,
				)

				if transition.StateChanged {
					_ = alertNotifier.Send(runCtx, notifier.Event{
						TargetName: target.Name,
						TargetURL:  target.URL,
						State:      transition.NewState,
						Reason:     transition.Reason,
						OccurredAt: res.CheckedAt,
					})
				}
			}(t)
		}

		wg.Wait()

		if redisClient != nil {
			_ = redisClient.Del(runCtx, statusCacheKey).Err()
		}
	}

	logger.Info("probe-worker loop started",
		"interval", cfg.ProbeInterval.String(),
		"max_concurrency", cfg.MaxConcurrency,
		"failure_threshold", cfg.FailureThreshold,
	)

	// Run initial sweep immediately
	runSweep()

	ticker := time.NewTicker(cfg.ProbeInterval)
	defer ticker.Stop()

	for {
		select {
		case <-runCtx.Done():
			logger.Info("shutdown signal received, stopping probe-worker")
			shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
			defer cancel()
			_ = opsServer.Shutdown(shutdownCtx)
			logger.Info("probe-worker stopped cleanly")
			return
		case <-ticker.C:
			runSweep()
		case <-triggerCh:
			logger.Info("received target update signal, triggering immediate probe sweep")
			runSweep()
		}
	}
}

func listenForTargetUpdates(ctx context.Context, rc *redis.Client, triggerCh chan<- struct{}, logger *slog.Logger) {
	pubsub := rc.Subscribe(ctx, targetsUpdatedChannel)
	defer func() { _ = pubsub.Close() }()

	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ch:
			if !ok {
				return
			}
			select {
			case triggerCh <- struct{}{}:
			default:
			}
		}
	}
}
