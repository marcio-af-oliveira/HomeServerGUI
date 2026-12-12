<template>
  <div class="space-y-4">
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
        <button type="button" class="btn" :disabled="!!busy" @click="refreshIndex">
          <Icon name="refresh-cw" :size="16" /> Refresh package lists
        </button>
        <button type="button" class="btn btn-primary" :disabled="!!busy || !updates.length" @click="upgrade([])">
          <Icon name="download" :size="16" /> Upgrade all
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
                :disabled="!!busy"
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
import { computed, onMounted, ref } from 'vue'
import axios from 'axios'
import Icon from './Icon.vue'

const MAX_ROWS = 300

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
  mode.value === 'updates' ? 'No updates found. Refresh the package lists to check again.' : 'No packages found.'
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
}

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

async function refreshIndex() {
  if (await runOperation('Refreshing package lists...', () => axios.post('/api/packages/update'))) {
    try {
      await loadUpdates()
    } catch (e) {
      error.value = errMsg(e, 'Could not check for updates.')
    }
  }
}

async function upgrade(names) {
  const what = names.length ? `upgrade ${names.join(', ')}` : `upgrade all ${updates.value.length} packages`
  if (!window.confirm(`Really ${what}?`)) return
  await runOperation('Upgrading...', () => axios.post('/api/packages/upgrade', { packages: names }))
  // Refresh either way: a partial upgrade still changes what is installed.
  try {
    await Promise.all([loadUpdates(), loadInstalled()])
  } catch {
    // The operation output is already shown; a failed refresh is not critical.
  }
}

onMounted(loadAll)
</script>
