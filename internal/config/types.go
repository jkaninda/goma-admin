package config

import (
	"time"

	"gorm.io/gorm"
)

type Config struct {
	Database       DatabaseConfig
	Server         ServerConfig
	Cors           CorsConfig
	JWT            JWTConfig
	Auth           AuthConfig
	OAuth          OAuthConfig
	Encryption     EncryptionConfig
	Log            LogConfig
	Docker         DockerConfig
	HealthCheck    HealthCheckConfig
	RepoSync       RepoSyncConfig
	TLS            TLSConfig
	Gateway        GatewayConfig
	MetricsHistory MetricsHistoryConfig
	ProvidersDir   string

	// WebDir overrides where the dashboard is served from. The UI is normally
	// embedded in the binary (internal/web); setting GOMA_WEB_DIR serves it
	// from this directory instead, for frontend development or a customized
	// build.
	WebDir string
}

// GatewayConfig holds settings for talking to Goma Gateway itself.
type GatewayConfig struct {
	// Binary is the goma CLI, used to sign provider bundles with the
	// gateway's own canonical serialization.
	Binary string
	// SigningKey is the base64 Ed25519 private key (goma config keygen) that
	// signs bundles served by the HTTP provider endpoint. Empty disables
	// signing.
	SigningKey string
	// ReloadDebounce coalesces config writes before calling a gateway's
	// reload endpoint, so a bulk import triggers one reload.
	ReloadDebounce time.Duration
	// ReloadTimeout bounds one reload request.
	ReloadTimeout time.Duration
}

// MetricsHistoryConfig controls the periodic metrics sampler.
type MetricsHistoryConfig struct {
	Enabled   bool
	Interval  time.Duration
	Retention time.Duration
}

type TLSConfig struct {
	AcmeStorageFile string
	CertsDir        string
}

type DockerConfig struct {
	Enabled      bool
	DockerHost   string
	PollInterval time.Duration
	EnableSwarm  bool
}

type DatabaseConfig struct {
	DB         *gorm.DB
	dbHost     string
	dbUser     string
	dbPassword string
	dbName     string
	dbPort     int
	dbSslMode  string
	dbURL      string
}
type AuthConfig struct {
	AdminEmail    string
	AdminPassword string
}

type ServerConfig struct {
	Port        int
	Environment string
	enableDocs  bool
}

type CorsConfig struct {
	AllowedOrigins []string
}

type JWTConfig struct {
	Secret string
	Issuer string
}

type LogConfig struct {
	Level string
}

type HealthCheckConfig struct {
	Enabled  bool
	Interval time.Duration
	Timeout  time.Duration
}

type RepoSyncConfig struct {
	Enabled  bool
	Interval time.Duration
}

type EncryptionConfig struct {
	Key string // AES-256 encryption key for secrets at rest
}

type OAuthConfig struct {
	BaseURL string // Base URL for OAuth callbacks, e.g. "http://localhost:8080"
}
