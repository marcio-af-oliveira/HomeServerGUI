import { defineStore } from 'pinia'
import axios from 'axios'
import { ref } from 'vue'
import { applyAccent } from '../utils/color'

const DEFAULT_TITLE = 'HomeServerUI'
const DEFAULT_ACCENT = '#3b82f6'

// The server-wide name and accent colour (Settings page). They come from a
// public endpoint so the login page is branded too.
export const useBrandingStore = defineStore('branding', () => {
  const title = ref(DEFAULT_TITLE)
  const accentColor = ref(DEFAULT_ACCENT)

  // Pushes the current values into the page: tab title and colour tokens.
  function apply() {
    document.title = title.value
    applyAccent(accentColor.value)
  }

  function set(next: { title?: string; accentColor?: string }) {
    if (next.title) title.value = next.title
    if (next.accentColor) accentColor.value = next.accentColor
    apply()
  }

  async function load() {
    try {
      const { data } = await axios.get('/api/branding')
      set({ title: data.title, accentColor: data.accent_color })
    } catch {
      apply()
    }
  }

  return { title, accentColor, apply, set, load }
})
