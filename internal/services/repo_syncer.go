package services

import (
	"context"
	"time"

	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/logger"
	"gorm.io/gorm"
)

// RepoSyncer is a background service that periodically pulls git repositories
// and syncs configs into instances that have auto_sync enabled.
type RepoSyncer struct {
	repoRepo     *repository.RepositoryRepository
	instanceRepo *repository.InstanceRepository
	configSvc    *InstanceConfigService
	git          *GitService
	interval     time.Duration
}

// NewRepoSyncer creates a new RepoSyncer.
func NewRepoSyncer(db *gorm.DB, git *GitService, configSvc *InstanceConfigService, interval time.Duration) *RepoSyncer {
	return &RepoSyncer{
		repoRepo:     repository.NewRepositoryRepository(db),
		instanceRepo: repository.NewInstanceRepository(db),
		configSvc:    configSvc,
		git:          git,
		interval:     interval,
	}
}

// Start begins the periodic sync loop. It blocks until ctx is cancelled.
func (rs *RepoSyncer) Start(ctx context.Context) error {
	logger.Info("Repo syncer started", "interval", rs.interval)

	ticker := time.NewTicker(rs.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("Repo syncer stopped")
			return ctx.Err()
		case <-ticker.C:
			rs.syncAll(ctx)
		}
	}
}

// syncAll pulls all synced repos and imports configs for auto-sync instances.
func (rs *RepoSyncer) syncAll(ctx context.Context) {
	repos, err := rs.repoRepo.List(ctx)
	if err != nil {
		logger.Error("Repo syncer: failed to list repositories", "error", err)
		return
	}

	for _, repo := range repos {
		// Skip repos that are actively being cloned (no other states to skip)
		if repo.URL == "" {
			continue
		}

		commit, pullErr := rs.git.Sync(&repo)
		if pullErr != nil {
			_ = rs.repoRepo.UpdateSyncStatus(ctx, repo.ID, "error", pullErr.Error(), "")
			logger.Error("Repo syncer: pull failed", "repo", repo.Name, "error", pullErr)
			continue
		}

		// Check if commit changed
		if commit == repo.LastCommit {
			continue
		}

		_ = rs.repoRepo.UpdateSyncStatus(ctx, repo.ID, "synced", "", commit)
		logger.Info("Repo syncer: new commit detected", "repo", repo.Name, "commit", commit)
		rs.configSvc.ImportRepository(ctx, &repo, commit)
	}
}
