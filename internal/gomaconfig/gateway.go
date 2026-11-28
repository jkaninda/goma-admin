package gomaconfig

import (
	"fmt"
	"strings"
)

// Gateway-level keys removed in v1.0 (the gateway's removed_keys.go). Unlike
// route keys, these are in the main config file, which the gateway itself
// refuses to start with.
var (
	removedTopLevelKeys = map[string]string{
		"certificateManager": "use `certManager`",
	}
	removedGatewayKeys = map[string]string{
		"readTimeout":      "use `timeouts.read`",
		"writeTimeout":     "use `timeouts.write`",
		"idleTimeout":      "use `timeouts.idle`",
		"enableMetrics":    "use `monitoring.enableMetrics`",
		"errorInterceptor": "use an errorInterceptor middleware",
		"cors":             "use a responseHeaders middleware",
	}
	removedGatewayTLSKeys = map[string]string{
		"keys": "use `certificates`",
	}
)

// ValidateGatewayConfig checks a whole gateway config document (goma.yml)
// against Goma 1.x. providerMiddlewares are the middlewares the gateway gets
// from Admin through its provider, which `gateway.defaults.middlewares` may
// also name.
func ValidateGatewayConfig(doc map[string]any, providerMiddlewares map[string]bool) []Issue {
	issues := removedKeyIssues(doc, "", removedTopLevelKeys)
	gateway, _ := asMap(doc["gateway"])
	if doc["gateway"] != nil && gateway == nil {
		issues = append(issues, errorf("gateway", "must be an object"))
	}
	if gateway != nil {
		issues = append(issues, removedKeyIssues(gateway, "gateway", removedGatewayKeys)...)
		if tls, ok := asMap(gateway["tls"]); ok {
			issues = append(issues, removedKeyIssues(tls, "gateway.tls", removedGatewayTLSKeys)...)
		}
	}

	defined := map[string]bool{}
	for name := range providerMiddlewares {
		defined[name] = true
	}
	mws, _ := asList(doc["middlewares"])
	for i, item := range mws {
		prefix := fmt.Sprintf("middlewares[%d]", i)
		m, ok := asMap(item)
		if !ok {
			issues = append(issues, errorf(prefix, "must be an object"))
			continue
		}
		name, _ := m["name"].(string)
		if name == "" {
			issues = append(issues, errorf(prefix+".name", "is required"))
		}
		defined[name] = true
		mwType, _ := m["type"].(string)
		envelope := map[string]any{}
		for k, v := range m {
			if k != "name" && k != "type" {
				envelope[k] = v
			}
		}
		issues = append(issues, prefixed(prefix, ValidateMiddleware(mwType, envelope))...)
	}

	if gateway != nil {
		routes, _ := asList(gateway["routes"])
		for i, item := range routes {
			prefix := fmt.Sprintf("gateway.routes[%d]", i)
			r, ok := asMap(item)
			if !ok {
				issues = append(issues, errorf(prefix, "must be an object"))
				continue
			}
			if name, _ := r["name"].(string); name == "" {
				issues = append(issues, errorf(prefix+".name", "is required"))
			}
			cfg := map[string]any{}
			for k, v := range r {
				if k != "name" {
					cfg[k] = v
				}
			}
			issues = append(issues, prefixed(prefix, ValidateRoute(cfg))...)
			issues = append(issues, prefixed(prefix, ValidateRefs(cfg, defined))...)
		}
		if defaults, ok := asMap(gateway["defaults"]); ok {
			names, _ := asList(defaults["middlewares"])
			for _, n := range names {
				if s, _ := n.(string); !defined[s] {
					issues = append(issues, errorf("gateway.defaults.middlewares",
						"middleware %q is not defined; the gateway refuses to start with an undefined default middleware", n))
				}
			}
		}
	}

	for _, key := range unknownKeys(schema.Config, withoutLists(doc), "", false) {
		if isRemovedGatewayKey(key) {
			continue
		}
		issues = append(issues, warnf(key, "unknown key, the gateway ignores it"))
	}
	sortIssues(issues)
	return issues
}

// withoutLists drops the middleware and route lists, which are validated with
// their own, more precise, messages above.
func withoutLists(doc map[string]any) map[string]any {
	out := make(map[string]any, len(doc))
	for k, v := range doc {
		if k == "middlewares" {
			continue
		}
		out[k] = v
	}
	if gw, ok := asMap(doc["gateway"]); ok {
		g := make(map[string]any, len(gw))
		for k, v := range gw {
			if k != "routes" {
				g[k] = v
			}
		}
		out["gateway"] = g
	}
	return out
}

func isRemovedGatewayKey(path string) bool {
	if _, ok := removedTopLevelKeys[path]; ok {
		return true
	}
	if rest, ok := strings.CutPrefix(path, "gateway."); ok {
		if _, ok := removedGatewayKeys[rest]; ok {
			return true
		}
		if key, ok := strings.CutPrefix(rest, "tls."); ok {
			_, removed := removedGatewayTLSKeys[key]
			return removed
		}
	}
	return false
}

func prefixed(prefix string, issues []Issue) []Issue {
	for i := range issues {
		issues[i].Path = joinPath(prefix, issues[i].Path)
	}
	return issues
}
