<template>
  <div class="max-w-2xl">
    <form class="card space-y-5 p-5" @submit.prevent="saveSettings">
      <div>
        <label for="s-title" class="mb-2 block text-sm font-medium">Page title / server name</label>
        <input
          id="s-title"
          v-model="settings.title"
          class="w-full rounded-lg border border-border bg-background px-3 py-2"
          placeholder="HomeServerUI"
        />
      </div>

      <div>
        <label for="s-accent" class="mb-2 block text-sm font-medium">Accent colour</label>
        <div class="flex items-center gap-3">
          <input
            id="s-accent"
            v-model="settings.accentColor"
            type="color"
            class="h-9 w-16 cursor-pointer rounded-lg border border-border bg-background p-1"
          />
          <code class="text-sm text-muted-foreground">{{ settings.accentColor }}</code>
        </div>
      </div>

      <div>
        <label class="inline-flex cursor-pointer items-center gap-2 text-sm font-medium">
          <input
            v-model="themeStore.darkMode"
            type="checkbox"
            class="h-4 w-4 cursor-pointer rounded border-border accent-primary"
          />
          Dark mode
        </label>
      </div>

      <div>
        <label for="s-port" class="mb-2 block text-sm font-medium">Listening port</label>
        <input
          id="s-port"
          v-model="settings.port"
          type="number"
          min="1"
          max="65535"
          class="w-full rounded-lg border border-border bg-background px-3 py-2"
          placeholder="8080"
        />
        <p class="mt-1 text-xs text-muted-foreground">
          Port for the web UI. A service restart is required for a change to take effect.
        </p>
      </div>

      <div class="flex items-center gap-3 border-t border-border pt-4">
        <button
          type="submit"
          :disabled="saving"
          class="rounded-md bg-primary px-4 py-2 font-medium text-white transition-colors hover:bg-primary/90 disabled:opacity-60"
        >
          {{ saving ? 'Saving...' : 'Save settings' }}
        </button>
        <p v-if="status === 'saved'" role="status" class="text-sm text-green-600 dark:text-green-400">Settings saved.</p>
        <p v-else-if="status" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ status }}</p>
      </div>
    </form>
  </div>
</template>

<script setup>
import { onMounted, ref, watch } from 'vue'
import axios from 'axios'
import { useThemeStore } from '../store/theme'

const themeStore = useThemeStore()

const settings = ref({
  title: 'HomeServerUI',
  accentColor: '#3b82f6',
  port: '8080',
  sessionTimeout: 0,
})
const saving = ref(false)
const status = ref('')

watch(
  () => settings.value.accentColor,
  (color) => document.documentElement.style.setProperty('--accent-color', color),
  { immediate: true }
)

onMounted(async () => {
  try {
    const { data } = await axios.get('/api/settings')
    settings.value = {
      title: data.ui?.title || settings.value.title,
      accentColor: data.ui?.accent_color || settings.value.accentColor,
      port: String(data.server?.port ?? settings.value.port),
      sessionTimeout: data.auth?.session_timeout ?? 0,
    }
  } catch (e) {
    status.value = e.response?.data?.error || 'Could not load settings.'
  }
})

const saveSettings = async () => {
  saving.value = true
  status.value = ''
  try {
    await axios.post('/api/settings', {
      title: settings.value.title,
      accent_color: settings.value.accentColor,
      dark_mode: themeStore.darkMode,
      port: String(settings.value.port),
      session_timeout: settings.value.sessionTimeout,
    })
    status.value = 'saved'
  } catch (e) {
    status.value = e.response?.data?.error || 'Failed to save settings.'
  } finally {
    saving.value = false
  }
}
</script>
