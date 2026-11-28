package gomaconfig

import (
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func parse(t *testing.T, src string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal([]byte(src), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func paths(issues []Issue, sev Severity) []string {
	var out []string
	for _, i := range issues {
		if i.Severity == sev {
			out = append(out, i.Path)
		}
	}
	return out
}

func TestSchemaLoaded(t *testing.T) {
	if GatewayVersion() == "" {
		t.Fatal("schema has no gateway version")
	}
	for _, typ := range []string{"oidc", "compress", "redirectHost", "geoBlock", "stripQuery", "basicAuth", "jwt"} {
		if !IsBuiltinType(typ) {
			t.Errorf("%s should be a built-in type", typ)
		}
	}
	if IsBuiltinType("oauth") {
		t.Error("oauth was removed in v1.0")
	}
	if !IsBuiltinType("ratelimit") {
		t.Error("the gateway accepts ratelimit in lower case")
	}
}

func TestRemovedRouteKeys(t *testing.T) {
	issues := ValidateRoute(parse(t, `
path: /api
destination: http://api:8080
disabled: true
blockCommonExploits: true
disableHostForwarding: true
insecureSkipVerify: true
cors: {origins: ["*"]}
errorInterceptor: {enabled: true}
security:
  tls:
    SkipVerification: true
`))
	errs := paths(issues, SeverityError)
	want := []string{"blockCommonExploits", "cors", "destination", "disableHostForwarding", "disabled",
		"errorInterceptor", "insecureSkipVerify", "security.tls.SkipVerification", "target"}
	if !reflect.DeepEqual(errs, want) {
		t.Fatalf("errors: got %v\nwant %v", errs, want)
	}
	if warns := paths(issues, SeverityWarning); len(warns) != 0 {
		t.Errorf("removed keys must not also be reported as unknown: %v", warns)
	}
	for _, i := range issues {
		if i.Path == "disabled" && !strings.Contains(i.Message, "enabled") {
			t.Errorf("removed key should name its replacement: %s", i)
		}
	}
}

func TestRemovedMiddlewareKeys(t *testing.T) {
	cases := []struct {
		typ, src string
		errs     []string
	}{
		{"oauth", "rule: {clientId: a, clientSecret: b, provider: google, redirectUrl: https://x/cb, state: s}", []string{"rule.redirectUrl", "rule.state", "type"}},
		{"jwtAuth", "rule: {secret: s, alg: HS256, forwardHeaders: {X-User: sub}}", []string{"rule.alg", "rule.forwardHeaders"}},
		{"jwt", "rule: {secret: s, alg: HS256}", []string{"rule.alg"}},
		{"forwardAuth", "rule: {authUrl: http://a, enableHostForwarding: true, skipInsecureVerify: true}", []string{"rule.enableHostForwarding", "rule.skipInsecureVerify"}},
		{"errorInterceptor", "rule: {errors: [{code: 404}, {status: 500}]}", []string{"rule.errors[0].code", "rule.errors[1].status"}},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			issues := ValidateMiddleware(tc.typ, parse(t, tc.src))
			if got := paths(issues, SeverityError); !reflect.DeepEqual(got, tc.errs) {
				t.Errorf("errors: got %v, want %v (%v)", got, tc.errs, issues)
			}
			if warns := paths(issues, SeverityWarning); len(warns) != 0 {
				t.Errorf("removed keys must not also be reported as unknown: %v", warns)
			}
		})
	}
}

func TestEncryptedRuleIsNotInspected(t *testing.T) {
	issues := ValidateMiddleware("jwtAuth", map[string]any{"rule": "-----BEGIN PGP MESSAGE-----..."})
	if len(issues) != 0 {
		t.Fatalf("encrypted rule cannot be validated: %v", issues)
	}
}

func TestValidateRoute(t *testing.T) {
	issues := ValidateRoute(parse(t, `
path: api
taget: http://typo
methods: [GET, FETCH]
cors:
  origins: ["*"]
backends:
  - endpoint: not-a-url
    match:
      - source: body
        operator: like
middlewares: ["auth", 3]
`))
	errs := strings.Join(paths(issues, SeverityError), ",")
	for _, want := range []string{"path", "cors", "methods", "middlewares", "backends[0].endpoint", "backends[0].match[0].source", "backends[0].match[0].operator"} {
		if !strings.Contains(errs, want) {
			t.Errorf("missing error for %s in %v", want, issues)
		}
	}
	if warns := paths(issues, SeverityWarning); !reflect.DeepEqual(warns, []string{"taget"}) {
		t.Errorf("warnings: got %v, want [taget]", warns)
	}
	if issues := ValidateRoute(parse(t, "path: /\n")); !strings.Contains(issues[0].Message, "target or at least one backend") {
		t.Errorf("missing target: %v", issues)
	}
}

func TestValidateRouteAcceptsFull1xRoute(t *testing.T) {
	issues := ValidateRoute(parse(t, `
path: /api
rewrite: /
priority: 10
enabled: true
hosts: [api.example.com]
methods: [GET, POST]
backends:
  - endpoint: http://stable:80
    weight: 90
  - endpoint: http://canary:80
    exclusive: true
    priority: 1
    match:
      - source: header
        name: X-Canary
        operator: equals
        value: "true"
healthCheck:
  path: /health
  interval: 30s
  timeout: 5s
  healthyStatuses: [200]
maintenance:
  enabled: false
  statusCode: 503
  message: down
  html: <h1>down</h1>
tls:
  provider: none
security:
  forwardHostHeaders: true
  enableExploitProtection: true
  tls:
    insecureSkipVerify: false
    rootCAs: /etc/ca.pem
disableMetrics: false
middlewares: [auth]
`))
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %v", issues)
	}
}

