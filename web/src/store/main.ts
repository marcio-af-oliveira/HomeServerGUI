import { defineStore } from 'pinia'
import axios from 'axios'

export const useStore = defineStore('main', () => {
  const metrics = ref({
    cpu: { UsagePercent: 0, Load1: 0, Load5: 0, Load15: 0, Model: '', PerCore: [], Cores: 0, Temperature: 0 },
    memory: { Total: 0, Available: 0, Used: 0, Free: 0, Cached: 0, Buffers: 0, UsedPercent: 0, SwapTotal: 0, SwapUsed: 0, SwapFree: 0, SwapUsedPercent: 0 },
    temperatures: [] as Array<{label: string, value: number}>,
    network: [] as Array<{interface: string, ip_address: string, bytes_sent: number, bytes_recv: number, sent_per_sec: number, recv_per_sec: number}>,
    system: { hostname: '', os: '', kernel: '', uptime: '', uptime_seconds: number, platform: '', platform_family: '', boot_time: '' },
    disk_usage: [] as Array<{path: string, device: string, total: number, used: number, free: number, used_percent: number, inodes_total: number, inodes_used: number, inodes_free: number}>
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
