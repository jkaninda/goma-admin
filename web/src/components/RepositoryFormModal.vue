<template>
  <Modal :show="show" :title="repository ? 'Edit Repository' : 'Add Repository'" @close="$emit('close')">
    <form @submit.prevent="handleSubmit">
      <div class="modal-body repo-form">
        <div v-if="!auth.isAdmin" class="notice notice-warning repo-notice">
          Adding and editing repositories needs the admin role. Saving will be refused.
        </div>

        <div class="form-group">
          <label class="form-label" for="rf-name">Name</label>
          <input id="rf-name" v-model="form.name" class="form-input" required minlength="2" placeholder="gateway-configs" />
        </div>
        <div class="form-group">
          <label class="form-label" for="rf-url">Git URL</label>
          <input id="rf-url" v-model="form.url" class="form-input" required :placeholder="form.authType === 'ssh' ? 'git@github.com:org/configs.git' : 'https://github.com/org/configs.git'" />
          <span v-if="urlMismatch" class="form-hint repo-warn">{{ urlMismatch }}</span>
        </div>
        <div class="form-group">
          <label class="form-label" for="rf-branch">Branch</label>
          <input id="rf-branch" v-model="form.branch" class="form-input" placeholder="main" />
        </div>

        <div class="form-section-divider">
          <span class="form-section-title">Authentication</span>
        </div>
        <div class="form-group">
          <label class="form-label" for="rf-auth-type">Auth Type</label>
          <select id="rf-auth-type" v-model="form.authType" class="form-select">
            <option value="">None (public)</option>
            <option value="token">Personal Access Token</option>
            <option value="basic">Basic Auth</option>
            <option value="ssh">SSH Key</option>
          </select>
          <span v-if="typeChanged && repository?.hasAuth" class="form-hint repo-warn">
            The stored credentials belong to the previous auth type. Enter new ones.
          </span>
        </div>
        <template v-if="form.authType">
          <div class="form-group">
            <label class="form-label" for="rf-auth-value">{{ authLabel }}</label>
            <textarea
              v-if="form.authType === 'ssh'"
              id="rf-auth-value"
              v-model="form.authValue"
              class="form-textarea"
              rows="5"
              spellcheck="false"
              autocomplete="off"
              :placeholder="keepAuth ? 'Stored. Leave blank to keep it.' : '-----BEGIN OPENSSH PRIVATE KEY-----\n...\n-----END OPENSSH PRIVATE KEY-----'"
            ></textarea>
            <input
              v-else
              id="rf-auth-value"
              v-model="form.authValue"
              class="form-input"
              type="password"
              autocomplete="new-password"
              :placeholder="keepAuth ? 'Stored. Leave blank to keep it.' : (form.authType === 'basic' ? 'user:password' : 'token')"
            />
            <span v-if="form.authType === 'ssh'" class="form-hint">An unencrypted private key with read access to the repository, e.g. a deploy key.</span>
            <span v-if="authMissing" class="form-error">Credentials are required for this auth type.</span>
          </div>
          <div v-if="form.authType === 'ssh'" class="form-group">
            <label class="form-label" for="rf-known-hosts">known_hosts</label>
            <textarea
              id="rf-known-hosts"
              v-model="form.knownHosts"
              class="form-textarea"
              rows="4"
              spellcheck="false"
              placeholder="github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
            ></textarea>
            <span class="form-hint">
              Required: host keys are always verified. Get them with <code class="inline-code">ssh-keyscan {{ sshHost || '&lt;host&gt;' }}</code>
              and check them against the provider's published fingerprints.
            </span>
            <span v-if="knownHostsMissing" class="form-error">known_hosts is required for SSH.</span>
          </div>
        </template>

        <div class="form-section-divider">
          <span class="form-section-title">Push Webhook</span>
        </div>
        <SecretField
          id="rf-webhook-secret"
          v-model="form.webhookSecret"
          v-model:clear="form.clearWebhookSecret"
          label="Webhook Secret"
          :stored="!!repository?.hasWebhookSecret"
          placeholder="A long random string"
          hint="Webhooks are refused until a secret is set. Use the same value in the git provider's webhook settings."
        />
        <button type="button" class="btn btn-secondary btn-sm repo-gen" :disabled="form.clearWebhookSecret" @click="generateSecret">
          Generate a secret
        </button>
        <div v-if="generated" class="notice notice-info repo-generated">
          Copy this secret now, it is not shown again after saving:
          <code class="repo-secret">{{ form.webhookSecret }}</code>
          <button type="button" class="btn btn-ghost btn-sm" @click="copy(form.webhookSecret)">Copy</button>
        </div>

        <div v-if="submitError" class="form-error">{{ submitError }}</div>
      </div>
      <div class="modal-footer">
        <button type="button" class="btn btn-secondary" @click="$emit('close')">Cancel</button>
        <button type="submit" class="btn btn-primary" :disabled="saving">
          {{ saving ? 'Saving...' : (repository ? 'Update' : 'Add') }}
        </button>
      </div>
    </form>
  </Modal>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import Modal from '@/components/Modal.vue'
