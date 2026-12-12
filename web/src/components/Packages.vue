<template>
  <div class="space-y-4">
    <div class="card flex items-center gap-3" role="status">
      <span class="chip"><Icon :name="updates.length ? 'download' : 'package'" :size="20" /></span>
      <div class="min-w-0 flex-1">
        <p class="font-medium">{{ headline }}</p>
        <p class="text-xs text-muted-foreground">{{ updateInfo }}</p>
      </div>
    </div>
    <p v-if="status.error" role="alert" class="text-xs text-red-600 dark:text-red-400">
      The last background check reported: {{ status.error }}
    </p>

    <div class="flex flex-wrap items-center gap-2">
      <div class="flex gap-1" role="group" aria-label="Package list">
        <button type="button" class="btn" :class="{ 'btn-primary': mode === 'installed' }" :aria-pressed="mode === 'installed'" @click="mode = 'installed'">
          Installed <span class="text-xs opacity-80">({{ installed.length }})</span>
        </button>
        <button type="button" class="btn" :class="{ 'btn-primary': mode === 'updates' }" :aria-pressed="mode === 'updates'" @click="mode = 'updates'">
          Updates <span class="text-xs opacity-80">({{ updates.length }})</span>
        </button>
        <button v-if="searched" type="button" class="btn" :class="{ 'btn-primary': mode === 'search' }" :aria-pressed="mode === 'search'" @click="mode = 'search'">
          Search results <span class="text-xs opacity-80">({{ results.length }})</span>
        </button>
      </div>

      <div class="ml-auto flex flex-wrap gap-2">
        <button type="button" class="btn" :disabled="!!busy || !canManage" @click="searchForUpdates">
          <Icon name="refresh-cw" :size="16" /> Search for Updates
        </button>
        <button type="button" class="btn" :disabled="!!busy || !canManage" @click="cleanPackages(false)">
          <Icon name="trash-2" :size="16" /> Clean Packages
        </button>
        <button type="button" class="btn btn-primary" :disabled="!!busy || !canManage" @click="upgrade([])">
          <Icon name="download" :size="16" /> Update All
        </button>
      </div>
    </div>

    <form class="flex gap-2" @submit.prevent="searchRemote">
      <label for="pkg-filter" class="sr-only">Filter or search packages</label>
      <input
        id="pkg-filter"
        v-model.trim="filter"
        class="field min-w-0 flex-1"
        placeholder="Filter the list, or press Enter to search the repositories"
        spellcheck="false"
        autocomplete="off"
      />
      <button type="submit" class="btn" :disabled="!!busy || !filter">Search repositories</button>
    </form>

    <p v-if="manager" class="text-xs text-muted-foreground">Package manager: {{ manager }}</p>
    <p v-if="!canManage" class="text-xs text-muted-foreground">
      Searching for updates and installing them needs membership of the root, sudo or wheel group.
    </p>
    <p v-if="busy" role="status" class="card text-sm">{{ busy }} This can take several minutes; keep this page open.</p>
    <p v-if="error" role="alert" class="card border-red-500/50 text-sm text-red-600 dark:text-red-400">{{ error }}</p>

    <div v-if="output" class="card space-y-2">
      <div class="flex items-center justify-between">
        <p class="stat-label">Last operation</p>
        <button type="button" class="icon-btn" title="Dismiss" aria-label="Dismiss output" @click="output = ''">
          <Icon name="x" :size="16" />
        </button>
      </div>
      <pre class="max-h-80 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted p-3 text-xs">{{ output }}</pre>
    </div>

    <div class="card overflow-x-auto p-0">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-border text-muted-foreground">
          <tr>
            <th scope="col" class="px-4 py-2 font-medium">Package</th>
            <th scope="col" class="px-4 py-2 font-medium">Version</th>
            <th scope="col" class="hidden px-4 py-2 font-medium md:table-cell">
              {{ mode === 'updates' ? 'Update' : 'Description' }}
            </th>
            <th v-if="mode === 'updates'" scope="col" class="w-12 px-4 py-2"><span class="sr-only">Actions</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading">
            <td colspan="4" class="px-4 py-6 text-center text-muted-foreground">Loading...</td>
          </tr>
          <tr v-else-if="!visible.length">
            <td colspan="4" class="px-4 py-6 text-center text-muted-foreground">{{ emptyText }}</td>
          </tr>
          <tr v-for="p in visible" :key="p.name + p.version" class="border-b border-border/50 last:border-0">
            <td class="px-4 py-2 font-medium">{{ p.name }}</td>
            <td class="px-4 py-2 text-muted-foreground">{{ p.version }}</td>
            <td class="hidden max-w-md truncate px-4 py-2 text-muted-foreground md:table-cell" :title="detail(p)">{{ detail(p) }}</td>
            <td v-if="mode === 'updates'" class="px-4 py-2">
              <button
                type="button"
                class="icon-btn"
                :disabled="!!busy || !canManage"
                :title="`Upgrade ${p.name}`"
                :aria-label="`Upgrade ${p.name}`"
                @click="upgrade([p.name])"
              >
                <Icon name="download" :size="16" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="hiddenCount > 0" class="text-xs text-muted-foreground">
      Showing the first {{ MAX_ROWS }} of {{ filtered.length }}. Use the filter to narrow the list.
    </p>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import axios from 'axios'
