package services

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/logger"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

const dockerProviderFile = "docker-provider.yaml"

// ProviderWriter writes instance configuration (routes + middlewares) to disk as YAML files.
// Each instance gets its own subdirectory: <baseDir>/<instanceName>/goma.yaml
type ProviderWriter struct {
	baseDir        string
	instanceRepo   *repository.InstanceRepository
	routeRepo      *repository.RouteRepository
	middlewareRepo *repository.MiddlewareRepository
	hashes         map[string]string // key: "<instanceID>:<filename>"
	mu             sync.Mutex
	// onChange is called with an instance whose delivered config changed, so
	// the gateway can be told to reload. WriteAll at startup only seeds the
	// hashes and does not call it.
	onChange func(instanceID uint)
}

// OnChange registers the callback run after an instance's config changed.
func (w *ProviderWriter) OnChange(fn func(instanceID uint)) {
	w.onChange = fn
}

func (w *ProviderWriter) notify(instanceID uint, changed, notify bool) {
	if changed && notify && w.onChange != nil {
		w.onChange(instanceID)
	}
}

func NewProviderWriter(baseDir string, db *gorm.DB) *ProviderWriter {
	return &ProviderWriter{
		baseDir:        baseDir,
		instanceRepo:   repository.NewInstanceRepository(db),
		routeRepo:      repository.NewRouteRepository(db),
		middlewareRepo: repository.NewMiddlewareRepository(db),
		hashes:         make(map[string]string),
	}
}

// providerConfigFile is the YAML structure written to disk.
type providerConfigFile struct {
	Routes      []map[string]interface{} `yaml:"routes"`
	Middlewares []map[string]interface{} `yaml:"middlewares,omitempty"`
}

// WriteInstance writes the configuration for a single instance to disk.
func (w *ProviderWriter) WriteInstance(ctx context.Context, instanceID uint) error {
	instance, err := w.instanceRepo.GetByID(ctx, instanceID)
	if err != nil {
		return fmt.Errorf("instance %d not found: %w", instanceID, err)
	}

	return w.writeInstanceConfig(ctx, instance, true)
}

// WriteInstanceByName writes configuration for an instance looked up by name.
func (w *ProviderWriter) WriteInstanceByName(ctx context.Context, name string) error {
	instance, err := w.instanceRepo.GetByName(ctx, name)
	if err != nil {
		return fmt.Errorf("instance %q not found: %w", name, err)
	}

	return w.writeInstanceConfig(ctx, instance, true)
}

// RemoveInstance removes the configuration directory for an instance.
func (w *ProviderWriter) RemoveInstance(name string) error {
	dir := filepath.Join(w.baseDir, name)
	if err := os.RemoveAll(dir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove provider directory %s: %w", dir, err)
	}
	logger.Info("Removed provider directory", "instance", name, "path", dir)
	return nil
}

// WriteAll writes configuration for all instances to disk.
func (w *ProviderWriter) WriteAll(ctx context.Context) error {
	instances, err := w.instanceRepo.List(ctx)
	if err != nil {
		return fmt.Errorf("failed to list instances: %w", err)
	}

	for _, inst := range instances {
		if err := w.writeInstanceConfig(ctx, &inst, false); err != nil {
			logger.Error("Failed to write provider config", "instance", inst.Name, "error", err)
		}
	}
	return nil
}

// WriteDockerDependents re-writes the docker-provider.yaml file for all instances
// that have IncludeDockerRoutes enabled. Called after Docker provider syncs.
func (w *ProviderWriter) WriteDockerDependents(ctx context.Context, dockerInstanceID uint) error {
	dependents, err := w.instanceRepo.ListWithDockerRoutes(ctx)
	if err != nil {
		return fmt.Errorf("failed to list docker-dependent instances: %w", err)
	}

	for _, inst := range dependents {
		if inst.ID == dockerInstanceID {
			continue // skip the docker-provider itself
		}
		changed, err := w.writeDockerRoutesFile(ctx, &inst, dockerInstanceID)
		if err != nil {
			logger.Error("Failed to write docker-provider.yaml", "instance", inst.Name, "error", err)
			continue
		}
		w.notify(inst.ID, changed, true)
	}
	return nil
}

