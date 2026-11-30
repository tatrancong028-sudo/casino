package config

import (
	"os"
	"strings"
	"time"
)

// Config is loaded from the environment. Secrets have local-dev defaults so
// docker compose / go run work without extra files; override them in any
// shared or production environment.
type Config struct {
	HTTPAddr               string
	DatabaseURL            string
	RedisURL               string
	TelegramBotToken       string
	AdminBootstrapUsername string
	AdminBootstrapPassword string
	AdminSupportUsername   string
	AdminSupportPassword   string
	AdminFinanceUsername   string
	AdminFinancePassword   string
	JWTSecret              string
	CORSOrigin             string
	TelegramAuthMaxAge     time.Duration
	ShutdownGrace          time.Duration
}

func Load() Config {
	return Config{
		HTTPAddr:               env("HTTP_ADDR", ":8080"),
		DatabaseURL:            env("DATABASE_URL", "postgres://casino:casino@localhost:5432/casino?sslmode=disable"),
		RedisURL:               env("REDIS_URL", "redis://localhost:6379/0"),
		TelegramBotToken:       env("TELEGRAM_BOT_TOKEN", "dev-telegram-bot-token"),
		AdminBootstrapUsername: env("ADMIN_BOOTSTRAP_USERNAME", "bootstrap"),
		AdminBootstrapPassword: env("ADMIN_BOOTSTRAP_PASSWORD", "dev-admin-password"),
		AdminSupportUsername:   env("ADMIN_SUPPORT_USERNAME", "support"),
		AdminSupportPassword:   env("ADMIN_SUPPORT_PASSWORD", "dev-support-password"),
		AdminFinanceUsername:   env("ADMIN_FINANCE_USERNAME", "finance"),
		AdminFinancePassword:   env("ADMIN_FINANCE_PASSWORD", "dev-finance-password"),
		JWTSecret:              env("JWT_SECRET", "dev-jwt-secret-change-me"),
		CORSOrigin:             env("CORS_ORIGIN", "*"),
		TelegramAuthMaxAge:     24 * time.Hour,
		ShutdownGrace:          15 * time.Second,
	}
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v)
	}
	return fallback
}
