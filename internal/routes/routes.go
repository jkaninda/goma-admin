package routes

import (
	"context"
	"net/http"
	"time"

	"github.com/jkaninda/goma-admin/internal/config"
	"github.com/jkaninda/goma-admin/internal/docker"
	"github.com/jkaninda/goma-admin/internal/dto"
	"github.com/jkaninda/goma-admin/internal/middlewares"
	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/services"
	"github.com/jkaninda/goma-admin/internal/web"
	"github.com/jkaninda/okapi"
)

type Router struct {
	app            *okapi.Okapi
	config         *config.Config
	cxt            context.Context
	group          *okapi.Group
	auth           *middlewares.Auth
	dockerProvider *docker.Provider
	eventBus       *services.EventBus
	shared         Shared
}

// Shared holds the services that HTTP handlers and background jobs must share,
// so there is one provider writer (one hash cache, one lock), one event bus and
// one git working tree.
type Shared struct {
	Writer         *services.ProviderWriter
	EventBus       *services.EventBus
	Git            *services.GitService
	InstanceConfig *services.InstanceConfigService
	Gateway        *services.GatewayClient
	Reloader       *services.Reloader
	MetricsSampler *services.MetricsSampler
}

// Shared returns the services background jobs should use.
func (r *Router) Shared() Shared { return r.shared }

var (
	commonService         = &services.CommonService{}
	routeService          = &services.RouteService{}
	providerService       *services.ProviderService
	middlewareService     = &services.MiddlewareService{}
	importService         *services.ImportService
	instanceConfigService *services.InstanceConfigService
	authService           *services.AuthService
	oauthService          *services.OAuthService
	instanceService       *services.InstanceService
	apiKeyService         *services.APIKeyService
	profileService        *services.ProfileService
	auditService          *services.AuditService
	metricsService        *services.MetricsService
	userService           *services.UserService
	repositoryService     *services.RepositoryService
	tlsService            *services.TLSService
	reloader              *services.Reloader
	bundleSigner          *services.BundleSigner
	metricsSampler        *services.MetricsSampler
	analyticsService      *services.AnalyticsService
	gatewayConfigService  *services.GatewayConfigService
	routeHealthService    *services.RouteHealthService
)

// SetDockerProvider sets the Docker provider after it has been initialized.
func (r *Router) SetDockerProvider(p *docker.Provider) {
	r.dockerProvider = p
}

func NewRouter(ctx context.Context, app *okapi.Okapi, conf *config.Config, dockerProvider *docker.Provider) *Router {
	writer := services.NewProviderWriter(conf.ProvidersDir, conf.Database.DB)
	eventBus := services.NewEventBus()
	gatewayClient := services.NewGatewayClient(conf.Gateway.ReloadTimeout)
	reloader = services.NewReloader(conf.Database.DB, gatewayClient, eventBus, conf.Gateway.ReloadDebounce)
	writer.OnChange(reloader.Schedule)
	routeHealthService = services.NewRouteHealthService(conf.Database.DB, gatewayClient)
	auditService = services.NewAuditService(conf.Database.DB)
	auditService.Attach(writer, eventBus)
	authService = services.NewAuthService(conf)
	oauthService = services.NewOAuthService(conf)
	userService = services.NewUserService(conf.Database.DB)
	instanceService = services.NewInstanceService(conf.Database.DB, writer, eventBus)
	commonService = services.NewCommonService(conf.Database.DB)
	routeService = services.NewRouteService(conf.Database.DB, writer, eventBus, auditService)
	middlewareService = services.NewMiddlewareService(conf.Database.DB, writer, eventBus, auditService)
	importService = services.NewImportService(conf.Database.DB, writer)
	instanceConfigService = services.NewInstanceConfigService(conf.Database.DB, writer, eventBus)
	bundleSigner = services.NewBundleSigner(conf.Gateway.Binary, conf.Gateway.SigningKey)
	providerService = services.NewProviderService(conf.Database.DB, bundleSigner)
	gatewayConfigService = services.NewGatewayConfigService(conf.Database.DB, conf.ProvidersDir, conf.OAuth.BaseURL, bundleSigner)
	apiKeyService = services.NewAPIKeyService(conf.Database.DB)
	profileService = services.NewProfileService(conf.Database.DB)
	metricsService = services.NewMetricsService(conf.Database.DB)
	analyticsService = services.NewAnalyticsService(conf.Database.DB)
	metricsSampler = services.NewMetricsSampler(conf.Database.DB, metricsService, conf.MetricsHistory.Interval, conf.MetricsHistory.Retention)
	gitService := services.NewGitService(conf.ProvidersDir + "/git-provider")
	repositoryService = services.NewRepositoryService(conf.Database.DB, gitService)
	tlsService = services.NewTLSService(conf.TLS.AcmeStorageFile, conf.TLS.CertsDir)
	instanceConfigService.SetGitService(gitService)
	repositoryService.SetInstanceConfigService(instanceConfigService)
	shared := Shared{
		Writer: writer, EventBus: eventBus, Git: gitService,
		InstanceConfig: instanceConfigService, Gateway: gatewayClient, Reloader: reloader,
		MetricsSampler: metricsSampler,
	}
	return &Router{
		shared:         shared,
		app:            app,
		config:         conf,
		cxt:            ctx,
		group:          &okapi.Group{Prefix: "api/v1"},
		auth:           middlewares.NewAuth(conf),
		dockerProvider: dockerProvider,
		eventBus:       eventBus,
	}
}

