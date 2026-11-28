package models

import (
	"time"

	"github.com/jkaninda/goma-admin/internal/crypto"
	"github.com/jkaninda/logger"
	"gorm.io/gorm"
)

type InstanceStatus string

const (
	InstanceStatusActive    InstanceStatus = "active"
	InstanceStatusInactive  InstanceStatus = "inactive"
	InstanceStatusUnhealthy InstanceStatus = "unhealthy"
	InstanceStatusUnknown   InstanceStatus = "unknown"
)

type InstanceEnvironment string

const (
	EnvironmentDevelopment InstanceEnvironment = "development"
	EnvironmentStaging     InstanceEnvironment = "staging"
	EnvironmentProduction  InstanceEnvironment = "production"
	EnvironmentTesting     InstanceEnvironment = "testing"
)

// Instance represents a Goma Gateway instance/environment
type Instance struct {
	ID                  uint        `gorm:"primaryKey" json:"id" yaml:"id"`
	Name                string      `gorm:"uniqueIndex;not null;size:255" json:"name" yaml:"name"`
	Environment         string      `gorm:"size:100;index" json:"environment" yaml:"environment"`
	Description         string      `gorm:"type:text" json:"description,omitempty" yaml:"description,omitempty"`
	Endpoint            string      `gorm:"not null;size:500" json:"endpoint" yaml:"endpoint"`
	EnableMetrics       bool        `gorm:"default:false" json:"enableMetrics" yaml:"enableMetrics"`
	MetricsEndpoint     string      `gorm:"size:500" json:"metricsEndpoint,omitempty" yaml:"metricsEndpoint,omitempty"`
	MetricsAuthType     string      `gorm:"size:50" json:"metricsAuthType,omitempty" yaml:"metricsAuthType,omitempty"`
	MetricsAuthValue    string      `gorm:"size:500" json:"-" yaml:"-"`
	HasMetricsAuth      bool        `gorm:"-" json:"hasMetricsAuth" yaml:"-"`
	HealthEndpoint      string      `gorm:"size:500" json:"healthEndpoint,omitempty" yaml:"healthEndpoint,omitempty"`
	Version             string      `gorm:"size:50" json:"version,omitempty" yaml:"version,omitempty"`
	Region              string      `gorm:"size:100" json:"region,omitempty" yaml:"region,omitempty"`
	Tags                StringArray `gorm:"type:text[]" json:"tags,omitempty" yaml:"tags,omitempty"`
	LastSeen            *time.Time  `gorm:"index" json:"lastSeen,omitempty" yaml:"lastSeen,omitempty"`
	Status              string      `gorm:"size:50;default:'unknown';index" json:"status" yaml:"status"`
	Enabled             bool        `gorm:"default:true;index" json:"enabled" yaml:"enabled"`
	BuiltIn             bool        `gorm:"default:false;index" json:"builtIn" yaml:"builtIn"`
	WriteConfig         bool        `gorm:"default:true" json:"writeConfig" yaml:"writeConfig"`
	IncludeDockerRoutes bool        `gorm:"default:false" json:"includeDockerRoutes" yaml:"includeDockerRoutes"`
	RepositoryID        *uint       `gorm:"index" json:"repositoryId,omitempty" yaml:"repositoryId,omitempty"`
	RepositoryPath      string      `gorm:"size:500" json:"repositoryPath,omitempty" yaml:"repositoryPath,omitempty"`
	AutoSync            bool        `gorm:"default:false" json:"autoSync" yaml:"autoSync"`

	// Reload: Admin calls the gateway's reload endpoint (gateway.reload) after
	// each config change so it applies at once instead of on the next poll or
	// file event.
	ReloadEnabled     bool       `gorm:"default:false" json:"reloadEnabled" yaml:"reloadEnabled"`
	ReloadURL         string     `gorm:"size:500" json:"reloadUrl,omitempty" yaml:"reloadUrl,omitempty"`
	ReloadToken       string     `gorm:"size:1000" json:"-" yaml:"-"`
	HasReloadToken    bool       `gorm:"-" json:"hasReloadToken" yaml:"-"`
	LastReloadAt      *time.Time `json:"lastReloadAt,omitempty" yaml:"-"`
	LastReloadStatus  string     `gorm:"size:50" json:"lastReloadStatus,omitempty" yaml:"-"`
	LastReloadMessage string     `gorm:"type:text" json:"lastReloadMessage,omitempty" yaml:"-"`
	LastReloadRoutes  int        `json:"lastReloadRoutes,omitempty" yaml:"-"`

	// Route health: the gateway's /healthz/routes (monitoring.enableRouteHealthCheck).
	RouteHealthEnabled  bool   `gorm:"default:false" json:"routeHealthEnabled" yaml:"routeHealthEnabled"`
	RouteHealthEndpoint string `gorm:"size:500" json:"routeHealthEndpoint,omitempty" yaml:"routeHealthEndpoint,omitempty"`

	// Analytics: the Redis stream the gateway writes (gateway.analytics).
	AnalyticsEnabled  bool   `gorm:"default:false" json:"analyticsEnabled" yaml:"analyticsEnabled"`
	AnalyticsRedisURL string `gorm:"size:1000" json:"-" yaml:"-"`
	HasAnalyticsRedis bool   `gorm:"-" json:"hasAnalyticsRedis" yaml:"-"`
	AnalyticsStream   string `gorm:"size:255" json:"analyticsStream,omitempty" yaml:"analyticsStream,omitempty"`
	// GatewayID filters the stream when several gateways share it (analytics.gatewayId).
	AnalyticsGatewayID string `gorm:"size:255" json:"analyticsGatewayId,omitempty" yaml:"analyticsGatewayId,omitempty"`

	// GatewayConfig is the instance's gateway-level config (the `gateway:` block
	// and friends of goma.yml), rendered by the gateway config endpoints. The
	// gateway reads it only at startup.
	GatewayConfig JSONB     `gorm:"type:jsonb" json:"gatewayConfig,omitempty" yaml:"-"`
	Metadata      JSONB     `gorm:"type:jsonb" json:"metadata,omitempty" yaml:"metadata,omitempty"`
	CreatedAt     time.Time `gorm:"column:created_at" json:"createdAt" yaml:"createdAt"`
	UpdatedAt     time.Time `gorm:"column:updated_at" json:"updatedAt" yaml:"updatedAt"`

	Routes      []Route      `gorm:"foreignKey:InstanceID" json:"routes,omitempty" yaml:"routes,omitempty"`
	Middlewares []Middleware `gorm:"foreignKey:InstanceID" json:"middlewares,omitempty" yaml:"middlewares,omitempty"`
}

