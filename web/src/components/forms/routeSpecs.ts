/**
 * Field specs for the Goma 1.x route sections that are plain key/value
 * objects (rendered by SpecFields). Matching, upstream and middlewares have
 * dedicated editors in RouteFormModal / BackendsEditor. Keys follow
 * internal/gomaconfig/schema.json (`route.keys`).
 */
import type { FieldSpec } from './fieldSpec'

export const MATCH_SOURCES = [
  { value: 'header', label: 'Header' },
  { value: 'cookie', label: 'Cookie' },
  { value: 'query', label: 'Query param' },
  { value: 'ip', label: 'Client IP' },
]

export const MATCH_OPERATORS = [
  { value: 'equals', label: 'equals' },
  { value: 'not_equals', label: 'not equals' },
  { value: 'contains', label: 'contains' },
  { value: 'not_contains', label: 'not contains' },
  { value: 'starts_with', label: 'starts with' },
  { value: 'ends_with', label: 'ends with' },
  { value: 'regex', label: 'regex' },
  { value: 'in', label: 'in (comma list)' },
]

export const healthCheckFields: FieldSpec[] = [
  { key: 'path', kind: 'string', label: 'Path', placeholder: '/health', help: 'Requested on every backend (or the target).' },
  { key: 'interval', kind: 'string', label: 'Interval', default: '30s', help: 'Go duration, e.g. 10s or 1m.' },
  { key: 'timeout', kind: 'string', label: 'Timeout', default: '10s' },
  { key: 'healthyStatuses', kind: 'numberList', label: 'Healthy statuses', placeholder: '200', help: 'Status codes counted as healthy. Empty: any status below 400.' },
]

export const maintenanceFields: FieldSpec[] = [
  { key: 'enabled', kind: 'boolean', label: 'Maintenance mode', help: 'Answer every request with the response below instead of forwarding it.' },
  { key: 'statusCode', kind: 'number', label: 'Status code', default: 503 },
  { key: 'message', kind: 'string', label: 'Message', default: '503 Service temporarily unavailable', wide: true },
  {
    key: 'html',
    kind: 'text',
    label: 'HTML page',
    mono: true,
    rows: 10,
    placeholder: '<!doctype html>\n<html>\n  <body><h1>Back soon</h1></body>\n</html>',
    help: 'A full HTML page served instead of the message to browsers.',
  },
]

export const tlsFields: FieldSpec[] = [
  {
    key: 'provider',
    kind: 'string',
    label: 'Certificate provider',
    placeholder: 'default provider',
    wide: true,
    options: [
      { value: 'none', label: "none: don't request a certificate" },
    ],
    help: 'A certManager provider name. Empty uses the default provider; "none" opts this route out.',
  },
  {
    key: 'certificate',
    kind: 'object',
    label: 'Custom certificate',
    collapsible: true,
    help: 'Served for the route hosts, ahead of gateway-level certificates. PEM content, a file path, or an encrypted value.',
    fields: [
      { key: 'cert', kind: 'text', label: 'Certificate', mono: true, rows: 5, placeholder: '-----BEGIN CERTIFICATE-----  or  /etc/goma/certs/site.crt' },
      { key: 'key', kind: 'text', label: 'Private key', mono: true, rows: 5, placeholder: '-----BEGIN PRIVATE KEY-----  or  /etc/goma/certs/site.key' },
    ],
  },
]

/** `security.tls`: how the gateway connects to the upstream. */
export const upstreamTlsFields: FieldSpec[] = [
  { key: 'insecureSkipVerify', kind: 'boolean', label: 'Skip upstream certificate verification', wide: true, help: 'Accept any upstream certificate. Avoid outside development.' },
  { key: 'rootCAs', kind: 'text', label: 'Root CAs', mono: true, rows: 4, placeholder: '-----BEGIN CERTIFICATE-----  or  /etc/goma/ca.pem', help: 'CA bundle trusted for the upstream: PEM, file path or base64.' },
  { key: 'clientCert', kind: 'text', label: 'Client certificate (mTLS)', mono: true, rows: 4, placeholder: '-----BEGIN CERTIFICATE-----  or  /etc/goma/client.crt' },
  { key: 'clientKey', kind: 'text', label: 'Client key (mTLS)', mono: true, rows: 4, placeholder: '-----BEGIN PRIVATE KEY-----  or  /etc/goma/client.key', help: 'mTLS is used when client certificate, key and root CAs are all set.' },
]

export const securityFields: FieldSpec[] = [
  { key: 'forwardHostHeaders', kind: 'boolean', label: 'Forward Host headers', default: true, help: "Forward the original Host header to the upstream." },
  { key: 'enableExploitProtection', kind: 'boolean', label: 'Exploit protection', help: 'Built-in protection against known exploits.' },
]

/** Every route key, for detecting keys the form does not cover. */
export const routeSchemaFields: FieldSpec[] = [
  { key: 'path', kind: 'string', label: 'Path' },
  { key: 'rewrite', kind: 'string', label: 'Rewrite' },
  { key: 'priority', kind: 'number', label: 'Priority' },
  { key: 'enabled', kind: 'boolean', label: 'Enabled' },
  { key: 'hosts', kind: 'stringList', label: 'Hosts' },
  { key: 'methods', kind: 'stringList', label: 'Methods' },
  { key: 'target', kind: 'string', label: 'Target' },
  {
    key: 'backends',
    kind: 'objectList',
    label: 'Backends',
    fields: [
      { key: 'endpoint', kind: 'string', label: 'Endpoint' },
      { key: 'weight', kind: 'number', label: 'Weight' },
      { key: 'exclusive', kind: 'boolean', label: 'Exclusive' },
      { key: 'priority', kind: 'number', label: 'Priority' },
      {
        key: 'match',
        kind: 'objectList',
        label: 'Match',
        fields: [
          { key: 'source', kind: 'enum', label: 'Source' },
          { key: 'name', kind: 'string', label: 'Name' },
          { key: 'operator', kind: 'enum', label: 'Operator' },
          { key: 'value', kind: 'string', label: 'Value' },
        ],
      },
    ],
  },
  { key: 'healthCheck', kind: 'object', label: 'Health check', fields: healthCheckFields },
  { key: 'maintenance', kind: 'object', label: 'Maintenance', fields: maintenanceFields },
  { key: 'tls', kind: 'object', label: 'TLS', fields: tlsFields },
  {
    key: 'security',
    kind: 'object',
    label: 'Security',
    fields: [...securityFields, { key: 'tls', kind: 'object', label: 'Upstream TLS', fields: upstreamTlsFields }],
  },
  { key: 'disableMetrics', kind: 'boolean', label: 'Disable metrics' },
  { key: 'middlewares', kind: 'stringList', label: 'Middlewares' },
]