func TestValidateMiddleware(t *testing.T) {
	cases := []struct {
		typ, src string
		errs     []string
		warns    []string
	}{
		{typ: "myPlugin", src: "rule: {x: 1}", warns: []string{"type"}},
		{typ: "rateLimit", src: "rule: {unit: day, requestsPerUnit: 0, burts: 3}", errs: []string{"rule.requestsPerUnit", "rule.unit"}, warns: []string{"rule.burts"}},
		{typ: "jwtAuth", src: "rule: {jwksUrl: http://jwks}", errs: []string{"rule.audience", "rule.issuer"}},
		{typ: "basicAuth", src: "rule: {users: ['admin:', {username: u, password: p}, 'a:b']}", errs: []string{"rule.users[0]"}},
		{typ: "basicAuth", src: "rule: {users: [{Username: u, Password: p}]}"}, // json matches case-insensitively
		{typ: "redirectHost", src: "rule: {www: add, host: example.com}", errs: []string{"rule"}},
		{typ: "redirectHost", src: "rule: {www: remove, permanent: true}"},
		{typ: "geoBlock", src: "rule: {action: BLOCK, countries: [USA]}", errs: []string{"rule.action", "rule.countries"}},
		{typ: "accessPolicy", src: "rule: {action: DENY, sourceRanges: [10.0.0.0/33, 192.168.1.1-192.168.1.9]}", errs: []string{"rule.sourceRanges"}},
		{typ: "oidc", src: "rule: {clientId: a, clientSecret: b, provider: github}"},
		{typ: "oidc", src: "rule: {clientId: a, clientSecret: b, session: {store: disk, ttl: forever}}", errs: []string{"rule", "rule", "rule.session.store", "rule.session.ttl"}},
		{typ: "compress", src: "paths: [/]\nrule: {algorithms: [br, gzip], minSize: 1KiB, levels: {gzip: 5}, upstream: passthrough}"},
		{typ: "responseHeaders", src: "rule: {cors: {origins: ['*'], allowCredentials: false}, setHeaders: {X-A: b}, setCookies: [{name: a, value: b, attributes: {httpOnly: true}}]}"},
		{typ: "access", src: "paths: /admin\nrule: {statusCode: 403}", errs: []string{"paths"}},
		{typ: "addPrefix", src: "pahts: [/]\nrule: {prefix: /v1}", warns: []string{"pahts"}},
	}
	for _, tc := range cases {
		t.Run(tc.typ+" "+tc.src, func(t *testing.T) {
			issues := ValidateMiddleware(tc.typ, parse(t, tc.src))
			if got := paths(issues, SeverityError); !reflect.DeepEqual(got, tc.errs) {
				t.Errorf("errors: got %v, want %v (%v)", got, tc.errs, issues)
			}
			if got := paths(issues, SeverityWarning); !reflect.DeepEqual(got, tc.warns) {
				t.Errorf("warnings: got %v, want %v (%v)", got, tc.warns, issues)
			}
		})
	}
}

func TestValidateRefs(t *testing.T) {
	cfg := parse(t, "middlewares: [auth, rate]")
	issues := ValidateRefs(cfg, map[string]bool{"auth": true})
	if len(issues) != 1 || !strings.Contains(issues[0].Message, `"rate"`) {
		t.Fatalf("got %v", issues)
	}
}

func TestStrict(t *testing.T) {
	issues := Strict([]Issue{warnf("x", "unknown")})
	if !HasErrors(issues) {
		t.Fatal("Strict should promote warnings")
	}
}

func TestValidateGatewayConfig(t *testing.T) {
	doc := parse(t, `
version: 2
certificateManager: {}
gateway:
  readTimeout: 15
  timeouts: {read: 30, write: 30, idle: 30}
  tls:
    keys: []
  entryPoints:
    web: {address: ":8080"}
  monitoring:
    enableMetrics: true
    enableRouteHealthCheck: true
    middleware:
      metrics: [basic-auth]
  networking:
    passiveHealthCheck: {enabled: true, maxFails: 3, ejectFor: 30s}
  providers:
    http:
      enabled: true
      endpoint: https://admin/api/v1/provider/prod
      headers: {Authorization: "Bearer ${KEY}"}
    signing:
      publicKey: abc
  reload: {enabled: true, token: "${GOMA_RELOAD_TOKEN}"}
  analytics: {enabled: true, sample: 0.5}
  geoip: {database: /etc/goma/country.mmdb, countryHeader: true, reloadInterval: 5m}
  defaults:
    middlewares: [basic-auth, from-admin, missing]
  bogus: true
  routes:
    - name: inline
      path: /x
      destination: http://old
middlewares:
  - name: basic-auth
    type: basicAuth
    rule:
      users: ["admin:$2y$05$hash"]
`)
	issues := ValidateGatewayConfig(doc, map[string]bool{"from-admin": true})
	errs := strings.Join(paths(issues, SeverityError), ",")
	for _, want := range []string{"certificateManager", "gateway.readTimeout", "gateway.tls.keys", "gateway.routes[0].destination", "gateway.defaults.middlewares"} {
		if !strings.Contains(errs, want) {
			t.Errorf("missing error %s in %v", want, issues)
		}
	}
	if warns := paths(issues, SeverityWarning); !reflect.DeepEqual(warns, []string{"gateway.bogus"}) {
		t.Errorf("warnings: %v", warns)
	}
	var missing int
	for _, i := range issues {
		if strings.Contains(i.Message, `"missing"`) {
			missing++
		}
		if strings.Contains(i.Message, "basic-auth") || strings.Contains(i.Message, "from-admin") {
			t.Errorf("defined middleware reported: %s", i)
		}
	}
	if missing != 1 {
		t.Errorf("undefined default middleware should be reported once: %v", issues)
	}
}
