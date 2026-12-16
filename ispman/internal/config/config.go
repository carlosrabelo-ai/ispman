package config

import (
	"fmt"
	"os"
	"strings"
)

// Config holds runtime configuration for the ISPMan server.
type Config struct {
	HTTPAddr                string
	DatabaseURL             string
	SessionSecret           string
	AutoMigrate             bool
	SeedDemo                bool
	FreeradiusDefaultSecret string
}

// Load reads configuration from environment variables with safe defaults.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:                envOrDefault("HTTP_ADDR", ":8080"),
		DatabaseURL:             os.Getenv("DATABASE_URL"),
		SessionSecret:           envOrDefault("SESSION_SECRET", "dev-session-secret-change-in-prod"),
		AutoMigrate:             envBool("AUTO_MIGRATE", true),
		SeedDemo:                envBool("SEED_DEMO", true),
		FreeradiusDefaultSecret: envOrDefault("FREERADIUS_DEFAULT_SECRET", "testing123"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
