package services

import (
	"math"
	"sort"
	"strconv"
)

// Metric names exported by Goma Gateway 1.x (internal/metrics/prometheus.go).
// The route label is `name`. The 0.x http_* series were removed in v1.0.
const (
	mRequests            = "gateway_requests_total"
	mResponseStatus      = "gateway_response_status_total"
	mDuration            = "gateway_request_duration_seconds"
	mUpstreamDuration    = "gateway_upstream_duration_seconds"
	mRequestBytes        = "gateway_request_bytes_total"
	mResponseBytes       = "gateway_response_bytes_total"
	mByCountry           = "gateway_requests_by_country_total"
	mGeoBlockDenied      = "gateway_geoblock_denied_total"
	mErrorsIntercepted   = "gateway_total_errors_intercepted"
	mBackendEjections    = "gateway_backend_ejections_total"
	mCompressionIn       = "gateway_compression_bytes_in_total"
	mCompressionOut      = "gateway_compression_bytes_out_total"
	mCompressionSkipped  = "gateway_compression_skipped_total"
	mRealtimeVisitors    = "gateway_realtime_visitors_count"
	mRoutesCount         = "gateway_routes_count"
	mMiddlewaresCount    = "gateway_middlewares_count"
	mUptimeSeconds       = "gateway_uptime_seconds"
	histogramBucketLabel = "le"
)

// RouteMetric holds parsed per-route metrics from a gateway instance.
type RouteMetric struct {
	RouteName          string  `json:"routeName"`
	TotalRequests      float64 `json:"totalRequests"`
	ErrorCount         float64 `json:"errorCount"`
	ErrorRate          float64 `json:"errorRate"`
	AvgLatencyMs       float64 `json:"avgLatencyMs"`
	P95LatencyMs       float64 `json:"p95LatencyMs"`
	AvgUpstreamMs      float64 `json:"avgUpstreamMs"`
	RequestBytes       float64 `json:"requestBytes"`
	ResponseBytes      float64 `json:"responseBytes"`
	ErrorsIntercepted  float64 `json:"errorsIntercepted"`
	CompressionSavedPc float64 `json:"compressionSavedPct"`
}

// CountMetric is a labelled counter value, e.g. requests per country.
type CountMetric struct {
	Key   string  `json:"key"`
	Value float64 `json:"value"`
}

// CompressionMetrics summarises the compress middleware (Goma 1.2+).
type CompressionMetrics struct {
	BytesIn         float64       `json:"bytesIn"`
	BytesOut        float64       `json:"bytesOut"`
	SavedPct        float64       `json:"savedPct"`
	ByEncoding      []CountMetric `json:"byEncoding"`
	SkippedByReason []CountMetric `json:"skippedByReason"`
}

// InstanceMetrics holds aggregated metrics fetched from a gateway instance.
// Counters are totals since the gateway started.
type InstanceMetrics struct {
	TotalRequests    float64            `json:"totalRequests"`
	TotalErrors      float64            `json:"totalErrors"`
	ErrorRate        float64            `json:"errorRate"`
	AvgLatencyMs     float64            `json:"avgLatencyMs"`
	P95LatencyMs     float64            `json:"p95LatencyMs"`
	AvgUpstreamMs    float64            `json:"avgUpstreamMs"`
	RequestBytes     float64            `json:"requestBytes"`
	ResponseBytes    float64            `json:"responseBytes"`
	RealtimeVisitors float64            `json:"realtimeVisitors"`
	RoutesCount      float64            `json:"routesCount"`
	MiddlewaresCount float64            `json:"middlewaresCount"`
	UptimeSeconds    float64            `json:"uptimeSeconds"`
	StatusClasses    map[string]float64 `json:"statusClasses"`
	Countries        []CountMetric      `json:"countries"`
	GeoBlockDenied   []CountMetric      `json:"geoBlockDenied"`
	// BackendEjections counts passive health check ejections per backend (Goma 1.1+).
	BackendEjections []CountMetric      `json:"backendEjections"`
	Compression      CompressionMetrics `json:"compression"`
	RouteMetrics     []RouteMetric      `json:"routeMetrics"`

	// Raw histogram totals, kept for the history sampler.
	latencySum, latencyCount float64
}

type histogram struct {
	sum, count float64
	buckets    map[float64]float64 // upper bound -> cumulative count
}