func (r *Router) RegisterRoutes() {
	// CORS
	r.app.WithCORS(okapi.Cors{
		AllowedOrigins: r.config.Cors.AllowedOrigins,
		AllowMethods:   []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"},
	})

	// API routes
	r.app.Register(r.versionRoute())
	r.app.Register(r.infoRoute())
	r.app.Register(r.healthRoutes()...)
	r.app.Register(r.dashboardRoute())
	r.app.Register(r.gatewayRoutes()...)
	r.app.Register(r.providerRoutes()...)
	r.app.Register(r.middlewareRoutes()...)
	r.app.Register(r.importRoutes()...)
	r.app.Register(r.authRoutes()...)
	r.app.Register(r.instanceRoutes()...)
	r.app.Register(r.apiKeyRoutes()...)
	r.app.Register(r.profileRoutes()...)
	r.app.Register(r.dockerRoutes()...)
	r.app.Register(r.userRoutes()...)
	r.app.Register(r.auditRoutes()...)
	r.app.Register(r.metricsRoutes()...)
	r.app.Register(r.eventRoutes()...)
	r.app.Register(r.repositoryRoutes()...)
	r.app.Register(r.tlsRoutes()...)
	r.app.Register(r.gatewaySettingsRoutes()...)

	if r.config.WebDir != "" {
		r.app.Web("/", r.config.WebDir, okapi.WebConfig{MaxAge: time.Hour})
	} else {
		r.app.WebFS("/", web.Assets, okapi.WebConfig{Root: "dist", MaxAge: time.Hour})
	}
}

func (r *Router) versionRoute() okapi.RouteDefinition {
	return okapi.RouteDefinition{
		Path:    "/version",
		Method:  http.MethodGet,
		Handler: commonService.Version,
		Group:   &okapi.Group{Prefix: "/", Tags: []string{"System"}},
		Summary: "Get application version",
	}
}

func (r *Router) infoRoute() okapi.RouteDefinition {
	return okapi.RouteDefinition{
		Path:    "/info",
		Method:  http.MethodGet,
		Handler: commonService.Info,
		Group:   &okapi.Group{Prefix: "/", Tags: []string{"System"}},
		Summary: "Get application info",
	}
}

func (r *Router) healthRoutes() []okapi.RouteDefinition {
	group := &okapi.Group{Prefix: "/", Tags: []string{"Health"}}
	return []okapi.RouteDefinition{
		{Path: "/healthz", Method: http.MethodGet, Handler: commonService.Healthz, Group: group, Summary: "Health check"},
		{Path: "/readyz", Method: http.MethodGet, Handler: commonService.Readyz, Group: group, Summary: "Readiness check"},
	}
}

func (r *Router) dashboardRoute() okapi.RouteDefinition {
	group := r.group.Group("/").WithTags([]string{"Dashboard"})
	group.Use(r.auth.JWT.Middleware)
	return okapi.RouteDefinition{
		Path:    "/dashboard",
		Method:  http.MethodGet,
		Handler: commonService.Dashboard,
		Group:   group,
		Summary: "Get dashboard statistics",
		Options: []okapi.RouteOption{okapi.DocBearerAuth()},
	}
}

