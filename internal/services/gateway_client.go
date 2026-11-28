package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jkaninda/goma-admin/internal/models"
)

// The gateway endpoints Admin calls. All of them are opt-in on the gateway:
//
//	POST <gateway.reload.path>   (default /gateway/reload)  gateway.reload.enabled + token
//	GET  /healthz/routes                                    monitoring.enableRouteHealthCheck
//	GET  <monitoring.metricsPath> (default /metrics)        monitoring.enableMetrics
//
// /metrics and /healthz/routes are protected by the middlewares listed in
// monitoring.middleware.*, so they share the instance's metrics credentials.

const (
	defaultReloadPath      = "/gateway/reload"
	defaultRouteHealthPath = "/healthz/routes"
	maxGatewayResponse     = 1 << 20
)

func joinEndpoint(endpoint, path string) string {
	return strings.TrimRight(endpoint, "/") + path
}

// reloadURL returns the instance's reload endpoint.
func reloadURL(inst *models.Instance) (string, error) {
	raw := inst.ReloadURL
	if raw == "" {
		if inst.Endpoint == "" {
			return "", fmt.Errorf("reload needs reloadUrl or an instance endpoint")
		}
		raw = joinEndpoint(inst.Endpoint, defaultReloadPath)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("reloadUrl %q must be an absolute URL", raw)
	}
	return raw, nil
}

func routeHealthURL(inst *models.Instance) string {
	if inst.RouteHealthEndpoint != "" {
		return inst.RouteHealthEndpoint
	}
	return joinEndpoint(inst.Endpoint, defaultRouteHealthPath)
}

// applyMonitoringAuth adds the instance's metrics credentials to a request for
// a monitoring endpoint.
func applyMonitoringAuth(req *http.Request, authType, authValue string) {
	switch authType {
	case "basic":
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(authValue)))
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+authValue)
	case "header":
		req.Header.Set("Authorization", authValue)
	}
}

// GatewayClient calls a gateway's management and monitoring endpoints.
type GatewayClient struct {
	http *http.Client
}

func NewGatewayClient(timeout time.Duration) *GatewayClient {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &GatewayClient{http: &http.Client{Timeout: timeout}}
}

// ReloadResult is the gateway's answer to a reload request.
type ReloadResult struct {
	Status     string `json:"status"`
	Routes     int    `json:"routes"`
	DurationMs int64  `json:"durationMs"`
	Error      string `json:"error,omitempty"`
}

// Reload asks the gateway to re-read its providers and extra config. The
// gateway compiles the new routing table off to the side and keeps the old one
// if the build fails, so an error here means the change did not apply.
// Gateway-level keys (`gateway.*`) are not reloaded; they need a restart.
func (g *GatewayClient) Reload(ctx context.Context, inst *models.Instance) (*ReloadResult, error) {
	endpoint, err := reloadURL(inst)
	if err != nil {
		return nil, err
	}
	if inst.ReloadToken == "" {
		return nil, fmt.Errorf("no reload token configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+inst.ReloadToken)
	req.Header.Set("Accept", "application/json")

	resp, err := g.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reload request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxGatewayResponse))

	var result ReloadResult
	_ = json.Unmarshal(body, &result)
	switch {
	case resp.StatusCode == http.StatusOK:
		return &result, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return &result, fmt.Errorf("the gateway rejected the reload token (401)")
	case resp.StatusCode == http.StatusNotFound:
		return &result, fmt.Errorf("no reload endpoint at %s (404); enable gateway.reload and set its token", endpoint)
	case result.Error != "":
		return &result, fmt.Errorf("the gateway refused the new config (%d): %s", resp.StatusCode, result.Error)
	default:
		return &result, fmt.Errorf("reload returned status %d", resp.StatusCode)
	}
}

// RouteHealth is the gateway's /healthz/routes answer. Status is derived from
// the routes: healthy, degraded (some unhealthy) or unhealthy (all). The
// gateway's own top-level status (GatewayStatus) reads "healthy" even when
// routes are not (v1.2.2), so it is kept only for reference.
type RouteHealth struct {
	Status        string             `json:"status"`
	GatewayStatus string             `json:"gatewayStatus,omitempty"`
	Healthy       int                `json:"healthy"`
	Unhealthy     int                `json:"unhealthy"`
	Routes        []RouteHealthEntry `json:"routes"`
	CheckedAt     time.Time          `json:"checkedAt"`
}

type RouteHealthEntry struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// RouteHealth fetches live per-route health. The gateway runs the route health
// checks during the request, so this can take up to the slowest check.
func (g *GatewayClient) RouteHealth(ctx context.Context, inst *models.Instance) (*RouteHealth, error) {
	endpoint := routeHealthURL(inst)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	applyMonitoringAuth(req, inst.MetricsAuthType, inst.MetricsAuthValue)
	req.Header.Set("Accept", "application/json")

	resp, err := g.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("route health request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxGatewayResponse))

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("no route health endpoint at %s (404); set monitoring.enableRouteHealthCheck on the gateway", endpoint)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("route health endpoint refused the metrics credentials (%d)", resp.StatusCode)
	}
	var health RouteHealth
	if err := json.Unmarshal(body, &health); err != nil {
		return nil, fmt.Errorf("route health returned status %d and no JSON body", resp.StatusCode)
	}
	health.GatewayStatus = health.Status
	health.CheckedAt = time.Now()
	if health.Routes == nil {
		health.Routes = []RouteHealthEntry{}
	}
	for _, r := range health.Routes {
		if r.Status == "healthy" {
			health.Healthy++
		} else {
			health.Unhealthy++
		}
	}
	switch {
	case health.Unhealthy == 0:
		health.Status = "healthy"
	case health.Healthy == 0:
		health.Status = "unhealthy"
	default:
		health.Status = "degraded"
	}
	return &health, nil
}
