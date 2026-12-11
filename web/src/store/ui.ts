import { defineStore } from 'pinia'
import { ref } from 'vue'

const COLLAPSED_KEY = 'homeserver-ui-sidebar-collapsed'

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSED_KEY) === '1'
  } catch {
    return false
  }
}

export const useUiStore = defineStore('ui', () => {
  // Desktop sidebar: expanded (labels) or collapsed (icons only). Persisted.
  const collapsed = ref(readCollapsed())
  // Mobile navigation drawer. Not persisted.
  const mobileOpen = ref(false)

  const toggleCollapsed = () => {
    collapsed.value = !collapsed.value
    try {
      localStorage.setItem(COLLAPSED_KEY, collapsed.value ? '1' : '0')
    } catch {
      // Storage can be unavailable (private mode); the state still works in memory.
    }
  }

  return { collapsed, mobileOpen, toggleCollapsed }
})
