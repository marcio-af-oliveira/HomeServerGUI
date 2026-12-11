import { defineStore } from 'pinia'
import axios from 'axios'
import { computed, ref } from 'vue'

interface Me {
  username: string
  home: string
  is_admin: boolean
}

export const useAuthStore = defineStore('auth', () => {
  const user = ref<Me | null>(null)
  // True once the first /api/auth/me check has finished (success or not).
  const loaded = ref(false)

  const isAuthenticated = computed(() => user.value !== null)
  const isAdmin = computed(() => user.value?.is_admin === true)

  async function fetchMe() {
    try {
      const { data } = await axios.get('/api/auth/me')
      user.value = { username: data.username, home: data.home, is_admin: !!data.is_admin }
    } catch {
      user.value = null
    } finally {
      loaded.value = true
    }
  }

  async function ensureLoaded() {
    if (!loaded.value) await fetchMe()
  }

  async function login(username: string, password: string) {
    await axios.post('/api/auth/login', { username, password })
    await fetchMe()
  }

  async function logout() {
    try {
      await axios.post('/api/auth/logout')
    } finally {
      user.value = null
    }
  }

  return { user, loaded, isAuthenticated, isAdmin, fetchMe, ensureLoaded, login, logout }
})
