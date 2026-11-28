package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/jkaninda/goma-admin/internal/dto"
	"github.com/jkaninda/goma-admin/internal/gomaconfig"
	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/repository"
	"gopkg.in/yaml.v3"
)

// gomaRouteDoc renders a stored route as the gateway reads it: the config with
// the name merged back in.
func gomaRouteDoc(r models.Route) map[string]any {
	doc := map[string]any(withoutKeys(r.Config))
	doc[fieldName] = r.Name
	return doc
}

// gomaMiddlewareDoc renders a stored middleware as the gateway reads it.
func gomaMiddlewareDoc(m models.Middleware) map[string]any {
	doc := map[string]any(withoutKeys(m.Config))
	doc[fieldName] = m.Name
	doc[fieldType] = m.Type
	return doc
}

func gomaRouteDocs(routes []models.Route) []map[string]any {
	out := make([]map[string]any, 0, len(routes))
	for _, r := range routes {
		out = append(out, gomaRouteDoc(r))
	}
	return out
}

func gomaMiddlewareDocs(mws []models.Middleware) []map[string]any {
	out := make([]map[string]any, 0, len(mws))
	for _, m := range mws {
		out = append(out, gomaMiddlewareDoc(m))
	}
	return out
}

// issueMessages renders issues of one severity as "path: message" strings.
func issueMessages(issues []gomaconfig.Issue, sev gomaconfig.Severity) []string {
	var out []string
	for _, i := range issues {
		if i.Severity == sev {
			out = append(out, i.String())
		}
	}
	return out
}

