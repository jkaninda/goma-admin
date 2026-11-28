/**
 * Per-type rule forms for every built-in Goma 1.x middleware.
 *
 * Keys follow internal/gomaconfig/schema.json (`rules`), spelled camelCase;
 * defaults, enums and help come from the gateway source and docs. The gateway
 * matches rule keys case-insensitively, so `Errors` or `ConnPool` in an
 * existing rule is picked up and rewritten as `errors` / `connPool`.
 */
import type { FieldOption, FieldSpec } from './fieldSpec'

const opts = (...values: string[]): FieldOption[] => values.map(value => ({ value }))

export const HTTP_METHODS = ['GET', 'POST', 'PUT', 'DELETE', 'PATCH', 'HEAD', 'OPTIONS', 'CONNECT', 'TRACE']

/* ── Shared fragments ── */

const permanent: FieldSpec = {
  key: 'permanent',
  kind: 'boolean',
  label: 'Permanent',
  help: 'Use 301 Moved Permanently instead of 302 Found.',
}

/** jwt / oidc `forward`: projects verified claims onto the upstream request. */
const forwardClaims: FieldSpec = {
  key: 'forward',
  kind: 'object',
  label: 'Forward claims',
  help: 'Project verified claims onto the upstream request. Values are claim paths (resource_access.app.tenant) or templates ({{ .given_name }} {{ .family_name }}).',
  collapsible: true,
  fields: [
    { key: 'headers', kind: 'map', label: 'Headers', keyPlaceholder: 'X-User-Email', valuePlaceholder: 'email' },
    { key: 'query', kind: 'map', label: 'Query parameters', keyPlaceholder: 'tenant', valuePlaceholder: 'tenant_id' },
    { key: 'cookies', kind: 'map', label: 'Cookies', keyPlaceholder: 'user', valuePlaceholder: 'sub' },
    {
      key: 'stripInbound',
      kind: 'tristate',
      label: 'Strip inbound copies',
      default: true,
      help: 'Remove client-supplied copies of the mapped keys first. Only disable when nothing but the gateway can reach the upstream.',
    },
    { key: 'arraySeparator', kind: 'string', label: 'Array separator', default: ',', placeholder: ',' },
    {
      key: 'encoding',
      kind: 'enum',
      label: 'Encoding',
      default: 'auto',
      options: [
        { value: 'auto', label: 'auto (base64 non-ASCII values)' },
        { value: 'raw', label: 'raw' },
      ],
    },
    { key: 'maxValueBytes', kind: 'number', label: 'Max value bytes', default: 4096 },
    { key: 'accessTokenHeader', kind: 'string', label: 'Access token header', placeholder: 'Authorization' },
    { key: 'idTokenHeader', kind: 'string', label: 'ID token header', placeholder: 'X-Auth-Id-Token' },
  ],
}

const claimsExpression: FieldSpec = {
  key: 'claimsExpression',
  kind: 'text',
  label: 'Claims expression',
  rows: 2,
  mono: true,
  placeholder: "Equals('email_verified', true) && Contains('roles', 'admin')",
  help: 'Boolean expression over the claims: Equals, Prefix, Contains, OneOf, combined with &&, || and !.',
}

const JWT_ALGORITHMS = opts(
  'HS256', 'HS384', 'HS512', 'RS256', 'RS384', 'RS512',
  'ES256', 'ES384', 'ES512', 'PS256', 'PS384', 'PS512', 'EdDSA',
)

const jwtFields: FieldSpec[] = [
  { key: 'secret', kind: 'string', label: 'Secret', secret: true, help: 'Shared secret for HMAC algorithms. One of secret, public key, JWKS URL or JWKS file is required.' },
  { key: 'publicKey', kind: 'text', label: 'Public key', mono: true, rows: 4, placeholder: '-----BEGIN PUBLIC KEY-----', help: 'PEM RSA public key or certificate: content, file path, or base64.' },
  { key: 'jwksUrl', kind: 'string', label: 'JWKS URL', placeholder: 'https://auth.example.com/.well-known/jwks.json' },
  { key: 'jwksFile', kind: 'string', label: 'JWKS file', help: 'File path or base64-encoded JWKS.' },
  { key: 'issuer', kind: 'string', label: 'Issuer', help: 'Expected iss. Required with public key, JWKS URL or JWKS file.' },
  { key: 'audience', kind: 'string', label: 'Audience', help: 'Expected aud. Required with public key, JWKS URL or JWKS file.' },
  { key: 'algorithms', kind: 'stringList', label: 'Algorithms', options: JWT_ALGORITHMS, help: 'Accepted signing algorithms. Empty uses a safe set for the configured key type.' },
  claimsExpression,
  { key: 'forwardAuthorization', kind: 'boolean', label: 'Forward Authorization header', help: 'Keep the Authorization header for the upstream (removed after validation by default).' },
  forwardClaims,
]

