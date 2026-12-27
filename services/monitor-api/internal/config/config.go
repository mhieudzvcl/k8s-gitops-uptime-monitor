package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds runtime configuration for the monitor-api service.
type Config struct {
	Port            string
	ServiceName     string
	Environment     string
	DatabaseURL     string
	RedisAddr       string
	RedisPassword   string
	OTLPEndpoint    string
	ChaosErrorRate  float64
	ShutdownTimeout time.Duration
	CacheTTL        time.Duration
}

// Load reads configuration from environment variables with safe defaults.
func Load() Config {
	return Config{
		Port:            getEnv("PORT", "8080"),
		ServiceName:     getEnv("SERVICE_NAME", "monitor-api"),
		Environment:     getEnv("ENVIRONMENT", "development"),
		DatabaseURL:     getEnv("DATABASE_URL", "postgres://pulseguard:pulseguard_dev_password@localhost:5432/pulseguard?sslmode=disable"),
		RedisAddr:       getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:   getEnv("REDIS_PASSWORD", ""),
		OTLPEndpoint:    getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", ""),
		ChaosErrorRate:  getEnvFloat("CHAOS_ERROR_RATE", 0.0),
		ShutdownTimeout: getEnvDuration("SHUTDOWN_TIMEOUT", 15*time.Second),
		CacheTTL:        getEnvDuration("STATUS_CACHE_TTL", 10*time.Second),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return parsed
}
