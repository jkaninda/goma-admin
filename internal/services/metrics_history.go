package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jkaninda/goma-admin/internal/models"
	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/logger"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

// MetricsSampler scrapes every metrics-enabled instance on an interval and
// stores its cumulative counters, so the dashboard can chart rates over time
// without a Prometheus server.
type MetricsSampler struct {
	db           *gorm.DB
	instanceRepo *repository.InstanceRepository
	metrics      *MetricsService
	interval     time.Duration
	retention    time.Duration
}

func NewMetricsSampler(db *gorm.DB, metrics *MetricsService, interval, retention time.Duration) *MetricsSampler {
	return &MetricsSampler{
		db: db, instanceRepo: repository.NewInstanceRepository(db), metrics: metrics,
		interval: interval, retention: retention,
	}
}

func (s *MetricsSampler) Start(ctx context.Context) error {
	logger.Info("Metrics sampler started", "interval", s.interval, "retention", s.retention)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	s.sampleAll(ctx)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			s.sampleAll(ctx)
		}
	}
}

func (s *MetricsSampler) sampleAll(ctx context.Context) {
	instances, err := s.instanceRepo.List(ctx)
	if err != nil {
		logger.Error("Metrics sampler: failed to list instances", "error", err)
		return
	}
	var wg sync.WaitGroup
	now := time.Now()
	for i := range instances {
		inst := &instances[i]
		if !inst.EnableMetrics || !inst.Enabled || inst.Endpoint == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			body, err := s.metrics.fetchMetrics(ctx, resolveMetricsEndpoint(inst.Endpoint, inst.MetricsEndpoint), inst.MetricsAuthType, inst.MetricsAuthValue)
			if err != nil {
				logger.Debug("Metrics sampler: scrape failed", "instance", inst.Name, "error", err)
				return
			}
			m := parsePrometheusMetrics(body)
			sample := &models.MetricsSample{
				InstanceID: inst.ID, At: now,
				Requests: m.TotalRequests, Errors: m.TotalErrors,
				LatencySum: m.latencySum, LatencyCount: m.latencyCount,
				RequestBytes: m.RequestBytes, ResponseBytes: m.ResponseBytes,
				RealtimeVisitors: m.RealtimeVisitors, UptimeSeconds: m.UptimeSeconds,
			}
			if err := s.db.WithContext(ctx).Create(sample).Error; err != nil {
				logger.Error("Metrics sampler: failed to store sample", "instance", inst.Name, "error", err)
			}
		}()
	}
	wg.Wait()
	if err := s.db.WithContext(ctx).Where("at < ?", now.Add(-s.retention)).Delete(&models.MetricsSample{}).Error; err != nil {
		logger.Error("Metrics sampler: failed to prune samples", "error", err)
	}
}

// HistoryPoint is one interval of the history chart.
type HistoryPoint struct {
	At               time.Time `json:"at"`
	Requests         float64   `json:"requests"`
	Errors           float64   `json:"errors"`
	RequestsPerSec   float64   `json:"requestsPerSec"`
	ErrorRate        float64   `json:"errorRate"`
	AvgLatencyMs     float64   `json:"avgLatencyMs"`
	ResponseBytes    float64   `json:"responseBytes"`
	RealtimeVisitors float64   `json:"realtimeVisitors"`
	// Restart is true when the gateway restarted during the interval; its
	// counters reset, so the interval counts only what came after.
	Restart bool `json:"restart,omitempty"`
}

// MetricsHistory is GET /instances/:id/metrics/history.
type MetricsHistory struct {
	InstanceID uint           `json:"instanceId"`
	Range      string         `json:"range"`
	Step       string         `json:"step"`
	Points     []HistoryPoint `json:"points"`
}

const maxHistoryPoints = 240

// counterDelta is the increase of a cumulative counter, treating a decrease as
// a reset to zero.
func counterDelta(prev, cur float64) (float64, bool) {
	if cur < prev {
		return cur, true
	}
	return cur - prev, false
}

// buildHistory turns consecutive samples into intervals, merged into at most
// maxHistoryPoints buckets of equal width.
func buildHistory(samples []models.MetricsSample, from, to time.Time) ([]HistoryPoint, time.Duration) {
	step := to.Sub(from) / maxHistoryPoints
	if step < time.Minute {
		step = time.Minute
	}
	type bucket struct {
		HistoryPoint
		latencySum, latencyCount, seconds float64
		visitorsMax                       float64
		n                                 int
	}
	buckets := map[int64]*bucket{}
	var order []int64
	for i := 1; i < len(samples); i++ {
		prev, cur := samples[i-1], samples[i]
		req, reset := counterDelta(prev.Requests, cur.Requests)
		errs, _ := counterDelta(prev.Errors, cur.Errors)
		lsum, _ := counterDelta(prev.LatencySum, cur.LatencySum)
		lcount, _ := counterDelta(prev.LatencyCount, cur.LatencyCount)
		rbytes, _ := counterDelta(prev.ResponseBytes, cur.ResponseBytes)
		if reset {
			errs, lsum, lcount, rbytes = cur.Errors, cur.LatencySum, cur.LatencyCount, cur.ResponseBytes
		}
		key := cur.At.Sub(from).Nanoseconds() / step.Nanoseconds()
		b, ok := buckets[key]
		if !ok {
			b = &bucket{}
			b.At = from.Add(time.Duration(key) * step)
			buckets[key] = b
			order = append(order, key)
		}
		b.Requests += req
		b.Errors += errs
		b.ResponseBytes += rbytes
		b.latencySum += lsum
		b.latencyCount += lcount
		b.seconds += cur.At.Sub(prev.At).Seconds()
		if cur.RealtimeVisitors > b.visitorsMax {
			b.visitorsMax = cur.RealtimeVisitors
		}
		b.Restart = b.Restart || reset
		b.n++
	}
	points := make([]HistoryPoint, 0, len(order))
	for _, key := range order {
		b := buckets[key]
		p := b.HistoryPoint
		if b.seconds > 0 {
			p.RequestsPerSec = roundTo(b.Requests / b.seconds)
		}
		if b.Requests > 0 {
			p.ErrorRate = roundTo(b.Errors / b.Requests * 100)
		}
		if b.latencyCount > 0 {
			p.AvgLatencyMs = roundTo(b.latencySum / b.latencyCount * 1000)
		}
		p.RealtimeVisitors = b.visitorsMax
		points = append(points, p)
	}
	return points, step
}

// History serves GET /instances/:id/metrics/history?range=24h.
func (s *MetricsSampler) History(c *okapi.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.AbortBadRequest("Invalid instance ID", err)
	}
	rangeParam := c.Query("range")
	if rangeParam == "" {
		rangeParam = "24h"
	}
	window, err := time.ParseDuration(rangeParam)
	if err != nil || window <= 0 {
		return c.AbortBadRequest(fmt.Sprintf("invalid range %q (e.g. 1h, 24h, 168h)", rangeParam))
	}
	if window > s.retention {
		window = s.retention
	}
	to := time.Now()
	from := to.Add(-window)

	var samples []models.MetricsSample
	if err := s.db.WithContext(c.Request().Context()).
		Where("instance_id = ? AND at >= ?", id, from.Add(-2*s.interval)).
		Order("at ASC").Find(&samples).Error; err != nil {
		return c.AbortInternalServerError("Failed to load metrics history", err)
	}
	points, step := buildHistory(samples, from, to)
	return c.OK(MetricsHistory{InstanceID: id, Range: window.String(), Step: step.String(), Points: points})
}
