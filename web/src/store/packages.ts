import { defineStore } from 'pinia'
import axios from 'axios'
import { ref } from 'vue'

export const usePackagesStore = defineStore('packages', () => {
  const updatesAvailableCount = ref(0)
  const checking = ref(false)
  const checkedAt = ref<string | null>(null)
  const error = ref('')

  function applyStatus(data: any) {
    updatesAvailableCount.value = Number(data?.updates_available_count ?? data?.count ?? 0)
    checking.value = !!data?.checking
    checkedAt.value = data?.checked_at ?? null
    error.value = data?.error || ''
  }

  async function fetchStatus() {
    const { data } = await axios.get('/api/packages/status')
    applyStatus(data)
  }

  return { updatesAvailableCount, checking, checkedAt, error, applyStatus, fetchStatus }
})