import Icon from './Icon.vue'
import { useAuthStore } from '../store/auth'
import { useSystemStore } from '../store/system'

const MAX_ROWS = 300

const auth = useAuthStore()
const system = useSystemStore()
const canManage = computed(() => !!auth.user?.packages)

// Result of the server's background check (see Settings > Check for package updates).
const status = ref({ checked_at: null, checking: false, error: '', interval_minutes: 0 })
let pollTimer = null

const mode = ref('installed')
const installed = ref([])
const updates = ref([])
const results = ref([])
const searched = ref(false)
const manager = ref('')
const filter = ref('')
const loading = ref(false)
const busy = ref('')
const error = ref('')
const output = ref('')

const errMsg = (e, fallback) => e.response?.data?.error || fallback

const current = computed(() =>
  mode.value === 'updates' ? updates.value : mode.value === 'search' ? results.value : installed.value
)
const filtered = computed(() => {
  const q = filter.value.toLowerCase()
  // In search mode the list already is the result of the filter text.
  if (!q || mode.value === 'search') return current.value
  return current.value.filter((p) => p.name.toLowerCase().includes(q) || (p.description || '').toLowerCase().includes(q))
})
const visible = computed(() => filtered.value.slice(0, MAX_ROWS))
const hiddenCount = computed(() => filtered.value.length - visible.value.length)
const emptyText = computed(() =>
  mode.value === 'updates' ? 'No updates found.' : 'No packages found.'
)

const detail = (p) => (mode.value === 'updates' ? `${p.repository} (${p.description})` : p.description || p.repository || '')

async function loadInstalled() {
  const { data } = await axios.get('/api/packages')
  installed.value = data.packages ?? []
  manager.value = data.manager || ''
}

async function loadUpdates() {
  const { data } = await axios.get('/api/packages/updates')
  updates.value = data.updates ?? []
  status.value = {
    checked_at: data.checked_at,
    checking: !!data.checking,
    error: data.error || '',
    interval_minutes: data.interval_minutes ?? 0,
  }
  // A check is running on the server: look again shortly.
  clearTimeout(pollTimer)
  if (status.value.checking) {
    pollTimer = setTimeout(() => loadUpdates().catch(() => {}), 5000)
  }
}

const formatInterval = (min) => {
  if (min % 1440 === 0) return min === 1440 ? 'day' : `${min / 1440} days`
  if (min % 60 === 0) return min === 60 ? 'hour' : `${min / 60} hours`
  return `${min} minutes`
}

