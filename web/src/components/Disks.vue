<template>
  <div class="space-y-6">
    <p v-if="error" role="alert" class="card border-red-500/50 text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    <p v-if="notice" role="status" class="card text-sm">{{ notice }}</p>

    <!-- Mount form -->
    <form v-if="mountTarget" class="card flex flex-wrap items-end gap-3" @submit.prevent="doMount">
      <div class="min-w-0 flex-1">
        <label for="mount-path" class="mb-1 block text-sm font-medium">Mount /dev/{{ mountTarget.name }} at</label>
        <input id="mount-path" v-model.trim="mountTarget.path" class="field w-full font-mono" spellcheck="false" required />
      </div>
      <button type="submit" class="btn btn-primary" :disabled="!!busy">Mount</button>
      <button type="button" class="btn" @click="mountTarget = null">Cancel</button>
    </form>

    <section aria-label="Devices">
      <div class="mb-3 flex items-center justify-between">
        <h2 class="text-sm font-semibold text-muted-foreground">Devices</h2>
        <button type="button" class="btn" :disabled="loading || !!busy" @click="load">
          <Icon name="refresh-cw" :size="16" /> Refresh
        </button>
      </div>
      <div class="card overflow-x-auto p-0">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border text-muted-foreground">
            <tr>
              <th scope="col" class="px-4 py-2 font-medium">Device</th>
              <th scope="col" class="px-4 py-2 font-medium">Size</th>
              <th scope="col" class="hidden px-4 py-2 font-medium sm:table-cell">Filesystem</th>
              <th scope="col" class="hidden px-4 py-2 font-medium md:table-cell">Label / model</th>
              <th scope="col" class="px-4 py-2 font-medium">Mounted at</th>
              <th scope="col" class="w-24 px-4 py-2"><span class="sr-only">Actions</span></th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="6" class="px-4 py-6 text-center text-muted-foreground">Loading...</td>
            </tr>
            <tr v-else-if="!devices.length">
              <td colspan="6" class="px-4 py-6 text-center text-muted-foreground">No disks found.</td>
            </tr>
            <tr v-for="d in devices" :key="d.name" class="border-b border-border/50 last:border-0">
              <td class="px-4 py-2 font-medium">
                <span class="inline-flex items-center gap-2" :class="d.type === 'part' ? 'pl-4' : ''">
                  <Icon name="hard-drive" :size="16" class="text-muted-foreground" />
                  {{ d.name }}
                </span>
              </td>
              <td class="px-4 py-2 text-muted-foreground">{{ d.size }}</td>
              <td class="hidden px-4 py-2 text-muted-foreground sm:table-cell">{{ d.filesystem || '-' }}</td>
              <td class="hidden px-4 py-2 text-muted-foreground md:table-cell">{{ d.label || d.model || '-' }}</td>
              <td class="px-4 py-2 font-mono text-xs text-muted-foreground">{{ d.mount_point || '-' }}</td>
              <td class="px-4 py-2 text-right">
                <button
                  v-if="canUnmount(d)"
                  type="button"
                  class="btn"
                  :disabled="!!busy"
                  :aria-label="`Unmount ${d.name}`"
                  @click="doUnmount(d)"
                >
                  <Icon name="unplug" :size="16" /> Unmount
                </button>
                <button
                  v-else-if="canMount(d)"
                  type="button"
                  class="btn"
                  :disabled="!!busy"
                  :aria-label="`Mount ${d.name}`"
                  @click="mountTarget = { name: d.name, path: `/mnt/${d.name}` }"
                >
                  <Icon name="plug" :size="16" /> Mount
                </button>
                <span v-else-if="d.mount_point && isSystem(d)" class="text-xs text-muted-foreground" title="Needed by the running system">
                  System
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <section v-if="usage.length" aria-label="Filesystem usage">
      <h2 class="mb-3 text-sm font-semibold text-muted-foreground">Usage</h2>
      <div class="card overflow-x-auto p-0">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border text-muted-foreground">
            <tr>
              <th scope="col" class="px-4 py-2 font-medium">Mounted on</th>
              <th scope="col" class="hidden px-4 py-2 font-medium sm:table-cell">Type</th>
              <th scope="col" class="px-4 py-2 font-medium">Used</th>
              <th scope="col" class="px-4 py-2 font-medium">Free</th>
              <th scope="col" class="px-4 py-2 font-medium">Use</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="u in usage" :key="u.mounted_on" class="border-b border-border/50 last:border-0">
              <td class="px-4 py-2 font-mono text-xs">{{ u.mounted_on }}</td>
              <td class="hidden px-4 py-2 text-muted-foreground sm:table-cell">{{ u.type }}</td>
              <td class="px-4 py-2 text-muted-foreground">{{ u.used }} / {{ u.size }}</td>
              <td class="px-4 py-2 text-muted-foreground">{{ u.available }}</td>
              <td class="px-4 py-2" :class="percent(u.use_percent) > 90 ? 'font-semibold text-danger' : ''">{{ u.use_percent }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <section v-if="fstab.length" aria-label="fstab">
      <h2 class="mb-3 text-sm font-semibold text-muted-foreground">Mounted at boot (/etc/fstab)</h2>
      <div class="card overflow-x-auto p-0">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border text-muted-foreground">
            <tr>
              <th scope="col" class="px-4 py-2 font-medium">Device</th>
              <th scope="col" class="px-4 py-2 font-medium">Mount point</th>
              <th scope="col" class="hidden px-4 py-2 font-medium sm:table-cell">Type</th>
              <th scope="col" class="hidden px-4 py-2 font-medium md:table-cell">Options</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="f in fstab" :key="f.device + f.mount" class="border-b border-border/50 last:border-0">
              <td class="max-w-[14rem] truncate px-4 py-2 font-mono text-xs" :title="f.device">{{ f.device }}</td>
              <td class="px-4 py-2 font-mono text-xs">{{ f.mount }}</td>
              <td class="hidden px-4 py-2 text-muted-foreground sm:table-cell">{{ f.type }}</td>
              <td class="hidden max-w-xs truncate px-4 py-2 text-muted-foreground md:table-cell" :title="f.options">{{ f.options }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import axios from 'axios'
import Icon from './Icon.vue'

const rawDevices = ref([])
const usage = ref([])
const fstab = ref([])
const loading = ref(false)
const busy = ref('')
const error = ref('')
const notice = ref('')
const mountTarget = ref(null)

// Mount points the running system depends on; never offered for unmounting.
const SYSTEM_MOUNTS = ['/', '/boot', '/boot/firmware', '/usr', '/var', '/home']
const VIRTUAL_FS = /^(squashfs|overlay|tmpfs|devtmpfs|efivarfs)$/

// Disks and partitions only; loop devices, optical drives etc. are noise here.
const devices = computed(() => rawDevices.value.filter((d) => d.type === 'disk' || d.type === 'part'))

const realMount = (d) => !!d.mount_point && !d.mount_point.startsWith('[')
const isSystem = (d) => SYSTEM_MOUNTS.includes(d.mount_point)
const canUnmount = (d) => realMount(d) && !isSystem(d)
const canMount = (d) => d.type === 'part' && !d.mount_point && !!d.filesystem && d.filesystem !== 'swap'
const percent = (s) => parseInt(s, 10) || 0

const errMsg = (e, fallback) => e.response?.data?.error || fallback

async function load() {
  loading.value = true
  error.value = ''
  const [dev, use, tab] = await Promise.allSettled([
    axios.get('/api/disks'),
    axios.get('/api/disks/usage'),
    axios.get('/api/disks/fstab'),
  ])
  if (dev.status === 'fulfilled') rawDevices.value = dev.value.data.devices ?? []
  else error.value = errMsg(dev.reason, 'Could not list disks (is lsblk installed?).')
  if (use.status === 'fulfilled') usage.value = (use.value.data.usage ?? []).filter((u) => !VIRTUAL_FS.test(u.type))
  if (tab.status === 'fulfilled') fstab.value = tab.value.data.entries ?? []
  loading.value = false
}

async function act(label, request, done) {
  busy.value = label
  error.value = ''
  notice.value = ''
  try {
    await request()
    notice.value = done
    mountTarget.value = null
    await load()
  } catch (e) {
    error.value = errMsg(e, `${label} failed.`)
  } finally {
    busy.value = ''
  }
}

function doMount() {
  const { name, path } = mountTarget.value
  return act('Mounting', () => axios.post('/api/disks/mount', { device: `/dev/${name}`, mount_point: path }), `Mounted /dev/${name} at ${path}.`)
}

function doUnmount(d) {
  if (!window.confirm(`Unmount ${d.mount_point}? Anything using it will lose access.`)) return
  return act('Unmounting', () => axios.post('/api/disks/unmount', { mount_point: d.mount_point }), `Unmounted ${d.mount_point}.`)
}

onMounted(load)
</script>
