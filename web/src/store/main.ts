import { defineStore } from 'pinia'
import axios from 'axios'
import { ref } from 'vue'

export const useStore = defineStore('main', () => {
  const metrics = ref({
    timestamp: '',
    load_1: 0,
    load_5: 0,
    load_15: 0,
    mem_alloc: 0,
    mem_sys: 0,
    num_goroutines: 0,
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
