package models

import (
	"time"

	"gorm.io/gorm"
)

// Repository represents a git repository containing Goma Gateway configurations.
type Repository struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	Name      string `gorm:"uniqueIndex;not null;size:255" json:"name"`
	URL       string `gorm:"not null;size:500" json:"url"`
	Branch    string `gorm:"size:100;default:'main'" json:"branch"`
	AuthType  string `gorm:"size:50" json:"authType,omitempty"`
	AuthValue string `gorm:"size:1000" json:"-"`
	HasAuth   bool   `gorm:"-" json:"hasAuth"`
	// KnownHosts holds known_hosts lines for SSH auth. Host keys are always
	// verified, as Goma Gateway's own git provider does.
	KnownHosts string `gorm:"type:text" json:"knownHosts,omitempty"`
	// WebhookSecret authenticates push webhooks: GitHub/Gitea HMAC signatures,
	// GitLab's X-Gitlab-Token, or X-Goma-Webhook-Token for anything else.
	WebhookSecret    string     `gorm:"size:1000" json:"-"`
	HasWebhookSecret bool       `gorm:"-" json:"hasWebhookSecret"`
	LastSyncedAt     *time.Time `json:"lastSyncedAt,omitempty"`
	LastCommit       string     `gorm:"size:100" json:"lastCommit,omitempty"`
	Status           string     `gorm:"size:50;default:'pending'" json:"status"`
	StatusMessage    string     `gorm:"type:text" json:"statusMessage,omitempty"`
	CreatedAt        time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt        time.Time  `gorm:"column:updated_at" json:"updatedAt"`
}

func (Repository) TableName() string {
	return "repositories"
}

// AfterFind decrypts secrets and populates computed fields. Secrets are
// plaintext in memory and encrypted on every write (BeforeCreate,
// RepositoryRepository.Update).
func (r *Repository) AfterFind(tx *gorm.DB) error {
	r.AuthValue = DecryptSecret(r.AuthValue, "repository", r.ID, "AuthValue")
	r.WebhookSecret = DecryptSecret(r.WebhookSecret, "repository", r.ID, "WebhookSecret")
	r.HasAuth = r.AuthValue != ""
	r.HasWebhookSecret = r.WebhookSecret != ""
	return nil
}

func (r *Repository) BeforeCreate(tx *gorm.DB) error {
	r.AuthValue = EncryptSecret(r.AuthValue)
	r.WebhookSecret = EncryptSecret(r.WebhookSecret)
	return nil
}

func (r *Repository) AfterCreate(tx *gorm.DB) error {
	return r.AfterFind(tx)
}
