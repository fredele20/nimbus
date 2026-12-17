package config

const (
	EnvAppHost = "APP_HOST"
	EnvAppPort = "APP_PORT"
	EnvApp     = "APP_ENV"

	EnvDatabaseURL       = "DATABASE_URL"
	EnvDatabaseDirectURL = "DATABASE_DIRECT_URL"

	EnvDBHost     = "DB_HOST"
	EnvDBPort     = "DB_PORT"
	EnvDBUser     = "DB_USER"
	EnvDBPassword = "DB_PASSWORD"
	EnvDBName     = "DB_NAME"
	EnvDBSSLMode  = "DB_SSLMODE"

	EnvRedisHost = "REDIS_HOST"
	EnvRedisPort = "REDIS_PORT"

	EnvLogLevel = "LOG_LEVEL"

	EnvJWTSecret = "JWT_SECRET"

	EnvLedgerReconciliationInterval = "LEDGER_RECONCILIATION_INTERVAL"
)
