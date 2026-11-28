package services

import (
	"context"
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

type MiddlewareService struct {
	repo      *repository.MiddlewareRepository
	routeRepo *repository.RouteRepository
	writer    *ProviderWriter
	eventBus  *EventBus
	audit     *AuditService
}

func NewMiddlewareService(db *gorm.DB, writer *ProviderWriter, eventBus *EventBus, audit *AuditService) *MiddlewareService {
	return &MiddlewareService{
		repo:      repository.NewMiddlewareRepository(db),
		routeRepo: repository.NewRouteRepository(db),
		writer:    writer,
		eventBus:  eventBus,
		audit:     audit,
	}
}

func (s MiddlewareService) List(c *okapi.Context, input *dto.ListRequest) error {
	instanceID := OptionalInstanceID(c)
	page, size, offset := NormalizePageParams(input.Page, input.Size)

	middlewares, total, err := s.repo.ListPaginated(c.Request().Context(), instanceID, size, offset, input.Search)
	if err != nil {
		return c.AbortInternalServerError("Internal Server Error", err)
	}
	return Paginated(c, middlewares, total, page, size)
}

func (s MiddlewareService) Create(c *okapi.Context, input *dto.CreateMiddlewareRq) error {
	instanceID, err := RequireInstanceID(c)
	if err != nil {
		return c.AbortBadRequest("Instance selection required", err)
	}

	mwType, config, issues := checkMiddleware(input.Body.Name, input.Body.Type, input.Body.Config)
	if len(issues) > 0 {
		return c.AbortBadRequest(strings.Join(issues, "; "), fmt.Errorf("validation failed"))
	}

	mw := &models.Middleware{
		InstanceID: instanceID,
		Name:       input.Body.Name,
		Type:       mwType,
		Config:     config,
	}

	if err := s.repo.Create(c.Context(), mw); err != nil {
		return c.AbortInternalServerError("Internal Server Error", err)
	}

	s.writeInstanceConfig(c, instanceID)
	s.logAudit(c, "middleware_created", mw.Name, mw.ID, instanceID, nil, mwSnapshot(mw))
	if s.eventBus != nil {
		s.eventBus.Broadcast(ConfigEvent{
			Type: "middleware_created", Resource: "middleware",
			ResourceID: mw.ID, InstanceID: instanceID,
			Name: mw.Name, Message: fmt.Sprintf("Middleware '%s' created", mw.Name),
		})
	}
	return c.Created(mw)
}

func (s MiddlewareService) Get(c *okapi.Context, input *dto.MiddlewareByIDRq) error {
	mw, err := s.repo.GetByID(c.Context(), uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Middleware not found", err)
	}
	return c.OK(mw)
}

func (s MiddlewareService) Update(c *okapi.Context, input *dto.UpdateMiddlewareRq) error {
	mw, err := s.repo.GetByID(c.Context(), uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Middleware not found", err)
	}

	mwType, config, issues := checkMiddleware(input.Body.Name, input.Body.Type, input.Body.Config)
	if len(issues) > 0 {
		return c.AbortBadRequest(strings.Join(issues, "; "), fmt.Errorf("validation failed"))
	}
	// Routes reference middlewares by name, and the gateway answers every
	// request on a route whose middleware is missing with 503.
	if input.Body.Name != mw.Name {
		if names := s.usedBy(c.Context(), mw); len(names) > 0 {
			return c.AbortConflict(fmt.Sprintf("Middleware '%s' is used by routes %s; rename it there first or the gateway would answer them with 503", mw.Name, strings.Join(names, ", ")), fmt.Errorf("middleware in use"))
		}
	}

	before := mwSnapshot(mw)
	mw.Name = input.Body.Name
	mw.Type = mwType
	mw.Config = config

	if err := s.repo.Update(c.Context(), mw); err != nil {
		return c.AbortInternalServerError("Internal Server Error", err)
	}

	s.writeInstanceConfig(c, mw.InstanceID)
	s.logAudit(c, "middleware_updated", mw.Name, mw.ID, mw.InstanceID, before, mwSnapshot(mw))
	if s.eventBus != nil {
		s.eventBus.Broadcast(ConfigEvent{
			Type: "middleware_updated", Resource: "middleware",
			ResourceID: mw.ID, InstanceID: mw.InstanceID,
			Name: mw.Name, Message: fmt.Sprintf("Middleware '%s' updated", mw.Name),
		})
	}
	return c.OK(mw)
}

func (s MiddlewareService) Delete(c *okapi.Context, input *dto.MiddlewareByIDRq) error {
	mw, err := s.repo.GetByID(c.Context(), uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Middleware not found", err)
	}
	instanceID := mw.InstanceID
	before := mwSnapshot(mw)

	if names := s.usedBy(c.Context(), mw); len(names) > 0 {
		return c.AbortConflict(fmt.Sprintf("Middleware '%s' is used by routes %s; remove it from them first or the gateway would answer them with 503", mw.Name, strings.Join(names, ", ")), fmt.Errorf("middleware in use"))
	}

	if err := s.repo.Delete(c.Context(), uint(input.ID)); err != nil {
		return c.AbortInternalServerError("Internal Server Error", err)
	}

	s.writeInstanceConfig(c, instanceID)
	s.logAudit(c, "middleware_deleted", mw.Name, mw.ID, instanceID, before, nil)
	if s.eventBus != nil {
		s.eventBus.Broadcast(ConfigEvent{
			Type: "middleware_deleted", Resource: "middleware",
			ResourceID: uint(input.ID), InstanceID: instanceID,
			Name: mw.Name, Message: fmt.Sprintf("Middleware '%s' deleted", mw.Name),
		})
	}
	return c.NoContent()
}

// checkMiddleware validates a middleware against Goma 1.x for an interactive
// save, where unknown keys are errors.
func checkMiddleware(name, mwType string, config models.JSONB) (string, models.JSONB, []string) {
	var errs []string
	if strings.TrimSpace(name) == "" {
		errs = append(errs, "name is required")
	}
	issues := gomaconfig.ValidateMiddleware(mwType, config)
	// A plugin type is legitimate, so that one warning stays a warning.
	var strict []gomaconfig.Issue
	for _, issue := range issues {
		if issue.Path == "type" && issue.Severity == gomaconfig.SeverityWarning {
			continue
		}
		strict = append(strict, issue)
	}
	for _, issue := range gomaconfig.Strict(strict) {
		errs = append(errs, "config."+issue.String())
	}
	return mwType, config, errs
}

// usedBy returns the names of the routes that reference mw.
func (s MiddlewareService) usedBy(ctx context.Context, mw *models.Middleware) []string {
	routes, err := s.routeRepo.FindByMiddlewareName(ctx, mw.Name, mw.InstanceID)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(routes))
	for _, r := range routes {
		names = append(names, "'"+r.Name+"'")
	}
	return names
}

