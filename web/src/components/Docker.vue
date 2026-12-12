<template>
  <div class="space-y-6">
    <p v-if="error" role="alert" class="card border-red-500/50 text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    <p v-if="notice" role="status" class="card text-sm">{{ notice }}</p>

    <p v-if="info && !info.available" class="card text-sm">
      Docker is not available. It is either not installed, or disabled in
      <code class="text-xs">/etc/homeserver-ui/config.json</code> (<code class="text-xs">docker.enabled</code>).
    </p>

    <template v-else-if="info">
      <div class="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <div class="card">
          <p class="stat-label">Engine</p>
          <p class="text-lg font-medium">{{ info.version || 'unknown' }}</p>
        </div>
        <div class="card">
          <p class="stat-label">Containers</p>
          <p class="text-lg font-medium">{{ info.running_containers }} running / {{ info.stopped_containers }} stopped</p>
        </div>
        <div class="card">
          <p class="stat-label">Images</p>
          <p class="text-lg font-medium">{{ info.total_images }}</p>
        </div>
        <div class="card">
          <p class="stat-label">Volumes</p>
          <p class="text-lg font-medium">{{ info.total_volumes }}</p>
        </div>
      </div>

      <section aria-label="Containers">
        <div class="mb-3 flex items-center justify-between">
          <h2 class="text-sm font-semibold text-muted-foreground">Containers</h2>
          <button type="button" class="btn" :disabled="!!busy" @click="load">
            <Icon name="refresh-cw" :size="16" /> Refresh
          </button>
        </div>
        <div class="card overflow-x-auto p-0">
          <table class="w-full text-left text-sm">
            <thead class="border-b border-border text-muted-foreground">
              <tr>
                <th scope="col" class="px-4 py-2 font-medium">Name</th>
                <th scope="col" class="hidden px-4 py-2 font-medium md:table-cell">Image</th>
                <th scope="col" class="px-4 py-2 font-medium">State</th>
                <th scope="col" class="hidden px-4 py-2 font-medium lg:table-cell">Ports</th>
                <th scope="col" class="px-4 py-2"><span class="sr-only">Actions</span></th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!containers.length">
                <td colspan="5" class="px-4 py-6 text-center text-muted-foreground">
                  {{ loading ? 'Loading...' : 'No containers.' }}
                </td>
              </tr>
              <tr v-for="c in containers" :key="c.id" class="border-b border-border/50 last:border-0">
                <td class="px-4 py-2">
                  <p class="font-medium">{{ nameOf(c) }}</p>
                  <p class="font-mono text-xs text-muted-foreground">{{ c.id }}</p>
                </td>
                <td class="hidden max-w-[14rem] truncate px-4 py-2 text-muted-foreground md:table-cell" :title="c.image">{{ c.image }}</td>
                <td class="px-4 py-2">
                  <span
                    class="rounded px-1.5 py-0.5 text-xs font-medium"
                    :class="c.state === 'running' ? 'bg-green-500/15 text-green-700 dark:text-green-400' : 'bg-muted text-muted-foreground'"
                  >
                    {{ c.state }}
                  </span>
                  <p class="mt-1 text-xs text-muted-foreground">{{ c.status }}</p>
                </td>
                <td class="hidden max-w-[14rem] truncate px-4 py-2 text-xs text-muted-foreground lg:table-cell" :title="c.ports">{{ c.ports || '-' }}</td>
                <td class="px-4 py-2">
                  <div class="flex justify-end gap-1">
                    <button
                      v-if="c.state !== 'running'"
                      type="button"
                      class="icon-btn"
                      :disabled="!!busy"
                      :title="`Start ${nameOf(c)}`"
                      :aria-label="`Start ${nameOf(c)}`"
                      @click="action('start', c)"
                    >
                      <Icon name="play" :size="16" />
                    </button>
                    <template v-else>
                      <button
                        type="button"
                        class="icon-btn"
                        :disabled="!!busy"
                        :title="`Restart ${nameOf(c)}`"
                        :aria-label="`Restart ${nameOf(c)}`"
                        @click="action('restart', c)"
                      >
                        <Icon name="rotate-cw" :size="16" />
                      </button>
                      <button
                        type="button"
                        class="icon-btn"
                        :disabled="!!busy"
                        :title="`Stop ${nameOf(c)}`"
                        :aria-label="`Stop ${nameOf(c)}`"
                        @click="action('stop', c)"
                      >
                        <Icon name="square" :size="16" />
                      </button>
                    </template>
                    <button
                      type="button"
                      class="icon-btn"
                      :title="`Logs of ${nameOf(c)}`"
                      :aria-label="`Show logs of ${nameOf(c)}`"
                      @click="showLogs(c)"
                    >
                      <Icon name="file-text" :size="16" />
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="logTarget" class="card space-y-2" aria-label="Container logs">
        <div class="flex items-center justify-between gap-2">
          <p class="truncate font-medium">Logs: {{ nameOf(logTarget) }} <span class="text-xs text-muted-foreground">(last 200 lines)</span></p>
          <div class="flex gap-1">
            <button type="button" class="icon-btn" title="Reload logs" aria-label="Reload logs" @click="showLogs(logTarget)">
              <Icon name="refresh-cw" :size="16" />
            </button>
            <button type="button" class="icon-btn" title="Close logs" aria-label="Close logs" @click="logTarget = null">
              <Icon name="x" :size="16" />
            </button>
          </div>
        </div>
        <pre class="max-h-96 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted p-3 text-xs">{{ logs || (logsLoading ? 'Loading...' : '(no output)') }}</pre>
      </section>
    </template>

    <p v-else-if="loading" class="text-sm text-muted-foreground">Loading...</p>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import axios from 'axios'
