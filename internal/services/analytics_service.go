package services

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

// Goma Gateway (gateway.analytics) XADDs one event per request to a Redis
// stream, as JSON in field "e" (internal/analytics.go). Admin reads the stream
// directly, so request analytics work without Prometheus.

const (
	defaultAnalyticsStream = "goma:analytics"
	analyticsPage          = 5000
	analyticsMaxEvents     = 200_000
	analyticsMaxWindow     = 24 * time.Hour
	analyticsBuckets       = 60
	analyticsTop           = 10
)

type analyticsEvent struct {
	Ts           int64  `json:"ts"`
	Gateway      string `json:"gw"`
	Route        string `json:"name"`
	Host         string `json:"host"`
	Method       string `json:"method"`
	Status       int    `json:"status"`
	Path         string `json:"path"`
	PathTemplate string `json:"path_template"`
	ReqBytes     int64  `json:"req_bytes"`
	RespBytes    int64  `json:"resp_bytes"`
	DurationMs   int64  `json:"duration_ms"`
	UpstreamMs   int64  `json:"upstream_ms"`
	VID          string `json:"vid"`
	Country      string `json:"country"`
	RefererHost  string `json:"referer_host"`
	Backend      string `json:"backend"`
}

// AnalyticsBucket is one slice of the timeline.
type AnalyticsBucket struct {
	At       time.Time `json:"at"`
	Requests int       `json:"requests"`
	Errors   int       `json:"errors"`
	Visitors int       `json:"visitors"`
}

// AnalyticsBackend compares the backends of multi-backend routes, e.g. a
// canary against the stable release (Goma 1.2.2+ records the backend).
type AnalyticsBackend struct {
	Route        string  `json:"route"`
	Backend      string  `json:"backend"`
	Requests     int     `json:"requests"`
	Share        float64 `json:"share"`
	ErrorRate    float64 `json:"errorRate"`
	AvgLatencyMs float64 `json:"avgLatencyMs"`
}

// AnalyticsReport is GET /instances/:id/analytics.
type AnalyticsReport struct {
	InstanceID uint      `json:"instanceId"`
	Stream     string    `json:"stream"`
	From       time.Time `json:"from"`
	To         time.Time `json:"to"`
	Route      string    `json:"route,omitempty"`
	// Events is the number of events read. The gateway may sample
	// (analytics.sample), in which case counts are a sample of the traffic.
	Events int `json:"events"`
	// Truncated is true when the window held more events than Admin reads;
	// the report then covers only the newest ones, from Oldest on.
	Truncated bool       `json:"truncated"`
	Oldest    *time.Time `json:"oldest,omitempty"`

	Requests      int                `json:"requests"`
	Errors4xx     int                `json:"errors4xx"`
	Errors5xx     int                `json:"errors5xx"`
	ErrorRate     float64            `json:"errorRate"`
	Visitors      int                `json:"visitors"`
	AvgLatencyMs  float64            `json:"avgLatencyMs"`
	P50LatencyMs  float64            `json:"p50LatencyMs"`
	P95LatencyMs  float64            `json:"p95LatencyMs"`
	P99LatencyMs  float64            `json:"p99LatencyMs"`
	AvgUpstreamMs float64            `json:"avgUpstreamMs"`
	RequestBytes  int64              `json:"requestBytes"`
	ResponseBytes int64              `json:"responseBytes"`
	StatusCodes   []CountMetric      `json:"statusCodes"`
	Methods       []CountMetric      `json:"methods"`
	TopRoutes     []CountMetric      `json:"topRoutes"`
	TopPaths      []CountMetric      `json:"topPaths"`
	TopCountries  []CountMetric      `json:"topCountries"`
	TopHosts      []CountMetric      `json:"topHosts"`
	TopReferrers  []CountMetric      `json:"topReferrers"`
	TopErrorPaths []CountMetric      `json:"topErrorPaths"`
	Backends      []AnalyticsBackend `json:"backends"`
	Timeline      []AnalyticsBucket  `json:"timeline"`
}

type AnalyticsService struct {
	instanceRepo *repository.InstanceRepository
}

