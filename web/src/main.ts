import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import { useThemeStore } from './store/theme'
import router from './router'
import './style.css'

const app = createApp(App)

app.use(createPinia())
app.use(router)
app.mount('#app')

// Initialize theme from persisted storage
const themeStore = useThemeStore()
themeStore.initializeFromStorage()
// Apply saved theme CSS variables
document.documentElement.style.setProperty('--accent-color', themeStore.accentColor)
document.documentElement.style.setProperty('--dark-mode', themeStore.darkMode ? 'true' : 'false')
