package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jkaninda/goma-admin/internal/dto"
	"github.com/jkaninda/goma-admin/internal/gomaconfig"
	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/logger"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

type AuditService struct {
	repo           *repository.AuditRepository
	routeRepo      *repository.RouteRepository
	middlewareRepo *repository.MiddlewareRepository
	db             *gorm.DB
	writer         *ProviderWriter
	eventBus       *EventBus
}

func NewAuditService(db *gorm.DB) *AuditService {
	return &AuditService{
		repo:           repository.NewAuditRepository(db),
		routeRepo:      repository.NewRouteRepository(db),
		middlewareRepo: repository.NewMiddlewareRepository(db),
		db:             db,
	}
}

// LogChange records a config change snapshot. Called by other services after mutations.
func (s *AuditService) LogChange(ctx context.Context, userID, action, resource, name string, resourceID, instanceID uint, before, after models.JSONB) {
	snap := &models.ConfigSnapshot{
		InstanceID: instanceID,
		UserID:     userID,
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		Name:       name,
		Before:     before,
		After:      after,
	}
	if err := s.repo.Create(ctx, snap); err != nil {
		logger.Error("Failed to create config snapshot", "action", action, "resource", resource, "error", err)
	}
}

// List returns paginated config snapshots.
func (s *AuditService) List(c *okapi.Context, input *dto.ListSnapshotsRq) error {
	instanceID := OptionalInstanceID(c)
	page, size, offset := NormalizePageParams(input.Page, input.Size)

	snapshots, total, err := s.repo.ListByInstance(c.Request().Context(), instanceID, size, offset)
	if err != nil {
		return c.AbortInternalServerError("Internal Server Error", err)
	}
	return Paginated(c, snapshots, total, page, size)
}

// Get returns a single config snapshot by ID.
func (s *AuditService) Get(c *okapi.Context, input *dto.SnapshotByIDRq) error {
	snap, err := s.repo.GetByID(c.Request().Context(), uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Snapshot not found", err)
	}
	return c.OK(snap)
}

// Attach gives rollbacks what they need to reach the gateway: the provider
// writer (which also triggers a reload) and the event bus.
func (s *AuditService) Attach(writer *ProviderWriter, eventBus *EventBus) {
	s.writer = writer
	s.eventBus = eventBus
}

// Rollback restores the "before" state from a snapshot. Rolling back a
// creation deletes the resource. The restored config is validated against
// Goma 1.x first, since a snapshot taken before the upgrade may still use
// 0.x keys.
func (s *AuditService) Rollback(c *okapi.Context, input *dto.SnapshotByIDRq) error {
	snap, err := s.repo.GetByID(c.Request().Context(), uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Snapshot not found", err)
	}

	created := strings.HasSuffix(snap.Action, "_created")
	if snap.Before == nil && !created {
		return c.AbortBadRequest("Nothing to rollback: snapshot has no 'before' state", fmt.Errorf("no before state"))
	}

	ctx := c.Request().Context()

	switch snap.Resource {
	case "route":
		return s.rollbackRoute(c, ctx, snap, created)
	case "middleware":
		return s.rollbackMiddleware(c, ctx, snap, created)
	default:
		return c.AbortBadRequest("Unsupported resource type: "+snap.Resource, fmt.Errorf("unknown resource"))
	}
}

// afterRollback records the rollback as a change of its own, rewrites the
// instance's provider config and tells the dashboard.
func (s *AuditService) afterRollback(c *okapi.Context, snap *models.ConfigSnapshot, name string, resourceID uint, before, after models.JSONB) {
	userID, _ := c.Get("user_id")
	uid, _ := userID.(string)
	action := snap.Resource + "_rolled_back"
	go s.LogChange(context.Background(), uid, action, snap.Resource, name, resourceID, snap.InstanceID, before, after)
	if s.writer != nil {
		go func() {
			if err := s.writer.WriteInstance(context.Background(), snap.InstanceID); err != nil {
				logger.Error("Failed to write provider config after rollback", "instanceID", snap.InstanceID, "error", err)
			}
		}()
	}
	if s.eventBus != nil {
		s.eventBus.Broadcast(ConfigEvent{
			Type: snap.Resource + "_updated", Resource: snap.Resource, ResourceID: resourceID,
			InstanceID: snap.InstanceID, Name: name, UserID: uid,
			Message: fmt.Sprintf("%s '%s' rolled back to snapshot %d", snap.Resource, name, snap.ID),
		})
	}
}

