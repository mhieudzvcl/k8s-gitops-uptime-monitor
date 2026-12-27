package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds runtime settings for probe-worker.
type Config struct {
	Port             string
	DatabaseURL      string
	RedisAddr        string
	RedisPassword    string
	ProbeInterval    time.Duration
	MaxConcurrency   int
	FailureThreshold int
	TelegramBotToken string
	TelegramChatID   string
	SlackWebhookURL  string
	ShutdownTimeout  time.Duration
}

// Load reads probe-worker settings from environment variables with safe defaults.
func Load() Config {
	return Config{
		Port:             getEnv("PORT", "8081"),
		DatabaseURL:      getEnv("DATABASE_URL", "postgres://pulseguard:pulseguard_dev_password@localhost:5432/pulseguard?sslmode=disable"),
		RedisAddr:        getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:    getEnv("REDIS_PASSWORD", ""),
		ProbeInterval:    getEnvDuration("PROBE_INTERVAL", 30*time.Second),
		MaxConcurrency:   getEnvInt("MAX_CONCURRENCY", 10),
		FailureThreshold: getEnvInt("FAILURE_THRESHOLD", 3),
		TelegramBotToken: getEnv("TELEGRAM_BOT_TOKEN", ""),
		TelegramChatID:   getEnv("TELEGRAM_CHAT_ID", ""),
		SlackWebhookURL:  getEnv("SLACK_WEBHOOK_URL", ""),
		ShutdownTimeout:  getEnvDuration("SHUTDOWN_TIMEOUT", 15*time.Second),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed <= 0 {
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
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