func (h *histogram) add(line prometheusLine, suffix string) {
	switch suffix {
	case "_sum":
		h.sum += line.value
	case "_count":
		h.count += line.value
	case "_bucket":
		le, err := strconv.ParseFloat(line.labels[histogramBucketLabel], 64)
		if line.labels[histogramBucketLabel] == "+Inf" {
			le, err = math.Inf(1), nil
		}
		if err != nil {
			return
		}
		if h.buckets == nil {
			h.buckets = make(map[float64]float64)
		}
		h.buckets[le] += line.value
	}
}

func (h *histogram) merge(o *histogram) {
	h.sum += o.sum
	h.count += o.count
	for le, v := range o.buckets {
		if h.buckets == nil {
			h.buckets = make(map[float64]float64)
		}
		h.buckets[le] += v
	}
}

func (h *histogram) avgMs() float64 {
	if h.count == 0 {
		return 0
	}
	return roundTo(h.sum / h.count * 1000)
}

// quantileMs estimates a quantile by linear interpolation within the bucket
// it falls in, as Prometheus' histogram_quantile does.
func (h *histogram) quantileMs(q float64) float64 {
	if len(h.buckets) == 0 {
		return 0
	}
	bounds := make([]float64, 0, len(h.buckets))
	for le := range h.buckets {
		bounds = append(bounds, le)
	}
	sort.Float64s(bounds)
	total := h.buckets[bounds[len(bounds)-1]]
	if total == 0 {
		return 0
	}
	rank := q * total
	prevBound, prevCount := 0.0, 0.0
	for _, le := range bounds {
		count := h.buckets[le]
		if count >= rank {
			if math.IsInf(le, 1) {
				// Above the largest finite bucket: report that bucket's bound.
				return roundTo(prevBound * 1000)
			}
			if count == prevCount {
				return roundTo(le * 1000)
			}
			return roundTo((prevBound + (le-prevBound)*(rank-prevCount)/(count-prevCount)) * 1000)
		}
		prevBound, prevCount = le, count
	}
	return roundTo(prevBound * 1000)
}

type routeAccumulator struct {
	requests, errors, reqBytes, respBytes, intercepted float64
	compressIn, compressOut                            float64
	duration, upstream                                 histogram
}

func getOrCreateRoute(m map[string]*routeAccumulator, name string) *routeAccumulator {
	if acc, ok := m[name]; ok {
		return acc
	}
	acc := &routeAccumulator{}
	m[name] = acc
	return acc
}

func savedPct(in, out float64) float64 {
	if in <= 0 {
		return 0
	}
	return roundTo((1 - out/in) * 100)
}

// histogramSeries splits "metric_bucket" into ("metric", "_bucket").
func histogramSeries(name string) (string, string) {
	for _, suffix := range []string{"_bucket", "_sum", "_count"} {
		if len(name) > len(suffix) && name[len(name)-len(suffix):] == suffix {
			return name[:len(name)-len(suffix)], suffix
		}
	}
	return name, ""
}

func addCount(m map[string]float64, key string, v float64) {
	if key == "" {
		key = "unknown"
	}
	m[key] += v
}

