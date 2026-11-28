package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jkaninda/goma-admin/internal/models"
	"gorm.io/gorm"
)

type InstanceRepository struct {
	db *gorm.DB
}

func NewInstanceRepository(db *gorm.DB) *InstanceRepository {
	return &InstanceRepository{db: db}
}

func (r *InstanceRepository) Create(ctx context.Context, instance *models.Instance) error {
	return r.db.WithContext(ctx).Create(instance).Error
}

func (r *InstanceRepository) GetByID(ctx context.Context, id uint) (*models.Instance, error) {
	var instance models.Instance
	err := r.db.WithContext(ctx).
		Preload("Routes").
		Preload("Middlewares").
		First(&instance, id).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("instance not found: %d", id)
		}
		return nil, err
	}
	return &instance, nil
}

// IsBuiltIn reports whether the instance is a built-in (auto-managed) instance.
func (r *InstanceRepository) IsBuiltIn(ctx context.Context, id uint) (bool, error) {
	var instance models.Instance
	err := r.db.WithContext(ctx).Select("built_in").First(&instance, id).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return false, fmt.Errorf("instance not found: %d", id)
		}
		return false, err
	}
	return instance.BuiltIn, nil
}

func (r *InstanceRepository) GetByName(ctx context.Context, name string) (*models.Instance, error) {
	var instance models.Instance
	err := r.db.WithContext(ctx).Where("name = ?", name).First(&instance).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("instance not found: %s", name)
		}
		return nil, err
	}
	return &instance, nil
}

func (r *InstanceRepository) List(ctx context.Context) ([]models.Instance, error) {
	var instances []models.Instance
	err := r.db.WithContext(ctx).Preload("Routes").Preload("Middlewares").Order("name ASC").Find(&instances).Error
	return instances, err
}

func (r *InstanceRepository) Update(ctx context.Context, instance *models.Instance) error {
	metricsAuth, reloadToken, analyticsRedisURL := instance.EncryptedSecrets()
	return r.db.WithContext(ctx).Model(instance).Updates(map[string]interface{}{
		"name":                  instance.Name,
		"environment":           instance.Environment,
		"description":           instance.Description,
		"endpoint":              instance.Endpoint,
		"enable_metrics":        instance.EnableMetrics,
		"metrics_endpoint":      instance.MetricsEndpoint,
		"metrics_auth_type":     instance.MetricsAuthType,
		"metrics_auth_value":    metricsAuth,
		"health_endpoint":       instance.HealthEndpoint,
		"version":               instance.Version,
		"region":                instance.Region,
		"tags":                  instance.Tags,
		"status":                instance.Status,
		"enabled":               instance.Enabled,
		"metadata":              instance.Metadata,
		"repository_id":         instance.RepositoryID,
		"repository_path":       instance.RepositoryPath,
		"auto_sync":             instance.AutoSync,
		"write_config":          instance.WriteConfig,
		"include_docker_routes": instance.IncludeDockerRoutes,
		"reload_enabled":        instance.ReloadEnabled,
		"reload_url":            instance.ReloadURL,
		"reload_token":          reloadToken,
		"route_health_enabled":  instance.RouteHealthEnabled,
		"route_health_endpoint": instance.RouteHealthEndpoint,
		"analytics_enabled":     instance.AnalyticsEnabled,
		"analytics_redis_url":   analyticsRedisURL,
		"analytics_stream":      instance.AnalyticsStream,
		"analytics_gateway_id":  instance.AnalyticsGatewayID,
	}).Error
}

// UpdateGatewayConfig stores the instance's gateway-level config.
func (r *InstanceRepository) UpdateGatewayConfig(ctx context.Context, id uint, cfg models.JSONB) error {
	return r.db.WithContext(ctx).Model(&models.Instance{}).Where("id = ?", id).
		Update("gateway_config", cfg).Error
}

// UpdateReloadResult records the outcome of the latest reload call.
func (r *InstanceRepository) UpdateReloadResult(ctx context.Context, id uint, status, message string, routes int) error {
	now := time.Now()
	return r.db.WithContext(ctx).Model(&models.Instance{}).Where("id = ?", id).
		Updates(map[string]interface{}{
			"last_reload_at":      now,
			"last_reload_status":  status,
			"last_reload_message": message,
			"last_reload_routes":  routes,
		}).Error
}

func (r *InstanceRepository) UpdateStatus(ctx context.Context, id uint, status string) error {
	now := time.Now()
	return r.db.WithContext(ctx).Model(&models.Instance{}).Where("id = ?", id).
		Updates(map[string]interface{}{"status": status, "last_seen": now}).Error
}

func (r *InstanceRepository) Delete(ctx context.Context, id uint) error {
	if err := r.db.WithContext(ctx).Where("instance_id = ?", id).Delete(&models.MetricsSample{}).Error; err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.Instance{}, id)
	if result.RowsAffected == 0 {
		return fmt.Errorf("instance not found: %d", id)
	}
	return result.Error
}

func (r *InstanceRepository) Exists(ctx context.Context, name string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.Instance{}).Where("name = ?", name).Count(&count).Error
	return count > 0, err
}

func (r *InstanceRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.Instance{}).Count(&count).Error
	return count, err
}

func (r *InstanceRepository) GetHealthyInstances(ctx context.Context) ([]models.Instance, error) {
	var instances []models.Instance
	fiveMinutesAgo := time.Now().Add(-5 * time.Minute)
	err := r.db.WithContext(ctx).
		Where("enabled = ? AND status = ? AND last_seen >= ?", true, "active", fiveMinutesAgo).
		Order("name ASC").Find(&instances).Error
	return instances, err
}

func (r *InstanceRepository) ListWithDockerRoutes(ctx context.Context) ([]models.Instance, error) {
	var instances []models.Instance
	err := r.db.WithContext(ctx).
		Where("include_docker_routes = ? AND write_config = ?", true, true).
		Order("name ASC").Find(&instances).Error
	return instances, err
}

func (r *InstanceRepository) GetInstanceStats(ctx context.Context) (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	total, _ := r.Count(ctx)
	stats["total"] = total

	var envCounts []struct {
		Environment string
		Count       int64
	}
	r.db.WithContext(ctx).Model(&models.Instance{}).
		Select("environment, COUNT(*) as count").
		Group("environment").Order("count DESC").Scan(&envCounts)
	stats["byEnvironment"] = envCounts

	var statusCounts []struct {
		Status string
		Count  int64
	}
	r.db.WithContext(ctx).Model(&models.Instance{}).
		Select("status, COUNT(*) as count").
		Group("status").Order("count DESC").Scan(&statusCounts)
	stats["byStatus"] = statusCounts

	return stats, nil
}
