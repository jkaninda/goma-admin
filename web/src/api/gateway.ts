import api from './client'
import type { ConfigIssue } from './instances'

export interface GatewayConfigResponse {
  instanceId: number
  gatewayVersion: string
  /** False when nothing is stored and the response is the starter template. */
  stored: boolean
  config: Record<string, unknown>
  yaml: string
  issues: ConfigIssue[] | null
  /** The gateway reads gateway-level config only at startup. */
  restartRequired: boolean
}

export interface SigningStatus {
  enabled: boolean
  publicKey?: string
  binary: string
  binaryVersion?: string
  error?: string
}

export const gatewayApi = {
  /** The stored goma.yml, or the starter template when nothing is stored. */
  getConfig(instanceId: number) {
    return api.get<GatewayConfigResponse>(`/instances/${instanceId}/gateway-config`)
  },
  /** Validates (400 on any issue) and stores. Admin only. */
  saveConfig(instanceId: number, yaml: string) {
    return api.put<GatewayConfigResponse>(`/instances/${instanceId}/gateway-config`, { yaml })
  },
  /** Removes the stored config so the template is served again. Admin only. */
  resetConfig(instanceId: number) {
    return api.delete(`/instances/${instanceId}/gateway-config`)
  },
  template(instanceId: number) {
    return api.get<GatewayConfigResponse>(`/instances/${instanceId}/gateway-config/template`)
  },
  download(instanceId: number) {
    return api.get<string>(`/instances/${instanceId}/gateway-config/download`, {
      responseType: 'text',
      headers: { Accept: 'application/yaml' },
    })
  },
  /** Provider bundle signing status and public key. Admin only. */
  signing() {
    return api.get<SigningStatus>('/gateway/signing')
  },
}
