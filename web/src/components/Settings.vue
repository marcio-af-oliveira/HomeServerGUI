<template>
  <div class="max-w-2xl">
    <form class="card space-y-5 p-5" @submit.prevent="saveSettings">
      <div>
        <label class="inline-flex cursor-pointer items-center gap-2 text-sm font-medium">
          <input
            v-model="themeStore.darkMode"
            type="checkbox"
            class="h-4 w-4 cursor-pointer rounded border-border accent-primary"
          />
          Dark mode
        </label>
        <p class="mt-1 text-xs text-muted-foreground">Applies to this browser only.</p>
      </div>

      <p v-if="!canEdit" role="status" class="rounded-md bg-muted p-3 text-sm text-muted-foreground">
        The settings below are shared by everyone and can only be changed by members of the root group.
      </p>

      <fieldset :disabled="!canEdit" class="m-0 min-w-0 space-y-5 border-0 p-0">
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
        <label for="s-pkg" class="mb-2 block text-sm font-medium">Check for package updates</label>
        <select id="s-pkg" v-model.number="settings.packagesMinutes" class="field w-full">
          <option v-for="o in intervalOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
        </select>
        <p class="mt-1 text-xs text-muted-foreground">
          The package lists are refreshed in the background, so the Packages page already knows what can be upgraded.
        </p>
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

      </fieldset>

      <div v-if="canEdit" class="flex items-center gap-3 border-t border-border pt-4">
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
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import axios from 'axios'
import { useAuthStore } from '../store/auth'
import { useBrandingStore } from '../store/branding'
import { useThemeStore } from '../store/theme'
import { applyAccent } from '../utils/color'

const themeStore = useThemeStore()
const branding = useBrandingStore()
const auth = useAuthStore()
const canEdit = computed(() => !!auth.user?.privileged)

const settings = ref({
  title: branding.title,
  accentColor: branding.accentColor,
  port: '8080',
  sessionTimeout: 0,
  packagesMinutes: 360,
})
const saving = ref(false)
const status = ref('')

const presets = [
  { value: 0, label: 'Never (manual only)' },
  { value: 15, label: 'Every 15 minutes' },
  { value: 30, label: 'Every 30 minutes' },
  { value: 60, label: 'Every hour' },
  { value: 180, label: 'Every 3 hours' },
  { value: 360, label: 'Every 6 hours' },
  { value: 720, label: 'Every 12 hours' },
  { value: 1440, label: 'Every day' },
]
const intervalOptions = computed(() => {
  const m = settings.value.packagesMinutes
  return presets.some((p) => p.value === m) ? presets : [...presets, { value: m, label: `Every ${m} minutes` }]
})

// Preview the accent colour while it is being chosen.
watch(
  () => settings.value.accentColor,
  (color) => applyAccent(color)
)

// Leaving without saving drops the preview.
onBeforeUnmount(() => branding.apply())

onMounted(async () => {
  try {
    const { data } = await axios.get('/api/settings')
    settings.value = {
      title: data.ui?.title || settings.value.title,
      accentColor: data.ui?.accent_color || settings.value.accentColor,
      port: String(data.server?.port ?? settings.value.port),
      sessionTimeout: data.auth?.session_timeout ?? 0,
      packagesMinutes: data.packages?.check_interval_minutes ?? settings.value.packagesMinutes,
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
      packages_check_minutes: settings.value.packagesMinutes,
    })
    branding.set({ title: settings.value.title.trim(), accentColor: settings.value.accentColor })
    status.value = 'saved'
  } catch (e) {
    status.value = e.response?.data?.error || 'Failed to save settings.'
  } finally {
    saving.value = false
  }
}
</script>