const basicFields: FieldSpec[] = [
  {
    key: 'users',
    kind: 'objectList',
    label: 'Users',
    required: true,
    itemNoun: 'user',
    itemTitleKey: 'username',
    help: 'Passwords may be bcrypt, apr1, SHA-1 or plaintext. Legacy "user:pass" strings are still accepted.',
    fields: [
      { key: 'username', kind: 'string', label: 'Username', required: true },
      { key: 'password', kind: 'string', label: 'Password', required: true, secret: true, mono: true },
    ],
  },
  { key: 'realm', kind: 'string', label: 'Realm', default: 'Restricted' },
  { key: 'forwardUsername', kind: 'boolean', label: 'Forward username', help: 'Send the authenticated user to the backend in a username header.' },
]

const ldapFields: FieldSpec[] = [
  { key: 'url', kind: 'string', label: 'Server URL', required: true, placeholder: 'ldap://ldap.example.com:389' },
  { key: 'baseDN', kind: 'string', label: 'Base DN', required: true, placeholder: 'dc=example,dc=com' },
  { key: 'userFilter', kind: 'string', label: 'User filter', placeholder: '(uid=%s)', help: '%s is replaced by the username.' },
  { key: 'bindDN', kind: 'string', label: 'Bind DN', help: 'Service account for the search; anonymous when empty.' },
  { key: 'bindPass', kind: 'string', label: 'Bind password', secret: true },
  { key: 'realm', kind: 'string', label: 'Realm', default: 'Restricted' },
  { key: 'forwardUsername', kind: 'boolean', label: 'Forward username' },
  { key: 'startTLS', kind: 'boolean', label: 'StartTLS', help: 'Upgrade a plain ldap:// connection to TLS.' },
  { key: 'insecureSkipVerify', kind: 'boolean', label: 'Skip TLS verification' },
  {
    key: 'connPool',
    kind: 'object',
    label: 'Bind attempt limit',
    collapsible: true,
    help: 'Throttles bind attempts; excess requests get 429.',
    fields: [
      { key: 'size', kind: 'number', label: 'Attempts per window', default: 10 },
      { key: 'burst', kind: 'number', label: 'Burst', default: 20 },
      { key: 'ttl', kind: 'string', label: 'Window', default: '1m', placeholder: '1m' },
    ],
  },
]

/* ── Rule specs, keyed by canonical type ── */

