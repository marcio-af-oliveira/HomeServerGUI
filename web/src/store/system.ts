import { defineStore } from 'pinia'
import axios from 'axios'
import { ref } from 'vue'

// Reboot notice and the reboot action itself.
export const useSystemStore = defineStore('system', () => {
  const rebootRequired = ref(false)
  const rebootPackages = ref<string[]>([])
  // True from the moment a reboot was requested until the server answers again.
  const rebooting = ref(false)

  async function checkReboot() {
    try {
      const { data } = await axios.get('/api/system/reboot-required')
      rebootRequired.value = !!data.required
      rebootPackages.value = data.packages ?? []
    } catch {
      // Not signed in or the server is unreachable: leave the last state alone.
    }
  }

  // Asks the server to reboot, then waits until it is back and reloads the page.
  async function reboot(): Promise<string | null> {
    try {
      await axios.post('/api/system/reboot')
    } catch (e: any) {
      return e.response?.data?.error || 'Could not reboot the system.'
    }
    rebooting.value = true
    waitForServer()
    return null
  }

  function waitForServer() {
    let wentDown = false
    const started = Date.now()
    const timer = setInterval(async () => {
      try {
        await axios.get('/api/branding', { timeout: 2500 })
        // Only trust an answer after the server was seen gone, or after a
        // generous delay in case the reboot was so fast we never noticed.
        if (wentDown || Date.now() - started > 60_000) {
          clearInterval(timer)
          window.location.reload()
        }
      } catch {
        wentDown = true
      }
    }, 3000)
  }

  return { rebootRequired, rebootPackages, rebooting, checkReboot, reboot }
})
