package app

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Address       string
	DatabasePath  string
	BackupDir     string
	CookieSecure  bool
	SessionExpiry time.Duration
}

func LoadConfig() (Config, error) {
	cfg := Config{
		Address:       env("APP_ADDRESS", ":8080"),
		DatabasePath:  env("DATABASE_PATH", "data/dulce-control.db"),
		BackupDir:     env("BACKUP_DIR", "backups"),
		SessionExpiry: 14 * 24 * time.Hour,
	}
	secure, err := strconv.ParseBool(env("COOKIE_SECURE", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("COOKIE_SECURE: %w", err)
	}
	cfg.CookieSecure = secure
	if cfg.Address == "" || cfg.DatabasePath == "" || cfg.BackupDir == "" {
		return Config{}, fmt.Errorf("address, database path, and backup directory are required")
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
