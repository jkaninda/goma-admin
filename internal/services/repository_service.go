package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"io"
	"net/http"
	"strings"

	"github.com/jkaninda/goma-admin/internal/dto"
	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/logger"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

// RepositoryService handles CRUD and sync for git repositories.
type RepositoryService struct {
	repo      *repository.RepositoryRepository
	git       *GitService
	configSvc *InstanceConfigService
}

// NewRepositoryService creates a new RepositoryService.
func NewRepositoryService(db *gorm.DB, git *GitService) *RepositoryService {
	return &RepositoryService{
		repo: repository.NewRepositoryRepository(db),
		git:  git,
	}
}

func (s *RepositoryService) List(c *okapi.Context) error {
	repos, err := s.repo.List(c.Request().Context())
	if err != nil {
		return c.AbortInternalServerError("Failed to list repositories", err)
	}
	return c.OK(repos)
}

func (s *RepositoryService) Get(c *okapi.Context, input *dto.RepositoryByIDRq) error {
	repo, err := s.repo.GetByID(c.Request().Context(), uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Repository not found", err)
	}
	return c.OK(repo)
}

func (s *RepositoryService) Create(c *okapi.Context, input *dto.CreateRepositoryRq) error {
	branch := input.Body.Branch
	if branch == "" {
		branch = "main"
	}

	repo := &models.Repository{
		Name:          input.Body.Name,
		URL:           input.Body.URL,
		Branch:        branch,
		AuthType:      input.Body.AuthType,
		AuthValue:     input.Body.AuthValue,
		KnownHosts:    input.Body.KnownHosts,
		WebhookSecret: input.Body.WebhookSecret,
		Status:        "pending",
	}
	if msg := validateRepositoryAuth(repo); msg != "" {
		return c.AbortBadRequest(msg)
	}

	if err := s.repo.Create(c.Request().Context(), repo); err != nil {
		return c.AbortInternalServerError("Failed to create repository", err)
	}

	// Clone asynchronously — use background context since the HTTP request will be done
	go func() {
		bgCtx := context.Background()
		commit, err := s.git.Clone(repo)
		if err != nil {
			logger.Error("Failed to clone repository", "repo", repo.Name, "error", err)
			_ = s.repo.UpdateSyncStatus(bgCtx, repo.ID, "error", err.Error(), "")
		} else {
			_ = s.repo.UpdateSyncStatus(bgCtx, repo.ID, "synced", "", commit)
		}
	}()

	return c.Created(repo)
}

// validateRepositoryAuth returns why the credentials cannot work, or "".
func validateRepositoryAuth(repo *models.Repository) string {
	switch repo.AuthType {
	case "", "token", "basic":
	case "ssh":
		if repo.AuthValue == "" {
			return "authValue must hold the SSH private key for ssh auth"
		}
		if strings.TrimSpace(repo.KnownHosts) == "" {
			return "knownHosts is required for ssh auth (host keys are always verified; get them with ssh-keyscan)"
		}
	default:
		return "authType must be token, basic or ssh"
	}
	return ""
}

func (s *RepositoryService) Update(c *okapi.Context, input *dto.UpdateRepositoryRq) error {
	ctx := c.Request().Context()

	existing, err := s.repo.GetByID(ctx, uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Repository not found", err)
	}

	existing.Name = input.Body.Name
	existing.URL = input.Body.URL
	if input.Body.Branch != "" {
		existing.Branch = input.Body.Branch
	}
	existing.AuthType = input.Body.AuthType
	existing.KnownHosts = input.Body.KnownHosts

	// Secrets stay plaintext in memory; the repository encrypts them on write.
	if input.Body.AuthType == "" || input.Body.ClearAuth {
		existing.AuthValue = ""
	} else if input.Body.AuthValue != "" {
		existing.AuthValue = input.Body.AuthValue
	}
	switch {
	case input.Body.ClearWebhookSecret:
		existing.WebhookSecret = ""
	case input.Body.WebhookSecret != "":
		existing.WebhookSecret = input.Body.WebhookSecret
	}
	if msg := validateRepositoryAuth(existing); msg != "" {
		return c.AbortBadRequest(msg)
	}

	if err := s.repo.Update(ctx, existing); err != nil {
		return c.AbortInternalServerError("Failed to update repository", err)
	}
	existing.HasAuth = existing.AuthValue != ""
	existing.HasWebhookSecret = existing.WebhookSecret != ""

	return c.OK(existing)
}