import Icon from './Icon.vue'

const info = ref(null)
const containers = ref([])
const loading = ref(false)
const busy = ref('')
const error = ref('')
const notice = ref('')
const logTarget = ref(null)
const logs = ref('')
const logsLoading = ref(false)

let timer = null

const errMsg = (e, fallback) => e.response?.data?.error || fallback
const nameOf = (c) => (c.names?.[0] || c.id).replace(/^\//, '')

async function load() {
  loading.value = true
  try {
    const { data } = await axios.get('/api/docker/info')
    info.value = data
    if (data.available) {
      const res = await axios.get('/api/docker/containers', { params: { all: true } })
      containers.value = res.data.containers ?? []
    }
    error.value = ''
  } catch (e) {
    error.value = errMsg(e, 'Could not reach Docker.')
  } finally {
    loading.value = false
  }
}

async function action(verb, c) {
  if (verb === 'stop' && !window.confirm(`Stop ${nameOf(c)}?`)) return
  busy.value = verb
  error.value = ''
  notice.value = ''
  try {
    const { data } = await axios.post(`/api/docker/containers/${verb}`, { id: c.id })
    if (data.success) notice.value = `${nameOf(c)}: ${data.message}.`
    else error.value = data.message || `Could not ${verb} the container.`
  } catch (e) {
    error.value = errMsg(e, `Could not ${verb} the container.`)
  } finally {
    busy.value = ''
  }
  await load()
}

async function showLogs(c) {
  logTarget.value = c
  logs.value = ''
  logsLoading.value = true
  try {
    // Logs are plain text: keep axios from trying to parse them as JSON.
    const { data } = await axios.get('/api/docker/containers/logs', {
      params: { id: c.id, tail: 200 },
      transformResponse: [(d) => d],
    })
    logs.value = data
  } catch (e) {
    let msg = 'Could not read the logs.'
    try {
      msg = JSON.parse(e.response?.data).error || msg
    } catch {
      // Not JSON; keep the generic message.
    }
    logs.value = msg
  } finally {
    logsLoading.value = false
  }
}

onMounted(() => {
  load()
  // Keep states fresh without user action; skipped while an action is running.
  timer = setInterval(() => {
    if (!busy.value) load()
  }, 10000)
})

onUnmounted(() => clearInterval(timer))
</script>
