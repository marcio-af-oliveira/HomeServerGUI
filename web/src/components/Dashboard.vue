<template>
  <div class="space-y-6">
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
      <!-- CPU -->
      <section class="card p-4" aria-label="CPU">
        <div class="flex items-start gap-3">
          <span class="chip"><Icon name="cpu" :size="22" /></span>
          <div>
            <p class="stat-label">CPU</p>
            <p class="text-2xl font-bold" :class="{ 'text-danger': cpu > 80 }">{{ cpu }}%</p>
          </div>
        </div>
        <div class="mt-3 flex justify-between text-xs text-muted-foreground">
          <span>Load (1 / 5 / 15 min)</span>
          <span>{{ load1 }} / {{ load5 }} / {{ load15 }}</span>
        </div>
        <div
          class="mt-2 h-2 overflow-hidden rounded-full bg-muted"
          role="progressbar"
          aria-label="CPU usage"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-valuenow="cpu"
        >
          <div class="h-full rounded-full bg-primary" :style="{ width: cpu + '%' }"></div>
        </div>
      </section>

      <!-- Memory -->
      <section class="card p-4" aria-label="Memory">
        <div class="flex items-start gap-3">
          <span class="chip"><Icon name="memory-stick" :size="22" /></span>
          <div>
            <p class="stat-label">Memory</p>
            <p class="text-2xl font-bold">{{ usedPercent }}%</p>
          </div>
        </div>
        <div class="mt-3 flex justify-between text-xs text-muted-foreground">
          <span>Used</span>
          <span>{{ formatBytes(memUsed) }} of {{ formatBytes(memTotal) }}</span>
        </div>
        <div
          class="mt-2 h-2 overflow-hidden rounded-full bg-muted"
          role="progressbar"
          aria-label="Memory usage"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-valuenow="usedPercent"
        >
          <div class="h-full rounded-full bg-secondary" :style="{ width: usedPercent + '%' }"></div>
        </div>
      </section>

      <!-- Network -->
      <section class="card p-4" aria-label="Network">
        <div class="flex items-start gap-3">
          <span class="chip"><Icon name="network" :size="22" /></span>
          <p class="stat-label">Network</p>
        </div>
        <dl class="mt-3 space-y-1 text-sm">
          <div class="flex items-center justify-between">
            <dt class="flex items-center gap-1 text-muted-foreground">
              <Icon name="arrow-up" :size="14" /> Upload
            </dt>
            <dd class="font-medium tabular-nums">{{ formatRate(uploadRate) }}</dd>
          </div>
          <div class="flex items-center justify-between">
            <dt class="flex items-center gap-1 text-muted-foreground">
              <Icon name="arrow-down" :size="14" /> Download
            </dt>
            <dd class="font-medium tabular-nums">{{ formatRate(downloadRate) }}</dd>
          </div>
        </dl>
      </section>
    </div>

    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
      <section class="card p-4" aria-label="Uptime">
        <div class="flex items-start gap-3">
          <span class="chip"><Icon name="clock" :size="22" /></span>
          <div class="min-w-0">
            <p class="stat-label">Uptime</p>
            <p class="truncate text-lg font-medium">{{ uptime }}</p>
          </div>
        </div>
      </section>

      <section class="card p-4" aria-label="Operating system">
        <div class="flex items-start gap-3">
          <span class="chip"><Icon name="monitor" :size="22" /></span>
          <div class="min-w-0">
            <p class="stat-label">OS</p>
            <p class="truncate text-lg font-medium" :title="os">{{ os }}</p>
            <p v-if="archLabel" class="text-xs text-muted-foreground">{{ archLabel }}</p>
          </div>
        </div>
      </section>

      <section class="card p-4" aria-label="Kernel">
        <div class="flex items-start gap-3">
          <span class="chip"><Icon name="terminal" :size="22" /></span>
          <div class="min-w-0">
            <p class="stat-label">Kernel</p>
            <p class="truncate text-lg font-medium" :title="kernel">{{ kernel }}</p>
          </div>
        </div>
      </section>

      <section class="card p-4 sm:col-span-2 xl:col-span-3" aria-label="Host network interfaces">
        <div class="flex items-start gap-3">
          <span class="chip"><Icon name="network" :size="22" /></span>
          <div class="min-w-0 flex-1">
            <p class="stat-label">Host Network</p>
            <p class="truncate text-sm font-medium">
              Primary LAN IPv4:
              <span class="font-mono">{{ primaryIPv4 }}</span>
              <span v-if="primaryIface" class="text-muted-foreground">via {{ primaryIface }}</span>
            </p>
            <p v-if="!hostIfaces.length" class="text-xs text-muted-foreground">Interface details are unavailable.</p>
          </div>
        </div>
        <div v-if="hostIfaces.length" class="mt-3 grid grid-cols-1 gap-2 lg:grid-cols-2">
          <article v-for="iface in hostIfaces" :key="iface.name" class="rounded-md border border-border p-3">
            <div class="flex items-center justify-between">
              <p class="font-medium">{{ iface.name }}</p>
              <span class="text-xs" :class="iface.up ? 'text-green-600 dark:text-green-400' : 'text-muted-foreground'">
                {{ iface.up ? 'Link up' : 'Link down' }}
              </span>
            </div>
            <p class="mt-1 text-xs text-muted-foreground">IPv4: {{ iface.ipv4?.join(', ') || '-' }}</p>
            <p class="text-xs text-muted-foreground">IPv6: {{ iface.ipv6?.join(', ') || '-' }}</p>
          </article>
        </div>
      </section>
    </div>

    <!-- Disks -->
    <section v-if="disks.length" aria-label="Disk usage">
      <h2 class="mb-3 text-sm font-semibold text-muted-foreground">Storage</h2>
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
        <div v-for="d in disks" :key="d.mounted_on" class="card p-4">
          <div class="flex items-start gap-3">
            <span class="chip"><Icon name="hard-drive" :size="22" /></span>
            <div class="min-w-0">
              <p class="truncate font-medium" :title="d.mounted_on">{{ d.mounted_on }}</p>
              <p class="truncate text-xs text-muted-foreground">{{ d.filesystem }} ({{ d.type }})</p>
            </div>
          </div>
          <div class="mt-3 flex justify-between text-xs text-muted-foreground">
            <span>{{ d.used }} of {{ d.size }}</span>
            <span>{{ d.use_percent }}</span>
          </div>
          <div
            class="mt-2 h-2 overflow-hidden rounded-full bg-muted"
            role="progressbar"
            :aria-label="`Disk usage of ${d.mounted_on}`"
            aria-valuemin="0"
            aria-valuemax="100"
            :aria-valuenow="percentOf(d.use_percent)"
          >
            <div
              class="h-full rounded-full"
              :class="percentOf(d.use_percent) > 90 ? 'bg-danger' : 'bg-primary'"
              :style="{ width: percentOf(d.use_percent) + '%' }"
            ></div>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import axios from 'axios'
