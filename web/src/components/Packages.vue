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
    <p v-if="busy" role="status" class="card text-sm">{{ busy }}</p>
    <p v-if="error" role="alert" class="card border-red-500/50 text-sm text-red-600 dark:text-red-400">{{ error }}</p>

    <div v-if="stream.running || stream.lines.length" class="card space-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <p class="stat-label">Live package operation</p>
        <span class="rounded-full px-2 py-0.5 text-xs font-semibold" :class="statusClass">{{ statusLabel }}</span>
        <span v-if="stream.stageLabel" class="text-xs text-muted-foreground">Stage: {{ stream.stageLabel }}</span>
        <button
          v-if="!stream.running"
          type="button"
          class="ml-auto icon-btn"
          title="Dismiss"
          aria-label="Dismiss output"
          @click="resetStream"
        >
          <Icon name="x" :size="16" />
        </button>
      </div>

      <div>
        <div
          class="h-2 overflow-hidden rounded-full bg-muted"
          role="progressbar"
          aria-label="Package operation progress"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-valuenow="stream.percent ?? undefined"
        >
          <div
            class="h-full rounded-full bg-primary transition-all duration-300"
            :class="stream.percent === null && stream.running ? 'animate-pulse w-1/3' : ''"
            :style="{ width: `${stream.percent ?? (stream.running ? 33 : stream.failed ? 100 : 100)}%` }"
          ></div>
        </div>
        <p class="mt-1 text-xs text-muted-foreground">
          <template v-if="stream.percent !== null">{{ stream.percent }}% complete.</template>
          <template v-else-if="stream.running">Running...</template>
          <template v-else-if="stream.failed">Operation failed.</template>
          <template v-else>Operation completed.</template>
        </p>
      </div>

      <div class="space-y-2">
        <div class="flex items-center justify-between">
          <p class="stat-label">Terminal output</p>
          <button
            v-if="!stream.autoScroll"
            type="button"
            class="btn"
            @click="scrollToBottom"
          >
            <Icon name="arrow-down" :size="14" /> Follow output
          </button>
        </div>
        <pre
          ref="terminalRef"
          class="max-h-80 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted p-3 text-xs"
          @scroll="onTerminalScroll"
        >{{ logText }}</pre>
      </div>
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
import { usePackagesStore } from '../store/packages'

const MAX_ROWS = 300

const auth = useAuthStore()
const system = useSystemStore()
const packagesStore = usePackagesStore()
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
const terminalRef = ref(null)

const stream = ref({
  running: false,
  failed: false,
  completed: false,
  stageLabel: '',
  percent: null,
  lines: [],
  autoScroll: true,
  maxLines: 2500,
})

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

const logText = computed(() => stream.value.lines.join('\n'))
const statusLabel = computed(() => {
  if (stream.value.running) return 'Running'
  if (stream.value.failed) return 'Failed'
  if (stream.value.completed) return 'Completed'
  return 'Idle'
})
const statusClass = computed(() => {
  if (stream.value.running) return 'bg-primary/15 text-primary'
  if (stream.value.failed) return 'bg-danger/15 text-danger'
  if (stream.value.completed) return 'bg-green-600/15 text-green-700 dark:text-green-300'
  return 'bg-muted text-muted-foreground'
})

function appendLine(text) {
  stream.value.lines.push(text)
  if (stream.value.lines.length > stream.value.maxLines) {
    stream.value.lines.splice(0, stream.value.lines.length - stream.value.maxLines)
  }
  if (stream.value.autoScroll) {
    requestAnimationFrame(() => {
      const el = terminalRef.value
      if (el) el.scrollTop = el.scrollHeight
    })
  }
}

function onTerminalScroll() {
  const el = terminalRef.value
  if (!el) return
  const threshold = 12
  stream.value.autoScroll = el.scrollTop + el.clientHeight >= el.scrollHeight - threshold
}

function scrollToBottom() {
  const el = terminalRef.value
  if (!el) return
  el.scrollTop = el.scrollHeight
  stream.value.autoScroll = true
}

function resetStream() {
  stream.value = {
    running: false,
    failed: false,
    completed: false,
    stageLabel: '',
    percent: null,
    lines: [],
    autoScroll: true,
    maxLines: 2500,
  }
}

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
  packagesStore.applyStatus(data)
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

async function cleanPackages(includeCache) {
  if (!window.confirm(includeCache ? 'Clean unused packages and cache?' : 'Clean unused dependency/orphan packages?')) return
  busy.value = 'Cleaning packages...'
  error.value = ''
  resetStream()
  stream.value.running = true
  stream.value.stageLabel = 'cleanup'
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
      appendLine(decoder.decode(value, { stream: true }).trimEnd())
    }
    const tail = decoder.decode().trim()
    if (tail) appendLine(tail)
    stream.value.completed = true
  } catch (e) {
    error.value = e?.message || 'Cleanup failed.'
    stream.value.failed = true
  } finally {
    stream.value.running = false
    busy.value = ''
  }
  try {
    await Promise.all([loadUpdates(), loadInstalled()])
    await packagesStore.fetchStatus()
  } catch {
    // Keep streamed logs visible even when refresh fails.
  }
}

