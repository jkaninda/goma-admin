package dto

import "github.com/jkaninda/goma-admin/internal/gomaconfig"

// CompatibilityReport says how an instance's stored config fares against the
// Goma Gateway release Admin targets. Nothing is changed: config still using
// 0.x keys has to be upgraded by hand, and the report names each replacement.
type CompatibilityReport struct {
	InstanceID     uint                    `json:"instanceId"`
	GatewayVersion string                  `json:"gatewayVersion" description:"Goma Gateway release the checks come from"`
	Summary        CompatibilitySummary    `json:"summary"`
	Routes         []ResourceCompatibility `json:"routes" description:"Routes with problems; clean routes are omitted"`
	Middlewares    []ResourceCompatibility `json:"middlewares" description:"Middlewares with problems; clean middlewares are omitted"`
}

// CompatibilitySummary counts resources, not individual issues.
type CompatibilitySummary struct {
	Checked int `json:"checked"`
	// WithErrors counts resources the gateway would reject, drop keys from, or
	// whose route it would answer with 503.
	WithErrors int `json:"withErrors"`
	// WithWarnings counts resources with keys the gateway ignores.
	WithWarnings int `json:"withWarnings"`
}

// ResourceCompatibility is the result for one route or middleware.
type ResourceCompatibility struct {
	ID     uint               `json:"id"`
	Name   string             `json:"name"`
	Type   string             `json:"type,omitempty"`
	Issues []gomaconfig.Issue `json:"issues"`
}

// Add counts entry and keeps it when it has issues.
func (r *CompatibilityReport) Add(list *[]ResourceCompatibility, entry ResourceCompatibility) {
	r.Summary.Checked++
	if len(entry.Issues) == 0 {
		return
	}
	if gomaconfig.HasErrors(entry.Issues) {
		r.Summary.WithErrors++
	}
	for _, issue := range entry.Issues {
		if issue.Severity == gomaconfig.SeverityWarning {
			r.Summary.WithWarnings++
			break
		}
	}
	*list = append(*list, entry)
}

// ValidateRouteRq checks a route without saving it. ID excludes the route
// itself from the path-conflict check when editing.
type ValidateRouteRq struct {
	Body struct {
		ID     uint                   `json:"id,omitempty" description:"ID of the route being edited, if any"`
		Name   string                 `json:"name" description:"Route name"`
		Config map[string]interface{} `json:"config" required:"true" description:"Route configuration"`
	} `json:"body"`
}

// ValidateMiddlewareRq checks a middleware without saving it.
type ValidateMiddlewareRq struct {
	Body struct {
		Name   string                 `json:"name" description:"Middleware name"`
		Type   string                 `json:"type" required:"true" description:"Middleware type"`
		Config map[string]interface{} `json:"config" required:"true" description:"Middleware configuration (paths, rule)"`
	} `json:"body"`
}

// ValidationResult lists what saving would reject (errors) and what the
// gateway would ignore (warnings). Saving fails on either.
type ValidationResult struct {
	Valid          bool               `json:"valid"`
	GatewayVersion string             `json:"gatewayVersion"`
	Issues         []gomaconfig.Issue `json:"issues"`
}
