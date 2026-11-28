/**
 * Declarative field specs for the typed config forms.
 *
 * A form is described as a list of FieldSpec and rendered by the generic,
 * recursive SpecFields component. The spec only says *what* a key is (its
 * kind, label, help, options, default); SpecFields decides how to edit it and
 * writes the value back into the config object without touching keys the spec
 * does not know, so unknown keys round-trip untouched.
 */
import type { ValidationIssue } from '@/api/routes'

export type { ValidationIssue }

export type FieldKind =
  /** Single-line text. */
  | 'string'
  /** Multi-line text (PEM, HTML, long expressions). */
  | 'text'
  /** Integer / number. Empty removes the key. */
  | 'number'
  /** A size written as a number of bytes or a string with a unit ("1KiB"). */
  | 'size'
  /** Toggle. See FieldSpec.default for how `false` is written. */
  | 'boolean'
  /** *bool in Go: unset / true / false, for keys with a non-false default. */
  | 'tristate'
  /** One value of `options`. */
  | 'enum'
  /** Unordered set of `options`, rendered as checkboxes. */
  | 'multiEnum'
  /** Ordered list of strings; `options` become quick-add suggestions. */
  | 'stringList'
  /** Ordered list of numbers. */
  | 'numberList'
  /** Open string → string map (headers, claim projections). */
  | 'map'
  /** Nested object with its own `fields`. */
  | 'object'
  /** List of objects, each with `fields`. */
  | 'objectList'

export interface FieldOption {
  value: string
  label?: string
}

export interface FieldSpec {
  /** camelCase key as written in YAML. Existing keys are matched case-insensitively. */
  key: string
  kind: FieldKind
  label: string
  help?: string
  placeholder?: string
  options?: FieldOption[]
  /**
   * The gateway's default, shown as a hint. For `boolean`, a `true` default
   * means the toggle shows on when the key is absent and `false` is written
   * explicitly; otherwise `false` removes the key.
   */
  default?: unknown
  required?: boolean
  /** Render a password-style input. */
  secret?: boolean
  /** Use a monospace font. */
  mono?: boolean
  /** Take the full row in the two-column grid (lists, maps and objects always do). */
  wide?: boolean
  /** Rows for `text`. */
  rows?: number
  /** Children of `object` / `objectList`. */
  fields?: FieldSpec[]
  /** `objectList`: key whose value titles each item. */
  itemTitleKey?: string
  /** `objectList`: noun for the add button ("user", "cookie"). */
  itemNoun?: string
  /** `object`: start collapsed when empty. */
  collapsible?: boolean
  /** `map`: column placeholders. */
  keyPlaceholder?: string
  valuePlaceholder?: string
}

/* ── Value helpers ── */

export type Obj = Record<string, unknown>

export function isObj(v: unknown): v is Obj {
  return !!v && typeof v === 'object' && !Array.isArray(v)
}

/** The key under which `key` is stored in `obj`, matched case-insensitively (Goma matches rule keys that way). */
export function findKey(obj: Obj | undefined, key: string): string {
  if (!obj) return key
  if (key in obj) return key
  const lower = key.toLowerCase()
  return Object.keys(obj).find(k => k.toLowerCase() === lower) ?? key
}

export function getField(obj: Obj | undefined, key: string): unknown {
  if (!obj) return undefined
  return obj[findKey(obj, key)]
}

/** True when a value carries no information and its key should be dropped. */
export function isEmptyValue(v: unknown): boolean {
  if (v === undefined || v === null || v === '') return true
  if (Array.isArray(v)) return v.length === 0
  if (isObj(v)) return Object.keys(v).length === 0
  return false
}

/**
 * Returns a copy of `obj` with `key` set to `value` (or removed when empty).
 * A differently-cased spelling of the key is replaced by the camelCase one.
 */
export function setField(obj: Obj | undefined, key: string, value: unknown): Obj {
  const next: Obj = { ...(obj || {}) }
  const existing = findKey(next, key)
  if (existing !== key) delete next[existing]
  if (isEmptyValue(value)) delete next[key]
  else next[key] = value
  return next
}

/* ── Issue helpers ── */

export function joinPath(prefix: string, key: string | number): string {
  if (typeof key === 'number') return `${prefix}[${key}]`
  return prefix ? `${prefix}.${key}` : key
}

function norm(p: string | undefined): string {
  return (p || '').toLowerCase()
}

/** Issues reported exactly at `path`, plus (with `items`) at its list items `path[N]`. */
export function issuesAt(issues: ValidationIssue[], path: string, items = false): ValidationIssue[] {
  const p = norm(path)
  return issues.filter(i => {
    const ip = norm(i.path)
    if (ip === p) return true
    return items && ip.startsWith(p + '[') && !/\]\./.test(ip.slice(p.length))
  })
}

/** Issues at `path` or anywhere below it. */
export function issuesUnder(issues: ValidationIssue[], path: string): ValidationIssue[] {
  const p = norm(path)
  if (!p) return issues
  return issues.filter(i => {
    const ip = norm(i.path)
    return ip === p || ip.startsWith(p + '.') || ip.startsWith(p + '[')
  })
}

/**
 * Keys present in `obj` that no spec describes, as dotted paths. Nested objects
 * with their own `fields` are checked too; open maps are not.
 */
export function unknownKeys(fields: FieldSpec[], obj: unknown, prefix = ''): string[] {
  if (!isObj(obj)) return []
  const out: string[] = []
  const byKey = new Map(fields.map(f => [f.key.toLowerCase(), f]))
  for (const [k, v] of Object.entries(obj)) {
    const spec = byKey.get(k.toLowerCase())
    const path = joinPath(prefix, k)
    if (!spec) {
      out.push(path)
      continue
    }
    if (spec.kind === 'object' && spec.fields) out.push(...unknownKeys(spec.fields, v, path))
    if (spec.kind === 'objectList' && spec.fields && Array.isArray(v)) {
      v.forEach((item, i) => out.push(...unknownKeys(spec.fields!, item, joinPath(path, i))))
    }
  }
  return out
}

/** Deep clone of plain JSON data. */
export function clone<T>(v: T): T {
  return v === undefined ? v : JSON.parse(JSON.stringify(v))
}