export const middlewareRuleSpecs: Record<string, FieldSpec[]> = {
  /* Authentication */
  basicAuth: basicFields,
  jwtAuth: jwtFields,
  ldapAuth: ldapFields,
  forwardAuth: [
    { key: 'authUrl', kind: 'string', label: 'Auth URL', required: true, placeholder: 'http://auth-service:8080/verify', wide: true },
    { key: 'authSignIn', kind: 'string', label: 'Sign-in URL', wide: true, help: 'Where unauthenticated users (401) are redirected. With a "?" (e.g. ?rd=) the current URL is appended.' },
    { key: 'forwardHostHeaders', kind: 'boolean', label: 'Forward Host header', help: "Send the original request's Host instead of the auth URL host." },
    { key: 'insecureSkipVerify', kind: 'boolean', label: 'Skip TLS verification' },
    { key: 'authRequestHeaders', kind: 'stringList', label: 'Auth request headers', help: 'Extra request headers copied to the auth request (Authorization and cookies always are).' },
    { key: 'addAuthCookiesToResponse', kind: 'stringList', label: 'Auth cookies to add to response', help: 'Empty adds every cookie from the auth response.' },
    { key: 'authResponseHeaders', kind: 'stringList', label: 'Auth response headers → upstream headers' },
    { key: 'authResponseHeadersAsParams', kind: 'stringList', label: 'Auth response headers → upstream query params' },
  ],
  oidc: [
    {
      key: 'provider',
      kind: 'enum',
      label: 'Provider',
      default: 'custom',
      options: opts('custom', 'google', 'github', 'gitlab', 'amazon', 'facebook'),
      help: 'Well-known providers fill in their endpoints.',
    },
    { key: 'issuer', kind: 'string', label: 'Issuer', placeholder: 'https://accounts.example.com', help: 'Enables discovery of every endpoint left empty.' },
    { key: 'clientId', kind: 'string', label: 'Client ID', required: true },
    { key: 'clientSecret', kind: 'string', label: 'Client secret', required: true, secret: true },
    { key: 'scopes', kind: 'stringList', label: 'Scopes', options: opts('openid', 'profile', 'email', 'offline_access', 'groups') },
    { key: 'audience', kind: 'string', label: 'Audience', help: 'Enforced as aud on JWT access tokens.' },
    { key: 'callbackPath', kind: 'string', label: 'Callback path', placeholder: '/oauth2/callback', help: 'Must match the redirect URI registered with the provider.' },
    { key: 'logoutPath', kind: 'string', label: 'Logout path', placeholder: '/oauth2/logout' },
    { key: 'postLoginRedirect', kind: 'string', label: 'Post-login redirect', help: 'Empty returns users to the URL they requested.' },
    { key: 'postLogoutRedirect', kind: 'string', label: 'Post-logout redirect' },
    { key: 'pkce', kind: 'tristate', label: 'PKCE', default: true },
    {
      key: 'claimsSource',
      kind: 'stringList',
      label: 'Claims source',
      options: opts('id_token', 'userinfo', 'access_token'),
      help: 'Where claims are read from, in increasing order of precedence.',
    },
    claimsExpression,
    {
      key: 'endpoint',
      kind: 'object',
      label: 'Endpoints',
      collapsible: true,
      help: 'Override what discovery or the provider preset supplies. Without an issuer, authUrl and tokenUrl are required, plus jwksUrl or userInfoUrl.',
      fields: [
        { key: 'authUrl', kind: 'string', label: 'Authorization URL', wide: true },
        { key: 'tokenUrl', kind: 'string', label: 'Token URL', wide: true },
        { key: 'userInfoUrl', kind: 'string', label: 'UserInfo URL', wide: true },
        { key: 'jwksUrl', kind: 'string', label: 'JWKS URL', wide: true },
      ],
    },
    {
      key: 'session',
      kind: 'object',
      label: 'Session',
      collapsible: true,
      fields: [
        {
          key: 'store',
          kind: 'enum',
          label: 'Store',
          default: 'cookie',
          options: [
            { value: 'cookie', label: 'cookie (stateless)' },
            { value: 'memory', label: 'memory (single replica)' },
            { value: 'redis', label: 'redis (shared, revocable)' },
          ],
        },
        { key: 'secret', kind: 'string', label: 'Secret', secret: true, help: 'Seals session data. Defaults to the client secret.' },
        { key: 'ttl', kind: 'string', label: 'Max lifetime', placeholder: '12h' },
        { key: 'idleTimeout', kind: 'string', label: 'Idle timeout', placeholder: '1h' },
        {
          key: 'cookie',
          kind: 'object',
          label: 'Cookie',
          fields: [
            { key: 'name', kind: 'string', label: 'Name' },
            { key: 'path', kind: 'string', label: 'Path', placeholder: '/' },
            { key: 'domain', kind: 'string', label: 'Domain' },
            {
              key: 'sameSite',
              kind: 'enum',
              label: 'SameSite',
              default: 'lax',
              options: opts('lax', 'strict', 'none'),
              help: 'strict breaks the cross-site callback redirect.',
            },
            { key: 'secure', kind: 'tristate', label: 'Secure', default: 'when served over TLS' },
          ],
        },
      ],
    },
    forwardClaims,
  ],

  /* Security */
  access: [
    { key: 'statusCode', kind: 'number', label: 'Status code', default: 403, help: 'Returned for requests to the middleware paths.' },
  ],
  accessPolicy: [
    { key: 'action', kind: 'enum', label: 'Action', default: 'ALLOW', options: opts('ALLOW', 'DENY') },
    { key: 'sourceRanges', kind: 'stringList', label: 'Source ranges', required: true, placeholder: '10.0.0.0/8', help: 'IPs, IP ranges or CIDR blocks.' },
  ],
  geoBlock: [
    { key: 'action', kind: 'enum', label: 'Action', required: true, options: [
      { value: 'ALLOW', label: 'ALLOW (allowlist)' },
      { value: 'DENY', label: 'DENY (blocklist)' },
    ] },
    { key: 'countries', kind: 'stringList', label: 'Countries', required: true, placeholder: 'US', help: 'ISO 3166-1 alpha-2 codes.' },
    { key: 'statusCode', kind: 'number', label: 'Status code', default: 403 },
    { key: 'message', kind: 'string', label: 'Message', default: 'Access denied from your region' },
    { key: 'allowUnknown', kind: 'tristate', label: 'Allow unknown countries', default: true, help: 'When the country cannot be resolved: allow (fail-open) or block.' },
    { key: 'addCountryHeader', kind: 'string', label: 'Country header', placeholder: 'X-Country-Code', help: 'Adds the resolved country to the upstream request.' },
  ],
  bodyLimit: [
    { key: 'limit', kind: 'string', label: 'Limit', required: true, placeholder: '10MiB', help: 'An integer with a unit, e.g. 512KB or 10MiB.' },
  ],
  userAgentBlock: [
    { key: 'userAgents', kind: 'stringList', label: 'User agents', required: true, placeholder: 'curl' },
  ],

  /* Traffic */
  rateLimit: [
    { key: 'requestsPerUnit', kind: 'number', label: 'Requests per unit', required: true },
    { key: 'unit', kind: 'enum', label: 'Unit', default: 'second', options: opts('second', 'minute', 'hour') },
    { key: 'burst', kind: 'number', label: 'Burst', default: 0, help: 'Bucket capacity is requestsPerUnit + burst.' },
    { key: 'banAfter', kind: 'number', label: 'Ban after', help: 'Ban the client after this many rejected requests.' },
    { key: 'banDuration', kind: 'string', label: 'Ban duration', default: '10m', placeholder: '10m' },
    {
      key: 'keyStrategy',
      kind: 'object',
      label: 'Client key',
      help: 'How clients are told apart. Defaults to the client IP.',
      fields: [
        { key: 'source', kind: 'enum', label: 'Source', default: 'ip', options: opts('ip', 'header', 'cookie') },
        { key: 'name', kind: 'string', label: 'Header / cookie name' },
      ],
    },
  ],
  redirect: [
    { key: 'url', kind: 'string', label: 'URL', required: true, wide: true, placeholder: 'https://example.com/new' },
    permanent,
  ],
  redirectHost: [
    { key: 'www', kind: 'enum', label: 'www prefix', options: [
      { value: 'add', label: 'add (example.com → www.example.com)' },
      { value: 'remove', label: 'remove (www.example.com → example.com)' },
    ], help: 'Set either www or host, not both.' },
    { key: 'host', kind: 'string', label: 'Canonical host', placeholder: 'example.com', help: 'A hostname, optionally with a port, not a URL.' },
    permanent,
  ],
  redirectRegex: [
    { key: 'pattern', kind: 'string', label: 'Pattern', required: true, mono: true, placeholder: '^/old/(.*)' },
    { key: 'replacement', kind: 'string', label: 'Replacement', required: true, mono: true, placeholder: '/new/$1' },
    permanent,
  ],
  redirectScheme: [
    { key: 'scheme', kind: 'enum', label: 'Scheme', required: true, options: opts('https', 'http') },
    { key: 'port', kind: 'number', label: 'Port', help: "Omitted from the URL when it is the scheme's default." },
    permanent,
  ],

  /* Transform */
  addPrefix: [
    { key: 'prefix', kind: 'string', label: 'Prefix', required: true, placeholder: '/api' },
  ],
  rewriteRegex: [
    { key: 'pattern', kind: 'string', label: 'Pattern', required: true, mono: true, placeholder: '^/api/(.*)' },
    { key: 'replacement', kind: 'string', label: 'Replacement', required: true, mono: true, placeholder: '/$1' },
  ],
  stripQuery: [
    { key: 'params', kind: 'stringList', label: 'Parameters', required: true, help: 'Query parameter names to remove.' },
    { key: 'methods', kind: 'multiEnum', label: 'Methods', options: opts(...HTTP_METHODS), help: 'Empty applies to all methods.' },
    { key: 'pathPattern', kind: 'string', label: 'Path pattern', mono: true, wide: true, help: 'Regular expression; empty applies to all paths.' },
  ],
  requestHeaders: [
    { key: 'setHeaders', kind: 'map', label: 'Set headers', keyPlaceholder: 'X-Forwarded-Proto', valuePlaceholder: 'https', help: 'Added or overridden. An empty value removes the client header.' },
    { key: 'removeHeaders', kind: 'stringList', label: 'Remove headers', help: 'Applied before Set headers.' },
  ],
  responseHeaders: [
    { key: 'setHeaders', kind: 'map', label: 'Set headers', keyPlaceholder: 'X-Frame-Options', valuePlaceholder: 'DENY', help: 'Added or overridden. An empty value removes the backend header.' },
    {
      key: 'cors',
      kind: 'object',
      label: 'CORS',
      collapsible: true,
      fields: [
        { key: 'enabled', kind: 'boolean', label: 'Enabled', wide: true },
        { key: 'origins', kind: 'stringList', label: 'Origins', placeholder: 'https://app.example.com', help: '"*" cannot be combined with other origins or with credentials.' },
        { key: 'allowMethods', kind: 'stringList', label: 'Allowed methods', options: opts(...HTTP_METHODS) },
        { key: 'allowedHeaders', kind: 'stringList', label: 'Allowed headers', options: opts('Content-Type', 'Authorization', 'X-Requested-With') },
        { key: 'exposeHeaders', kind: 'stringList', label: 'Exposed headers' },
        { key: 'maxAge', kind: 'number', label: 'Preflight max age (s)', default: 86400 },
        { key: 'allowCredentials', kind: 'boolean', label: 'Allow credentials' },
      ],
    },
    {
      key: 'setCookies',
      kind: 'objectList',
      label: 'Set cookies',
      itemNoun: 'cookie',
      itemTitleKey: 'name',
      fields: [
        { key: 'name', kind: 'string', label: 'Name', required: true },
        { key: 'value', kind: 'string', label: 'Value' },
        {
          key: 'attributes',
          kind: 'object',
          label: 'Attributes',
          fields: [
            { key: 'path', kind: 'string', label: 'Path', placeholder: '/' },
            { key: 'domain', kind: 'string', label: 'Domain' },
            { key: 'maxAge', kind: 'number', label: 'Max age (s)', help: '0 = session, -1 = delete.' },
            { key: 'sameSite', kind: 'enum', label: 'SameSite', options: opts('Strict', 'Lax', 'None') },
            { key: 'secure', kind: 'boolean', label: 'Secure' },
            { key: 'httpOnly', kind: 'boolean', label: 'HttpOnly' },
          ],
        },
      ],
    },
    { key: 'cacheControl', kind: 'string', label: 'Cache-Control', placeholder: 'public, max-age=3600' },
    { key: 'cacheStatuses', kind: 'numberList', label: 'Cache-Control statuses', placeholder: '200', help: 'Apply Cache-Control only to these status codes.' },
  ],

  /* Performance */
  httpCache: [
    { key: 'maxTtl', kind: 'number', label: 'Max TTL (s)', default: 300 },
    { key: 'maxStale', kind: 'number', label: 'Max stale (s)', default: 0 },
    { key: 'memoryLimit', kind: 'string', label: 'Memory limit', default: '64Mi', placeholder: '64Mi', help: 'Units: Ki, Mi, Gi, Ti or K, M, G, T.' },
    { key: 'cacheableStatusCodes', kind: 'numberList', label: 'Cacheable status codes', help: 'When set, only these are cached and excluded codes are ignored.' },
    { key: 'excludedResponseCodes', kind: 'stringList', label: 'Excluded response codes', placeholder: '500-599' },
    { key: 'includeQueryInKey', kind: 'boolean', label: 'Include query in key' },
    { key: 'queryParamsToCache', kind: 'stringList', label: 'Query params in key' },
    { key: 'ignoreVary', kind: 'stringList', label: 'Ignore Vary headers' },
    { key: 'cachePrivateResponses', kind: 'boolean', label: 'Cache private responses' },
    { key: 'disableCacheStatusHeader', kind: 'boolean', label: 'Disable cache status header' },
  ],
  compress: [
    { key: 'algorithms', kind: 'stringList', label: 'Algorithms', options: opts('zstd', 'br', 'gzip'), help: 'Server preference order. Default: zstd, br, gzip.' },
    { key: 'minSize', kind: 'size', label: 'Minimum size', default: '1KiB', placeholder: '1KiB', help: 'Bytes (1024) or a size with a unit (1KiB, 2KB).' },
    { key: 'upstream', kind: 'enum', label: 'Upstream encoding', default: 'passthrough', options: [
      { value: 'passthrough', label: 'passthrough (keep backend-compressed bodies)' },
      { value: 'identity', label: 'identity (ask backend for uncompressed bodies)' },
    ] },
    {
      key: 'levels',
      kind: 'object',
      label: 'Levels',
      fields: [
        { key: 'gzip', kind: 'number', label: 'gzip (1-9)', default: 5 },
        { key: 'br', kind: 'number', label: 'Brotli (1-11)', default: 2 },
        { key: 'zstd', kind: 'enum', label: 'zstd', default: 'default', options: opts('fastest', 'default', 'better', 'best') },
      ],
    },
    { key: 'includedContentTypes', kind: 'stringList', label: 'Included content types', help: 'Replaces the built-in list of compressible types.' },
    { key: 'excludedContentTypes', kind: 'stringList', label: 'Excluded content types', placeholder: 'application/pdf' },
    { key: 'excludedPaths', kind: 'stringList', label: 'Excluded paths', placeholder: '/login', help: 'Never compressed, e.g. pages reflecting user input next to a secret (BREACH).' },
  ],

  /* Observability */
  errorInterceptor: [
    { key: 'enabled', kind: 'boolean', label: 'Enabled', help: 'Must be on for anything to be intercepted.' },
    { key: 'contentType', kind: 'string', label: 'Content type', placeholder: "request's Accept header", help: 'application/json, application/xml, or anything else for plain text.' },
    {
      key: 'errors',
      kind: 'objectList',
      label: 'Errors',
      required: true,
      itemNoun: 'error',
      itemTitleKey: 'statusCode',
      fields: [
        { key: 'statusCode', kind: 'number', label: 'Status code', required: true },
        { key: 'file', kind: 'string', label: 'File', help: 'Served as text/html instead of the body.' },
        { key: 'body', kind: 'text', label: 'Body', rows: 3, wide: true },
      ],
    },
  ],
  accessLog: [
    { key: 'headers', kind: 'stringList', label: 'Headers' },
    { key: 'query', kind: 'stringList', label: 'Query parameters' },
    { key: 'cookies', kind: 'stringList', label: 'Cookies' },
  ],
}

