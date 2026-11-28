import api from './client'

export type RepositoryAuthType = '' | 'token' | 'basic' | 'ssh'

export interface Repository {
  id: number
  name: string
  url: string
  branch: string
  authType: RepositoryAuthType
  hasAuth: boolean
  /** known_hosts lines for SSH auth; host keys are always verified. */
  knownHosts?: string
  /** Webhooks are refused until a secret is set. */
  hasWebhookSecret: boolean
  lastSyncedAt: string | null
  lastCommit: string
  status: string
  statusMessage: string
  createdAt: string
  updatedAt: string
}

export interface RepositoryCreateRequest {
  name: string
  url: string
  branch?: string
  authType?: RepositoryAuthType
  /** PAT, user:pass, or the SSH private key. Blank keeps the stored value on update. */
  authValue?: string
  /** Required for ssh. */
  knownHosts?: string
  /** Blank keeps the stored secret on update. */
  webhookSecret?: string
  /** Update only: removes the secret, disabling webhooks. */
  clearWebhookSecret?: boolean
  /** Update only: removes the stored credentials. */
  clearAuth?: boolean
}

export interface BrowseEntry {
  name: string
  isDir: boolean
  path: string
}

export interface SyncResult {
  status: string
  commit?: string
}

export function repositoryWebhookUrl(id: number): string {
  return `${window.location.origin}/api/v1/repositories/${id}/webhook`
}

export const repositoriesApi = {
  list() {
    return api.get<Repository[]>('/repositories')
  },
  get(id: number) {
    return api.get<Repository>(`/repositories/${id}`)
  },
  create(data: RepositoryCreateRequest) {
    return api.post<Repository>('/repositories', data)
  },
  update(id: number, data: Partial<RepositoryCreateRequest>) {
    return api.put<Repository>(`/repositories/${id}`, data)
  },
  delete(id: number) {
    return api.delete(`/repositories/${id}`)
  },
  sync(id: number) {
    return api.post<SyncResult>(`/repositories/${id}/sync`)
  },
  browse(id: number, path?: string) {
    const params = path ? { path } : {}
    return api.get<BrowseEntry[]>(`/repositories/${id}/browse`, { params })
  },
}
