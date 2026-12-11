import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import { useThemeStore } from './store/theme'
import { useRouter } from './router'

const app = createApp(App)

app.use(createPinia())
app.mount('#app')

// Initialize theme from persisted storage
const themeStore = useThemeStore()
const router = useRouter()
themeStore.initializeFromStorage()
// Apply saved theme CSS variables
document.documentElement.style.setProperty('--accent-color', themeStore.accentColor)
document.documentElement.style.setProperty('--dark-mode', themeStore.darkMode ? 'true' : 'false')
