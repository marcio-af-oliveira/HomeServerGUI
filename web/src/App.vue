<template>
  <div class="min-h-screen bg-background text-foreground">
    <header class="border-b border-border/50 bg-background/80 backdrop-blur-sm">
      <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        <div class="flex items-center justify-between h-16">
          <div class="flex items-center gap-3">
            <div class="w-10 h-10 rounded-lg bg-primary/20 flex items-center justify-center">
              <svg class="h-6 w-6 text-primary" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path d="M3 3v2h20v20H3zM12 8v8M8 12h8"/>
              </svg>
            </div>
            <h1 class="text-xl font-semibold tracking-tighter">HomeServerUI</h1>
          </div>
          
          <div class="flex items-center gap-4">
            <button 
              @click="toggleDarkMode"
              class="rounded-md bg-primary/10 px-3 py-1.5 text-sm text-primary hover:bg-primary/20 transition-colors"
              title="Toggle dark mode">
              <svg v-if="isDark" class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>
              </svg>
              <svg v-else class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <circle cx="12" cy="12" r="5"/>
                <path d="M12 1v2M12 21v2M4.22 4.22l1.42 1.42M18.36 18.36l1.42 1.42M1 12h2M21 12h2M4.22 19.78l1.42-1.42M18.36 5.64l1.42-1.42"/>
              </svg>
            </button>
            
            <button 
              @click="openSettings"
              class="rounded-md bg-secondary/10 px-3 py-1.5 text-sm text-secondary hover:bg-secondary/20 transition-colors"
              title="Settings">
              <svg class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path d="M21 15v4a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11l2.576 6.44a2.8 2.8 0 0 1 .022 2.625L21 15z"/>
              </svg>
            </button>
          </div>
        </div>
      </div>
    </header>

    <main class="min-h-[calc(100vh-4rem)]">
      <router-view />
    </main>

    <footer class="border-t border-border/50 bg-background/80 backdrop-blur-sm">
      <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-4">
        <div class="flex flex-col sm:flex-row justify-between items-center text-sm text-muted-foreground">
          <span>HomeServerUI v1.0.0</span>
          <span>v1.0.0</span>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { useThemeStore } from './store/theme'
import { useRouter } from 'vue-router'

const themeStore = useThemeStore()
const isDark = ref(themeStore.darkMode)

watch(
  () => themeStore.darkMode,
  (newValue) => {
    isDark.value = newValue
    document.documentElement.style.setProperty('--dark-mode', newValue ? 'true' : 'false')
  }
)

const router = useRouter()
const toggleDarkMode = () => {
  themeStore.darkMode = !themeStore.darkMode
}

const openSettings = () => {
  router.push('/settings')
}
</script>

<style scoped>
:root {
  --background: oklch(100% 0 0);
  --foreground: oklch(20% 0 0);
  --card: oklch(100% 0 0);
  --border: oklch(90% 0 0);
  --input: oklch(90% 0 0);
  --primary: oklch(27.5% 0.4 270);
  --secondary: oklch(30% 0.2 250);
  --accent: oklch(42% 0.3 190);
  --muted: oklch(60% 0 0);
  --accent-hover: oklch(40% 0.3 190);
}

@media (prefers-color-scheme: dark) {
  :root {
    --background: oklch(15% 0 0);
    --foreground: oklch(80% 0 0);
    --card: oklch(20% 0 0);
    --border: oklch(30% 0 0);
    --input: oklch(25% 0 0);
    --primary: oklch(42% 0.4 270);
    --secondary: oklch(40% 0.3 250);
    --accent: oklch(55% 0.3 200);
    --muted: oklch(40% 0 0);
  }
}

@media (forced-color-adjust: active) {
  :root {
    --background: #0a0a0a;
    --foreground: #e5e5e5;
    --card: #181818;
    --border: #3f3f3f;
    --input: #272727;
    --primary: #a5f3fc;
    --secondary: #cfeaff;
    --accent: #bfdbfe;
  }
}
</style>
