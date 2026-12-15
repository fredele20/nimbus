package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadWorkerUsesDefaultReconciliationInterval(t *testing.T) {
	cfg, err := LoadWorker()
	if err != nil {
		t.Fatalf("LoadWorker() error = %v", err)
	}

	expected := 24 * time.Hour

	if cfg.Worker.LedgerReconciliationInterval != expected {
		t.Fatalf("expected default reconciliation interval %s, got %s", expected, cfg.Worker.LedgerReconciliationInterval)
	}
}

func TestLoadWorkerUsesConfiguredReconciliationInterval(t *testing.T) {
	t.Setenv(EnvLedgerReconciliationInterval, "45m")

	cfg, err := LoadWorker()
	if err != nil {
		t.Fatalf("LoadWorker() error = %v", err)
	}

	expected := 45 * time.Minute
	if cfg.Worker.LedgerReconciliationInterval != expected {
		t.Fatalf("expected default reconciliation interval %s, got %s", expected, cfg.Worker.LedgerReconciliationInterval)
	}
}

func TestLoadWorkerRejectsInvalidReconciliationInterval(t *testing.T) {
	t.Setenv(EnvLedgerReconciliationInterval, "invalid reconciliation time")

	_, err := LoadWorker()
	if err == nil {
		t.Fatal("expected LoadWorker() to reject invalid interval")
	}

	if !strings.Contains(err.Error(), "positive duration") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateWorkerDoesNotRequireRedisOrJWT(t *testing.T) {
	cfg := Config{
		Database: DatabaseConfig{
			Host: "localhost",
			Name: "nimbus",
		},
		Logger: LoggerConfig{
			Level: "info",
		},
		Worker: WorkerConfig{
			LedgerReconciliationInterval: 24 * time.Hour,
		},
	}

	if err := validateWorker(cfg); err != nil {
		t.Fatalf("validateWorker() unexpectedly failed: %v", err)
	}
}

func TestValidateWorkerRejectsNonPositiveInterval(t *testing.T) {
	cfg := Config{
		Database: DatabaseConfig{
			Host: "localhost",
			Name: "nimbus",
		},
		Logger: LoggerConfig{
			Level: "info",
		},
		Worker: WorkerConfig{
			LedgerReconciliationInterval: -24 * time.Hour,
		},
	}

	if err := validateWorker(cfg); err == nil {
		t.Fatal("expected validateWorker() to reject non-positive interval")
	}
}

func TestValidateAPIStillRequiresJWTSecret(t *testing.T) {
	cfg := Config{
		Server: ServerConfig{
			Port: "8080",
		},
		Database: DatabaseConfig{
			Host: "localhost",
			Name: "nimbus",
		},
		Redis: RedisConfig{
			Host: "localhost",
		},
		Logger: LoggerConfig{
			Level: "info",
		},
	}

	err := validateAPI(cfg)
	if err == nil {
		t.Fatal("expected validateAPI() to require JWT secret")
	}

	if !strings.Contains(err.Error(), "jwt secret is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}