func (s *RepositoryService) Delete(c *okapi.Context, input *dto.RepositoryByIDRq) error {
	ctx := c.Request().Context()

	if err := s.repo.Delete(ctx, uint(input.ID)); err != nil {
		return c.AbortNotFound("Repository not found", err)
	}

	// Remove local clone
	if err := s.git.RemoveClone(uint(input.ID)); err != nil {
		logger.Error("Failed to remove repo clone", "repoID", input.ID, "error", err)
	}

	return c.NoContent()
}

func (s *RepositoryService) Sync(c *okapi.Context, input *dto.RepositoryByIDRq) error {
	ctx := c.Request().Context()

	repo, err := s.repo.GetByID(ctx, uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Repository not found", err)
	}
	return s.pullAndImport(c, repo)
}

// pullAndImport pulls a repository and, when the commit is new, imports it
// into its auto-sync instances.
func (s *RepositoryService) pullAndImport(c *okapi.Context, repo *models.Repository) error {
	ctx := c.Request().Context()
	commit, err := s.git.Sync(repo)
	if err != nil {
		_ = s.repo.UpdateSyncStatus(ctx, repo.ID, "error", err.Error(), "")
		return c.AbortInternalServerError("Sync failed", err)
	}

	_ = s.repo.UpdateSyncStatus(ctx, repo.ID, "synced", "", commit)
	if s.configSvc != nil && commit != repo.LastCommit {
		go s.configSvc.ImportRepository(context.Background(), repo, commit)
	}

	return c.OK(dto.SyncResult{Status: "synced", Commit: commit})
}

func (s *RepositoryService) Browse(c *okapi.Context, input *dto.RepositoryByIDRq) error {
	repo, err := s.repo.GetByID(c.Request().Context(), uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Repository not found", err)
	}

	if !s.git.Exists(repo.ID) {
		return c.AbortBadRequest("Repository has not been synced yet", nil)
	}

	path := c.Query("path")
	entries, err := s.git.Browse(repo.ID, path)
	if err != nil {
		return c.AbortBadRequest("Failed to browse path", err)
	}

	return c.OK(entries)
}

// SetInstanceConfigService lets a sync import the new commit right away.
func (s *RepositoryService) SetInstanceConfigService(svc *InstanceConfigService) {
	s.configSvc = svc
}

// maxWebhookBody bounds a push payload read for signature verification.
const maxWebhookBody = 25 << 20

// Webhook handles push notifications from Git providers. The repository must
// have a webhook secret; the request must prove it with one of:
//
//	X-Hub-Signature-256: sha256=<hmac>  (GitHub)
//	X-Gitea-Signature / X-Gogs-Signature: <hex hmac>  (Gitea, Gogs, Forgejo)
//	X-Gitlab-Token: <secret>  (GitLab)
//	X-Goma-Webhook-Token: <secret>  (anything else)
func (s *RepositoryService) Webhook(c *okapi.Context, input *dto.RepositoryByIDRq) error {
	ctx := c.Request().Context()

	repo, err := s.repo.GetByID(ctx, uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Repository not found", err)
	}
	if repo.WebhookSecret == "" {
		return c.AbortForbidden("Webhooks are disabled for this repository: set a webhook secret first")
	}

	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxWebhookBody))
	if err != nil {
		return c.AbortBadRequest("Failed to read webhook body", err)
	}
	if !verifyWebhook(c.Request().Header, body, repo.WebhookSecret) {
		return c.AbortUnauthorized("Invalid webhook signature")
	}

	return s.pullAndImport(c, repo)
}

func verifyWebhook(h http.Header, body []byte, secret string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := mac.Sum(nil)

	if sig := h.Get("X-Hub-Signature-256"); sig != "" {
		got, err := hex.DecodeString(strings.TrimPrefix(sig, "sha256="))
		return err == nil && hmac.Equal(got, expected)
	}
	for _, name := range []string{"X-Gitea-Signature", "X-Gogs-Signature"} {
		if sig := h.Get(name); sig != "" {
			got, err := hex.DecodeString(sig)
			return err == nil && hmac.Equal(got, expected)
		}
	}
	for _, name := range []string{"X-Gitlab-Token", "X-Goma-Webhook-Token"} {
		if token := h.Get(name); token != "" {
			return subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1
		}
	}
	return false
}
