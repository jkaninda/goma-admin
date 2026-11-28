<template>
  <div class="card">
    <div class="card-header">
      <h2>1.x Compatibility</h2>
      <button class="btn btn-secondary btn-sm" :disabled="loading" @click="load">
        {{ loading ? 'Checking...' : 'Re-check' }}
      </button>
    </div>
    <div class="card-body">
      <div v-if="loading && !report" class="compat-center"><div class="spinner"></div></div>
      <div v-else-if="error" class="notice notice-danger">{{ error }}</div>

      <template v-else-if="report">
        <div class="compat-summary">
          <span v-if="clean" class="badge badge-success">Compatible</span>
          <template v-else>
            <span v-if="report.summary.withErrors" class="badge badge-danger">{{ report.summary.withErrors }} with errors</span>
            <span v-if="report.summary.withWarnings" class="badge badge-warning">{{ report.summary.withWarnings }} with warnings</span>
          </template>
          <span class="compat-meta">
            {{ report.summary.checked }} resources checked against Goma Gateway {{ report.gatewayVersion }}
          </span>
        </div>

        <p v-if="clean" class="compat-ok">Every route and middleware uses 1.x keys.</p>

        <template v-else>
          <div class="notice compat-note">
            Nothing is migrated automatically. Open each resource below and replace the keys as the message says.
            <strong>Errors</strong> are config the gateway rejects or drops (a route may answer 503);
            <strong>warnings</strong> are keys it ignores.
          </div>

          <div v-for="group in groups" :key="group.kind" class="compat-group">
            <div class="panel-subtitle">{{ group.label }} ({{ group.items.length }})</div>
            <div v-for="item in group.items" :key="item.id" class="compat-item">
              <div class="compat-item-head">
                <router-link :to="`/${group.kind}/${item.id}`" class="compat-link">{{ item.name }}</router-link>
                <span v-if="item.type" class="badge badge-info">{{ item.type }}</span>
                <span :class="['badge', hasErrors(item.issues) ? 'badge-danger' : 'badge-warning']">
                  {{ item.issues.length }} {{ item.issues.length === 1 ? 'issue' : 'issues' }}
                </span>
                <router-link :to="`/${group.kind}/${item.id}`" class="btn btn-secondary btn-sm compat-fix">Fix</router-link>
              </div>
              <div class="issue-list">
                <div v-for="(issue, i) in item.issues" :key="i" class="issue">
                  <span :class="['badge', issue.severity === 'error' ? 'badge-danger' : 'badge-warning']">{{ issue.severity }}</span>
                  <span>
                    <span v-if="issue.path" class="issue-path">{{ issue.path }}</span><span v-if="issue.path">: </span>{{ issue.message }}
                  </span>
                </div>
              </div>
            </div>
          </div>
        </template>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { instancesApi, type CompatibilityReport, type ConfigIssue } from '@/api/instances'
import { apiErrorMessage } from '@/api/errors'

const props = defineProps<{ instanceId: number; refreshKey?: number }>()

const report = ref<CompatibilityReport | null>(null)
const loading = ref(false)
const error = ref('')

const clean = computed(() => !!report.value && !report.value.summary.withErrors && !report.value.summary.withWarnings)

const groups = computed(() =>
  [
    { kind: 'routes', label: 'Routes', items: report.value?.routes || [] },
    { kind: 'middlewares', label: 'Middlewares', items: report.value?.middlewares || [] },
  ].filter((g) => g.items.length)
)

function hasErrors(issues: ConfigIssue[]): boolean {
  return issues.some((i) => i.severity === 'error')
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await instancesApi.compatibility(props.instanceId)
    report.value = res.data
  } catch (err) {
    error.value = apiErrorMessage(err, 'Compatibility check failed')
  } finally {
    loading.value = false
  }
}

onMounted(load)
watch(() => [props.instanceId, props.refreshKey], load)
</script>

<style scoped>
.compat-center {
  display: flex;
  justify-content: center;
  padding: 16px;
}

.compat-summary {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.compat-meta {
  font-size: 12px;
  color: var(--text-muted);
}

.compat-ok {
  margin-top: 10px;
  font-size: 13px;
  color: var(--text-secondary);
}

.compat-note {
  margin: 14px 0;
}

.compat-group + .compat-group {
  margin-top: 18px;
}

.compat-item {
  padding: 12px 14px;
  border: 1px solid var(--border-primary);
  border-radius: var(--radius);
  margin-bottom: 8px;
}

.compat-item-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.compat-link {
  font-weight: 600;
  font-size: 14px;
}

.compat-fix {
  margin-left: auto;
}
</style>
