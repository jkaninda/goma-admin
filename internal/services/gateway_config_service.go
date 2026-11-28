package services

import (
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/jkaninda/goma-admin/internal/gomaconfig"
	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/okapi"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// GatewayConfigService manages an instance's gateway-level config: the
// `gateway:` block and the other top-level keys of goma.yml (certManager,
// plugins, main-file middlewares). Routes and middlewares normally come from
// Admin through a provider; this is everything else. The gateway reads its
// main file only at startup, so Admin offers it as a file to deploy rather
// than pushing it.
type GatewayConfigService struct {
	instanceRepo   *repository.InstanceRepository
	middlewareRepo *repository.MiddlewareRepository
	providersDir   string
	baseURL        string
	signer         *BundleSigner
}

func NewGatewayConfigService(db *gorm.DB, providersDir, baseURL string, signer *BundleSigner) *GatewayConfigService {
	return &GatewayConfigService{
		instanceRepo:   repository.NewInstanceRepository(db),
		middlewareRepo: repository.NewMiddlewareRepository(db),
		providersDir:   providersDir,
		baseURL:        strings.TrimRight(baseURL, "/"),
		signer:         signer,
	}
}

// GatewayConfigResponse is GET /instances/:id/gateway-config.
type GatewayConfigResponse struct {
	InstanceID     uint   `json:"instanceId"`
	GatewayVersion string `json:"gatewayVersion"`
	// Stored is false when no config was saved yet; Config is then the
	// starter template.
	Stored bool               `json:"stored"`
	Config map[string]any     `json:"config"`
	YAML   string             `json:"yaml"`
	Issues []gomaconfig.Issue `json:"issues"`
	// RestartRequired is always true: gateway-level keys are applied when the
	// gateway starts, not on reload.
	RestartRequired bool `json:"restartRequired"`
}

// UpdateGatewayConfigRq is PUT /instances/:id/gateway-config. Send either the
// parsed document or its YAML text.
type UpdateGatewayConfigRq struct {
	ID   int `param:"id" required:"true" description:"Instance ID"`
	Body struct {
		Config map[string]any `json:"config,omitempty" description:"The goma.yml document"`
		YAML   string         `json:"yaml,omitempty" description:"The goma.yml document as YAML text"`
	} `json:"body"`
}

func (s *GatewayConfigService) load(c *okapi.Context) (*models.Instance, error) {
	id, err := parseIDParam(c)
	if err != nil {
		return nil, c.AbortBadRequest("Invalid instance ID", err)
	}
	inst, err := s.instanceRepo.GetByID(c.Request().Context(), id)
	if err != nil {
		return nil, c.AbortNotFound("Instance not found", err)
	}
	return inst, nil
}

func (s *GatewayConfigService) respond(c *okapi.Context, inst *models.Instance, doc map[string]any, stored bool) error {
	data, err := yaml.Marshal(doc)
	if err != nil {
		return c.AbortInternalServerError("Failed to render config", err)
	}
	issues := gomaconfig.ValidateGatewayConfig(doc, s.providerMiddlewares(c, inst))
	if issues == nil {
		issues = []gomaconfig.Issue{}
	}
	return c.OK(GatewayConfigResponse{
		InstanceID: inst.ID, GatewayVersion: gomaconfig.GatewayVersion(),
		Stored: stored, Config: doc, YAML: string(data), Issues: issues, RestartRequired: true,
	})
}

func (s *GatewayConfigService) providerMiddlewares(c *okapi.Context, inst *models.Instance) map[string]bool {
	defined, err := definedMiddlewares(c.Request().Context(), s.middlewareRepo, inst.ID)
	if err != nil {
		return map[string]bool{}
	}
	return defined
}

// Get returns the stored config, or the starter template.
func (s *GatewayConfigService) Get(c *okapi.Context) error {
	inst, err := s.load(c)
	if inst == nil {
		return err
	}
	if len(inst.GatewayConfig) > 0 {
		return s.respond(c, inst, inst.GatewayConfig, true)
	}
	return s.respond(c, inst, s.template(inst), false)
}

// Template returns the starter config generated from the instance settings.
func (s *GatewayConfigService) Template(c *okapi.Context) error {
	inst, err := s.load(c)
	if inst == nil {
		return err
	}
	return s.respond(c, inst, s.template(inst), false)
}

// Update validates and stores the config. Anything the gateway would refuse
// or ignore is rejected.
func (s *GatewayConfigService) Update(c *okapi.Context, input *UpdateGatewayConfigRq) error {
	inst, err := s.load(c)
	if inst == nil {
		return err
	}
	doc := input.Body.Config
	if strings.TrimSpace(input.Body.YAML) != "" {
		doc = nil
		if err := yaml.Unmarshal([]byte(input.Body.YAML), &doc); err != nil {
			return c.AbortBadRequest("Invalid YAML: "+err.Error(), err)
		}
	}
	if len(doc) == 0 {
		return c.AbortBadRequest("config or yaml is required")
	}
	if issues := gomaconfig.ValidateGatewayConfig(doc, s.providerMiddlewares(c, inst)); len(issues) > 0 {
		msgs := make([]string, len(issues))
		for i, issue := range issues {
			msgs[i] = issue.String()
		}
		return c.AbortBadRequest(strings.Join(msgs, "; "), fmt.Errorf("validation failed"))
	}
	if err := s.instanceRepo.UpdateGatewayConfig(c.Request().Context(), inst.ID, models.JSONB(doc)); err != nil {
		return c.AbortInternalServerError("Failed to store config", err)
	}
	return s.respond(c, inst, doc, true)
}

// Reset removes the stored config, so Get serves the template again.
func (s *GatewayConfigService) Reset(c *okapi.Context) error {
	inst, err := s.load(c)
	if inst == nil {
		return err
	}
	if err := s.instanceRepo.UpdateGatewayConfig(c.Request().Context(), inst.ID, nil); err != nil {
		return c.AbortInternalServerError("Failed to reset config", err)
	}
	return c.NoContent()
}

// Download serves goma.yml for the instance.
func (s *GatewayConfigService) Download(c *okapi.Context) error {
	inst, err := s.load(c)
	if inst == nil {
		return err
	}
	doc := map[string]any(inst.GatewayConfig)
	if len(doc) == 0 {
		doc = s.template(inst)
	}
	data, err := yaml.Marshal(doc)
	if err != nil {
		return c.AbortInternalServerError("Failed to render config", err)
	}
	header := fmt.Sprintf("# Goma Gateway %s config for instance %q, from Goma Admin.\n"+
		"# ${VARS} are expanded from the gateway's environment at startup.\n\n", gomaconfig.GatewayVersion(), inst.Name)
	c.ResponseWriter().Header().Set("Content-Type", "application/yaml")
	c.ResponseWriter().Header().Set("Content-Disposition", `attachment; filename="goma.yml"`)
	c.ResponseWriter().WriteHeader(http.StatusOK)
	_, err = c.ResponseWriter().Write(append([]byte(header), data...))
	return err
}

// template builds a starter goma.yml wired to this Admin: the provider it
// delivers config through, the reload endpoint, monitoring and analytics as
// the instance is set up. Secrets are left as ${VARS} for the gateway's
// environment.
func (s *GatewayConfigService) template(inst *models.Instance) map[string]any {
	monitoring := map[string]any{
		"enableMetrics":          inst.EnableMetrics,
		"enableRouteHealthCheck": inst.RouteHealthEnabled,
	}
	providers := map[string]any{}
	if inst.WriteConfig {
		providers["file"] = map[string]any{
			"enabled":   true,
			"directory": path.Join(s.providersDir, inst.Name),
			"watch":     true,
		}
	} else {
		providers["http"] = map[string]any{
			"enabled":  true,
			"endpoint": s.baseURL + "/api/v1/provider/" + inst.Name,
			"interval": "30s",
			"timeout":  "10s",
			"headers":  map[string]any{"Authorization": "Bearer ${GOMA_ADMIN_API_KEY}"},
		}
		if s.signer.Enabled() {
			if pub, err := s.signer.PublicKey(); err == nil {
				providers["signing"] = map[string]any{"publicKey": pub}
			}
		}
	}
	gateway := map[string]any{
		"timeouts": map[string]any{"read": 60, "write": 60, "idle": 60},
		"entryPoints": map[string]any{
			"web":       map[string]any{"address": ":8080"},
			"webSecure": map[string]any{"address": ":8443"},
		},
		"log":        map[string]any{"level": "info"},
		"monitoring": monitoring,
		"providers":  providers,
		"networking": map[string]any{
			"passiveHealthCheck": map[string]any{"enabled": true, "maxFails": 2, "ejectFor": "10s"},
		},
	}
	if inst.ReloadEnabled {
		gateway["reload"] = map[string]any{"enabled": true, "token": "${GOMA_RELOAD_TOKEN}"}
	}
	if inst.AnalyticsEnabled {
		stream := inst.AnalyticsStream
		if stream == "" {
			stream = defaultAnalyticsStream
		}
		analytics := map[string]any{"enabled": true, "stream": stream}
		if inst.AnalyticsGatewayID != "" {
			analytics["gatewayId"] = inst.AnalyticsGatewayID
		}
		gateway["analytics"] = analytics
		gateway["redis"] = map[string]any{"addr": "${GOMA_REDIS_ADDR}", "password": "${GOMA_REDIS_PASSWORD}"}
	}
	return map[string]any{"version": "2", "gateway": gateway}
}

// Signing serves GET /gateway/signing: whether bundle signing is set up, with
// the public key for providers.signing.publicKey.
func (s *GatewayConfigService) Signing(c *okapi.Context) error {
	return s.signer.Status(c)
}
