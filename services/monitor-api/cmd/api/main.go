package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/cache"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/config"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/database"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/handler"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/metrics"
	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/tracing"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg := config.Load()

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelStartup()

	shutdownTracing, err := tracing.Init(startupCtx, cfg.ServiceName, cfg.Environment, cfg.OTLPEndpoint, logger)
	if err != nil {
		logger.Error("failed to initialize OpenTelemetry tracing", "error", err)
		os.Exit(1)
	}

	store, err := database.NewPostgresStore(startupCtx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	var redisCache cache.Cache
	if cfg.RedisAddr != "" {
		rc, redisErr := cache.NewRedisCache(startupCtx, cfg.RedisAddr, cfg.RedisPassword)
		if redisErr != nil {
			logger.Warn("redis unavailable at startup, running without cache", "addr", cfg.RedisAddr, "error", redisErr)
		} else {
			redisCache = rc
			defer func() { _ = rc.Close() }()
		}
	}

	collector := metrics.New()
	apiServer := handler.New(store, redisCache, collector, logger, cfg.ServiceName, cfg.CacheTTL, cfg.ChaosErrorRate)

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           apiServer.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("monitor-api server starting",
			"port", cfg.Port,
			"environment", cfg.Environment,
			"chaos_error_rate", cfg.ChaosErrorRate,
		)
		if serveErr := httpServer.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case serveErr := <-errCh:
		logger.Error("http server failed", "error", serveErr)
		os.Exit(1)
	case <-sigCtx.Done():
		logger.Info("shutdown signal received, draining in-flight requests")
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancelShutdown()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful http shutdown failed", "error", err)
	}
	if err := shutdownTracing(shutdownCtx); err != nil {
		logger.Error("tracing shutdown failed", "error", err)
	}

	logger.Info("monitor-api stopped cleanly")
}
