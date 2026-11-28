package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/logger"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

// Reloader tells gateways to apply a config change at once, through their
// reload endpoint, instead of waiting for the file watcher or the next HTTP
// provider poll. Changes within the debounce window are coalesced into one
// reload, so a bulk import reloads once.
type Reloader struct {
	instanceRepo *repository.InstanceRepository
	client       *GatewayClient
	eventBus     *EventBus
	debounce     time.Duration

	mu     sync.Mutex
	timers map[uint]*time.Timer
}

func NewReloader(db *gorm.DB, client *GatewayClient, eventBus *EventBus, debounce time.Duration) *Reloader {
	return &Reloader{
		instanceRepo: repository.NewInstanceRepository(db),
		client:       client,
		eventBus:     eventBus,
		debounce:     debounce,
		timers:       make(map[uint]*time.Timer),
	}
}

// Schedule queues a reload of the instance after the debounce window. It is
// a no-op for instances without reload enabled.
func (r *Reloader) Schedule(instanceID uint) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t, ok := r.timers[instanceID]; ok {
		t.Reset(r.debounce)
		return
	}
	r.timers[instanceID] = time.AfterFunc(r.debounce, func() {
		r.mu.Lock()
		delete(r.timers, instanceID)
		r.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), r.client.http.Timeout+5*time.Second)
		defer cancel()
		if _, err := r.reload(ctx, instanceID, false); err != nil {
			logger.Error("Gateway reload failed", "instanceID", instanceID, "error", err)
		}
	})
}

// reload calls the gateway and records the outcome on the instance. With
// manual unset, an instance without reload enabled is skipped silently.
func (r *Reloader) reload(ctx context.Context, instanceID uint, manual bool) (*ReloadResult, error) {
	inst, err := r.instanceRepo.GetByID(ctx, instanceID)
	if err != nil {
		return nil, fmt.Errorf("instance %d not found: %w", instanceID, err)
	}
	if !inst.ReloadEnabled {
		if manual {
			return nil, fmt.Errorf("reload is not enabled for instance %q", inst.Name)
		}
		return nil, nil
	}

	result, err := r.client.Reload(ctx, inst)
	status, message, routes := "ok", "", 0
	if result != nil {
		routes = result.Routes
		message = fmt.Sprintf("%d routes in %dms", result.Routes, result.DurationMs)
	}
	if err != nil {
		status, message = "error", err.Error()
	}
	if updErr := r.instanceRepo.UpdateReloadResult(ctx, inst.ID, status, message, routes); updErr != nil {
		logger.Error("Failed to record reload result", "instance", inst.Name, "error", updErr)
	}

	if r.eventBus != nil {
		evType := "instance_reloaded"
		if err != nil {
			evType = "instance_reload_failed"
		}
		r.eventBus.Broadcast(ConfigEvent{
			Type: evType, Resource: "instance", ResourceID: inst.ID, InstanceID: inst.ID,
			Name: inst.Name, Message: fmt.Sprintf("Gateway '%s' reload: %s", inst.Name, message),
		})
	}
	if err == nil {
		logger.Info("Gateway reloaded", "instance", inst.Name, "routes", routes)
	}
	return result, err
}

// Reload is the manual reload endpoint: POST /instances/:id/reload.
func (r *Reloader) Reload(c *okapi.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}
	result, err := r.reload(c.Request().Context(), id, true)
	if err != nil {
		return c.AbortBadGateway("Reload failed: "+err.Error(), err)
	}
	return c.OK(result)
}

// RouteHealthService serves GET /instances/:id/route-health.
type RouteHealthService struct {
	instanceRepo *repository.InstanceRepository
	client       *GatewayClient
}

func NewRouteHealthService(db *gorm.DB, client *GatewayClient) *RouteHealthService {
	return &RouteHealthService{instanceRepo: repository.NewInstanceRepository(db), client: client}
}

func (s *RouteHealthService) Get(c *okapi.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}
	inst, err := s.instanceRepo.GetByID(c.Request().Context(), id)
	if err != nil {
		return c.AbortNotFound("Instance not found", err)
	}
	if !inst.RouteHealthEnabled {
		return c.AbortBadRequest("Route health is not enabled for this instance")
	}
	if inst.Endpoint == "" && inst.RouteHealthEndpoint == "" {
		return c.AbortBadRequest("Instance has no endpoint configured")
	}
	health, err := s.client.RouteHealth(c.Request().Context(), inst)
	if err != nil {
		return c.AbortBadGateway(err.Error(), err)
	}
	return c.OK(health)
}
