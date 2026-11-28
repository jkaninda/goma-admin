package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jkaninda/goma-admin/internal/models"
)

// Response bodies captured from Goma Gateway v1.2.2.
const (
	gwReloadOK           = `{"durationMs":0,"routes":2,"status":"ok"}`
	gwReloadUnauthorized = `{"error":"unauthorized","status":"error"}`
	gwRouteHealth        = `{"status":"healthy","routes":[{"name":"broken","status":"unhealthy","error":"connection refused"},{"name":"web","status":"healthy","error":""}]}`
)

func fakeGateway(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/reload":
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if r.Header.Get("Authorization") != "Bearer good" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(gwReloadUnauthorized))
				return
			}
			_, _ = w.Write([]byte(gwReloadOK))
		case "/healthz/routes":
			if r.Header.Get("Authorization") != "Bearer metrics" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(gwRouteHealth))
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestGatewayClientReload(t *testing.T) {
	srv := fakeGateway(t)
	defer srv.Close()
	client := NewGatewayClient(5 * time.Second)

	res, err := client.Reload(context.Background(), &models.Instance{Endpoint: srv.URL, ReloadToken: "good"})
	if err != nil || res.Routes != 2 || res.Status != "ok" {
		t.Fatalf("reload: %+v, %v", res, err)
	}
	if _, err := client.Reload(context.Background(), &models.Instance{Endpoint: srv.URL, ReloadToken: "bad"}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("bad token: %v", err)
	}
	if _, err := client.Reload(context.Background(), &models.Instance{Endpoint: srv.URL, ReloadURL: srv.URL + "/other", ReloadToken: "good"}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("missing endpoint: %v", err)
	}
}

func TestGatewayClientRouteHealth(t *testing.T) {
	srv := fakeGateway(t)
	defer srv.Close()
	client := NewGatewayClient(5 * time.Second)

	h, err := client.RouteHealth(context.Background(), &models.Instance{Endpoint: srv.URL, MetricsAuthType: "bearer", MetricsAuthValue: "metrics"})
	if err != nil {
		t.Fatal(err)
	}
	if h.Status != "degraded" || h.GatewayStatus != "healthy" || h.Healthy != 1 || h.Unhealthy != 1 {
		t.Fatalf("route health: %+v", h)
	}
	if _, err := client.RouteHealth(context.Background(), &models.Instance{Endpoint: srv.URL}); err == nil {
		t.Fatal("missing credentials should fail")
	}
}
