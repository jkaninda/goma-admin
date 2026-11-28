package services

import (
	"os"
	"testing"
)

// testdata/gateway_metrics_v1.2.2.txt is a real /metrics scrape from Goma
// Gateway v1.2.2: 20 gzip, 20 br and 21 not-found requests on route "web" (one
// of them without Accept-Encoding), and one 502 on route "broken".
func TestParsePrometheusMetricsGateway122(t *testing.T) {
	raw, err := os.ReadFile("testdata/gateway_metrics_v1.2.2.txt")
	if err != nil {
		t.Fatal(err)
	}
	m := parsePrometheusMetrics(string(raw))

	if m.TotalRequests != 62 || m.TotalErrors != 22 {
		t.Errorf("requests=%v errors=%v, want 62 and 22", m.TotalRequests, m.TotalErrors)
	}
	if m.StatusClasses["2xx"] != 40 || m.StatusClasses["4xx"] != 21 || m.StatusClasses["5xx"] != 1 {
		t.Errorf("status classes: %v", m.StatusClasses)
	}
	if m.RoutesCount != 2 || m.MiddlewaresCount != 1 {
		t.Errorf("routes=%v middlewares=%v", m.RoutesCount, m.MiddlewaresCount)
	}
	if len(m.RouteMetrics) != 2 || m.RouteMetrics[0].RouteName != "web" {
		t.Fatalf("route metrics: %+v", m.RouteMetrics)
	}
	web := m.RouteMetrics[0]
	if web.ResponseBytes == 0 || web.P95LatencyMs <= 0 || web.P95LatencyMs < web.AvgLatencyMs/10 {
		t.Errorf("web: %+v", web)
	}
	if m.Compression.BytesIn != 200040 || m.Compression.BytesOut != 1340 {
		t.Errorf("compression: %+v", m.Compression)
	}
	if m.Compression.SavedPct < 99 {
		t.Errorf("compression saved %v%%, want > 99", m.Compression.SavedPct)
	}
	if len(m.Compression.SkippedByReason) != 1 || m.Compression.SkippedByReason[0].Key != "client_identity" {
		t.Errorf("skipped: %+v", m.Compression.SkippedByReason)
	}
}

func TestHistogramQuantile(t *testing.T) {
	h := histogram{buckets: map[float64]float64{0.1: 50, 0.2: 90, 0.5: 100}}
	h.buckets[posInf()] = 100
	// rank 95 falls in (0.2, 0.5]: 0.2 + 0.3*(5/10) = 0.35s
	if got := h.quantileMs(0.95); got != 350 {
		t.Errorf("p95 = %v, want 350", got)
	}
	if got := h.quantileMs(0.5); got != 100 {
		t.Errorf("p50 = %v, want 100", got)
	}
}