import Icon from './Icon.vue'
import { useStore } from '../store/main'
import { formatBytes, formatRate } from '../utils/format'

const store = useStore()

const POLL_MS = 3000
const DISK_MS = 30000
const VIRTUAL_FS = /^(squashfs|overlay|tmpfs|devtmpfs|efivarfs)$/

let eventSource = null
let pollTimer = null
let diskTimer = null

function startPolling() {
  if (pollTimer) return
  pollTimer = setInterval(() => store.fetchMetrics(), POLL_MS)
}

function startStream() {
  if (typeof EventSource === 'undefined') {
    startPolling()
    return
  }
  eventSource = new EventSource('/api/metrics/stream')
  eventSource.onmessage = (event) => {
    try {
      store.metrics = JSON.parse(event.data)
    } catch (error) {
      console.error('Failed to parse SSE metrics payload:', error)
    }
  }
  eventSource.onerror = () => {
    // The stream is unavailable (e.g. needs a session): fall back to polling.
    eventSource?.close()
    eventSource = null
    startPolling()
  }
}

const disks = ref([])
const hostIfaces = ref([])
const primary = ref(null)
async function fetchDisks() {
  try {
    const { data } = await axios.get('/api/disks/usage')
    disks.value = (data.usage ?? []).filter((d) => d.mounted_on && !VIRTUAL_FS.test(d.type))
  } catch {
    disks.value = []
  }
}

async function fetchNetwork() {
  try {
    const { data } = await axios.get('/api/system/network')
    hostIfaces.value = data.interfaces ?? []
    primary.value = data.primary ?? null
  } catch {
    hostIfaces.value = []
    primary.value = null
  }
}

onMounted(async () => {
  await store.fetchMetrics()
  startStream()
  fetchDisks()
  fetchNetwork()
  diskTimer = setInterval(fetchDisks, DISK_MS)
})

onUnmounted(() => {
  eventSource?.close()
  clearInterval(pollTimer)
  clearInterval(diskTimer)
})

const m = computed(() => store.metrics)
const cpu = computed(() => Math.round(m.value.cpu?.usage_percent ?? 0))
const usedPercent = computed(() => Math.round(m.value.memory?.used_percent ?? 0))
const memUsed = computed(() => m.value.memory?.used ?? 0)
const memTotal = computed(() => m.value.memory?.total ?? 0)
const load1 = computed(() => (m.value.cpu?.load_1 ?? 0).toFixed(2))
const load5 = computed(() => (m.value.cpu?.load_5 ?? 0).toFixed(2))
const load15 = computed(() => (m.value.cpu?.load_15 ?? 0).toFixed(2))
const uptime = computed(() => m.value.system?.uptime || 'N/A')
const os = computed(() => m.value.system?.distro || m.value.system?.os || 'Linux')
const kernel = computed(() => m.value.system?.kernel || 'Unknown')

const ARCH_LABELS = { arm: 'armv7', arm64: 'arm64', amd64: 'amd64' }
const archLabel = computed(() => {
  const a = m.value.cpu?.arch
  return a ? ARCH_LABELS[a] || a : ''
})
const primaryIPv4 = computed(() => primary.value?.primary_ipv4 || 'Unavailable')
const primaryIface = computed(() => primary.value?.name || '')

const percentOf = (s) => Math.min(100, Math.max(0, parseInt(s, 10) || 0))

// Throughput derived from successive cumulative byte counters.
const uploadRate = ref(0)
const downloadRate = ref(0)
let lastNet = null
watch(
  () => store.metrics,
  (snap) => {
    const t = Date.parse(snap.timestamp) || Date.now()
    const nics = (snap.network || []).filter((n) => !/^(lo|veth|docker|br-)/.test(n.interface))
    const rx = nics.reduce((a, n) => a + n.rx_bytes, 0)
    const tx = nics.reduce((a, n) => a + n.tx_bytes, 0)
    if (lastNet && t > lastNet.t) {
      const dt = (t - lastNet.t) / 1000
      downloadRate.value = Math.max(0, (rx - lastNet.rx) / dt)
      uploadRate.value = Math.max(0, (tx - lastNet.tx) / dt)
    }
    lastNet = { t, rx, tx }
  }
)
</script>
