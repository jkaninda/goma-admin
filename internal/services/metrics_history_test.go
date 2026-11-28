package services

import (
	"testing"
	"time"

	"github.com/jkaninda/goma-admin/internal/models"
)

func TestBuildHistory(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return from.Add(time.Duration(m) * time.Minute) }
	samples := []models.MetricsSample{
		{At: at(0), Requests: 100, Errors: 10, LatencySum: 10, LatencyCount: 100},
		{At: at(1), Requests: 160, Errors: 16, LatencySum: 13, LatencyCount: 160}, // +60 req, 6 err, 50ms avg
		{At: at(2), Requests: 30, Errors: 3, LatencySum: 3, LatencyCount: 30},     // restart: counts 30
	}
	points, step := buildHistory(samples, from, at(60))
	if step != time.Minute {
		t.Fatalf("step = %v", step)
	}
	if len(points) != 2 {
		t.Fatalf("points: %+v", points)
	}
	p := points[0]
	if p.Requests != 60 || p.Errors != 6 || p.RequestsPerSec != 1 || p.ErrorRate != 10 || p.AvgLatencyMs != 50 || p.Restart {
		t.Errorf("first interval: %+v", p)
	}
	if r := points[1]; r.Requests != 30 || !r.Restart || r.AvgLatencyMs != 100 {
		t.Errorf("restart interval: %+v", r)
	}
}