func NewAnalyticsService(db *gorm.DB) *AnalyticsService {
	return &AnalyticsService{instanceRepo: repository.NewInstanceRepository(db)}
}

// Get serves GET /instances/:id/analytics?range=1h&route=<name>.
func (s *AnalyticsService) Get(c *okapi.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}
	inst, err := s.instanceRepo.GetByID(c.Request().Context(), id)
	if err != nil {
		return c.AbortNotFound("Instance not found", err)
	}
	if !inst.AnalyticsEnabled || inst.AnalyticsRedisURL == "" {
		return c.AbortBadRequest("Analytics is not enabled for this instance")
	}
	window := time.Hour
	if raw := c.Query("range"); raw != "" {
		if window, err = time.ParseDuration(raw); err != nil || window <= 0 {
			return c.AbortBadRequest(fmt.Sprintf("invalid range %q (e.g. 15m, 1h, 24h)", raw))
		}
	}
	if window > analyticsMaxWindow {
		window = analyticsMaxWindow
	}
	stream := inst.AnalyticsStream
	if stream == "" {
		stream = defaultAnalyticsStream
	}

	ctx, cancel := context.WithTimeout(c.Request().Context(), 30*time.Second)
	defer cancel()
	to := time.Now()
	events, truncated, err := readAnalytics(ctx, inst.AnalyticsRedisURL, stream, to.Add(-window), inst.AnalyticsGatewayID, c.Query("route"))
	if err != nil {
		return c.AbortBadGateway(err.Error(), err)
	}
	report := aggregateAnalytics(events, to.Add(-window), to)
	report.InstanceID, report.Stream, report.Route, report.Truncated = id, stream, c.Query("route"), truncated
	return c.OK(report)
}

// readAnalytics pages through the stream from the newest entry back to from.
func readAnalytics(ctx context.Context, redisURL, stream string, from time.Time, gatewayID, route string) ([]analyticsEvent, bool, error) {
	conn, err := dialRedis(ctx, redisURL)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = conn.Close() }()

	fromMs := from.UnixMilli()
	var events []analyticsEvent
	end, read := "+", 0
	for read < analyticsMaxEvents {
		entries, err := conn.xrevrange(stream, end, analyticsPage)
		if err != nil {
			return nil, false, fmt.Errorf("reading stream %q: %w", stream, err)
		}
		if len(entries) == 0 {
			return events, false, nil
		}
		for _, e := range entries {
			read++
			// Stream IDs start with the insertion time in milliseconds.
			if ms, _, ok := strings.Cut(e.ID, "-"); ok {
				if v, err := strconv.ParseInt(ms, 10, 64); err == nil && v < fromMs {
					return events, false, nil
				}
			}
			var ev analyticsEvent
			if json.Unmarshal([]byte(e.Fields["e"]), &ev) != nil {
				continue
			}
			if ev.Ts < fromMs {
				continue
			}
			if (gatewayID != "" && ev.Gateway != gatewayID) || (route != "" && ev.Route != route) {
				continue
			}
			events = append(events, ev)
		}
		end = prevStreamID(entries[len(entries)-1].ID)
	}
	return events, true, nil
}

func percentile(sorted []int64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	i := int(q*float64(len(sorted)-1) + 0.5)
	return float64(sorted[i])
}

