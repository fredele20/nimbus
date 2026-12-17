package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/viper"
)

// Load loads and validates configurations required by the HTTP API
func Load() (Config, error) {
	cfg, err := loadConfig()
	if err != nil {
		return Config{}, err
	}

	if err := validateAPI(cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// LoadWorker loads and validates configuration required by background workers
func LoadWorker() (Config, error) {
	cfg, err := loadConfig()
	if err != nil {
		return Config{}, err
	}

	if cfg.Database.DirectURL == "" {
		return Config{}, errors.New("direct database URL is required by the worker")
	}

	cfg.Database.URL = cfg.Database.DirectURL

	if err := validateWorker(cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// loadConfig performs shared configuration loading.
// Executable-specific validation happens in Load and LoadWorker

func loadConfig() (Config, error) {
	v := viper.New()

	v.SetConfigFile(".env")
	v.SetConfigType("env")

	// Explicitly bind environment variables.
	// This allows OS environment variables to override .env values.
	if err := bindEnvironment(v); err != nil {
		return Config{}, fmt.Errorf("bind environment variables: %w", err)
	}

	// Read .env. Environment variables take precedence over file values.
	if err := v.ReadInConfig(); err != nil {
		var configFileNotFound viper.ConfigFileNotFoundError

		if !errors.Is(err, os.ErrNotExist) &&
			!errors.As(err, &configFileNotFound) {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	}

	setDefaults(v)

	cfg := Config{
		App: AppConfig{
			Env: v.GetString(EnvApp),
		},
		Server: ServerConfig{
			Host: v.GetString(EnvAppHost),
			Port: v.GetString(EnvAppPort),
		},
		Database: DatabaseConfig{
			URL:       v.GetString(EnvDatabaseURL),
			DirectURL: v.GetString(EnvDatabaseDirectURL),
			Host:      v.GetString(EnvDBHost),
			Port:      v.GetInt(EnvDBPort),
			User:      v.GetString(EnvDBUser),
			Password:  v.GetString(EnvDBPassword),
			Name:      v.GetString(EnvDBName),
			SSLMode:   v.GetString(EnvDBSSLMode),
		},
		Redis: RedisConfig{
			Host: v.GetString(EnvRedisHost),
			Port: v.GetInt(EnvRedisPort),
		},
		Logger: LoggerConfig{
			Level: v.GetString(EnvLogLevel),
		},
		JWT: JWTConfig{
			Secret: v.GetString(EnvJWTSecret),
		},
		Worker: WorkerConfig{
			LedgerReconciliationInterval: v.GetDuration(
				EnvLedgerReconciliationInterval,
			),
		},
	}

	return cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault(EnvAppHost, "0.0.0.0")
	v.SetDefault(EnvAppPort, "8080")
	v.SetDefault(EnvApp, "development")

	v.SetDefault(EnvDBHost, "localhost")
	v.SetDefault(EnvDBPort, 5432)
	v.SetDefault(EnvDBUser, "postgres")
	v.SetDefault(EnvDBPassword, "postgres")
	v.SetDefault(EnvDBName, "nimbus")
	v.SetDefault(EnvDBSSLMode, "disable")

	v.SetDefault(EnvRedisHost, "localhost")
	v.SetDefault(EnvRedisPort, 6379)

	v.SetDefault(EnvLogLevel, "debug")

	v.SetDefault(EnvLedgerReconciliationInterval, "24h")
}

// validateAPI validates the settings required by the HTTP API
func validateAPI(cfg Config) error {
	if cfg.Server.Port == "" {
		return errors.New("server port is required")
	}

	if err := validateDatabase(cfg.Database); err != nil {
		return err
	}

	if cfg.Redis.Host == "" {
		return errors.New("redis host is required")
	}

	if cfg.JWT.Secret == "" {
		return errors.New("jwt secret is required")
	}

	if err := validateLogger(cfg.Logger); err != nil {
		return err
	}

	return nil
}

// validateWorker validates settings required by background workers
func validateWorker(cfg Config) error {
	if err := validateDatabase(cfg.Database); err != nil {
		return err
	}

	if err := validateLogger(cfg.Logger); err != nil {
		return err
	}

	if cfg.Worker.LedgerReconciliationInterval <= 0 {
		return fmt.Errorf(
			"invalid ledger reconciliation interval %q: must be a positive duration such as 24h or 30m",
			cfg.Worker.LedgerReconciliationInterval,
		)
	}

	return nil
}

func validateDatabase(cfg DatabaseConfig) error {
	if cfg.URL == "" {
		if cfg.Host == "" {
			return errors.New("database host is required")
		}

		if cfg.Name == "" {
			return errors.New("database name is required")
		}
	}

	return nil
}

func validateLogger(cfg LoggerConfig) error {
	switch cfg.Level {
	case "debug", "info", "warn", "error":
		return nil
	default:
		return fmt.Errorf("invalid log level %q: must be one of debug, info, warn, error", cfg.Level)
	}
}

func bindEnvironment(v *viper.Viper) error {
	keys := []string{
		EnvAppHost,
		EnvAppPort,
		EnvApp,

		EnvDatabaseURL,
		EnvDatabaseDirectURL,
		EnvDBHost,
		EnvDBPort,
		EnvDBUser,
		EnvDBPassword,
		EnvDBName,
		EnvDBSSLMode,

		EnvRedisHost,
		EnvRedisPort,
		EnvLogLevel,
		EnvJWTSecret,
		EnvLedgerReconciliationInterval,
	}

	for _, key := range keys {
		if err := v.BindEnv(key); err != nil {
			return fmt.Errorf("bind %s: %w", key, err)
		}
	}

	return nil
}
