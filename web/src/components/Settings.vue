<template>
  <div class="p-4 sm:p-6 lg:p-8 max-w-2xl">
    <h2 class="text-lg font-semibold mb-6">Settings</h2>
    
    <div class="space-y-4">
      
      <!-- Page Title -->
      <div>
        <label class="block text-sm font-medium mb-2">Page Title / Server Name</label>
        <input 
          v-model="settings.title"
          class="w-full rounded-lg border-border px-3 py-2 focus outline-none focus-ring-2 focus-ring-primary/30"
          placeholder="HomeServerUI"
        />
      </div>
      
      <!-- Accent Color -->
      <div>
        <label class="block text-sm font-medium mb-2">Accent Color</label>
        <div class="flex items-center gap-2">
          <input 
            v-model="settings.accentColor"
            type="color"
            class="w-24 h-6 rounded-lg border-none focus:outline-none"
            @input="validateColor"
          />
          <div class="w-16 h-6 rounded-lg" :style="{ background: settings.accentColor }"></div>
        </div>
        <p class="text-xs text-muted-foreground mt-1">Hex color code (e.g., #3b82f6)</p>
      </div>
      
      <!-- Dark Mode Toggle -->
      <div>
        <label class="block text-sm font-medium mb-2">
          <input 
            type="checkbox"
            v-model="settings.darkMode"
            class="w-4 h-4 rounded border-border cursor-pointer accent-primary"
          />
          Dark Mode
        </label>
      </div>
      
      <!-- Server Port -->
      <div>
        <label class="block text-sm font-medium mb-2">Listening Port</label>
        <input 
          v-model="settings.port"
          type="number"
          min="1"
          max="65535"
          class="w-full rounded-lg border-border px-3 py-2 focus outline-none focus-ring-primary/30"
          :placeholder="8080"
        />
        <p class="text-xs text-muted-foreground mt-1">Port to listen on for the web UI</p>
      </div>
      
    </div>
    
    <div class="mt-6 pt-4 border-t border-border/50">
      <button 
        @click="saveSettings"
        class="w-full rounded-md bg-primary px-4 py-2 text-white font-medium hover:bg-primary/90 transition-colors"
      >
        Save Settings
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import axios from 'axios'
import { useThemeStore } from '../store/theme'

const settings = ref({
  title: 'HomeServerUI',
  accentColor: '#3b82f6',
  darkMode: true,
  port: '8080'
})

// Validate color hex format
const validateColor = (e) => {
  const value = e.target.value
  if (!/^#[0-9A-Fa-f]{6}$/.test(value)) {
    // Revert to last valid
    settings.value.accentColor = '#3b82f6'
  }
}

const themeStore = useThemeStore()

// Watch settings changes and apply to DOM
watch(
  () => settings.value.accentColor,
  (newColor) => {
    document.documentElement.style.setProperty('--accent-color', newColor)
  },
  { immediate: true }
)

watch(
  () => settings.value.darkMode,
  (newValue) => {
    themeStore.darkMode = newValue
    document.documentElement.style.setProperty('--dark-mode', newValue ? 'true' : 'false')
  }
)

// Save settings via API
const saveSettings = async () => {
  try {
    await axios.post('/api/settings', settings.value)
    // Show success - could add toast notification
  } catch (error) {
    console.error('Failed to save settings:', error)
  }
}
</script>
