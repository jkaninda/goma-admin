import { ref, watch, onBeforeUnmount } from 'vue'
import type { AxiosResponse } from 'axios'
import type { ValidationIssue, ValidationResult } from '@/api/routes'

/**
 * Debounced live validation against the admin's /validate endpoints.
 *
 * `source` returns the payload to check, or null when there is nothing valid
 * to send (modal closed, YAML that does not parse). Responses that arrive out
 * of order are discarded. If the endpoint itself fails (older backend, network)
 * the form keeps working: `unavailable` is set and no issues are reported, so
 * the server's create/update check remains the final word.
 */
export function useLiveValidation<T>(
  source: () => T | null,
  run: (payload: T, signal: AbortSignal) => Promise<AxiosResponse<ValidationResult>>,
  delay = 400
) {
  const issues = ref<ValidationIssue[]>([])
  const gatewayVersion = ref('')
  const validating = ref(false)
  const unavailable = ref(false)
  /** True once a result for the current payload has arrived. */
  const checked = ref(false)

  let timer: ReturnType<typeof setTimeout> | null = null
  let controller: AbortController | null = null
  let seq = 0
  let pending: Promise<void> | null = null

  async function validateNow(): Promise<void> {
    if (timer) {
      clearTimeout(timer)
      timer = null
    }
    const payload = source()
    if (payload === null) {
      validating.value = false
      return
    }
    controller?.abort()
    controller = new AbortController()
    const mine = ++seq
    validating.value = true
    try {
      const res = await run(payload, controller.signal)
      if (mine !== seq) return
      issues.value = Array.isArray(res.data?.issues) ? res.data.issues : []
      gatewayVersion.value = res.data?.gatewayVersion || ''
      unavailable.value = false
      checked.value = true
    } catch (e: any) {
      if (mine !== seq || e?.code === 'ERR_CANCELED' || e?.name === 'CanceledError') return
      const data = e?.response?.data
      if (data && Array.isArray(data.issues)) {
        issues.value = data.issues
        checked.value = true
      } else {
        issues.value = []
        unavailable.value = true
        checked.value = false
      }
    } finally {
      if (mine === seq) validating.value = false
    }
  }

  function schedule() {
    checked.value = false
    if (timer) clearTimeout(timer)
    if (source() === null) return
    validating.value = true
    timer = setTimeout(() => {
      pending = validateNow()
    }, delay)
  }

  /** Validate immediately (e.g. on submit) and wait for the result. */
  async function flush(): Promise<void> {
    if (timer || !checked.value) {
      pending = validateNow()
    }
    await pending
  }

  function reset() {
    if (timer) clearTimeout(timer)
    timer = null
    controller?.abort()
    seq++
    issues.value = []
    gatewayVersion.value = ''
    validating.value = false
    unavailable.value = false
    checked.value = false
  }

  watch(() => JSON.stringify(source()), schedule)

  onBeforeUnmount(reset)

  return { issues, gatewayVersion, validating, unavailable, checked, flush, reset, validateNow }
}
