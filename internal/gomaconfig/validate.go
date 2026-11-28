package gomaconfig

import (
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Severity says whether the gateway would reject a problem or only ignore it.
type Severity string

const (
	// SeverityError: the gateway refuses the config, or the route answers 503
	// (Goma 1.1+ fails closed on a misconfigured security middleware or an
	// undefined middleware reference).
	SeverityError Severity = "error"
	// SeverityWarning: the gateway ignores the key, which is usually a typo.
	SeverityWarning Severity = "warning"
)

// Issue is one problem found in a route or middleware config.
type Issue struct {
	Severity Severity `json:"severity"`
	// Path locates the problem within the config, e.g. "rule.algorithms".
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

func (i Issue) String() string {
	if i.Path == "" {
		return i.Message
	}
	return i.Path + ": " + i.Message
}

func errorf(path, format string, args ...any) Issue {
	return Issue{Severity: SeverityError, Path: path, Message: fmt.Sprintf(format, args...)}
}

func warnf(path, format string, args ...any) Issue {
	return Issue{Severity: SeverityWarning, Path: path, Message: fmt.Sprintf(format, args...)}
}

// HasErrors reports whether any issue is an error.
func HasErrors(issues []Issue) bool {
	for _, i := range issues {
		if i.Severity == SeverityError {
			return true
		}
	}
	return false
}

// Strict promotes warnings to errors. Interactive edits use it: the person is
// there to fix a typo, and `goma config check` fails on unknown keys too.
func Strict(issues []Issue) []Issue {
	out := make([]Issue, len(issues))
	for i, issue := range issues {
		issue.Severity = SeverityError
		out[i] = issue
	}
	return out
}

// Keys removed in Goma Gateway v1.0 (the gateway's internal/removed_keys.go).
// The gateway refuses them in its main config file, but config delivered
// through a provider - which is how Admin delivers it - is not checked, so a
// removed key would be dropped silently. Two of them invert their replacement
// (disabled, disableHostForwarding), so a dropped key can turn a disabled route
// on. Admin rejects them instead, naming the replacement.
const upgradeGuide = "see https://jkaninda.github.io/goma-gateway/upgrade/v1.0"

var removedRouteKeys = map[string]string{
	"destination":           "use `target`",
	"disabled":              "use `enabled` (inverted: disabled: true becomes enabled: false)",
	"blockCommonExploits":   "use `security.enableExploitProtection`",
	"disableHostForwarding": "use `security.forwardHostHeaders` (inverted: disableHostForwarding: true becomes forwardHostHeaders: false)",
	"insecureSkipVerify":    "use `security.tls.insecureSkipVerify`",
	"cors":                  "move it to a responseHeaders middleware (rule.cors) and attach it to the route",
	"errorInterceptor":      "move it to an errorInterceptor middleware and attach it to the route",
}

var removedRouteSecurityTLSKeys = map[string]string{
	"SkipVerification": "use `security.tls.insecureSkipVerify`",
}

var removedRuleKeys = map[string]map[string]string{
	"jwt": {
		"alg":            "use `algorithms`, a list, e.g. algorithms: [HS256]",
		"forwardHeaders": "use `forward.headers`",
	},
	"forwardAuth": {
		"enableHostForwarding": "use `forwardHostHeaders`",
		"skipInsecureVerify":   "use `insecureSkipVerify`",
	},
	"oidc": {
		"redirectUrl":  "use `callbackPath`; the full URL is now derived from the request",
		"redirectPath": "use `postLoginRedirect`",
		"cookiePath":   "use `session.cookie.path`",
		"state":        "delete it; the state is now random per login",
	},
}

var removedErrorKeys = map[string]string{
	"code":   "use `statusCode`",
	"status": "use `statusCode`",
}

func removedKeyIssues(m map[string]any, prefix string, removed map[string]string) []Issue {
	var issues []Issue
	for _, key := range sortedKeys(m) {
		if hint, ok := removed[key]; ok {
			issues = append(issues, errorf(joinPath(prefix, key), "was removed in Goma v1.0, %s (%s)", hint, upgradeGuide))
		}
	}
	return issues
}

var validMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "DELETE": true, "PATCH": true,
	"HEAD": true, "OPTIONS": true, "CONNECT": true, "TRACE": true,
}

var (
	backendSources   = []string{"header", "cookie", "query", "ip"}
	backendOperators = []string{"equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with", "regex", "in"}
)

// ValidateRoute checks a route config (without its name) against Goma 1.x.
func ValidateRoute(config map[string]any) []Issue {
	issues := removedKeyIssues(config, "", removedRouteKeys)
	if security, ok := asMap(config["security"]); ok {
		if tls, ok := asMap(security["tls"]); ok {
			issues = append(issues, removedKeyIssues(tls, "security.tls", removedRouteSecurityTLSKeys)...)
		}
	}

	path, _ := config["path"].(string)
	switch {
	case config["path"] == nil:
		issues = append(issues, errorf("path", "is required"))
	case strings.TrimSpace(path) == "":
		issues = append(issues, errorf("path", "must be a non-empty string"))
	case !strings.HasPrefix(path, "/"):
		issues = append(issues, errorf("path", "must start with /"))
	}

	target, hasTarget := config["target"]
	backends, hasBackends := asList(config["backends"])
	targetStr, _ := target.(string)
	if (!hasTarget || targetStr == "") && (!hasBackends || len(backends) == 0) {
		issues = append(issues, errorf("target", "a route needs a target or at least one backend"))
	}
	if hasTarget {
		if _, ok := target.(string); !ok {
			issues = append(issues, errorf("target", "must be a string"))
		} else if targetStr != "" {
			if msg := endpointError(targetStr); msg != "" {
				issues = append(issues, errorf("target", "%s", msg))
			}
		}
	}
	if config["backends"] != nil && !hasBackends {
		issues = append(issues, errorf("backends", "must be a list"))
	}
	for i, b := range backends {
		issues = append(issues, validateBackend(fmt.Sprintf("backends[%d]", i), b)...)
	}

	if v, ok := config["methods"]; ok {
		methods, isList := asList(v)
		if !isList {
			issues = append(issues, errorf("methods", "must be a list"))
		}
		for _, m := range methods {
			s, isStr := m.(string)
			if !isStr || !validMethods[strings.ToUpper(s)] {
				issues = append(issues, errorf("methods", "invalid HTTP method %v", m))
			}
		}
	}

	if v, ok := config["hosts"]; ok {
		if _, isList := asList(v); !isList {
			issues = append(issues, errorf("hosts", "must be a list"))
		}
	}

	if _, err := MiddlewareRefs(config); err != nil {
		issues = append(issues, errorf("middlewares", "%v", err))
	}

	if m, ok := asMap(config["maintenance"]); ok {
		if code, ok := toInt(m["statusCode"]); ok && (code < 100 || code > 599) {
			issues = append(issues, errorf("maintenance.statusCode", "must be an HTTP status code"))
		}
	}

	for _, key := range unknownKeys(schema.Route, config, "", false) {
		if _, removed := removedRouteKeys[key]; removed || key == "security.tls.SkipVerification" {
			continue
		}
		issues = append(issues, warnf(key, "unknown key, the gateway ignores it"))
	}

	sortIssues(issues)
	return issues
}

func validateBackend(path string, value any) []Issue {
	b, ok := asMap(value)
	if !ok {
		return []Issue{errorf(path, "must be an object with an endpoint")}
	}
	var issues []Issue
	endpoint, _ := b["endpoint"].(string)
	if endpoint == "" {
		issues = append(issues, errorf(path+".endpoint", "is required"))
	} else if msg := endpointError(endpoint); msg != "" {
		issues = append(issues, errorf(path+".endpoint", "%s", msg))
	}
	if w, ok := toInt(b["weight"]); ok && w < 0 {
		issues = append(issues, errorf(path+".weight", "must not be negative"))
	}
	matches, _ := asList(b["match"])
	for j, item := range matches {
		mp := fmt.Sprintf("%s.match[%d]", path, j)
		m, ok := asMap(item)
		if !ok {
			issues = append(issues, errorf(mp, "must be an object"))
			continue
		}
		if s, _ := m["source"].(string); !contains(backendSources, s) {
			issues = append(issues, errorf(mp+".source", "must be one of %s", strings.Join(backendSources, ", ")))
		}
		if op, ok := m["operator"].(string); ok && op != "" && !contains(backendOperators, op) {
			issues = append(issues, errorf(mp+".operator", "must be one of %s", strings.Join(backendOperators, ", ")))
		}
	}
	return issues
}

// MiddlewareRefs returns the middleware names a route config references.
func MiddlewareRefs(config map[string]any) ([]string, error) {
	v, ok := config["middlewares"]
	if !ok || v == nil {
		return nil, nil
	}
	list, ok := asList(v)
	if !ok {
		return nil, fmt.Errorf("must be a list of middleware names")
	}
	names := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok || s == "" {
			return nil, fmt.Errorf("must be a list of middleware names")
		}
		names = append(names, s)
	}
	return names, nil
}