func mwSnapshot(m *models.Middleware) models.JSONB {
	return models.JSONB{"name": m.Name, "type": m.Type, "config": m.Config}
}

func (s MiddlewareService) logAudit(c *okapi.Context, action, name string, resourceID, instanceID uint, before, after models.JSONB) {
	if s.audit == nil {
		return
	}
	userID, _ := c.Get("user_id")
	uid, _ := userID.(string)
	go s.audit.LogChange(context.Background(), uid, action, "middleware", name, resourceID, instanceID, before, after)
}

func (s MiddlewareService) writeInstanceConfig(_ *okapi.Context, instanceID uint) {
	if s.writer == nil {
		return
	}
	go func() {
		if err := s.writer.WriteInstance(context.Background(), instanceID); err != nil {
			logger.Error("Failed to write provider config after middleware change", "instanceID", instanceID, "error", err)
		}
	}()
}

func (s MiddlewareService) Search(c *okapi.Context, input *dto.SearchMiddlewareRq) error {
	middlewares, err := s.repo.Search(c.Context(), input.Query)
	if err != nil {
		return c.AbortInternalServerError("Internal Server Error", err)
	}
	return c.OK(middlewares)
}

func (s MiddlewareService) Stats(c *okapi.Context) error {
	count, err := s.repo.Count(c.Context())
	if err != nil {
		return c.AbortInternalServerError("Internal Server Error", err)
	}
	return c.OK(okapi.M{"total": count})
}

func (s MiddlewareService) Usage(c *okapi.Context, input *dto.MiddlewareByIDRq) error {
	mw, err := s.repo.GetByID(c.Context(), uint(input.ID))
	if err != nil {
		return c.AbortNotFound("Middleware not found", err)
	}

	routes, err := s.routeRepo.FindByMiddlewareName(c.Context(), mw.Name, mw.InstanceID)
	if err != nil {
		return c.AbortInternalServerError("Failed to find routes", err)
	}

	return c.OK(routes)
}

// Validate checks a middleware as Create/Update would, without saving it.
func (s MiddlewareService) Validate(c *okapi.Context, input *dto.ValidateMiddlewareRq) error {
	// Same rules as save: a plugin type is allowed, so its warning is left out.
	var issues []gomaconfig.Issue
	for _, issue := range gomaconfig.ValidateMiddleware(input.Body.Type, input.Body.Config) {
		if issue.Path == "type" && issue.Severity == gomaconfig.SeverityWarning {
			continue
		}
		issues = append(issues, issue)
	}
	if strings.TrimSpace(input.Body.Name) == "" {
		issues = append(issues, gomaconfig.Issue{Severity: gomaconfig.SeverityError, Path: "name", Message: "is required"})
	}
	return c.OK(validationResult(issues))
}

// Types returns the catalog of supported middleware types.
func (s MiddlewareService) Types(c *okapi.Context) error {
	return c.OK(middlewareTypes)
}

