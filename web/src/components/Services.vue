<template>
  <div class="space-y-4">
    <p v-if="error" role="alert" class="card border-red-500/50 text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    <p v-if="notice" role="status" class="card text-sm">{{ notice }}</p>

    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <article class="card p-3">
        <p class="stat-label">Total</p>
        <p class="text-xl font-semibold">{{ summary.total }}</p>
      </article>
      <article class="card p-3">
        <p class="stat-label">Running</p>
        <p class="text-xl font-semibold text-green-600 dark:text-green-400">{{ summary.running }}</p>
      </article>
      <article class="card p-3">
        <p class="stat-label">Failed</p>
        <p class="text-xl font-semibold text-red-600 dark:text-red-400">{{ summary.failed }}</p>
      </article>
      <article class="card p-3">
        <p class="stat-label">Autoboot Enabled</p>
        <p class="text-xl font-semibold">{{ summary.enabled }}</p>
      </article>
    </div>

    <div class="card flex flex-wrap items-center gap-2">
      <input v-model.trim="search" class="field min-w-0 flex-1" placeholder="Search services" spellcheck="false" />
      <select v-model="statusFilter" class="field w-44">
        <option value="all">All states</option>
        <option value="active">Running</option>
        <option value="failed">Failed</option>
        <option value="inactive">Inactive</option>
      </select>
      <button type="button" class="btn" :disabled="loading || !!busy" @click="load">
        <Icon name="refresh-cw" :size="16" /> Refresh
      </button>
    </div>

    <div class="card overflow-x-auto p-0">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-border text-muted-foreground">
          <tr>
            <th class="px-4 py-2 font-medium">Service</th>
            <th class="px-4 py-2 font-medium">State</th>
            <th class="hidden px-4 py-2 font-medium lg:table-cell">Description</th>
            <th class="px-4 py-2 font-medium">Autoboot</th>
            <th class="px-4 py-2"><span class="sr-only">Actions</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading">
            <td colspan="5" class="px-4 py-6 text-center text-muted-foreground">Loading...</td>
          </tr>
          <tr v-else-if="!filtered.length">
            <td colspan="5" class="px-4 py-6 text-center text-muted-foreground">No services match your filters.</td>
          </tr>
          <tr v-for="svc in filtered" :key="svc.name" class="border-b border-border/50 last:border-0">
            <td class="px-4 py-2 font-mono text-xs">{{ svc.name }}</td>
            <td class="px-4 py-2">
              <span :class="stateClass(svc)">{{ svc.active_state }} / {{ svc.sub_state }}</span>
            </td>
            <td class="hidden max-w-md truncate px-4 py-2 text-muted-foreground lg:table-cell" :title="svc.description">{{ svc.description || '-' }}</td>
            <td class="px-4 py-2">
              <button
                type="button"
                class="btn"
                :disabled="!svc.can_toggle_autoboot || !!busy || !canManage"
                :title="autobootTitle(svc)"
                @click="toggleAutoboot(svc)"
              >
                {{ svc.unit_file_state === 'enabled' ? 'Disable' : 'Enable' }}
              </button>
            </td>
            <td class="px-4 py-2">
              <div class="flex flex-wrap justify-end gap-1">
                <button type="button" class="icon-btn" :disabled="!!busy || !canManage" title="Start" @click="serviceAction(svc, 'start')">
                  <Icon name="play" :size="16" />
                </button>
                <button type="button" class="icon-btn" :disabled="!!busy || !canManage" title="Stop" @click="serviceAction(svc, 'stop')">
                  <Icon name="square" :size="16" />
                </button>
                <button type="button" class="icon-btn" :disabled="!!busy || !canManage" title="Restart" @click="serviceAction(svc, 'restart')">
                  <Icon name="rotate-cw" :size="16" />
                </button>
                <button type="button" class="icon-btn" :disabled="!!busy" title="Logs" @click="showLogs(svc)">
                  <Icon name="file-text" :size="16" />
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="logsService" class="card space-y-2">
      <div class="flex items-center justify-between">
        <p class="stat-label">Logs: {{ logsService }}</p>
        <button type="button" class="icon-btn" aria-label="Dismiss logs" @click="logsService = ''; logsText = ''">
          <Icon name="x" :size="16" />
        </button>
      </div>
      <pre class="max-h-96 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted p-3 text-xs">{{ logsText || 'Loading logs...' }}</pre>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import axios from 'axios'