// ValidateRefs reports route middleware references that are not defined. The
// gateway answers every request on such a route with 503.
func ValidateRefs(config map[string]any, defined map[string]bool) []Issue {
	refs, _ := MiddlewareRefs(config)
	var issues []Issue
	for _, name := range refs {
		if !defined[name] {
			issues = append(issues, errorf("middlewares", "middleware %q is not defined; the gateway would answer every request on this route with 503", name))
		}
	}
	return issues
}

// removedMiddlewareTypes were replaced by oidc in v1.0.
var removedMiddlewareTypes = map[string]bool{"oauth": true, "oauth2": true}

// ValidateMiddleware checks a middleware type and config (the paths and rule
// envelope) against Goma 1.x.
func ValidateMiddleware(mwType string, config map[string]any) []Issue {
	var issues []Issue

	switch {
	case strings.TrimSpace(mwType) == "":
		issues = append(issues, errorf("type", "is required"))
	case removedMiddlewareTypes[strings.ToLower(mwType)]:
		issues = append(issues, errorf("type", "%q was removed in Goma v1.0, use oidc; the rule keys changed too (%s)", mwType, upgradeGuide))
	case !IsBuiltinType(mwType):
		issues = append(issues, warnf("type", "%q is not a built-in type; it must be a plugin loaded from plugins.path, or every route using it answers 503", mwType))
	}

	if v, ok := config["paths"]; ok && v != nil {
		paths, isList := asList(v)
		if !isList {
			issues = append(issues, errorf("paths", "must be a list"))
		}
		for _, p := range paths {
			if s, ok := p.(string); !ok || s == "" {
				issues = append(issues, errorf("paths", "must be a list of non-empty strings"))
				break
			}
		}
	}

	for _, key := range unknownKeys(schema.Middleware, config, "", false) {
		issues = append(issues, warnf(key, "unknown key, the gateway ignores it"))
	}

	rawRule := config["rule"]
	if s, ok := rawRule.(string); ok && s != "" {
		// An encrypted rule; only the gateway can read it.
		sortIssues(issues)
		return issues
	}
	rule, _ := asMap(rawRule)
	if rawRule != nil && rule == nil {
		issues = append(issues, errorf("rule", "must be an object"))
	}

	ruleType := mwType
	if removedMiddlewareTypes[strings.ToLower(mwType)] {
		ruleType = "oidc"
	}
	removed := removedRuleKeys[canonicalType(ruleType)]
	issues = append(issues, removedKeyIssues(rule, "rule", removed)...)
	if ruleType == "errorInterceptor" {
		errs, _ := asList(rule["errors"])
		for i, e := range errs {
			if m, ok := asMap(e); ok {
				issues = append(issues, removedKeyIssues(m, fmt.Sprintf("rule.errors[%d]", i), removedErrorKeys)...)
			}
		}
	}

	if rs, ok := ruleSchema(mwType); ok {
		for _, key := range unknownKeys(rs, rule, "rule", true) {
			if isRemovedRuleKey(key, removed) {
				continue
			}
			issues = append(issues, warnf(key, "unknown key for %s, the gateway ignores it", mwType))
		}
		issues = append(issues, validateRule(mwType, rule)...)
	}

	sortIssues(issues)
	return issues
}

