import { defineStore } from 'pinia'
import { ref } from 'vue'
import { connectConfigSSE, type ConfigEvent } from '@/api/events'
import { useNotificationStore } from '@/stores/notification'

type Listener = (evt: ConfigEvent) => void

/**
 * One config event stream for the whole dashboard. The layout connects it;
 * views subscribe for live updates. Failed gateway reloads are toasted here so
 * they show on every page.
 */
export const useEventsStore = defineStore('events', () => {
  const connected = ref(false)
  const recent = ref<ConfigEvent[]>([])
  const listeners = new Set<Listener>()
  let source: EventSource | null = null

  function dispatch(evt: ConfigEvent) {
    recent.value = [evt, ...recent.value].slice(0, 20)
    if (evt.type === 'instance_reload_failed') {
      useNotificationStore().show(evt.message || `Gateway '${evt.name}' reload failed`, 'error', 8000)
    }
    for (const fn of listeners) {
      try {
        fn(evt)
      } catch {
        // a broken listener must not stop the others
      }
    }
  }

  function connect() {
    if (source) return
    source = connectConfigSSE(dispatch)
    source.onopen = () => { connected.value = true }
    source.onerror = () => { connected.value = false }
  }

  function disconnect() {
    source?.close()
    source = null
    connected.value = false
  }

  /** Returns the unsubscribe function. */
  function subscribe(fn: Listener): () => void {
    listeners.add(fn)
    return () => listeners.delete(fn)
  }

  return { connected, recent, connect, disconnect, subscribe }
})
