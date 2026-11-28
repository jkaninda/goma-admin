package services

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/jkaninda/goma-admin/internal/dto"
	"github.com/jkaninda/goma-admin/internal/gomaconfig"
	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/logger"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

type InstanceConfigService struct {
	instanceRepo   *repository.InstanceRepository
	repoRepo       *repository.RepositoryRepository
	routeRepo      *repository.RouteRepository
	middlewareRepo *repository.MiddlewareRepository
	writer         *ProviderWriter
	git            *GitService
	eventBus       *EventBus
}

func NewInstanceConfigService(db *gorm.DB, writer *ProviderWriter, eventBus *EventBus) *InstanceConfigService {
	return &InstanceConfigService{
		instanceRepo:   repository.NewInstanceRepository(db),
		repoRepo:       repository.NewRepositoryRepository(db),
		routeRepo:      repository.NewRouteRepository(db),
		middlewareRepo: repository.NewMiddlewareRepository(db),
		writer:         writer,
		eventBus:       eventBus,
	}
}

// SetGitService sets the git service for repository sync operations.
func (s *InstanceConfigService) SetGitService(git *GitService) {
	s.git = git
}

func (s *InstanceConfigService) importer() configImporter {
	return newConfigImporter(s.routeRepo, s.middlewareRepo)
}

// Export returns routes and middlewares for an instance as a YAML file.
func (s *InstanceConfigService) Export(c *okapi.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}

	ctx := c.Request().Context()

	instance, err := s.instanceRepo.GetByID(ctx, id)
	if err != nil {
		return c.AbortNotFound("Instance not found", err)
	}

	dbRoutes, err := s.routeRepo.ListByInstance(ctx, instance.ID)
	if err != nil {
		return c.AbortInternalServerError("Failed to get routes", err)
	}
	dbMiddlewares, err := s.middlewareRepo.ListByInstance(ctx, instance.ID)
	if err != nil {
		return c.AbortInternalServerError("Failed to get middlewares", err)
	}

	export := configFile{
		Routes:      gomaRouteDocs(dbRoutes),
		Middlewares: gomaMiddlewareDocs(dbMiddlewares),
	}

	filename := fmt.Sprintf("goma-config-%s.yaml", instance.Name)
	c.ResponseWriter().Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	return c.YAML(http.StatusOK, export)
}

// Import reads a YAML file and upserts routes + middlewares into the instance.
func (s *InstanceConfigService) Import(c *okapi.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}

	ctx := c.Request().Context()

	instance, err := s.instanceRepo.GetByID(ctx, id)
	if err != nil {
		return c.AbortNotFound("Instance not found", err)
	}
	if instance.BuiltIn {
		return c.AbortBadRequest("Cannot import routes into a built-in instance")
	}

	body, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.AbortBadRequest("Failed to read request body", err)
	}
	defer func() { _ = c.Request().Body.Close() }()

	file, err := parseConfigFiles(body)
	if err != nil {
		return c.AbortBadRequest("Invalid YAML", err)
	}

	result := s.importer().Apply(ctx, id, file)

	s.writeInstanceConfig(ctx, id)
	if s.eventBus != nil {
		s.eventBus.Broadcast(ConfigEvent{
			Type: "config_imported", Resource: "instance",
			InstanceID: id,
			Message:    fmt.Sprintf("Config imported: %d created, %d updated, %d skipped", result.Created, result.Updated, result.Skipped),
		})
	}
	return c.OK(result)
}