// canonicalType maps type aliases to the name removedRuleKeys uses.
func canonicalType(t string) string {
	if t == "jwtAuth" {
		return "jwt"
	}
	return t
}

func isRemovedRuleKey(path string, removed map[string]string) bool {
	if _, ok := removed[strings.TrimPrefix(path, "rule.")]; ok {
		return true
	}
	// errorInterceptor: rule.errors[N].code
	if i := strings.LastIndex(path, "."); i >= 0 && strings.HasPrefix(path, "rule.errors[") {
		_, ok := removedErrorKeys[path[i+1:]]
		return ok
	}
	return false
}

// validateRule ports the gateway's per-type rule checks that reject the
// middleware. For security middlewares a rejected rule makes the route answer
// 503 (Goma 1.1+), so these are errors.
func validateRule(mwType string, rule map[string]any) []Issue {
	str := func(key string) string {
		s, _ := rule[key].(string)
		return strings.TrimSpace(s)
	}
	list := func(key string) []any {
		l, _ := asList(rule[key])
		return l
	}
	var issues []Issue

	switch mwType {
	case "basic", "basicAuth":
		users := list("users")
		if len(users) == 0 {
			issues = append(issues, errorf("rule.users", "at least one user is required"))
		}
		for i, u := range users {
			if !validBasicUser(u) {
				issues = append(issues, errorf(fmt.Sprintf("rule.users[%d]", i), "needs a username and a password"))
			}
		}

	case "ldap", "ldapAuth":
		if str("url") == "" {
			issues = append(issues, errorf("rule.url", "is required"))
		}
		if str("baseDN") == "" {
			issues = append(issues, errorf("rule.baseDN", "is required"))
		}

	case "jwt", "jwtAuth":
		if str("secret") == "" && str("publicKey") == "" && str("jwksUrl") == "" && str("jwksFile") == "" {
			issues = append(issues, errorf("rule", "one of secret, publicKey, jwksUrl or jwksFile is required"))
		}
		if str("publicKey") != "" || str("jwksUrl") != "" || str("jwksFile") != "" {
			if str("issuer") == "" {
				issues = append(issues, errorf("rule.issuer", "is required when the key comes from publicKey, jwksUrl or jwksFile"))
			}
			if str("audience") == "" {
				issues = append(issues, errorf("rule.audience", "is required when the key comes from publicKey, jwksUrl or jwksFile"))
			}
		}

	case "forwardAuth":
		if str("authUrl") == "" {
			issues = append(issues, errorf("rule.authUrl", "is required"))
		}

	case "oidc":
		issues = append(issues, validateOIDC(rule)...)

	case "accessPolicy":
		switch strings.ToUpper(str("action")) {
		case "", "ALLOW", "DENY":
		default:
			issues = append(issues, errorf("rule.action", "must be ALLOW or DENY"))
		}
		ranges := list("sourceRanges")
		if len(ranges) == 0 {
			issues = append(issues, errorf("rule.sourceRanges", "at least one IP or CIDR is required"))
		}
		for _, r := range ranges {
			// The gateway only rejects strings it can't parse as an IP or a CIDR
			// that look like one; anything else is passed through unchecked.
			if s, _ := r.(string); strings.TrimSpace(s) == "" {
				issues = append(issues, errorf("rule.sourceRanges", "entries must be non-empty strings"))
			} else if strings.Contains(s, "/") {
				if _, _, err := net.ParseCIDR(strings.TrimSpace(s)); err != nil {
					issues = append(issues, errorf("rule.sourceRanges", "%q is not a valid CIDR", s))
				}
			}
		}

	case "geoBlock":
		switch strings.ToUpper(str("action")) {
		case "ALLOW", "DENY":
		default:
			issues = append(issues, errorf("rule.action", "must be ALLOW or DENY"))
		}
		countries := list("countries")
		if len(countries) == 0 {
			issues = append(issues, errorf("rule.countries", "at least one country is required"))
		}
		for _, c := range countries {
			if s, _ := c.(string); len(strings.TrimSpace(s)) != 2 {
				issues = append(issues, errorf("rule.countries", "%v is not an ISO 3166-1 alpha-2 code (e.g. US)", c))
			}
		}

	case "redirectHost":
		www, host := str("www"), str("host")
		switch {
		case www != "" && host != "":
			issues = append(issues, errorf("rule", "set either www or host, not both"))
		case host != "":
			if strings.ContainsAny(host, "/?#@ ") {
				issues = append(issues, errorf("rule.host", "must be a hostname, optionally with a port, not a URL"))
			}
		case www == "add" || www == "remove":
		case www != "":
			issues = append(issues, errorf("rule.www", "must be add or remove"))
		default:
			issues = append(issues, errorf("rule", "set www (add or remove) or host"))
		}

	case "rateLimit", "ratelimit":
		if n, _ := toInt(rule["requestsPerUnit"]); n <= 0 {
			issues = append(issues, errorf("rule.requestsPerUnit", "must be greater than 0"))
		}
		switch str("unit") {
		case "", "second", "minute", "hour":
		default:
			issues = append(issues, errorf("rule.unit", "must be second, minute or hour"))
		}

	case "redirect":
		if str("url") == "" {
			issues = append(issues, errorf("rule.url", "is required"))
		}
	case "redirectScheme":
		if str("scheme") == "" {
			issues = append(issues, errorf("rule.scheme", "is required"))
		}
	case "redirectRegex":
		if str("pattern") == "" {
			issues = append(issues, errorf("rule.pattern", "is required"))
		}
		if str("replacement") == "" {
			issues = append(issues, errorf("rule.replacement", "is required"))
		}
	case "userAgentBlock":
		if len(list("userAgents")) == 0 {
			issues = append(issues, errorf("rule.userAgents", "at least one user agent is required"))
		}
	}
	return issues
}

