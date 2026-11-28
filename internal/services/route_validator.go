package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/jkaninda/goma-admin/internal/gomaconfig"
	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/repository"
)

// ValidateRouteConfig validates a route's name and config
// before an interactive save. It returns human-readable errors, empty if
// valid. Unknown keys are errors here: the person is there to fix the typo.
func ValidateRouteConfig(ctx context.Context, name string, config models.JSONB, instanceID uint, routeRepo *repository.RouteRepository, middlewareRepo *repository.MiddlewareRepository, existingRouteID *uint) []string {
	var errs []string

	// Name: non-empty, 2-255 chars
	if len(strings.TrimSpace(name)) == 0 {
		errs = append(errs, "name is required")
	} else if len(name) < 2 || len(name) > 255 {
		errs = append(errs, "name must be between 2 and 255 characters")
	}

	issues := gomaconfig.ValidateRoute(config)
	if middlewareRepo != nil {
		if defined, err := definedMiddlewares(ctx, middlewareRepo, instanceID); err == nil {
			issues = append(issues, gomaconfig.ValidateRefs(config, defined)...)
		}
	}
	for _, issue := range gomaconfig.Strict(issues) {
		errs = append(errs, "config."+issue.String())
	}

	return append(errs, routeConflicts(ctx, config, instanceID, routeRepo, existingRouteID)...)
}

// routeConflicts reports another route in the instance with the same path and
// overlapping hosts. Routes with the same path but different hosts are allowed
// (host-based routing).
func routeConflicts(ctx context.Context, config models.JSONB, instanceID uint, routeRepo *repository.RouteRepository, existingRouteID *uint) []string {
	pathStr, ok := config["path"].(string)
	if !ok || len(strings.TrimSpace(pathStr)) == 0 {
		return nil
	}
	existing, err := routeRepo.FindByPathAndInstance(ctx, pathStr, instanceID)
	if err != nil {
		return nil
	}
	newHosts := extractHosts(config)
	for _, r := range existing {
		if existingRouteID != nil && r.ID == *existingRouteID {
			continue
		}
		if hostsOverlap(newHosts, extractHosts(r.Config)) {
			return []string{fmt.Sprintf("another route already uses path %q with overlapping hosts in this instance", pathStr)}
		}
	}
	return nil
}

// extractHosts returns the hosts list from a route config JSONB, or nil if none/empty.
func extractHosts(config models.JSONB) []string {
	hostsVal, ok := config["hosts"]
	if !ok {
		return nil
	}
	arr, ok := hostsVal.([]interface{})
	if !ok {
		return nil
	}
	var hosts []string
	for _, v := range arr {
		if s, ok := v.(string); ok && s != "" {
			hosts = append(hosts, strings.ToLower(s))
		}
	}
	return hosts
}

// hostsOverlap returns true if two host lists conflict.
// Rules:
//   - If either list is empty, it means "all hosts" → always overlaps.
//   - Otherwise, overlap exists only if they share at least one common host.
func hostsOverlap(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	set := make(map[string]struct{}, len(a))
	for _, h := range a {
		set[h] = struct{}{}
	}
	for _, h := range b {
		if _, ok := set[h]; ok {
			return true
		}
	}
	return false
}
