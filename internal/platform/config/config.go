package config

import (
	"fmt"
	"time"
)

type Config struct {
	App      AppConfig
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Logger   LoggerConfig
	JWT      JWTConfig
	Worker   WorkerConfig
}

type AppConfig struct {
	Port string
	Host string
	Log  LoggerConfig
	Env  string
}

type ServerConfig struct {
	Host string
	Port string
}

func (s ServerConfig) Address() string {
	return fmt.Sprintf("%s:%s", s.Host, s.Port)
}

type DatabaseConfig struct {
	URL       string
	DirectURL string
	Host      string
	Port      int
	User      string
	Password  string
	Name      string
	SSLMode   string
}

func (d DatabaseConfig) DSN() string {
	if d.URL != "" {
		return d.URL
	}

	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		d.Host,
		d.Port,
		d.User,
		d.Password,
		d.Name,
		d.SSLMode,
	)
}

type RedisConfig struct {
	Host string
	Port int
}

func (r RedisConfig) Address() string {
	return fmt.Sprintf("%s:%d", r.Host, r.Port)
}

type LoggerConfig struct {
	Level string
}

type JWTConfig struct {
	Secret string
}

// WorkerConfig contains configurations used by background workers
type WorkerConfig struct {
	LedgerReconciliationInterval time.Duration
}