// CopyTo copies all routes and middlewares from the source instance to the
// target instance. They go through the same validation as an import, since
// the source may still hold 0.x config.
func (s *InstanceConfigService) CopyTo(c *okapi.Context) error {
	sourceID, err := parseIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid source instance ID", err)
	}

	targetIDStr := c.Param("targetId")
	if targetIDStr == "" {
		return c.AbortBadRequest("Target instance ID is required", nil)
	}
	var targetID uint
	if _, err := fmt.Sscanf(targetIDStr, "%d", &targetID); err != nil {
		return c.AbortBadRequest("Invalid target instance ID", err)
	}

	if sourceID == targetID {
		return c.AbortBadRequest("Source and target instance must be different", nil)
	}

	ctx := c.Request().Context()

	if _, err = s.instanceRepo.GetByID(ctx, sourceID); err != nil {
		return c.AbortNotFound("Source instance not found", err)
	}
	target, err := s.instanceRepo.GetByID(ctx, targetID)
	if err != nil {
		return c.AbortNotFound("Target instance not found", err)
	}
	if target.BuiltIn {
		return c.AbortBadRequest("Cannot copy routes into a built-in instance")
	}

	srcRoutes, err := s.routeRepo.ListByInstance(ctx, sourceID)
	if err != nil {
		return c.AbortInternalServerError("Failed to get source routes", err)
	}
	srcMiddlewares, err := s.middlewareRepo.ListByInstance(ctx, sourceID)
	if err != nil {
		return c.AbortInternalServerError("Failed to get source middlewares", err)
	}

	result := s.importer().Apply(ctx, targetID, configFile{
		Routes:      gomaRouteDocs(srcRoutes),
		Middlewares: gomaMiddlewareDocs(srcMiddlewares),
	})

	s.writeInstanceConfig(ctx, targetID)
	if s.eventBus != nil {
		s.eventBus.Broadcast(ConfigEvent{
			Type: "config_copied", Resource: "instance",
			InstanceID: targetID,
			Message:    fmt.Sprintf("Config copied: %d created, %d updated, %d skipped", result.Created, result.Updated, result.Skipped),
		})
	}
	return c.OK(result)
}

// Compatibility reports, without changing anything, which of an instance's
// routes and middlewares the Goma 1.x gateway would reject, answer with 503, or
// partly ignore - including every 0.x key still in use and its replacement.
func (s *InstanceConfigService) Compatibility(c *okapi.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}
	ctx := c.Request().Context()

	if _, err := s.instanceRepo.GetByID(ctx, id); err != nil {
		return c.AbortNotFound("Instance not found", err)
	}
	dbRoutes, err := s.routeRepo.ListByInstance(ctx, id)
	if err != nil {
		return c.AbortInternalServerError("Failed to get routes", err)
	}
	dbMiddlewares, err := s.middlewareRepo.ListByInstance(ctx, id)
	if err != nil {
		return c.AbortInternalServerError("Failed to get middlewares", err)
	}

	report := dto.CompatibilityReport{
		InstanceID:     id,
		GatewayVersion: gomaconfig.GatewayVersion(),
		Routes:         []dto.ResourceCompatibility{},
		Middlewares:    []dto.ResourceCompatibility{},
	}
	defined := make(map[string]bool, len(dbMiddlewares))
	for _, m := range dbMiddlewares {
		defined[m.Name] = true
		report.Add(&report.Middlewares, dto.ResourceCompatibility{
			ID: m.ID, Name: m.Name, Type: m.Type,
			Issues: gomaconfig.ValidateMiddleware(m.Type, m.Config),
		})
	}
	for _, r := range dbRoutes {
		issues := append(gomaconfig.ValidateRoute(r.Config), gomaconfig.ValidateRefs(r.Config, defined)...)
		report.Add(&report.Routes, dto.ResourceCompatibility{ID: r.ID, Name: r.Name, Issues: issues})
	}
	return c.OK(report)
}

func (s *InstanceConfigService) writeInstanceConfig(_ context.Context, instanceID uint) {
	if s.writer == nil {
		return
	}
	go func() {
		if err := s.writer.WriteInstance(context.Background(), instanceID); err != nil {
			logger.Error("Failed to write provider config", "instanceID", instanceID, "error", err)
		}
	}()
}

