<template>
  <div class="card">
    <div class="card-header">
      <h2>Push Webhook</h2>
      <span :class="['badge', repository.hasWebhookSecret ? 'badge-success' : 'badge-neutral']">
        {{ repository.hasWebhookSecret ? 'Secret set' : 'Disabled' }}
      </span>
    </div>
    <div class="card-body">
      <div v-if="!repository.hasWebhookSecret" class="notice notice-warning wh-gap">
        Webhooks are refused until a webhook secret is set. Edit the repository to add one.
      </div>

      <div class="wh-label">Payload URL</div>
      <div class="wh-url">
        <code class="code-block wh-code">{{ url }}</code>
        <button class="btn btn-secondary btn-sm" @click="copy">Copy</button>
      </div>
      <p class="wh-hint">Method <code class="inline-code">POST</code>, content type <code class="inline-code">application/json</code>, push events only.</p>

      <div class="wh-label">Configure the secret</div>
      <table class="panel-table wh-table">
        <thead>
          <tr>
            <th>Provider</th>
            <th>Where</th>
            <th>Header Admin checks</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>GitHub</td>
            <td>Webhook <em>Secret</em> field</td>
            <td class="text-mono">X-Hub-Signature-256</td>
          </tr>
          <tr>
            <td>Gitea / Forgejo</td>
            <td>Webhook <em>Secret</em> field</td>
            <td class="text-mono">X-Gitea-Signature</td>
          </tr>
          <tr>
            <td>GitLab</td>
            <td>Webhook <em>Secret token</em> field</td>
            <td class="text-mono">X-Gitlab-Token</td>
          </tr>
          <tr>
            <td>Anything else</td>
            <td>Send the secret as a header</td>
            <td class="text-mono">X-Goma-Webhook-Token</td>
          </tr>
        </tbody>
      </table>
      <p class="wh-hint">
        GitHub and Gitea sign the body with the secret (HMAC-SHA256); GitLab and the generic header send it as is.
        Instances linked to this repository with <em>Auto-sync on push</em> import their configs on each push.
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { repositoryWebhookUrl, type Repository } from '@/api/repositories'
import { useNotificationStore } from '@/stores/notification'
import { copyToClipboard } from '@/utils/format'

const props = defineProps<{ repository: Repository }>()
const notify = useNotificationStore()
const url = computed(() => repositoryWebhookUrl(props.repository.id))

async function copy() {
  if (await copyToClipboard(url.value)) notify.success('Webhook URL copied')
  else notify.error('Could not copy to the clipboard')
}
</script>

<style scoped>
.wh-gap {
  margin-bottom: 16px;
}

.wh-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-muted);
  text-transform: uppercase;
  letter-spacing: 0.04em;
  margin: 16px 0 6px;
}

.wh-label:first-of-type {
  margin-top: 0;
}

.wh-url {
  display: flex;
  gap: 8px;
  align-items: center;
}

.wh-code {
  flex: 1;
  min-width: 0;
  padding: 8px 12px;
  font-size: 12px;
  word-break: break-all;
  white-space: normal;
}

.wh-hint {
  font-size: 12px;
  color: var(--text-muted);
  margin-top: 8px;
  line-height: 1.6;
}

.wh-table td {
  font-size: 13px;
}
</style>
