<template>
  <div class="p-4 sm:p-6 lg:p-8">
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
      
      <!-- CPU Card -->
      <div class="bg-card rounded-xl p-4 border border-border/50">
        <div class="flex items-start gap-3">
          <div class="w-12 h-12 rounded-lg bg-primary/10 flex items-center justify-center">
            <svg class="h-6 w-6 text-primary" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="12" cy="12" r="10"/>
              <path d="M12 2v4M12 20v4M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h16M6 12h2"/>
            </svg>
          </div>
          <div>
            <p class="text-xs text-muted-foreground uppercase tracking-wider">CPU</p>
            <p class="text-2xl font-bold" :class="{ 'text-danger': cpu > 80 }">
              {{ cpu }}%
            </p>
          </div>
        </div>
        <div class="mt-2 flex gap-2">
          <span class="w-1/2 text-xs text-muted-foreground">Overall</span>
          <span class="w-1/2 text-right text-xs text-muted-foreground">{{ load1 }} / {{ load5 }} / {{ load15 }}</span>
        </div>
        <div class="mt-2 h-2 rounded-full bg-muted/50 overflow-hidden">
          <div class="h-full bg-primary rounded-full" :style="{ width: cpu + '%' }"></div>
        </div>
      </div>
      
      <!-- Memory Card -->
      <div class="bg-card rounded-xl p-4 border border-border/50">
        <div class="flex items-start gap-3">
          <div class="w-12 h-12 rounded-lg bg-secondary/10 flex items-center justify-center">
            <svg class="h-6 w-6 text-secondary" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="6" width="20" height="12" rx="2"/>
              <path d="M6 2L3 6M21 6l-3 9h5v-6"/>
            </svg>
          </div>
          <div>
            <p class="text-xs text-muted-foreground uppercase tracking-wider">Memory</p>
            <p class="text-2xl font-bold">
              {{ usedPercent }}% used
            </p>
          </div>
        </div>
        <div class="mt-2 h-2 rounded-full bg-muted/50 overflow-hidden">
          <div class="h-full bg-secondary rounded-full" :style="{ width: usedPercent + '%' }"></div>
        </div>
      </div>
      
      <!-- Temperature Card -->
      <div v-if="temps.length > 0" class="bg-card rounded-xl p-4 border border-border/50">
        <p class="text-xs text-muted-foreground uppercase tracking-wider">Temperatures</p>
        <div class="mt-2 space-y-1">
          <temp-item v-for="(temp, index) in temps" :key="index" :temp="temp" />
        </div>
      </div>
      
      <!-- Network Card -->
      <div class="bg-card rounded-xl p-4 border border-border/50">
        <p class="text-xs text-muted-foreground uppercase tracking-wider">Network</p>
        <div class="mt-2 flex items-center gap-2">
          <div class="w-12 h-12 rounded-lg bg-primary/10 flex items-center justify-center">
            <svg class="h-6 w-6 text-primary" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M14.7 6.3a1.2 1.2 0 0 1 1.6 1.6l-2.7 2.7a1.2 1.2 0 0 1-1.6 0l2.7-2.7zM6.3 14.7a1.2 1.2 0 0 1 1.6 1.6l-2.7 2.7a1.2 1.2 0 0 1-1.6 0l2.7-2.7zM18.3 14.7a1.2 1.2 0 0 1 1.6 1.6l-2.7 2.7a1.2 1.2 0 0 1-1.6 0l2.7-2.7zM6.3 23.7a1.2 1.2 0 0 1 1.6 1.6l-2.7 2.7a1.2 1.2 0 0 1-1.6 0l2.7-2.7z"/>
            </svg>
          </div>
          <div>
            <p class="text-sm text-primary">UP: {{ uploadSpeed.toFixed(1) }} MB/s</p>
            <p class="text-sm text-secondary">DOWN: {{ downloadSpeed.toFixed(1) }} MB/s</p>
          </div>
        </div>
      </div>
      
    </div>
    
    <!-- System Info -->
    <div class="mt-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
      <div class="bg-card rounded-xl p-4 border border-border/50">
        <p class="text-xs text-muted-foreground uppercase tracking-wider">Uptime</p>
        <p class="text-lg font-medium">{{ uptime }}</p>
      </div>
      <div class="bg-card rounded-xl p-4 border border-border/50">
        <p class="text-xs text-muted-foreground uppercase tracking-wider">OS</p>
        <p class="text-lg font-medium">{{ os }}</p>
      </div>
      <div class="bg-card rounded-xl p-4 border border-border/50">
        <p class="text-xs text-muted-foreground uppercase tracking-wider">Kernel</p>
        <p class="text-lg font-medium">{{ kernel }}</p>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useStore } from '../store/main'

const store = useStore()

let eventSource = null

onMounted(async () => {
  await store.fetchMetrics()

  eventSource = new EventSource('/api/metrics/stream')
  eventSource.onmessage = (event) => {
    try {
      store.metrics = JSON.parse(event.data)
    } catch (error) {
      console.error('Failed to parse SSE metrics payload:', error)
    }
  }
  eventSource.onerror = () => {
    // Keep UI functional even if streaming fails.
    eventSource?.close()
    eventSource = null
  }
})

onUnmounted(() => {
  eventSource?.close()
})

const cpu = computed(() => Math.round(store.metrics.cpu?.usage_percent ?? 0))
const usedPercent = computed(() => Math.round(store.metrics.memory?.used_percent ?? 0))
const load1 = computed(() => (store.metrics.cpu?.load_1 ?? 0).toFixed(2))
const load5 = computed(() => (store.metrics.cpu?.load_5 ?? 0).toFixed(2))
const load15 = computed(() => (store.metrics.cpu?.load_15 ?? 0).toFixed(2))
const uptime = computed(() => store.metrics.system?.uptime || 'N/A')
const os = computed(() => store.metrics.system?.os || 'Linux')
const kernel = computed(() => store.metrics.system?.kernel || 'Unknown')
const temps = computed(() => [])

// Throughput (MB/s) derived from successive cumulative byte counters.
const uploadSpeed = ref(0)
const downloadSpeed = ref(0)
let lastNet = null
watch(
  () => store.metrics,
  (m) => {
    const now = Date.now()
    const rx = (m.network || []).filter((n) => n.interface !== 'lo').reduce((a, n) => a + n.rx_bytes, 0)
    const tx = (m.network || []).filter((n) => n.interface !== 'lo').reduce((a, n) => a + n.tx_bytes, 0)
    if (lastNet && now > lastNet.t) {
      const dt = (now - lastNet.t) / 1000
      downloadSpeed.value = Math.max(0, (rx - lastNet.rx) / dt / 1048576)
      uploadSpeed.value = Math.max(0, (tx - lastNet.tx) / dt / 1048576)
    }
    lastNet = { t: now, rx, tx }
  }
)
</script>
