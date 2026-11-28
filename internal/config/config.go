package config

import (
	"fmt"
	"strings"
	"time"

	goutils "github.com/jkaninda/go-utils"
	"github.com/jkaninda/goma-admin/internal/crypto"
	"github.com/jkaninda/okapi"
	"github.com/jkaninda/okapi/okapicli"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func New(app *okapi.Okapi, cli *okapicli.CLI) (*Config, error) {
	// Parse flags
	if err := cli.Parse(); err != nil {
		return nil, err
	}
	port := cli.GetInt("port")
	cfg := &Config{
		Database: DatabaseConfig{
			dbHost:     goutils.Env("GOMA_DB_HOST", "localhost"),
			dbUser:     goutils.Env("GOMA_DB_USER", "goma"),
			dbPassword: goutils.Env("GOMA_DB_PASSWORD", "goma"),
			dbName:     goutils.Env("GOMA_DB_NAME", "goma"),
			dbPort:     goutils.EnvInt("GOMA_DB_PORT", 5432),
			dbSslMode:  goutils.Env("GOMA_DB_SSL_MODE", "disable"),
			dbURL:      goutils.Env("GOMA_DB_URL", ""),
		},
		Server: ServerConfig{
			enableDocs:  goutils.EnvBool("GOMA_ENABLE_DOCS", true),
			Port:        goutils.EnvInt("GOMA_PORT", port),
			Environment: goutils.Env("GOMA_ENVIRONMENT", "development"),
		},
		Cors: CorsConfig{
			AllowedOrigins: parseCorsOrigins(goutils.Env("GOMA_CORS_ALLOWED_ORIGINS", "")),
		},
		JWT: JWTConfig{
			Secret: goutils.Env("GOMA_JWT_SECRET", "default-secret-key"),
			Issuer: goutils.Env("GOMA_JWT_ISSUER", "goma-admin"),
		},
		Auth: AuthConfig{
			AdminEmail:    goutils.Env("GOMA_ADMIN_EMAIL", "admin@example.com"),
			AdminPassword: goutils.Env("GOMA_ADMIN_PASSWORD", "Admin@1234"),
		},
		Log: LogConfig{
			Level: goutils.Env("GOMA_LOG_LEVEL", "info"),
		},
		Docker: DockerConfig{
			Enabled:      goutils.EnvBool("GOMA_DOCKER_ENABLED", true),
			DockerHost:   goutils.Env("GOMA_DOCKER_HOST", "unix:///var/run/docker.sock"),
			PollInterval: parseDuration(goutils.Env("GOMA_DOCKER_POLL_INTERVAL", "10s"), 10*time.Second),
			EnableSwarm:  goutils.EnvBool("GOMA_DOCKER_ENABLE_SWARM", false),
		},
		OAuth: OAuthConfig{
			BaseURL: goutils.Env("GOMA_BASE_URL", "http://localhost:9000"),
		},
		Encryption: EncryptionConfig{
			Key: goutils.Env("GOMA_ENCRYPTION_KEY", ""),
		},
		HealthCheck: HealthCheckConfig{
			Enabled:  goutils.EnvBool("GOMA_HEALTH_CHECK_ENABLED", true),
			Interval: parseDuration(goutils.Env("GOMA_HEALTH_CHECK_INTERVAL", "30s"), 30*time.Second),
			Timeout:  parseDuration(goutils.Env("GOMA_HEALTH_CHECK_TIMEOUT", "5s"), 5*time.Second),
		},
		RepoSync: RepoSyncConfig{
			Enabled:  goutils.EnvBool("GOMA_REPO_SYNC_ENABLED", true),
			Interval: parseDuration(goutils.Env("GOMA_REPO_SYNC_INTERVAL", "2m"), 2*time.Minute),
		},
		TLS: TLSConfig{
			AcmeStorageFile: goutils.Env("GOMA_ACME_STORAGE_FILE", "/etc/letsencrypt/acme.json"),
			CertsDir:        goutils.Env("GOMA_CERTS_DIR", "/etc/goma/certs"),
		},
		Gateway: GatewayConfig{
			Binary:         goutils.Env("GOMA_GATEWAY_BINARY", "goma"),
			SigningKey:     goutils.Env("GOMA_BUNDLE_SIGNING_KEY", ""),
			ReloadDebounce: parseDuration(goutils.Env("GOMA_RELOAD_DEBOUNCE", "1s"), time.Second),
			ReloadTimeout:  parseDuration(goutils.Env("GOMA_RELOAD_TIMEOUT", "30s"), 30*time.Second),
		},
		MetricsHistory: MetricsHistoryConfig{
			Enabled:   goutils.EnvBool("GOMA_METRICS_HISTORY_ENABLED", true),
			Interval:  parseDuration(goutils.Env("GOMA_METRICS_HISTORY_INTERVAL", "1m"), time.Minute),
			Retention: parseDuration(goutils.Env("GOMA_METRICS_HISTORY_RETENTION", "168h"), 7*24*time.Hour),
		},
		ProvidersDir: goutils.Env("GOMA_PROVIDERS_DIR", "/etc/goma/providers"),
		WebDir:       goutils.Env("GOMA_WEB_DIR", ""),
	}
	if err := cfg.initialize(app); err != nil {
		return nil, err
	}
	return cfg, nil

}
func (c *Config) validate() error {
	if c.Server.Port == 0 {
		return fmt.Errorf("GOMA_PORT is required")
	}
	if c.JWT.Secret == "" {
		return fmt.Errorf("GOMA_JWT_SECRET is required")
	}
	return nil
}

func (c *Config) initialize(app *okapi.Okapi) error {
	if err := c.validate(); err != nil {
		return err
	}
	var dsn string
	if c.Database.dbURL != "" {
		dsn = c.Database.dbURL
	} else {
		dsn = fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%d sslmode=%s", c.Database.dbHost, c.Database.dbUser, c.Database.dbPassword, c.Database.dbName, c.Database.dbPort, c.Database.dbSslMode)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return err
	}
	c.Database.DB = db

	// Init encryption — prefer dedicated key, fall back to JWT secret
	encKey := c.Encryption.Key
	if encKey == "" {
		encKey = c.JWT.Secret
	}
	crypto.Init(encKey)

	// Init Doc
	if c.Server.enableDocs {
		app.WithOpenAPIDocs(okapi.OpenAPI{
			Title:       AppName,
			Version:     Version,
			UI:          okapi.SwaggerUI,
			StrictDocUI: true,
		})
	}
	app.WithPort(c.Server.Port)

	if err := goutils.SetEnv("ENV", goutils.Env("ENV", c.Server.Environment)); err != nil {
		return err
	}
	return nil
}

func parseDuration(raw string, fallback time.Duration) time.Duration {
	d, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return d
}

func parseCorsOrigins(raw string) []string {
	if raw == "" {
		return []string{"*"}
	}
	var origins []string
	for _, s := range strings.Split(raw, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			origins = append(origins, s)
		}
	}
	if len(origins) == 0 {
		return []string{"*"}
	}
	return origins
}
