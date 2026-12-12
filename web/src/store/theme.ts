import { defineStore } from 'pinia'
import { ref, computed, watch } from 'vue'

export const useThemeStore = defineStore('theme', () => {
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
      darkMode.value = parsed.darkMode !== false
    } else {
      darkMode.value = true
    }
    checkSystemPref()
    // Keep dark as default when no explicit preference was saved.
    window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
      if (!localStorage.getItem('homeserver-ui-theme')) {
        darkMode.value = true
      }
    })
  }

  // Save to localStorage on change
  watch(darkMode, () => {
    localStorage.setItem('homeserver-ui-theme', JSON.stringify({
      darkMode: darkMode.value,
    }))
  })

  // Computed CSS class
  const bodyClass = computed(() => {
    return darkMode.value ? 'dark' : ''
  })

  return {
    darkMode,
    systemPrefersDark,
    initializeFromStorage,
    bodyClass,
  }
})