// middlewareTypes is the catalog of Goma Gateway 1.x middleware types. Aliases
// the gateway accepts (basic, ldap, jwt) are listed so existing config is
// recognised, but the UI offers the canonical name. gomaconfig's tests check
// this list against the gateway's own.
var middlewareTypes = []dto.MiddlewareTypeInfo{
	// Authentication
	{Type: "basicAuth", Name: "Basic Auth", Description: "Requires HTTP Basic Authentication credentials, with bcrypt, apr1, SHA-1 or plaintext passwords.", Category: "auth"},
	{Type: "basic", Name: "Basic Auth", Description: "Alias of basicAuth.", Category: "auth", AliasOf: "basicAuth"},
	{Type: "forwardAuth", Name: "Forward Auth", Description: "Delegates authentication to an external service by forwarding requests for verification.", Category: "auth"},
	{Type: "oidc", Name: "OpenID Connect", Description: "Signs users in with an OpenID Connect or OAuth 2.0 provider (Google, GitHub, GitLab, Amazon, Facebook or custom), with PKCE and cookie, memory or Redis sessions.", Category: "auth"},
	{Type: "jwtAuth", Name: "JWT Auth", Description: "Validates JSON Web Tokens using shared secrets, public keys, or JWKS endpoints, and can forward claims as headers, query parameters or cookies.", Category: "auth"},
	{Type: "jwt", Name: "JWT Auth", Description: "Alias of jwtAuth.", Category: "auth", AliasOf: "jwtAuth"},
	{Type: "ldapAuth", Name: "LDAP Auth", Description: "Validates HTTP Basic Authentication credentials against an LDAP directory server.", Category: "auth"},
	{Type: "ldap", Name: "LDAP Auth", Description: "Alias of ldapAuth.", Category: "auth", AliasOf: "ldapAuth"},
	// Security
	{Type: "access", Name: "Access", Description: "Blocks requests to the middleware's paths with a configurable status code.", Category: "security"},
	{Type: "accessPolicy", Name: "Access Policy", Description: "IP-based access control with ALLOW/DENY rules using IPs or CIDR blocks.", Category: "security"},
	{Type: "geoBlock", Name: "Geo Block", Description: "Allows or denies requests by client country, using the gateway's GeoIP database.", Category: "security"},
	{Type: "bodyLimit", Name: "Body Limit", Description: "Restricts request body size and rejects oversized payloads with 413 status.", Category: "security"},
	{Type: "userAgentBlock", Name: "User Agent Block", Description: "Blocks requests from specific user agents such as bots and crawlers.", Category: "security"},
	// Traffic management
	{Type: "rateLimit", Name: "Rate Limiting", Description: "Limits requests per second, minute or hour by IP, header or cookie, and optionally bans repeat offenders. Shared through Redis when configured.", Category: "traffic"},
	{Type: "redirect", Name: "Redirect", Description: "Redirects requests to a fixed URL with 301 or 302.", Category: "traffic"},
	{Type: "redirectHost", Name: "Redirect Host", Description: "Redirects to the canonical host: adds or removes www, or sends every route host to one host.", Category: "traffic"},
	{Type: "redirectRegex", Name: "Redirect Regex", Description: "Redirects requests using regular expression patterns with capture group support.", Category: "traffic"},
	{Type: "redirectScheme", Name: "Redirect Scheme", Description: "Redirects requests to a different scheme (e.g., HTTP to HTTPS) with optional port.", Category: "traffic"},
	// Request/response transformation
	{Type: "addPrefix", Name: "Add Prefix", Description: "Adds a path prefix to incoming requests before forwarding to the backend.", Category: "transform"},
	{Type: "rewriteRegex", Name: "Rewrite Regex", Description: "Rewrites request paths using regular expressions with capture group support.", Category: "transform"},
	{Type: "stripQuery", Name: "Strip Query", Description: "Removes query parameters before the request reaches the backend, optionally only for some methods or paths.", Category: "transform"},
	{Type: "requestHeaders", Name: "Request Headers", Description: "Adds, modifies, or removes headers on incoming requests before forwarding to backends.", Category: "transform"},
	{Type: "responseHeaders", Name: "Response Headers", Description: "Manages response headers including CORS, security headers, cookies, and cache control.", Category: "transform"},
	// Performance
	{Type: "httpCache", Name: "HTTP Caching", Description: "Caches backend responses in memory/Redis with configurable TTL, status codes, and query key options.", Category: "performance"},
	{Type: "compress", Name: "Compression", Description: "Compresses responses with zstd, brotli or gzip, with per-algorithm levels and content-type rules.", Category: "performance"},
	// Observability
	{Type: "errorInterceptor", Name: "Error Interceptor", Description: "Intercepts backend error responses and serves custom error pages or JSON payloads.", Category: "observability"},
	{Type: "accessLog", Name: "Access Log", Description: "Adds selected headers, query parameters and cookies to the access log.", Category: "observability"},
}