const headline = computed(() => {
  if (loading.value) return 'Checking for updates...'
  if (!status.value.checked_at) return status.value.checking ? 'Checking for updates...' : 'Not checked yet'
  const n = updates.value.length
  if (n) return `${n} update${n === 1 ? '' : 's'} available`
  return 'Everything is up to date'
})

const updateInfo = computed(() => {
  const parts = []
  if (status.value.checked_at) parts.push(`Last checked ${new Date(status.value.checked_at).toLocaleString()}.`)
  if (status.value.checking) parts.push('A check is running now.')
  const m = status.value.interval_minutes
  parts.push(m ? `Checked automatically every ${formatInterval(m)}.` : 'Automatic checking is off.')
  return parts.join(' ')
})

async function loadAll() {
  loading.value = true
  error.value = ''
  const [a, b] = await Promise.allSettled([loadInstalled(), loadUpdates()])
  const failed = [a, b].find((r) => r.status === 'rejected')
  if (failed) error.value = errMsg(failed.reason, 'Could not read the package database.')
  loading.value = false
}

async function searchRemote() {
  if (!filter.value) return
  busy.value = 'Searching...'
  error.value = ''
  try {
    const { data } = await axios.get('/api/packages/search', { params: { q: filter.value } })
    results.value = data.packages ?? []
    searched.value = true
    mode.value = 'search'
  } catch (e) {
    error.value = errMsg(e, 'Search failed.')
  } finally {
    busy.value = ''
  }
}

async function runOperation(label, request) {
  busy.value = label
  error.value = ''
  output.value = ''
  try {
    const { data } = await request()
    output.value = (data.output || '').trim() || (data.success ? 'Done.' : '')
    if (!data.success) error.value = data.error || 'The operation failed.'
    return data.success
  } catch (e) {
    error.value = errMsg(e, 'Request failed. It may have timed out.')
    return false
  } finally {
    busy.value = ''
  }
}

async function cleanPackages(includeCache) {
  if (!window.confirm(includeCache ? 'Clean unused packages and cache?' : 'Clean unused dependency/orphan packages?')) return
  busy.value = 'Cleaning packages...'
  error.value = ''
  output.value = ''
  try {
    const response = await fetch('/api/packages/clean', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ include_cache: includeCache }),
      credentials: 'same-origin',
    })
    if (!response.ok || !response.body) {
      throw new Error('Cleanup request failed.')
    }
    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      output.value += decoder.decode(value, { stream: true })
    }
    output.value += decoder.decode()
  } catch (e) {
    error.value = e?.message || 'Cleanup failed.'
  } finally {
    busy.value = ''
  }
  try {
    await Promise.all([loadUpdates(), loadInstalled()])
  } catch {
    // Keep streamed logs visible even when refresh fails.
  }
}

// Fetches the repository lists and shows what can be upgraded.
async function searchForUpdates() {
  if (await runOperation('Searching for updates...', () => axios.post('/api/packages/update'))) {
    try {
      await loadUpdates()
      mode.value = 'updates'
    } catch (e) {
      error.value = errMsg(e, 'Could not check for updates.')
    }
  }
}

// Upgrades the named packages, or with none named: refreshes the lists first
// and then upgrades everything that has an update.
async function upgrade(names) {
  const what = names.length ? `upgrade ${names.join(', ')}` : 'search for updates and install all of them'
  if (!window.confirm(`Really ${what}?`)) return
  await runOperation(names.length ? 'Upgrading...' : 'Updating all packages...', () =>
    axios.post('/api/packages/upgrade', { packages: names, refresh: names.length === 0 })
  )
  // Refresh either way: a partial upgrade still changes what is installed.
  try {
    await Promise.all([loadUpdates(), loadInstalled()])
  } catch {
    // The operation output is already shown; a failed refresh is not critical.
  }
  // A new kernel, for instance, may now ask for a reboot.
  system.checkReboot()
}

onMounted(loadAll)
onBeforeUnmount(() => clearTimeout(pollTimer))
</script>
