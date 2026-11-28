<template>
  <div>
    <div class="page-header">
      <h1>Repositories</h1>
      <button class="btn btn-primary" :disabled="!auth.isAdmin" :title="auth.isAdmin ? '' : 'Needs the admin role'" @click="showCreate = true">
        <svg width="16" height="16" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4v16m8-8H4" />
        </svg>
        Add Repository
      </button>
    </div>

    <div v-if="loading" class="loading-page">
      <div class="spinner"></div>
    </div>

    <div v-else-if="repos.length === 0" class="card">
      <div class="empty-state">
        <svg width="48" height="48" fill="none" stroke="currentColor" viewBox="0 0 24 24" style="margin: 0 auto 12px;">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M9 19c-5 1.5-5-2.5-7-3m14 6v-3.87a3.37 3.37 0 0 0-.94-2.61c3.14-.35 6.44-1.54 6.44-7A5.44 5.44 0 0 0 20 4.77 5.07 5.07 0 0 0 19.91 1S18.73.65 16 2.48a13.38 13.38 0 0 0-7 0C6.27.65 5.09 1 5.09 1A5.07 5.07 0 0 0 5 4.77a5.44 5.44 0 0 0-1.5 3.78c0 5.42 3.3 6.61 6.44 7A3.37 3.37 0 0 0 9 18.13V22" />
        </svg>
        <h3>No repositories</h3>
        <p>Add a git repository to sync gateway configs from.</p>
        <button class="btn btn-primary" :disabled="!auth.isAdmin" @click="showCreate = true">Add Repository</button>
        <p v-if="!auth.isAdmin" class="text-muted text-sm">Adding repositories needs the admin role.</p>
      </div>
    </div>

    <template v-else>
      <div class="card">
        <div class="card-body" style="padding: 0">
          <div class="table-wrapper">
            <table class="data-table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th>URL</th>
                  <th>Branch</th>
                  <th>Auth</th>
                  <th>Status</th>
                  <th>Last Sync</th>
                  <th>Commit</th>
                  <th>Webhook</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="repo in repos" :key="repo.id">
                  <td>
                    <router-link :to="`/repositories/${repo.id}`" class="link-primary">{{ repo.name }}</router-link>
                  </td>
                  <td class="text-mono text-muted" style="max-width: 300px; overflow: hidden; text-overflow: ellipsis;">{{ repo.url }}</td>
                  <td>{{ repo.branch }}</td>
                  <td>
                    <span v-if="repo.authType" class="badge badge-neutral">{{ authLabel(repo.authType) }}</span>
                    <span v-else class="text-muted text-sm">public</span>
                  </td>
                  <td>
                    <span :class="['badge', statusBadge(repo.status)]" :title="repo.statusMessage || ''">{{ repo.status }}</span>
                  </td>
                  <td class="text-muted">{{ repo.lastSyncedAt ? relativeTime(repo.lastSyncedAt) : 'Never' }}</td>
                  <td class="text-mono">{{ repo.lastCommit || '-' }}</td>
                  <td>
                    <span :class="['badge', repo.hasWebhookSecret ? 'badge-success' : 'badge-neutral']">
                      {{ repo.hasWebhookSecret ? 'on' : 'off' }}
                    </span>
                  </td>
                  <td>
                    <div style="display: flex; gap: 6px; justify-content: flex-end;">
                      <button class="btn btn-secondary btn-sm" :disabled="syncing === repo.id || !auth.canWrite" @click="syncRepo(repo)">
                        {{ syncing === repo.id ? 'Syncing...' : 'Sync' }}
                      </button>
                      <button v-if="auth.isAdmin" class="btn btn-secondary btn-sm" @click="editing = repo">Edit</button>
                      <button v-if="auth.isAdmin" class="btn btn-danger btn-sm" @click="deleteRepo(repo)">Delete</button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </template>

    <RepositoryFormModal
      :show="showCreate || !!editing"
      :repository="editing"
      @close="closeModal"
      @saved="onSaved"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { repositoriesApi, type Repository } from '@/api/repositories'
import { apiErrorMessage } from '@/api/errors'
import { useConfirm } from '@/composables/useConfirm'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notification'
import { relativeTime } from '@/utils/format'
import RepositoryFormModal from '@/components/RepositoryFormModal.vue'

const { confirm } = useConfirm()
const auth = useAuthStore()
const notify = useNotificationStore()
const router = useRouter()

const loading = ref(true)
const syncing = ref<number | null>(null)
const repos = ref<Repository[]>([])
const showCreate = ref(false)
const editing = ref<Repository | null>(null)

function closeModal() {
  showCreate.value = false
  editing.value = null
}

async function onSaved(repo: Repository) {
  const created = showCreate.value
  closeModal()
  if (created) {
    // The detail page has the webhook setup steps.
    router.push(`/repositories/${repo.id}`)
    return
  }
  await fetchRepos()
}

function authLabel(t: string): string {
  return ({ token: 'token', basic: 'basic', ssh: 'ssh' } as Record<string, string>)[t] || t
}

async function syncRepo(repo: Repository) {
  syncing.value = repo.id
  try {
    await repositoriesApi.sync(repo.id)
    notify.success(`Synced ${repo.name}`)
    await fetchRepos()
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Sync failed', 'user'))
    await fetchRepos()
  } finally {
    syncing.value = null
  }
}

async function deleteRepo(repo: Repository) {
  const confirmed = await confirm({
    title: 'Delete Repository',
    message: `Are you sure you want to delete "${repo.name}"? The local clone will be removed.`,
    confirmText: 'Delete',
    variant: 'danger',
  })
  if (!confirmed) return
  try {
    await repositoriesApi.delete(repo.id)
    notify.success('Repository deleted')
    await fetchRepos()
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Failed to delete repository'))
  }
}

function statusBadge(status: string): string {
  const map: Record<string, string> = {
    synced: 'badge-success',
    error: 'badge-danger',
    pending: 'badge-warning',
  }
  return map[status] || 'badge-neutral'
}

async function fetchRepos() {
  loading.value = repos.value.length === 0
  try {
    const res = await repositoriesApi.list()
    repos.value = res.data
  } catch (err) {
    notify.error(apiErrorMessage(err, 'Failed to load repositories'))
  } finally {
    loading.value = false
  }
}

onMounted(fetchRepos)
</script>
