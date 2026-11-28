package services

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/logger"
	"github.com/jkaninda/okapi"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

type ProviderService struct {
	instanceRepo   *repository.InstanceRepository
	routeRepo      *repository.RouteRepository
	middlewareRepo *repository.MiddlewareRepository
	signer         *BundleSigner
}

func NewProviderService(db *gorm.DB, signer *BundleSigner) *ProviderService {
	return &ProviderService{
		instanceRepo:   repository.NewInstanceRepository(db),
		routeRepo:      repository.NewRouteRepository(db),
		middlewareRepo: repository.NewMiddlewareRepository(db),
		signer:         signer,
	}
}

// configBundle is the provider response matching Goma Gateway's ConfigBundle.
type configBundle struct {
	Version     string                   `json:"version" yaml:"version"`
	Routes      []map[string]interface{} `json:"routes" yaml:"routes"`
	Middlewares []map[string]interface{} `json:"middlewares" yaml:"middlewares"`
	Metadata    map[string]string        `json:"metadata,omitempty" yaml:"metadata,omitempty"`
	Checksum    string                   `json:"checksum" yaml:"checksum"`
	Timestamp   time.Time                `json:"timestamp" yaml:"timestamp"`
}

// errForbiddenInstance means the API key is bound to another instance.
var errForbiddenInstance = errors.New("this API key is not allowed to read this instance")

// Provider returns the full config bundle as YAML. Gateways poll it with
// providers.http; when GOMA_BUNDLE_SIGNING_KEY is set the bundle is signed for
// providers.signing.
func (s *ProviderService) Provider(c *okapi.Context) error {
	name := c.Param("name")
	bundle, err := s.buildConfigBundle(c, name)
	if err != nil {
		return s.abort(c, name, err)
	}

	if match := c.Request().Header.Get("If-None-Match"); match == bundle.Checksum || match == `"`+bundle.Checksum+`"` {
		c.ResponseWriter().WriteHeader(http.StatusNotModified)
		return nil
	}

	data, err := yaml.Marshal(bundle)
	if err != nil {
		return c.AbortInternalServerError("Failed to render bundle", err)
	}
	if s.signer.Enabled() {
		data, err = s.signer.Sign(c.Request().Context(), bundle.Checksum, data)
		if err != nil {
			// Never serve an unsigned bundle when signing is configured: the
			// gateways would refuse it anyway, and silently.
			logger.Error("Failed to sign provider bundle", "instance", name, "error", err)
			return c.AbortServiceUnavailable("Bundle signing failed", err)
		}
	}
	c.ResponseWriter().Header().Set("ETag", bundle.Checksum)
	c.ResponseWriter().Header().Set("Content-Type", "application/yaml")
	c.ResponseWriter().WriteHeader(http.StatusOK)
	_, err = c.ResponseWriter().Write(data)
	return err
}

func (s *ProviderService) abort(c *okapi.Context, name string, err error) error {
	if errors.Is(err, errForbiddenInstance) {
		return c.AbortForbidden(err.Error())
	}
	logger.Error("Provider config error", "instance", name, "error", err)
	return c.AbortNotFound("Instance not found")
}

// Routes returns only routes as YAML
func (s *ProviderService) Routes(c *okapi.Context) error {
	name := c.Param("name")
	bundle, err := s.buildConfigBundle(c, name)
	if err != nil {
		return s.abort(c, name, err)
	}
	return c.YAML(http.StatusOK, bundle.Routes)
}

// Middlewares returns only middlewares as YAML
func (s *ProviderService) Middlewares(c *okapi.Context) error {
	name := c.Param("name")
	bundle, err := s.buildConfigBundle(c, name)
	if err != nil {
		return s.abort(c, name, err)
	}
	return c.YAML(http.StatusOK, bundle.Middlewares)
}

// Webhook marks the instance active.
func (s *ProviderService) Webhook(c *okapi.Context) error {
	name := c.Param("name")

	instance, err := s.authorizedInstance(c, name)
	if err != nil {
		return s.abort(c, name, err)
	}

	if err := s.instanceRepo.UpdateStatus(c.Request().Context(), instance.ID, "active"); err != nil {
		logger.Error("Failed to update instance status", "instance", name, "error", err)
	}

	return c.OK(okapi.M{"status": "ok", "timestamp": time.Now()})
}

// authorizedInstance looks the instance up by name and checks that the API
// key may read it: a key bound to an instance reads only that instance.
func (s *ProviderService) authorizedInstance(c *okapi.Context, name string) (*models.Instance, error) {
	instance, err := s.instanceRepo.GetByName(c.Request().Context(), name)
	if err != nil {
		return nil, fmt.Errorf("instance not found: %s", name)
	}
	if bound, ok := c.Get("instance_id"); ok {
		if id, ok := bound.(uint); ok && id != instance.ID {
			return nil, errForbiddenInstance
		}
	}
	return instance, nil
}

func (s *ProviderService) buildConfigBundle(c *okapi.Context, name string) (*configBundle, error) {
	ctx := c.Request().Context()

	instance, err := s.authorizedInstance(c, name)
	if err != nil {
		return nil, err
	}

	// Get routes for this instance — config is already the full Goma route config
	dbRoutes, err := s.routeRepo.ListByInstance(ctx, instance.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get routes: %w", err)
	}

	routes := gomaRouteDocs(dbRoutes)

	// Get middlewares for this instance
	dbMiddlewares, err := s.middlewareRepo.ListByInstance(ctx, instance.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get middlewares: %w", err)
	}

	middlewares := gomaMiddlewareDocs(dbMiddlewares)

	metadata := make(map[string]string)
	if instance.Environment != "" {
		metadata["environment"] = instance.Environment
	}
	if instance.Region != "" {
		metadata["region"] = instance.Region
	}

	bundle := &configBundle{
		Version:     "1.0",
		Routes:      routes,
		Middlewares: middlewares,
		Metadata:    metadata,
		Timestamp:   time.Now(),
	}

	// Compute checksum
	data, _ := json.Marshal(struct {
		Routes      []map[string]interface{} `json:"routes"`
		Middlewares []map[string]interface{} `json:"middlewares"`
	}{Routes: routes, Middlewares: middlewares})
	bundle.Checksum = fmt.Sprintf("%x", sha256.Sum256(data))

	return bundle, nil
}