func (w *ProviderWriter) writeInstanceConfig(ctx context.Context, instance *models.Instance, notify bool) error {
	dir := filepath.Join(w.baseDir, instance.Name)

	// Build routes
	dbRoutes, err := w.routeRepo.ListByInstance(ctx, instance.ID)
	if err != nil {
		return fmt.Errorf("failed to get routes: %w", err)
	}

	routes := gomaRouteDocs(dbRoutes)

	// Build middlewares
	dbMiddlewares, err := w.middlewareRepo.ListByInstance(ctx, instance.ID)
	if err != nil {
		return fmt.Errorf("failed to get middlewares: %w", err)
	}

	middlewares := gomaMiddlewareDocs(dbMiddlewares)

	config := providerConfigFile{
		Routes:      routes,
		Middlewares: middlewares,
	}

	// With WriteConfig disabled the gateway pulls the config from the HTTP
	// provider endpoint instead: no file, but a change still needs a reload.
	if !instance.WriteConfig {
		if err := os.RemoveAll(dir); err != nil && !os.IsNotExist(err) {
			logger.Error("Failed to clean up provider directory", "instance", instance.Name, "error", err)
		}
		w.notify(instance.ID, w.swapHash(fmt.Sprintf("%d:bundle", instance.ID), w.computeHash(config)), notify)
		return nil
	}

	changed, err := w.writeYAMLFile(instance, "goma.yaml", config)
	if err != nil {
		return err
	}

	// Handle IncludeDockerRoutes
	if instance.IncludeDockerRoutes {
		dockerInst, err := w.instanceRepo.GetByName(ctx, "docker-provider")
		if err == nil {
			dockerChanged, err := w.writeDockerRoutesFile(ctx, instance, dockerInst.ID)
			if err != nil {
				logger.Error("Failed to write docker-provider.yaml", "instance", instance.Name, "error", err)
			}
			changed = changed || dockerChanged
		}
	} else {
		// Clean up docker-provider.yaml if it exists
		dockerFile := filepath.Join(dir, dockerProviderFile)
		if err := os.Remove(dockerFile); err == nil {
			changed = true
		}
	}

	w.notify(instance.ID, changed, notify)
	return nil
}

// swapHash stores hash under key and reports whether it differs from the
// previous one.
func (w *ProviderWriter) swapHash(key, hash string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	changed := w.hashes[key] != hash
	w.hashes[key] = hash
	return changed
}

func (w *ProviderWriter) writeDockerRoutesFile(ctx context.Context, instance *models.Instance, dockerInstanceID uint) (bool, error) {
	// Build routes from docker-provider instance
	dbRoutes, err := w.routeRepo.ListByInstance(ctx, dockerInstanceID)
	if err != nil {
		return false, fmt.Errorf("failed to get docker routes: %w", err)
	}

	config := providerConfigFile{
		Routes: gomaRouteDocs(dbRoutes),
	}

	return w.writeYAMLFile(instance, dockerProviderFile, config)
}

// writeYAMLFile writes one provider file and reports whether its content
// changed.
func (w *ProviderWriter) writeYAMLFile(instance *models.Instance, filename string, config providerConfigFile) (bool, error) {
	// Hash-compare to skip no-op writes
	hashKey := fmt.Sprintf("%d:%s", instance.ID, filename)
	hash := w.computeHash(config)
	w.mu.Lock()
	if w.hashes[hashKey] == hash {
		w.mu.Unlock()
		return false, nil
	}
	w.mu.Unlock()

	// Marshal to YAML
	data, err := yaml.Marshal(config)
	if err != nil {
		return false, fmt.Errorf("failed to marshal config: %w", err)
	}

	header := []byte(fmt.Sprintf("# Goma Gateway — %s for instance %q\n# Generated automatically — DO NOT EDIT MANUALLY\n\n", filename, instance.Name))
	data = append(header, data...)

	// Write atomically: write to temp file then rename
	dir := filepath.Join(w.baseDir, instance.Name)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return false, fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	target := filepath.Join(dir, filename)
	tmp := target + ".tmp"

	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return false, fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return false, fmt.Errorf("failed to rename temp file: %w", err)
	}

	// Update cached hash
	w.mu.Lock()
	w.hashes[hashKey] = hash
	w.mu.Unlock()

	logger.Info("Provider config written", "instance", instance.Name, "file", filename, "routes", len(config.Routes), "middlewares", len(config.Middlewares), "path", target)
	return true, nil
}

// CleanupOrphaned removes provider directories/files that no longer correspond
// to any known instance in the database. This is intended to run on startup
// after WriteAll to garbage-collect leftovers from deleted instances.
func (w *ProviderWriter) CleanupOrphaned(ctx context.Context) error {
	entries, err := os.ReadDir(w.baseDir)
	if err != nil {
		return fmt.Errorf("failed to read providers directory %s: %w", w.baseDir, err)
	}

	instances, err := w.instanceRepo.List(ctx)
	if err != nil {
		return fmt.Errorf("failed to list instances: %w", err)
	}

	knownNames := make(map[string]struct{}, len(instances))
	for _, inst := range instances {
		knownNames[inst.Name] = struct{}{}
	}

	for _, entry := range entries {
		if _, ok := knownNames[entry.Name()]; ok {
			continue
		}
		path := filepath.Join(w.baseDir, entry.Name())
		if err := os.RemoveAll(path); err != nil {
			logger.Error("Failed to remove orphaned provider entry", "name", entry.Name(), "path", path, "error", err)
			continue
		}
		logger.Info("Removed orphaned provider entry", "name", entry.Name(), "path", path)
	}
	return nil
}

func (w *ProviderWriter) computeHash(config providerConfigFile) string {
	data, _ := json.Marshal(config)
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash)
}
