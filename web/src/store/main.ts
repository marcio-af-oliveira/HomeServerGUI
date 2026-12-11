import { defineStore } from 'pinia'
import axios from 'axios'
import { ref } from 'vue'

export const useStore = defineStore('main', () => {
  const metrics = ref({
    timestamp: '',
    cpu: { usage_percent: 0, load_1: 0, load_5: 0, load_15: 0, cores: 0, arch: '' },
    memory: { total: 0, available: 0, used: 0, free: 0, cached: 0, buffers: 0, used_percent: 0 },
    system: { hostname: '', os: '', distro: '', kernel: '', uptime: '', uptime_seconds: 0 },
    network: [] as Array<{ interface: string; rx_bytes: number; tx_bytes: number }>,
  })
  
  const fetchMetrics = async () => {
    try {
      const res = await axios.get('/api/metrics')
      metrics.value = res.data
    } catch (err) {
      console.error('Failed to fetch metrics:', err)
    }
  }
  
  return { metrics, fetchMetrics }
})
