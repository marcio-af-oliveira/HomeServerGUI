import { defineStore } from 'pinia'
import axios from 'axios'
import { ref } from 'vue'

// Reboot notice and the reboot action itself.
export const useSystemStore = defineStore('system', () => {
  const rebootRequired = ref(false)
  const rebootPackages = ref<string[]>([])
  // True from the moment a reboot was requested until the server answers again.
  const rebooting = ref(false)
  // True from the moment a shutdown was requested until the host answers again.
  const shuttingDown = ref(false)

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
    waitForServer('reboot')
    return null
  }

  async function shutdown(): Promise<string | null> {
    try {
      await axios.post('/api/system/shutdown')
    } catch (e: any) {
      return e.response?.data?.error || 'Could not shut down the system.'
    }
    shuttingDown.value = true
    waitForServer('shutdown')
    return null
  }

  function waitForServer(action: 'reboot' | 'shutdown') {
    let wentDown = false
    const started = Date.now()
    const timer = setInterval(async () => {
      try {
        await axios.get('/api/branding', { timeout: 2500 })
        // Only trust an answer after the server was seen gone, or after a
        // generous delay in case the reboot was so fast we never noticed.
        if (wentDown || Date.now() - started > 60_000) {
          clearInterval(timer)
          rebooting.value = false
          shuttingDown.value = false
          window.location.reload()
        }
      } catch {
        wentDown = true
        if (action === 'shutdown' && Date.now() - started > 90_000) {
          clearInterval(timer)
        }
      }
    }, 3000)
  }

  return { rebootRequired, rebootPackages, rebooting, shuttingDown, checkReboot, reboot, shutdown }
})