func aggregateAnalytics(events []analyticsEvent, from, to time.Time) AnalyticsReport {
	r := AnalyticsReport{From: from, To: to, Events: len(events)}
	status, methods, routes, paths, countries, hosts, refs, errPaths :=
		map[string]float64{}, map[string]float64{}, map[string]float64{}, map[string]float64{},
		map[string]float64{}, map[string]float64{}, map[string]float64{}, map[string]float64{}
	visitors := map[string]struct{}{}
	type backendAcc struct{ requests, errors, latency int64 }
	backends := map[[2]string]*backendAcc{}
	routeTotals := map[string]int64{}

	step := to.Sub(from) / analyticsBuckets
	timeline := make([]AnalyticsBucket, analyticsBuckets)
	bucketVisitors := make([]map[string]struct{}, analyticsBuckets)
	for i := range timeline {
		timeline[i].At = from.Add(time.Duration(i) * step)
		bucketVisitors[i] = map[string]struct{}{}
	}

	durations := make([]int64, 0, len(events))
	var durSum, upSum int64
	var oldest int64
	for _, ev := range events {
		if oldest == 0 || ev.Ts < oldest {
			oldest = ev.Ts
		}
		r.Requests++
		isErr := ev.Status >= 400
		switch {
		case ev.Status >= 500:
			r.Errors5xx++
		case ev.Status >= 400:
			r.Errors4xx++
		}
		path := ev.PathTemplate
		if path == "" {
			path = ev.Path
		}
		status[strconv.Itoa(ev.Status)]++
		methods[ev.Method]++
		routes[ev.Route]++
		paths[path]++
		if ev.Country != "" {
			countries[ev.Country]++
		}
		hosts[ev.Host]++
		if ev.RefererHost != "" {
			refs[ev.RefererHost]++
		}
		if isErr {
			errPaths[path]++
		}
		if ev.VID != "" {
			visitors[ev.VID] = struct{}{}
		}
		durations = append(durations, ev.DurationMs)
		durSum += ev.DurationMs
		upSum += ev.UpstreamMs
		r.RequestBytes += ev.ReqBytes
		r.ResponseBytes += ev.RespBytes
		routeTotals[ev.Route]++
		if ev.Backend != "" {
			key := [2]string{ev.Route, ev.Backend}
			b := backends[key]
			if b == nil {
				b = &backendAcc{}
				backends[key] = b
			}
			b.requests++
			b.latency += ev.DurationMs
			if isErr {
				b.errors++
			}
		}
		if step > 0 {
			i := int(time.UnixMilli(ev.Ts).Sub(from) / step)
			if i >= 0 && i < analyticsBuckets {
				timeline[i].Requests++
				if isErr {
					timeline[i].Errors++
				}
				if ev.VID != "" {
					bucketVisitors[i][ev.VID] = struct{}{}
				}
			}
		}
	}
	for i := range timeline {
		timeline[i].Visitors = len(bucketVisitors[i])
	}

	r.Visitors = len(visitors)
	if r.Requests > 0 {
		r.ErrorRate = roundTo(float64(r.Errors4xx+r.Errors5xx) / float64(r.Requests) * 100)
		r.AvgLatencyMs = roundTo(float64(durSum) / float64(r.Requests))
		r.AvgUpstreamMs = roundTo(float64(upSum) / float64(r.Requests))
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	r.P50LatencyMs = percentile(durations, 0.50)
	r.P95LatencyMs = percentile(durations, 0.95)
	r.P99LatencyMs = percentile(durations, 0.99)
	if oldest > 0 {
		t := time.UnixMilli(oldest)
		r.Oldest = &t
	}

	r.StatusCodes = sortedCounts(status, 0)
	r.Methods = sortedCounts(methods, 0)
	r.TopRoutes = sortedCounts(routes, analyticsTop)
	r.TopPaths = sortedCounts(paths, analyticsTop)
	r.TopCountries = sortedCounts(countries, analyticsTop)
	r.TopHosts = sortedCounts(hosts, analyticsTop)
	r.TopReferrers = sortedCounts(refs, analyticsTop)
	r.TopErrorPaths = sortedCounts(errPaths, analyticsTop)

	r.Backends = make([]AnalyticsBackend, 0, len(backends))
	for key, b := range backends {
		entry := AnalyticsBackend{Route: key[0], Backend: key[1], Requests: int(b.requests)}
		if t := routeTotals[key[0]]; t > 0 {
			entry.Share = roundTo(float64(b.requests) / float64(t) * 100)
		}
		if b.requests > 0 {
			entry.ErrorRate = roundTo(float64(b.errors) / float64(b.requests) * 100)
			entry.AvgLatencyMs = roundTo(float64(b.latency) / float64(b.requests))
		}
		r.Backends = append(r.Backends, entry)
	}
	sort.Slice(r.Backends, func(i, j int) bool {
		if r.Backends[i].Route != r.Backends[j].Route {
			return r.Backends[i].Route < r.Backends[j].Route
		}
		return r.Backends[i].Requests > r.Backends[j].Requests
	})
	r.Timeline = timeline
	return r
}