// definedMiddlewares returns the names of an instance's middlewares.
func definedMiddlewares(ctx context.Context, repo *repository.MiddlewareRepository, instanceID uint) (map[string]bool, error) {
	mws, err := repo.ListByInstance(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	defined := make(map[string]bool, len(mws))
	for _, m := range mws {
		defined[m.Name] = true
	}
	return defined, nil
}

// configFile is a routes and/or middlewares YAML document: a Goma extra-config
// file, an Admin export, or a file from a linked repository.
type configFile struct {
	Routes      []map[string]any `yaml:"routes"`
	Middlewares []map[string]any `yaml:"middlewares"`
}

// parseConfigFiles merges several config documents into one, so a route in one
// file may reference a middleware defined in another.
func parseConfigFiles(files ...[]byte) (configFile, error) {
	var merged configFile
	for _, data := range files {
		var f configFile
		if err := yaml.Unmarshal(data, &f); err != nil {
			return merged, fmt.Errorf("invalid YAML: %w", err)
		}
		merged.Routes = append(merged.Routes, f.Routes...)
		merged.Middlewares = append(merged.Middlewares, f.Middlewares...)
	}
	return merged, nil
}

// configImporter upserts routes and middlewares by name into an instance. It
// is the single write path for bulk changes (YAML import, repository sync,
// copy between instances) and applies the same 1.x validation as interactive
// edits; config still using 0.x keys is rejected, naming the replacement. Unknown keys are reported as warnings rather than
// rejecting the item, since bulk sources are often existing gateway files;
// anything the gateway would refuse or answer with 503 skips the item.
type configImporter struct {
	routeRepo      *repository.RouteRepository
	middlewareRepo *repository.MiddlewareRepository
}

func newConfigImporter(routeRepo *repository.RouteRepository, middlewareRepo *repository.MiddlewareRepository) configImporter {
	return configImporter{routeRepo: routeRepo, middlewareRepo: middlewareRepo}
}

type pendingMiddleware struct {
	name, mwType string
	config       models.JSONB
}

type pendingRoute struct {
	name   string
	config models.JSONB
}

// Apply validates and upserts f into instanceID. Middlewares are written
// first so the routes that reference them are never written ahead of them.
func (ci configImporter) Apply(ctx context.Context, instanceID uint, f configFile) dto.ImportResult {
	result := dto.ImportResult{}

	defined, err := definedMiddlewares(ctx, ci.middlewareRepo, instanceID)
	if err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("failed to list middlewares: %v", err))
		return result
	}

	// Validate every middleware before writing anything, so routes are checked
	// against the middlewares that will actually exist.
	var mws []pendingMiddleware
	for i, raw := range f.Middlewares {
		name, _ := raw[fieldName].(string)
		label := fmt.Sprintf("middleware '%s'", name)
		if name == "" {
			result.Errors = append(result.Errors, fmt.Sprintf("middleware[%d]: missing 'name'", i))
			result.Skipped++
			continue
		}
		mwType, _ := raw[fieldType].(string)
		config := withoutKeys(raw, fieldName, fieldType)
		issues := gomaconfig.ValidateMiddleware(mwType, config)
		ci.record(&result, label, issues)
		if gomaconfig.HasErrors(issues) {
			result.Skipped++
			continue
		}
		mws = append(mws, pendingMiddleware{name: name, mwType: mwType, config: config})
		defined[name] = true
	}

	var routes []pendingRoute
	for i, raw := range f.Routes {
		name, _ := raw[fieldName].(string)
		label := fmt.Sprintf("route '%s'", name)
		if name == "" {
			result.Errors = append(result.Errors, fmt.Sprintf("route[%d]: missing 'name'", i))
			result.Skipped++
			continue
		}
		config := withoutKeys(raw, fieldName)
		issues := append(gomaconfig.ValidateRoute(config), gomaconfig.ValidateRefs(config, defined)...)
		var existingID *uint
		if existing, err := ci.routeRepo.FindByNameAndInstance(ctx, name, instanceID); err == nil && existing != nil {
			existingID = &existing.ID
		}
		for _, msg := range routeConflicts(ctx, config, instanceID, ci.routeRepo, existingID) {
			issues = append(issues, gomaconfig.Issue{Severity: gomaconfig.SeverityError, Message: msg})
		}
		ci.record(&result, label, issues)
		if gomaconfig.HasErrors(issues) {
			result.Skipped++
			continue
		}
		routes = append(routes, pendingRoute{name: name, config: config})
	}

	for _, m := range mws {
		existing, err := ci.middlewareRepo.FindByNameAndInstance(ctx, m.name, instanceID)
		if err == nil && existing != nil {
			existing.Type = m.mwType
			existing.Config = m.config
			if err := ci.middlewareRepo.Update(ctx, existing); err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("middleware '%s': update failed: %v", m.name, err))
				continue
			}
			result.Updated++
			continue
		}
		mw := &models.Middleware{InstanceID: instanceID, Name: m.name, Type: m.mwType, Config: m.config}
		if err := ci.middlewareRepo.Create(ctx, mw); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("middleware '%s': create failed: %v", m.name, err))
			continue
		}
		result.Created++
	}

	for _, r := range routes {
		existing, err := ci.routeRepo.FindByNameAndInstance(ctx, r.name, instanceID)
		if err == nil && existing != nil {
			existing.Config = r.config
			if err := ci.routeRepo.Update(ctx, existing); err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("route '%s': update failed: %v", r.name, err))
				continue
			}
			result.Updated++
			continue
		}
		route := &models.Route{InstanceID: instanceID, Name: r.name, Config: r.config}
		if err := ci.routeRepo.Create(ctx, route); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("route '%s': create failed: %v", r.name, err))
			continue
		}
		result.Created++
	}

	return result
}

func (ci configImporter) record(result *dto.ImportResult, label string, issues []gomaconfig.Issue) {
	for _, msg := range issueMessages(issues, gomaconfig.SeverityError) {
		result.Errors = append(result.Errors, label+": "+msg)
	}
	for _, msg := range issueMessages(issues, gomaconfig.SeverityWarning) {
		result.Warnings = append(result.Warnings, label+": "+msg)
	}
}

func withoutKeys(raw map[string]any, keys ...string) models.JSONB {
	out := make(models.JSONB, len(raw))
	for k, v := range raw {
		out[k] = v
	}
	for _, k := range keys {
		delete(out, k)
	}
	return out
}

// validationError formats issues for a 400 response.
func validationError(issues []gomaconfig.Issue) string {
	return strings.Join(issueMessages(issues, gomaconfig.SeverityError), "; ")
}

func validationResult(issues []gomaconfig.Issue) dto.ValidationResult {
	if issues == nil {
		issues = []gomaconfig.Issue{}
	}
	return dto.ValidationResult{
		Valid:          len(issues) == 0,
		GatewayVersion: gomaconfig.GatewayVersion(),
		Issues:         issues,
	}
}