func (s *InstanceConfigService) SyncFromRepo(c *okapi.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}

	ctx := c.Request().Context()

	instance, err := s.instanceRepo.GetByID(ctx, id)
	if err != nil {
		return c.AbortNotFound("Instance not found", err)
	}
	if instance.BuiltIn {
		return c.AbortBadRequest("Cannot sync routes into a built-in instance")
	}

	if instance.RepositoryID == nil {
		return c.AbortBadRequest("Instance has no repository linked", nil)
	}

	if s.git == nil {
		return c.AbortInternalServerError("Git service not configured", nil)
	}

	repo, err := s.repoRepo.GetByID(ctx, *instance.RepositoryID)
	if err != nil {
		return c.AbortNotFound("Repository not found", err)
	}

	// Pull latest
	commit, err := s.git.Sync(repo)
	if err != nil {
		_ = s.repoRepo.UpdateSyncStatus(ctx, repo.ID, "error", err.Error(), "")
		return c.AbortInternalServerError("Failed to sync repository", err)
	}
	_ = s.repoRepo.UpdateSyncStatus(ctx, repo.ID, "synced", "", commit)

	// Read YAML files from the configured path
	yamlFiles, err := s.git.ReadYAMLFiles(repo.ID, instance.RepositoryPath)
	if err != nil {
		return c.AbortBadRequest("Failed to read config files from repository", err)
	}

	if len(yamlFiles) == 0 {
		return c.OK(dto.ImportResult{Errors: []string{"no YAML files found at path: " + instance.RepositoryPath}})
	}

	result := s.importYAMLFiles(ctx, id, yamlFiles)

	s.writeInstanceConfig(ctx, id)
	if s.eventBus != nil {
		s.eventBus.Broadcast(ConfigEvent{
			Type: "config_synced_from_repo", Resource: "instance",
			InstanceID: id,
			Message:    fmt.Sprintf("Synced from repo (commit %s): %d created, %d updated", commit, result.Created, result.Updated),
		})
	}
	return c.OK(result)
}

// ImportRepository imports a repository's config into every instance linked
// to it with auto-sync on. The background syncer, a manual repository sync and
// a push webhook all end here, so a new commit is imported whichever of them
// sees it first.
func (s *InstanceConfigService) ImportRepository(ctx context.Context, repo *models.Repository, commit string) {
	if s.git == nil {
		return
	}
	instances, err := s.instanceRepo.List(ctx)
	if err != nil {
		logger.Error("Repository import: failed to list instances", "repo", repo.Name, "error", err)
		return
	}
	for _, inst := range instances {
		if inst.RepositoryID == nil || *inst.RepositoryID != repo.ID || !inst.AutoSync || inst.BuiltIn {
			continue
		}
		files, err := s.git.ReadYAMLFiles(repo.ID, inst.RepositoryPath)
		if err != nil {
			logger.Error("Repository import: failed to read config files", "instance", inst.Name, "repo", repo.Name, "error", err)
			continue
		}
		result := s.importYAMLFiles(ctx, inst.ID, files)
		logger.Info("Repository import", "instance", inst.Name, "repo", repo.Name, "commit", commit,
			"created", result.Created, "updated", result.Updated, "skipped", result.Skipped)
		if result.Skipped > 0 || len(result.Errors) > 0 {
			logger.Warn("Repository import: some config was not imported",
				"instance", inst.Name, "repo", repo.Name, "commit", commit, "errors", result.Errors)
		}
		s.writeInstanceConfig(ctx, inst.ID)
		if s.eventBus != nil {
			s.eventBus.Broadcast(ConfigEvent{
				Type: "config_synced_from_repo", Resource: "instance", InstanceID: inst.ID, Name: inst.Name,
				Message: fmt.Sprintf("Synced from %s (commit %s): %d created, %d updated, %d skipped",
					repo.Name, commit, result.Created, result.Updated, result.Skipped),
			})
		}
	}
}

// importYAMLFiles parses config documents and upserts their routes and
// middlewares into an instance. The files are merged first, so a route may use
// a middleware defined in another file.
func (s *InstanceConfigService) importYAMLFiles(ctx context.Context, instanceID uint, files [][]byte) dto.ImportResult {
	file, err := parseConfigFiles(files...)
	if err != nil {
		return dto.ImportResult{Errors: []string{err.Error()}}
	}
	return s.importer().Apply(ctx, instanceID, file)
}

func parseIDParam(c *okapi.Context) (uint, error) {
	idStr := c.Param("id")
	var id uint
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		return 0, err
	}
	return id, nil
}