// oidcProviders preset their endpoints in the gateway.
var oidcProviders = map[string]bool{"google": true, "gitlab": true, "github": true, "amazon": true, "facebook": true}

func validateOIDC(rule map[string]any) []Issue {
	str := func(m map[string]any, key string) string {
		s, _ := m[key].(string)
		return strings.TrimSpace(s)
	}
	var issues []Issue
	if str(rule, "clientId") == "" || str(rule, "clientSecret") == "" {
		issues = append(issues, errorf("rule", "clientId and clientSecret are required"))
	}
	provider := strings.ToLower(str(rule, "provider"))
	if provider != "" && provider != "custom" && !oidcProviders[provider] {
		issues = append(issues, errorf("rule.provider", "must be one of google, gitlab, github, amazon, facebook or custom"))
	}
	if !oidcProviders[provider] {
		endpoint, _ := asMap(rule["endpoint"])
		issuer := str(rule, "issuer")
		if issuer == "" && (str(endpoint, "authUrl") == "" || str(endpoint, "tokenUrl") == "") {
			issues = append(issues, errorf("rule", "issuer, or endpoint.authUrl and endpoint.tokenUrl, is required"))
		}
		if issuer == "" && str(endpoint, "jwksUrl") == "" && str(endpoint, "userInfoUrl") == "" {
			issues = append(issues, errorf("rule", "issuer, endpoint.jwksUrl or endpoint.userInfoUrl is required to verify tokens"))
		}
	}
	sources, _ := asList(rule["claimsSource"])
	for _, s := range sources {
		switch s {
		case "id_token", "userinfo", "access_token":
		default:
			issues = append(issues, errorf("rule.claimsSource", "%v is not one of id_token, userinfo, access_token", s))
		}
	}
	if session, ok := asMap(rule["session"]); ok {
		switch str(session, "store") {
		case "", "cookie", "memory", "redis":
		default:
			issues = append(issues, errorf("rule.session.store", "must be cookie, memory or redis"))
		}
		for _, key := range []string{"ttl", "idleTimeout"} {
			if v := str(session, key); v != "" {
				if _, err := time.ParseDuration(v); err != nil {
					issues = append(issues, errorf("rule.session."+key, "%q is not a duration (e.g. 8h)", v))
				}
			}
		}
		if cookie, ok := asMap(session["cookie"]); ok {
			switch strings.ToLower(str(cookie, "sameSite")) {
			case "", "lax", "strict", "none":
			default:
				issues = append(issues, errorf("rule.session.cookie.sameSite", "must be lax, strict or none"))
			}
		}
	}
	return issues
}

// validBasicUser accepts {username, password} objects and legacy
// "user:pass" strings, as the gateway does.
func validBasicUser(u any) bool {
	if s, ok := u.(string); ok {
		name, pass, found := strings.Cut(s, ":")
		return found && name != "" && pass != ""
	}
	m, ok := asMap(u)
	if !ok {
		return false
	}
	var name, pass string
	for k, v := range m {
		s, _ := v.(string)
		switch strings.ToLower(k) {
		case "username":
			name = s
		case "password":
			pass = s
		}
	}
	return name != "" && pass != ""
}

// endpointError returns why an upstream URL is unusable, or "".
func endpointError(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "must be a URL with a scheme and host, e.g. http://backend:8080"
	}
	return ""
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case float64:
		return int(n), true
	case float32:
		return int(n), true
	}
	return 0, false
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

func sortIssues(issues []Issue) {
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Severity != issues[j].Severity {
			return issues[i].Severity == SeverityError
		}
		return issues[i].Path < issues[j].Path
	})
}