import SecretField from '@/components/SecretField.vue'
import { repositoriesApi, type Repository, type RepositoryAuthType, type RepositoryCreateRequest } from '@/api/repositories'
import { apiErrorMessage } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notification'
import { copyToClipboard } from '@/utils/format'

const props = defineProps<{ show: boolean; repository: Repository | null }>()
const emit = defineEmits<{ close: []; saved: [repository: Repository] }>()

const auth = useAuthStore()
const notify = useNotificationStore()
const saving = ref(false)
const submitError = ref('')
const generated = ref(false)

interface FormState {
  name: string
  url: string
  branch: string
  authType: RepositoryAuthType
  authValue: string
  knownHosts: string
  webhookSecret: string
  clearWebhookSecret: boolean
}

function blank(): FormState {
  return { name: '', url: '', branch: 'main', authType: '', authValue: '', knownHosts: '', webhookSecret: '', clearWebhookSecret: false }
}

const form = reactive<FormState>(blank())

watch(
  () => [props.show, props.repository] as const,
  ([show]) => {
    if (!show) return
    Object.assign(form, blank())
    submitError.value = ''
    generated.value = false
    const r = props.repository
    if (r) {
      Object.assign(form, { name: r.name, url: r.url, branch: r.branch || 'main', authType: r.authType || '', knownHosts: r.knownHosts || '' })
    }
  },
  { immediate: true }
)

const typeChanged = computed(() => !!props.repository && form.authType !== (props.repository.authType || ''))
/** Blank credentials keep the stored ones, unless the auth type changed. */
const keepAuth = computed(() => !!props.repository?.hasAuth && !typeChanged.value)
const authMissing = computed(() => !!form.authType && !form.authValue.trim() && !keepAuth.value)
const knownHostsMissing = computed(() => form.authType === 'ssh' && !form.knownHosts.trim())

const authLabel = computed(() => ({ token: 'Token', basic: 'Credentials', ssh: 'Private Key', '': '' })[form.authType])

const sshHost = computed(() => {
  const m = form.url.match(/^(?:ssh:\/\/)?(?:[^@/]+@)?([^:/]+)/)
  return m && !/^https?$/.test(m[1]) ? m[1] : ''
})

const urlMismatch = computed(() => {
  const isHttp = /^https?:\/\//.test(form.url)
  if (form.authType === 'ssh' && isHttp) return 'SSH auth needs an SSH URL, e.g. git@host:org/repo.git.'
  if ((form.authType === 'token' || form.authType === 'basic') && form.url && !isHttp) return 'Token and basic auth need an https:// URL.'
  return ''
})

function generateSecret() {
  const bytes = new Uint8Array(32)
  crypto.getRandomValues(bytes)
  form.webhookSecret = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  generated.value = true
}

async function copy(text: string) {
  if (await copyToClipboard(text)) notify.success('Copied to clipboard')
}

function payload(): RepositoryCreateRequest {
  const body: RepositoryCreateRequest = { name: form.name, url: form.url, branch: form.branch, authType: form.authType }
  if (form.authType && form.authValue.trim()) body.authValue = form.authValue
  if (form.authType === 'ssh') body.knownHosts = form.knownHosts.trim()
  if (form.clearWebhookSecret) body.clearWebhookSecret = true
  // Credentials for another auth type are never kept.
  if (typeChanged.value && !body.authValue) body.clearAuth = true
  else if (form.webhookSecret) body.webhookSecret = form.webhookSecret
  return body
}

async function handleSubmit() {
  submitError.value = ''
  if (authMissing.value || knownHostsMissing.value) {
    submitError.value = 'Fix the highlighted fields first.'
    return
  }
  saving.value = true
  try {
    const res = props.repository
      ? await repositoriesApi.update(props.repository.id, payload())
      : await repositoriesApi.create(payload())
    notify.success(props.repository ? 'Repository updated' : 'Repository added')
    emit('saved', res.data)
  } catch (err) {
    submitError.value = apiErrorMessage(err, 'Failed to save repository')
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.repo-form .form-group {
  margin-bottom: 14px;
}

.repo-notice {
  margin-bottom: 14px;
}

.form-section-divider {
  padding-top: 12px;
  margin-bottom: 10px;
  border-top: 1px solid var(--border-secondary);
}

.form-section-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-muted);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.form-hint {
  display: block;
  font-size: 11px;
  color: var(--text-muted);
  margin-top: 2px;
  line-height: 1.5;
}

.repo-warn {
  color: var(--warning-600);
}

.repo-gen {
  margin-top: -6px;
}

.repo-generated {
  margin-top: 10px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.repo-secret {
  word-break: break-all;
}
</style>