import Icon from './Icon.vue'
import { useAuthStore } from '../store/auth'

const auth = useAuthStore()
const canManage = computed(() => !!auth.user?.reboot)

const services = ref([])
const loading = ref(false)
const busy = ref('')
const error = ref('')
const notice = ref('')
const search = ref('')
const statusFilter = ref('all')
const logsService = ref('')
const logsText = ref('')

const errMsg = (e, fallback) => e.response?.data?.error || e.message || fallback

const filtered = computed(() => {
  const q = search.value.toLowerCase()
  return services.value.filter((svc) => {
    if (q && !svc.name.toLowerCase().includes(q) && !(svc.description || '').toLowerCase().includes(q)) return false
    if (statusFilter.value === 'active') return svc.active_state === 'active'
    if (statusFilter.value === 'failed') return svc.active_state === 'failed' || svc.sub_state === 'failed'
    if (statusFilter.value === 'inactive') return svc.active_state !== 'active'
    return true
  })
})

const summary = computed(() => ({
  total: services.value.length,
  running: services.value.filter((s) => s.active_state === 'active').length,
  failed: services.value.filter((s) => s.active_state === 'failed' || s.sub_state === 'failed').length,
  enabled: services.value.filter((s) => s.unit_file_state === 'enabled').length,
}))

function stateClass(svc) {
  if (svc.active_state === 'active') return 'text-green-600 dark:text-green-400'
  if (svc.active_state === 'failed' || svc.sub_state === 'failed') return 'text-red-600 dark:text-red-400'
  return 'text-muted-foreground'
}

function autobootTitle(svc) {
  if (svc.can_toggle_autoboot) return svc.unit_file_state === 'enabled' ? 'Disable autoboot' : 'Enable autoboot'
  return `Autoboot cannot be toggled for ${svc.unit_file_state} units`
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const { data } = await axios.get('/api/services')
    services.value = data.services ?? []
  } catch (e) {
    error.value = errMsg(e, 'Could not list services.')
  } finally {
    loading.value = false
  }
}

async function serviceAction(svc, action) {
  if ((action === 'stop' || action === 'disable') && svc.name === 'homeserver-ui.service') {
    const typed = window.prompt('Type homeserver-ui.service to confirm this action:') || ''
    if (typed !== 'homeserver-ui.service') return
  }
  busy.value = `${action} ${svc.name}`
  error.value = ''
  notice.value = ''
  try {
    await axios.post(`/api/services/${encodeURIComponent(svc.name)}/action`, {
      action,
      confirm_self: svc.name === 'homeserver-ui.service' ? 'homeserver-ui.service' : '',
    })
    notice.value = `${action} ${svc.name} succeeded.`
    await load()
  } catch (e) {
    error.value = errMsg(e, `${action} failed.`)
  } finally {
    busy.value = ''
  }
}

function toggleAutoboot(svc) {
  const action = svc.unit_file_state === 'enabled' ? 'disable' : 'enable'
  return serviceAction(svc, action)
}

async function showLogs(svc) {
  logsService.value = svc.name
  logsText.value = ''
  try {
    const { data } = await axios.get(`/api/services/${encodeURIComponent(svc.name)}/logs`, { responseType: 'text' })
    logsText.value = data
  } catch (e) {
    logsText.value = errMsg(e, 'Could not fetch logs.')
  }
}

onMounted(load)
</script>
