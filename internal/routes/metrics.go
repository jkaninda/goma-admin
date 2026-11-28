package routes

import (
	"net/http"

	"github.com/jkaninda/goma-admin/internal/services"
	"github.com/jkaninda/okapi"
)

func (r *Router) metricsRoutes() []okapi.RouteDefinition {
	group := r.group.Group("/instances").WithTags([]string{"Metrics"})
	group.Use(r.auth.JWT.Middleware)

	return []okapi.RouteDefinition{
		{
			Path:    "/:id/metrics",
			Method:  http.MethodGet,
			Group:   group,
			Handler: metricsService.GetMetrics,
			Summary: "Get parsed metrics for an instance",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocPathParam("id", "integer", "Instance ID")},
		},
		{
			Path:    "/:id/metrics/history",
			Method:  http.MethodGet,
			Group:   group,
			Handler: metricsSampler.History,
			Summary: "Request rate, error rate and latency over time (?range=24h)",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocPathParam("id", "integer", "Instance ID"),
				okapi.DocQueryParam("range", "string", "Time range, e.g. 1h, 24h, 168h", false),
				okapi.DocResponse(200, services.MetricsHistory{})},
		},
		{
			Path:    "/:id/analytics",
			Method:  http.MethodGet,
			Group:   group,
			Handler: analyticsService.Get,
			Summary: "Request analytics from the gateway's Redis stream (?range=1h&route=)",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocPathParam("id", "integer", "Instance ID"),
				okapi.DocQueryParam("range", "string", "Time range, up to 24h (default 1h)", false),
				okapi.DocQueryParam("route", "string", "Only this route", false),
				okapi.DocResponse(200, services.AnalyticsReport{})},
		},
		{
			Path:    "/:id/metrics/raw",
			Method:  http.MethodGet,
			Group:   group,
			Handler: metricsService.GetRawMetrics,
			Summary: "Get raw Prometheus metrics for an instance",
			Options: []okapi.RouteOption{okapi.DocBearerAuth(), okapi.DocPathParam("id", "integer", "Instance ID")},
		},
	}
}