/** Aliases the gateway accepts for the same rule. */
export const typeAliases: Record<string, string> = {
  basic: 'basicAuth',
  jwt: 'jwtAuth',
  ldap: 'ldapAuth',
}

export function canonicalType(type: string): string {
  return typeAliases[type] || type
}

/** Rule fields for a type (aliases resolved), or null for plugin / unknown types. */
export function ruleSpecFor(type: string): FieldSpec[] | null {
  return middlewareRuleSpecs[canonicalType(type)] || null
}

/** How a type treats the envelope's `paths`. */
export type PathsBehaviour = 'scoped' | 'required' | 'ignored'

const scopedTypes = new Set([
  'basicAuth', 'jwtAuth', 'oidc', 'ldapAuth', 'forwardAuth', 'access',
  'rateLimit', 'requestHeaders', 'responseHeaders', 'compress',
])

export function pathsBehaviour(type: string): PathsBehaviour {
  const t = canonicalType(type)
  if (t === 'httpCache') return 'required'
  if (scopedTypes.has(t)) return 'scoped'
  if (middlewareRuleSpecs[t]) return 'ignored'
  return 'scoped'
}

/** Starter rules for new middlewares, filled when a type is picked on an empty rule. */
export const ruleTemplates: Record<string, Record<string, unknown>> = {
  rateLimit: { unit: 'minute', requestsPerUnit: 60 },
  compress: { algorithms: ['zstd', 'br', 'gzip'] },
  errorInterceptor: { enabled: true, errors: [{ statusCode: 500 }] },
  oidc: { provider: 'custom', scopes: ['openid', 'profile', 'email'], callbackPath: '/oauth2/callback' },
  responseHeaders: { setHeaders: { 'X-Frame-Options': 'DENY', 'X-Content-Type-Options': 'nosniff' } },
}