func (r *Router) gatewayRoutes() []okapi.RouteDefinition {
	group := r.group.Group("/routes").WithTags([]string{"Routes"})
	group.Use(r.auth.JWT.Middleware)
	group.Use(middlewares.RequireRole(models.RoleUser))
	return []okapi.RouteDefinition{
		{
			Path: "", Method: http.MethodGet, Group: group,
			Handler:  okapi.H(routeService.List),
			Summary:  "List all routes",
			Request:  &dto.ListRequest{},
			Response: &dto.PageableResponse[models.Route]{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "", Method: http.MethodPost, Group: group,
			Handler:  okapi.H(routeService.Create),
			Summary:  "Create route",
			Request:  &dto.CreateRouteRq{},
			Response: &models.Route{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/validate", Method: http.MethodPost, Group: group,
			Handler:  okapi.H(routeService.Validate),
			Summary:  "Validate a route against Goma Gateway 1.x without saving it",
			Request:  &dto.ValidateRouteRq{},
			Response: &dto.ValidationResult{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/find", Method: http.MethodGet, Group: group,
			Handler:  okapi.H(routeService.FindByPath),
			Summary:  "Find routes by path",
			Request:  &dto.FindRouteByPathRq{},
			Response: &models.Route{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/:id", Method: http.MethodGet, Group: group,
			Handler:  okapi.H(routeService.Get),
			Summary:  "Get route by ID",
			Request:  &dto.RouteByIDRq{},
			Response: &models.Route{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/:id", Method: http.MethodPut, Group: group,
			Handler:  okapi.H(routeService.Update),
			Summary:  "Update route",
			Request:  &dto.UpdateRouteRq{},
			Response: &models.Route{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/:id", Method: http.MethodDelete, Group: group,
			Handler: okapi.H(routeService.Delete),
			Summary: "Delete route",
			Request: &dto.RouteByIDRq{},
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocResponse(204, nil)},
		},
	}
}

func (r *Router) middlewareRoutes() []okapi.RouteDefinition {
	group := r.group.Group("/middlewares").WithTags([]string{"Middlewares"})
	group.Use(r.auth.JWT.Middleware)
	group.Use(middlewares.RequireRole(models.RoleUser))
	return []okapi.RouteDefinition{
		{
			Path: "", Method: http.MethodGet, Group: group,
			Handler:  okapi.H(middlewareService.List),
			Summary:  "List all middlewares",
			Request:  &dto.ListRequest{},
			Response: &dto.PageableResponse[models.Middleware]{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "", Method: http.MethodPost, Group: group,
			Handler:  okapi.H(middlewareService.Create),
			Summary:  "Create middleware",
			Request:  &dto.CreateMiddlewareRq{},
			Response: &models.Middleware{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/validate", Method: http.MethodPost, Group: group,
			Handler:  okapi.H(middlewareService.Validate),
			Summary:  "Validate a middleware against Goma Gateway 1.x without saving it",
			Request:  &dto.ValidateMiddlewareRq{},
			Response: &dto.ValidationResult{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/types", Method: http.MethodGet, Group: group,
			Handler: middlewareService.Types,
			Summary: "List supported middleware types",
			Options: []okapi.RouteOption{
				okapi.DocBearerAuth(),
				okapi.DocResponse(&[]dto.MiddlewareTypeInfo{}),
			},
		},
		{
			Path: "/search", Method: http.MethodGet, Group: group,
			Handler:  okapi.H(middlewareService.Search),
			Summary:  "Search middlewares",
			Request:  &dto.SearchMiddlewareRq{},
			Response: &models.Middleware{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/stats", Method: http.MethodGet, Group: group,
			Handler: middlewareService.Stats,
			Summary: "Get middleware statistics",
			Options: []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/:id", Method: http.MethodGet, Group: group,
			Handler:  okapi.H(middlewareService.Get),
			Summary:  "Get middleware by ID",
			Request:  &dto.MiddlewareByIDRq{},
			Response: &models.Middleware{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/:id", Method: http.MethodPut, Group: group,
			Handler:  okapi.H(middlewareService.Update),
			Summary:  "Update middleware",
			Request:  &dto.UpdateMiddlewareRq{},
			Response: &models.Middleware{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/:id", Method: http.MethodDelete, Group: group,
			Handler: okapi.H(middlewareService.Delete),
			Summary: "Delete middleware",
			Request: &dto.MiddlewareByIDRq{},
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocResponse(204, nil)},
		},
		{
			Path: "/:id/usage", Method: http.MethodGet, Group: group,
			Handler: okapi.H(middlewareService.Usage),
			Summary: "Get routes using this middleware",
			Request: &dto.MiddlewareByIDRq{},
			Options: []okapi.RouteOption{
				okapi.DocBearerAuth(),
				okapi.DocResponse(&[]models.Route{}),
			},
		},
	}
}

func (r *Router) importRoutes() []okapi.RouteDefinition {
	group := r.group.Group("/import").WithTags([]string{"Import"})
	group.Use(r.auth.JWT.Middleware)
	group.Use(middlewares.RequireRole(models.RoleAdmin))
	return []okapi.RouteDefinition{
		{
			Path: "/routes", Method: http.MethodPost, Group: group,
			Handler: importService.ImportRoutes,
			Summary: "Import routes from YAML file",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocResponse(200, dto.ImportResult{})},
		},
		{
			Path: "/middlewares", Method: http.MethodPost, Group: group,
			Handler: importService.ImportMiddlewares,
			Summary: "Import middlewares from YAML file",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocResponse(200, dto.ImportResult{})},
		},
	}
}

func (r *Router) providerRoutes() []okapi.RouteDefinition {
	group := r.group.Group("/provider").WithTags([]string{"Provider"})
	group.Use(middlewares.APIKeyAuthMiddleware(r.config.Database.DB))
	return []okapi.RouteDefinition{
		{
			Path: "/:name", Method: http.MethodGet, Group: group,
			Handler: providerService.Provider,
			Summary: "Get full config bundle for instance",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocPathParam("name", "string", "Instance name")},
		},
		{
			Path: "/:name/routes", Method: http.MethodGet, Group: group,
			Handler: providerService.Routes,
			Summary: "Get routes for instance",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocPathParam("name", "string", "Instance name")},
		},
		{
			Path: "/:name/middlewares", Method: http.MethodGet, Group: group,
			Handler: providerService.Middlewares,
			Summary: "Get middlewares for instance",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocPathParam("name", "string", "Instance name")},
		},
		{
			Path: "/:name/webhook", Method: http.MethodPost, Group: group,
			Handler: providerService.Webhook,
			Summary: "Webhook notification from gateway",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocPathParam("name", "string", "Instance name")},
		},
	}
}

func (r *Router) tlsRoutes() []okapi.RouteDefinition {
	group := r.group.Group("/tls").WithTags([]string{"TLS Certificates"})
	group.Use(r.auth.JWT.Middleware)
	group.Use(middlewares.RequireRole(models.RoleUser))
	return []okapi.RouteDefinition{
		{
			Path: "/overview", Method: http.MethodGet, Group: group,
			Handler:  tlsService.Overview,
			Summary:  "Get TLS certificates overview",
			Response: &models.TLSOverview{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/certificates", Method: http.MethodGet, Group: group,
			Handler:  okapi.H(tlsService.List),
			Summary:  "List all TLS certificates",
			Request:  &dto.ListRequest{},
			Response: &dto.PageableResponse[models.CertificateSummary]{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
		{
			Path: "/certificates/:domain", Method: http.MethodGet, Group: group,
			Handler:  okapi.H(tlsService.Get),
			Summary:  "Get certificate by domain",
			Request:  &dto.CertificateByDomainRq{},
			Response: &models.CertificateSummary{},
			Options:  []okapi.RouteOption{okapi.DocBearerAuth()},
		},
	}
}

// gatewaySettingsRoutes are Admin-wide settings for talking to gateways.
func (r *Router) gatewaySettingsRoutes() []okapi.RouteDefinition {
	group := r.group.Group("/gateway").WithTags([]string{"Gateway"})
	group.Use(r.auth.JWT.Middleware)
	group.Use(middlewares.RequireRole(models.RoleAdmin))
	return []okapi.RouteDefinition{
		{
			Path: "/signing", Method: http.MethodGet, Group: group,
			Handler: gatewayConfigService.Signing,
			Summary: "Provider bundle signing status and public key",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocResponse(200, services.SigningStatus{})},
		},
	}
}