func (s *AuditService) rollbackRoute(c *okapi.Context, ctx context.Context, snap *models.ConfigSnapshot, created bool) error {
	if created {
		route, err := s.routeRepo.GetByID(ctx, snap.ResourceID)
		if err != nil {
			return c.AbortNotFound("Route not found, may have been deleted", err)
		}
		before := routeSnapshot(route)
		if err := s.routeRepo.Delete(ctx, route.ID); err != nil {
			return c.AbortInternalServerError("Failed to delete route", err)
		}
		s.afterRollback(c, snap, route.Name, route.ID, before, nil)
		return c.NoContent()
	}

	// Extract name and config from the before snapshot
	name, config, err := extractNameAndConfig(snap.Before)
	if err != nil {
		return c.AbortInternalServerError("Failed to parse snapshot data", err)
	}
	if issues := gomaconfig.ValidateRoute(config); gomaconfig.HasErrors(issues) {
		return c.AbortBadRequest("The snapshot is not valid Goma 1.x config: "+validationError(issues), fmt.Errorf("validation failed"))
	}

	if strings.HasSuffix(snap.Action, "_deleted") {
		// Route was deleted; recreate it
		route := &models.Route{
			InstanceID: snap.InstanceID,
			Name:       name,
			Config:     config,
		}
		if err := s.routeRepo.Create(ctx, route); err != nil {
			return c.AbortInternalServerError("Failed to recreate route", err)
		}
		s.afterRollback(c, snap, name, route.ID, nil, routeSnapshot(route))
		return c.OK(route)
	}

	// Route was updated; restore old state
	route, err := s.routeRepo.GetByID(ctx, snap.ResourceID)
	if err != nil {
		return c.AbortNotFound("Route not found, may have been deleted", err)
	}
	before := routeSnapshot(route)
	route.Name = name
	route.Config = config
	if err := s.routeRepo.Update(ctx, route); err != nil {
		return c.AbortInternalServerError("Failed to rollback route", err)
	}
	s.afterRollback(c, snap, name, route.ID, before, routeSnapshot(route))
	return c.OK(route)
}

func (s *AuditService) rollbackMiddleware(c *okapi.Context, ctx context.Context, snap *models.ConfigSnapshot, created bool) error {
	if created {
		mw, err := s.middlewareRepo.GetByID(ctx, snap.ResourceID)
		if err != nil {
			return c.AbortNotFound("Middleware not found, may have been deleted", err)
		}
		if routes, err := s.routeRepo.FindByMiddlewareName(ctx, mw.Name, mw.InstanceID); err == nil && len(routes) > 0 {
			return c.AbortConflict(fmt.Sprintf("Middleware '%s' is used by %d route(s); remove it from them first", mw.Name, len(routes)))
		}
		before := mwSnapshot(mw)
		if err := s.middlewareRepo.Delete(ctx, mw.ID); err != nil {
			return c.AbortInternalServerError("Failed to delete middleware", err)
		}
		s.afterRollback(c, snap, mw.Name, mw.ID, before, nil)
		return c.NoContent()
	}

	name, config, err := extractNameAndConfig(snap.Before)
	if err != nil {
		return c.AbortInternalServerError("Failed to parse snapshot data", err)
	}

	mwType, _ := snap.Before["type"].(string)
	if issues := gomaconfig.ValidateMiddleware(mwType, config); gomaconfig.HasErrors(issues) {
		return c.AbortBadRequest("The snapshot is not valid Goma 1.x config: "+validationError(issues), fmt.Errorf("validation failed"))
	}

	if strings.HasSuffix(snap.Action, "_deleted") {
		mw := &models.Middleware{
			InstanceID: snap.InstanceID,
			Name:       name,
			Type:       mwType,
			Config:     config,
		}
		if err := s.middlewareRepo.Create(ctx, mw); err != nil {
			return c.AbortInternalServerError("Failed to recreate middleware", err)
		}
		s.afterRollback(c, snap, name, mw.ID, nil, mwSnapshot(mw))
		return c.OK(mw)
	}

	mw, err := s.middlewareRepo.GetByID(ctx, snap.ResourceID)
	if err != nil {
		return c.AbortNotFound("Middleware not found, may have been deleted", err)
	}
	if name != mw.Name {
		if routes, err := s.routeRepo.FindByMiddlewareName(ctx, mw.Name, mw.InstanceID); err == nil && len(routes) > 0 {
			return c.AbortConflict(fmt.Sprintf("Rolling back renames middleware '%s' to '%s', but %d route(s) still use the current name", mw.Name, name, len(routes)))
		}
	}
	before := mwSnapshot(mw)
	mw.Name = name
	mw.Config = config
	if mwType != "" {
		mw.Type = mwType
	}
	if err := s.middlewareRepo.Update(ctx, mw); err != nil {
		return c.AbortInternalServerError("Failed to rollback middleware", err)
	}
	s.afterRollback(c, snap, name, mw.ID, before, mwSnapshot(mw))
	return c.OK(mw)
}

// extractNameAndConfig pulls the "name" and "config" fields from a JSONB snapshot.
// The snapshot stores the full resource state: { "name": "...", "config": {...}, ... }
func extractNameAndConfig(data models.JSONB) (string, models.JSONB, error) {
	name, _ := data["name"].(string)
	if name == "" {
		return "", nil, fmt.Errorf("missing 'name' in snapshot data")
	}

	configRaw, ok := data["config"]
	if !ok {
		return name, models.JSONB{}, nil
	}

	// configRaw may be map[string]interface{} already, or need re-marshalling
	switch v := configRaw.(type) {
	case map[string]interface{}:
		return name, models.JSONB(v), nil
	default:
		// Re-marshal / unmarshal to get a clean JSONB
		b, err := json.Marshal(v)
		if err != nil {
			return name, nil, fmt.Errorf("failed to marshal config: %w", err)
		}
		var config models.JSONB
		if err := json.Unmarshal(b, &config); err != nil {
			return name, nil, fmt.Errorf("failed to unmarshal config: %w", err)
		}
		return name, config, nil
	}
}
