package services

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

// MetricsService fetches and parses Prometheus metrics from gateway instances.
type MetricsService struct {
	instanceRepo *repository.InstanceRepository
	httpClient   *http.Client
}

// NewMetricsService creates a new MetricsService.
func NewMetricsService(db *gorm.DB) *MetricsService {
	return &MetricsService{
		instanceRepo: repository.NewInstanceRepository(db),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// resolveMetricsEndpoint returns the metrics endpoint for an instance.
// If the instance has an explicit MetricsEndpoint, it is used as-is.
// Otherwise, it falls back to Endpoint + "/metrics".
func resolveMetricsEndpoint(endpoint, metricsEndpoint string) string {
	if metricsEndpoint != "" {
		return metricsEndpoint
	}
	return strings.TrimRight(endpoint, "/") + "/metrics"
}

// GetMetrics fetches Prometheus metrics from a gateway instance and returns parsed results.
func (s *MetricsService) GetMetrics(c *okapi.Context) error {
	id, err := parseMetricsIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}

	instance, err := s.instanceRepo.GetByID(c.Request().Context(), id)
	if err != nil {
		return c.AbortNotFound("Instance not found")
	}

	if !instance.EnableMetrics {
		return c.AbortBadRequest("Metrics are not enabled for this instance", nil)
	}

	if instance.Endpoint == "" {
		return c.AbortBadRequest("Instance has no endpoint configured", nil)
	}

	metricsURL := resolveMetricsEndpoint(instance.Endpoint, instance.MetricsEndpoint)

	body, err := s.fetchMetrics(c.Request().Context(), metricsURL, instance.MetricsAuthType, instance.MetricsAuthValue)
	if err != nil {
		return c.AbortInternalServerError("Failed to fetch metrics from gateway", err)
	}

	metrics := parsePrometheusMetrics(body)
	return c.OK(metrics)
}

// GetRawMetrics proxies the raw Prometheus text from a gateway instance.
func (s *MetricsService) GetRawMetrics(c *okapi.Context) error {
	id, err := parseMetricsIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}

	instance, err := s.instanceRepo.GetByID(c.Request().Context(), id)
	if err != nil {
		return c.AbortNotFound("Instance not found")
	}

	if !instance.EnableMetrics {
		return c.AbortBadRequest("Metrics are not enabled for this instance", nil)
	}

	if instance.Endpoint == "" {
		return c.AbortBadRequest("Instance has no endpoint configured", nil)
	}

	metricsURL := resolveMetricsEndpoint(instance.Endpoint, instance.MetricsEndpoint)

	body, err := s.fetchMetrics(c.Request().Context(), metricsURL, instance.MetricsAuthType, instance.MetricsAuthValue)
	if err != nil {
		return c.AbortInternalServerError("Failed to fetch metrics from gateway", err)
	}

	c.ResponseWriter().Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, writeErr := c.ResponseWriter().Write([]byte(body))
	return writeErr
}

// maxMetricsBodySize is the maximum allowed response size from a metrics endpoint (5 MB).
const maxMetricsBodySize = 5 * 1024 * 1024

// fetchMetrics performs an HTTP GET to the given metrics endpoint with optional authentication.
func (s *MetricsService) fetchMetrics(ctx context.Context, endpoint, authType, authValue string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	// Apply authentication
	switch authType {
	case "basic":
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(authValue)))
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+authValue)
	case "header":
		req.Header.Set("Authorization", authValue)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to connect to metrics endpoint: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("metrics endpoint returned status %d", resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, maxMetricsBodySize+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("failed to read metrics response: %w", err)
	}
	if len(data) > maxMetricsBodySize {
		return "", fmt.Errorf("metrics response exceeds maximum size of %d bytes", maxMetricsBodySize)
	}
	return string(data), nil
}

func parseMetricsIDParam(c *okapi.Context) (uint, error) {
	idStr := c.Param("id")
	var id uint
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		return 0, err
	}
	return id, nil
}

// prometheusLine represents a single parsed Prometheus metric line.
type prometheusLine struct {
	name   string
	labels map[string]string
	value  float64
}

// parsePrometheusLines parses raw Prometheus text format into structured lines.
func parsePrometheusLines(raw string) []prometheusLine {
	var result []prometheusLine
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		pl, ok := parseSingleLine(line)
		if ok {
			result = append(result, pl)
		}
	}
	return result
}

// parseSingleLine parses a single Prometheus metric line.
// Format: metric_name{label1="val1",label2="val2"} value
// or:     metric_name value
func parseSingleLine(line string) (prometheusLine, bool) {
	var pl prometheusLine
	pl.labels = make(map[string]string)

	// Find the labels section
	braceStart := strings.IndexByte(line, '{')
	braceEnd := strings.IndexByte(line, '}')

	var nameAndValue string
	if braceStart >= 0 && braceEnd > braceStart {
		pl.name = strings.TrimSpace(line[:braceStart])
		labelsStr := line[braceStart+1 : braceEnd]
		parseLabels(labelsStr, pl.labels)
		nameAndValue = line[braceEnd+1:]
	} else {
		nameAndValue = line
	}

	// Split remaining into name (if not set) and value
	parts := strings.Fields(nameAndValue)
	if pl.name == "" {
		if len(parts) < 2 {
			return pl, false
		}
		pl.name = parts[0]
		parts = parts[1:]
	}

	if len(parts) == 0 {
		return pl, false
	}

	val, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return pl, false
	}
	pl.value = val
	return pl, true
}

// parseLabels parses the comma-separated key="value" pairs inside braces.
func parseLabels(s string, out map[string]string) {
	for s != "" {
		s = strings.TrimSpace(s)
		if s == "" {
			break
		}

		eqIdx := strings.IndexByte(s, '=')
		if eqIdx < 0 {
			break
		}
		key := strings.TrimSpace(s[:eqIdx])
		s = s[eqIdx+1:]

		if len(s) == 0 {
			break
		}
		if s[0] == '"' {
			s = s[1:]
			endQuote := strings.IndexByte(s, '"')
			if endQuote < 0 {
				break
			}
			out[key] = s[:endQuote]
			s = s[endQuote+1:]
			if len(s) > 0 && s[0] == ',' {
				s = s[1:]
			}
		} else {
			commaIdx := strings.IndexByte(s, ',')
			if commaIdx < 0 {
				out[key] = strings.TrimSpace(s)
				break
			}
			out[key] = strings.TrimSpace(s[:commaIdx])
			s = s[commaIdx+1:]
		}
	}
}

// isErrorStatus returns true if the HTTP status code string represents an error (4xx/5xx).
func roundTo(val float64) float64 {
	return math.Round(val*100) / 100
}
