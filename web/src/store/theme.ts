import { defineStore } from 'pinia'
import { ref, computed, watch } from 'vue'

export const useThemeStore = defineStore('theme', () => {
  const accentColor = ref('#3b82f6')
  const darkMode = ref(true)
  const systemPrefersDark = ref(false)

  // Check system preference on init
  const checkSystemPref = () => {
    systemPrefersDark.value = window.matchMedia('(prefers-color-scheme: dark)').matches
  }

  // Initialize from localStorage or system preference
  const initializeFromStorage = () => {
    const saved = localStorage.getItem('homeserver-ui-theme')
    if (saved) {
      const parsed = JSON.parse(saved)
      accentColor.value = parsed.accentColor || '#3b82f6'
      darkMode.value = parsed.darkMode !== false
    } else {
      darkMode.value = systemPrefersDark.value
    }
    checkSystemPref()
    // Watch for system changes
    window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', (e) => {
      if (!localStorage.getItem('homeserver-ui-theme')) {
        darkMode.value = e.matches
      }
    })
  }

  // Save to localStorage on change
  watch([accentColor, darkMode], () => {
    localStorage.setItem('homeserver-ui-theme', JSON.stringify({
      accentColor: accentColor.value,
      darkMode: darkMode.value,
    }))
  })

  // Computed CSS class
  const bodyClass = computed(() => {
    return darkMode.value ? 'dark' : ''
  })

  return {
    accentColor,
    darkMode,
    systemPrefersDark,
    initializeFromStorage,
    bodyClass,
  }
})