func sortedCounts(m map[string]float64, limit int) []CountMetric {
	out := make([]CountMetric, 0, len(m))
	for k, v := range m {
		out = append(out, CountMetric{Key: k, Value: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Value != out[j].Value {
			return out[i].Value > out[j].Value
		}
		return out[i].Key < out[j].Key
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// parsePrometheusMetrics parses Prometheus text format into InstanceMetrics.
func parsePrometheusMetrics(raw string) *InstanceMetrics {
	routes := make(map[string]*routeAccumulator)
	m := &InstanceMetrics{StatusClasses: map[string]float64{}}
	countries := map[string]float64{}
	geoDenied := map[string]float64{}
	ejections := map[string]float64{}
	encIn, encOut := map[string]float64{}, map[string]float64{}
	skipped := map[string]float64{}

	for _, line := range parsePrometheusLines(raw) {
		route := line.labels["name"]
		base, suffix := histogramSeries(line.name)

		switch {
		case line.name == mRequests && route != "":
			getOrCreateRoute(routes, route).requests += line.value
		case line.name == mResponseStatus:
			status := line.labels["status"]
			if len(status) > 0 {
				m.StatusClasses[status[:1]+"xx"] += line.value
			}
			if route != "" && isErrorStatus(status) {
				getOrCreateRoute(routes, route).errors += line.value
			}
		case base == mDuration && suffix != "" && route != "":
			getOrCreateRoute(routes, route).duration.add(line, suffix)
		case base == mUpstreamDuration && suffix != "" && route != "":
			getOrCreateRoute(routes, route).upstream.add(line, suffix)
		case line.name == mRequestBytes && route != "":
			getOrCreateRoute(routes, route).reqBytes += line.value
		case line.name == mResponseBytes && route != "":
			getOrCreateRoute(routes, route).respBytes += line.value
		case line.name == mErrorsIntercepted && route != "":
			getOrCreateRoute(routes, route).intercepted += line.value
		case line.name == mByCountry:
			addCount(countries, line.labels["country"], line.value)
		case line.name == mGeoBlockDenied:
			addCount(geoDenied, line.labels["country"], line.value)
		case line.name == mBackendEjections:
			addCount(ejections, line.labels["backend"], line.value)
		case line.name == mCompressionIn:
			addCount(encIn, line.labels["encoding"], line.value)
			if route != "" {
				getOrCreateRoute(routes, route).compressIn += line.value
			}
		case line.name == mCompressionOut:
			addCount(encOut, line.labels["encoding"], line.value)
			if route != "" {
				getOrCreateRoute(routes, route).compressOut += line.value
			}
		case line.name == mCompressionSkipped:
			addCount(skipped, line.labels["reason"], line.value)
		case line.name == mRealtimeVisitors:
			m.RealtimeVisitors += line.value
		case line.name == mRoutesCount:
			m.RoutesCount = line.value
		case line.name == mMiddlewaresCount:
			m.MiddlewaresCount = line.value
		case line.name == mUptimeSeconds:
			m.UptimeSeconds = line.value
		}
	}

	var duration, upstream histogram
	m.RouteMetrics = make([]RouteMetric, 0, len(routes))
	for name, acc := range routes {
		var errorRate float64
		if acc.requests > 0 {
			errorRate = roundTo(acc.errors / acc.requests * 100)
		}
		m.RouteMetrics = append(m.RouteMetrics, RouteMetric{
			RouteName:          name,
			TotalRequests:      acc.requests,
			ErrorCount:         acc.errors,
			ErrorRate:          errorRate,
			AvgLatencyMs:       acc.duration.avgMs(),
			P95LatencyMs:       acc.duration.quantileMs(0.95),
			AvgUpstreamMs:      acc.upstream.avgMs(),
			RequestBytes:       acc.reqBytes,
			ResponseBytes:      acc.respBytes,
			ErrorsIntercepted:  acc.intercepted,
			CompressionSavedPc: savedPct(acc.compressIn, acc.compressOut),
		})
		m.TotalRequests += acc.requests
		m.TotalErrors += acc.errors
		m.RequestBytes += acc.reqBytes
		m.ResponseBytes += acc.respBytes
		duration.merge(&acc.duration)
		upstream.merge(&acc.upstream)
	}
	sort.Slice(m.RouteMetrics, func(i, j int) bool {
		if m.RouteMetrics[i].TotalRequests != m.RouteMetrics[j].TotalRequests {
			return m.RouteMetrics[i].TotalRequests > m.RouteMetrics[j].TotalRequests
		}
		return m.RouteMetrics[i].RouteName < m.RouteMetrics[j].RouteName
	})

	if m.TotalRequests > 0 {
		m.ErrorRate = roundTo(m.TotalErrors / m.TotalRequests * 100)
	}
	m.latencySum, m.latencyCount = duration.sum, duration.count
	m.AvgLatencyMs = duration.avgMs()
	m.P95LatencyMs = duration.quantileMs(0.95)
	m.AvgUpstreamMs = upstream.avgMs()
	m.Countries = sortedCounts(countries, 20)
	m.GeoBlockDenied = sortedCounts(geoDenied, 20)
	m.BackendEjections = sortedCounts(ejections, 0)

	for _, v := range encIn {
		m.Compression.BytesIn += v
	}
	for _, v := range encOut {
		m.Compression.BytesOut += v
	}
	m.Compression.SavedPct = savedPct(m.Compression.BytesIn, m.Compression.BytesOut)
	m.Compression.ByEncoding = sortedCounts(encOut, 0)
	m.Compression.SkippedByReason = sortedCounts(skipped, 0)
	return m
}

func isErrorStatus(status string) bool {
	return len(status) > 0 && (status[0] == '4' || status[0] == '5')
}

func posInf() float64 { return math.Inf(1) }