func (Instance) TableName() string {
	return "instances"
}

// BeforeCreate hook to set defaults and encrypt secrets.
func (i *Instance) BeforeCreate(tx *gorm.DB) error {
	if i.Status == "" {
		i.Status = "unknown"
	}
	i.BeforeCreateSecrets()
	return nil
}

// Secrets are plaintext in memory and encrypted at rest. They are encrypted on
// every write (BeforeCreate here, InstanceRepository.Update) and decrypted on
// every read, so a service never handles ciphertext.

// secrets returns the instance's secret fields.
func (i *Instance) secrets() map[string]*string {
	return map[string]*string{
		"MetricsAuthValue":  &i.MetricsAuthValue,
		"ReloadToken":       &i.ReloadToken,
		"AnalyticsRedisURL": &i.AnalyticsRedisURL,
	}
}

// EncryptedSecrets returns the secrets as they are stored.
func (i *Instance) EncryptedSecrets() (metricsAuth, reloadToken, analyticsRedisURL string) {
	return EncryptSecret(i.MetricsAuthValue), EncryptSecret(i.ReloadToken), EncryptSecret(i.AnalyticsRedisURL)
}

func (i *Instance) BeforeCreateSecrets() {
	for _, v := range i.secrets() {
		*v = EncryptSecret(*v)
	}
}

// AfterFind decrypts secrets and populates computed fields after loading from DB.
func (i *Instance) AfterFind(tx *gorm.DB) error {
	for name, v := range i.secrets() {
		*v = DecryptSecret(*v, "instance", i.ID, name)
	}
	i.HasMetricsAuth = i.MetricsAuthValue != ""
	i.HasReloadToken = i.ReloadToken != ""
	i.HasAnalyticsRedis = i.AnalyticsRedisURL != ""
	return nil
}

// RefreshComputed recomputes the has* flags after secrets changed in memory.
func (i *Instance) RefreshComputed() {
	i.HasMetricsAuth = i.MetricsAuthValue != ""
	i.HasReloadToken = i.ReloadToken != ""
	i.HasAnalyticsRedis = i.AnalyticsRedisURL != ""
}

// AfterCreate restores the plaintext secrets BeforeCreate encrypted.
func (i *Instance) AfterCreate(tx *gorm.DB) error {
	return i.AfterFind(tx)
}

// EncryptSecret encrypts a secret for storage. Empty and already encrypted
// values are returned as they are.
func EncryptSecret(plaintext string) string {
	if plaintext == "" || crypto.IsEncrypted(plaintext) {
		return plaintext
	}
	encrypted, err := crypto.Encrypt(plaintext)
	if err != nil {
		logger.Error("Failed to encrypt secret", "error", err)
		return plaintext
	}
	return encrypted
}

// DecryptSecret decrypts a stored secret. A value without the encryption
// prefix is returned as it is: earlier releases could store some secrets in
// plaintext, and they are encrypted on the next write.
func DecryptSecret(stored, resource string, id uint, field string) string {
	if stored == "" || !crypto.IsEncrypted(stored) {
		return stored
	}
	decrypted, err := crypto.Decrypt(stored)
	if err != nil {
		logger.Error("Failed to decrypt secret", "resource", resource, "id", id, "field", field, "error", err)
		return ""
	}
	return decrypted
}

func (i *Instance) IsHealthy() bool {
	if i.Status != "active" || !i.Enabled {
		return false
	}
	if i.LastSeen == nil {
		return false
	}
	return time.Since(*i.LastSeen) < 5*time.Minute
}

func (i *Instance) UpdateStatus(status string) {
	i.Status = status
	now := time.Now()
	i.LastSeen = &now
}
