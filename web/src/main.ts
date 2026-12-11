import { createApp } from 'vue'
import { createPinia } from 'pinia'
import axios from 'axios'
import App from './App.vue'
import { useThemeStore } from './store/theme'
import { useAuthStore } from './store/auth'
import router from './router'
import './style.css'

const app = createApp(App)

app.use(createPinia())

// An expired or missing session on any API call sends the user to the login page.
axios.interceptors.response.use(undefined, (error) => {
  const url = error.config?.url ?? ''
  if (error.response?.status === 401 && !url.startsWith('/api/auth/')) {
    useAuthStore().user = null
    const current = router.currentRoute.value
    if (!current.meta.public) {
      router.replace({ name: 'login', query: { redirect: current.fullPath } })
    }
  }
  return Promise.reject(error)
})

app.use(router)
app.mount('#app')

// Initialize theme from persisted storage
const themeStore = useThemeStore()
themeStore.initializeFromStorage()
// Apply saved theme CSS variables
document.documentElement.style.setProperty('--accent-color', themeStore.accentColor)
document.documentElement.style.setProperty('--dark-mode', themeStore.darkMode ? 'true' : 'false')
