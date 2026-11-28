export type ConfigEventType =
  | 'route_created' | 'route_updated' | 'route_deleted'
  | 'middleware_created' | 'middleware_updated' | 'middleware_deleted'
  | 'instance_created' | 'instance_updated' | 'instance_deleted'
  | 'config_imported' | 'config_copied' | 'config_synced_from_repo'
  | 'instance_reloaded' | 'instance_reload_failed'

export interface ConfigEvent {
  type: ConfigEventType | string
  resource: string
  resourceId?: number
  instanceId?: number
  name?: string
  message: string
  timestamp: string
}

export const CONFIG_EVENT_TYPES: ConfigEventType[] = [
  'route_created', 'route_updated', 'route_deleted',
  'middleware_created', 'middleware_updated', 'middleware_deleted',
  'instance_created', 'instance_updated', 'instance_deleted',
  'config_imported', 'config_copied', 'config_synced_from_repo',
  'instance_reloaded', 'instance_reload_failed',
]

/** Reload outcomes, sent after every manual or automatic (debounced) reload. */
export const RELOAD_EVENT_TYPES: string[] = ['instance_reloaded', 'instance_reload_failed']

/**
 * Opens a stream of config events. Prefer the shared connection in
 * `stores/events.ts`, which every view can subscribe to.
 */
export function connectConfigSSE(onEvent: (evt: ConfigEvent) => void): EventSource {
  const token = localStorage.getItem('access_token')
  const url = `/api/v1/events${token ? `?token=${encodeURIComponent(token)}` : ''}`
  const es = new EventSource(url)

  for (const type of CONFIG_EVENT_TYPES) {
    es.addEventListener(type, (e) => {
      try {
        onEvent(JSON.parse((e as MessageEvent).data))
      } catch {
        // ignore malformed events
      }
    })
  }

  return es
}