function processSSEChunk(chunk) {
  const events = chunk.split('\n\n')
  return events
}

function handleSSEEvent(eventType, payload) {
  if (eventType === 'status') {
    stream.value.stageLabel = payload.label || payload.stage || stream.value.stageLabel
    return
  }
  if (eventType === 'line') {
    const prefix = payload.stream === 'stderr' ? '[err] ' : ''
    appendLine(`${prefix}${payload.text || ''}`)
    return
  }
  if (eventType === 'progress') {
    stream.value.stageLabel = payload.stage || stream.value.stageLabel
    stream.value.percent = typeof payload.percent === 'number' ? Math.max(0, Math.min(100, Math.round(payload.percent))) : null
    return
  }
  if (eventType === 'done') {
    stream.value.running = false
    stream.value.completed = !!payload.success
    stream.value.failed = !payload.success
    if (!payload.success && payload.error) {
      error.value = payload.error
      appendLine(`[error] ${payload.error}`)
    }
    if (typeof payload.updates_available_count === 'number') {
      packagesStore.applyStatus({
        updates_available_count: payload.updates_available_count,
        checking: false,
        checked_at: new Date().toISOString(),
      })
    }
  }
}

async function runStreamOperation(label, endpoint, body) {
  busy.value = label
  error.value = ''
  resetStream()
  stream.value.running = true

  try {
    const response = await fetch(`${endpoint}?stream=1`, {
      method: 'POST',
      credentials: 'same-origin',
      headers: {
        Accept: 'text/event-stream',
        'Content-Type': 'application/json',
      },
      body: JSON.stringify(body ?? {}),
    })

    if (!response.ok || !response.body) {
      const text = await response.text()
      throw new Error(text || 'Request failed.')
    }

    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''

    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })

      const chunks = processSSEChunk(buffer)
      buffer = chunks.pop() ?? ''
      for (const raw of chunks) {
        if (!raw.trim()) continue
        const lines = raw.split('\n')
        let eventType = 'message'
        const dataLines = []
        for (const line of lines) {
          if (line.startsWith('event:')) {
            eventType = line.slice(6).trim()
          } else if (line.startsWith('data:')) {
            dataLines.push(line.slice(5).trim())
          }
        }
        if (!dataLines.length) continue
        const payload = JSON.parse(dataLines.join('\n'))
        handleSSEEvent(eventType, payload)
      }
    }

    const remainder = decoder.decode()
    if (remainder) buffer += remainder
    if (buffer.trim()) {
      const lines = buffer.split('\n')
      let eventType = 'message'
      const dataLines = []
      for (const line of lines) {
        if (line.startsWith('event:')) eventType = line.slice(6).trim()
        else if (line.startsWith('data:')) dataLines.push(line.slice(5).trim())
      }
      if (dataLines.length) {
        const payload = JSON.parse(dataLines.join('\n'))
        handleSSEEvent(eventType, payload)
      }
    }
  } catch (e) {
    stream.value.running = false
    stream.value.failed = true
    error.value = e?.message || 'Request failed. It may have timed out.'
  } finally {
    busy.value = ''
  }
}

// Fetches the repository lists and shows what can be upgraded.
async function searchForUpdates() {
  await runStreamOperation('Searching for updates... This can take several minutes; keep this page open.', '/api/packages/update')
  try {
    await loadUpdates()
    mode.value = 'updates'
    await packagesStore.fetchStatus()
  } catch (e) {
    error.value = errMsg(e, 'Could not check for updates.')
  }
}

// Upgrades the named packages, or with none named: refreshes the lists first
// and then upgrades everything that has an update.
async function upgrade(names) {
  const what = names.length ? `upgrade ${names.join(', ')}` : 'search for updates and install all of them'
  if (!window.confirm(`Really ${what}?`)) return
  await runStreamOperation(
    names.length ? 'Upgrading selected package(s)... This can take several minutes; keep this page open.' : 'Updating all packages... This can take several minutes; keep this page open.',
    '/api/packages/upgrade',
    { packages: names, refresh: names.length === 0 }
  )
  // Refresh either way: a partial upgrade still changes what is installed.
  try {
    await Promise.all([loadUpdates(), loadInstalled()])
    await packagesStore.fetchStatus()
  } catch {
    // The operation output is already shown; a failed refresh is not critical.
  }
  // A new kernel, for instance, may now ask for a reboot.
  system.checkReboot()
}

onMounted(loadAll)
onBeforeUnmount(() => clearTimeout(pollTimer))
</script>
