<template>
  <div class="space-y-6">
    <p v-if="error" role="alert" class="card border-red-500/50 text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    <p v-if="notice" role="status" class="card text-sm">{{ notice }}</p>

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
              <th class="px-4 py-2 font-medium">Device</th>
              <th class="px-4 py-2 font-medium">Type</th>
              <th class="px-4 py-2 font-medium">Size</th>
              <th class="px-4 py-2 font-medium">Filesystem</th>
              <th class="px-4 py-2 font-medium">Mount</th>
              <th class="px-4 py-2"><span class="sr-only">Actions</span></th>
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
              <td class="px-4 py-2 font-mono text-xs">/dev/{{ d.name }}</td>
              <td class="px-4 py-2 text-muted-foreground">{{ d.type }}</td>
              <td class="px-4 py-2 text-muted-foreground">{{ d.size }}</td>
              <td class="px-4 py-2 text-muted-foreground">{{ d.filesystem || '-' }}</td>
              <td class="px-4 py-2 font-mono text-xs">{{ d.mount_point || '-' }}</td>
              <td class="px-4 py-2">
                <div class="flex flex-wrap justify-end gap-1">
                  <button v-if="canMount(d)" type="button" class="btn" :disabled="!!busy" @click="mountTarget = { name: d.name, path: `/mnt/${d.name}`, persist: false }">Mount</button>
                  <button v-if="canUnmount(d)" type="button" class="btn" :disabled="!!busy" @click="unmount(d)">Unmount</button>
                  <button v-if="d.type === 'part'" type="button" class="btn" :disabled="!!busy" @click="openFormat(d)">Format</button>
                  <button v-if="d.type === 'part'" type="button" class="btn" :disabled="!!busy" @click="openLabel(d)">Label</button>
                  <button v-if="d.type === 'part'" type="button" class="btn" :disabled="!!busy" @click="deletePartition(d)">Delete</button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <form v-if="mountTarget" class="card flex flex-wrap items-end gap-3" @submit.prevent="mount">
      <div class="min-w-0 flex-1">
        <label class="mb-1 block text-sm font-medium">Mount /dev/{{ mountTarget.name }} at</label>
        <input v-model.trim="mountTarget.path" class="field w-full font-mono" required spellcheck="false" />
        <label class="mt-2 inline-flex items-center gap-2 text-xs text-muted-foreground">
          <input v-model="mountTarget.persist" type="checkbox" class="h-4 w-4 rounded border-border accent-primary" />
          Add to /etc/fstab for mount at boot
        </label>
      </div>
      <button type="submit" class="btn btn-primary" :disabled="!!busy">Mount</button>
      <button type="button" class="btn" @click="mountTarget = null">Cancel</button>
    </form>

    <form v-if="formatTarget" class="card space-y-3" @submit.prevent="formatPartition">
      <h3 class="text-sm font-semibold text-muted-foreground">Format {{ formatTarget }}</h3>
      <div class="grid grid-cols-1 gap-2 md:grid-cols-3">
        <select v-model="formatForm.filesystem" class="field">
          <option v-for="f in filesystems" :key="f" :value="f">{{ f }}</option>
        </select>
        <input v-model.trim="formatForm.label" class="field" placeholder="Optional label" spellcheck="false" />
        <input v-model.trim="formatForm.confirm" class="field" :placeholder="`Type ${formatTarget} to confirm`" spellcheck="false" />
      </div>
      <p class="text-xs text-muted-foreground">Available tools: {{ toolStatus }}</p>
      <div class="flex gap-2">
        <button type="submit" class="btn btn-primary" :disabled="!!busy">Format</button>
        <button type="button" class="btn" @click="formatTarget = ''">Cancel</button>
      </div>
    </form>

    <form v-if="labelTarget" class="card space-y-3" @submit.prevent="setLabel">
      <h3 class="text-sm font-semibold text-muted-foreground">Set Label / Name for {{ labelTarget }}</h3>
      <div class="grid grid-cols-1 gap-2 md:grid-cols-3">
        <select v-model="labelForm.filesystem" class="field">
          <option value="">Auto-detect FS</option>
          <option v-for="f in filesystems" :key="f" :value="f">{{ f }}</option>
        </select>
        <input v-model.trim="labelForm.label" class="field" placeholder="Filesystem label" spellcheck="false" required />
        <input v-model.trim="labelForm.partName" class="field" placeholder="Optional GPT partition name" spellcheck="false" />
      </div>
      <div class="flex gap-2">
        <button type="submit" class="btn btn-primary" :disabled="!!busy">Apply</button>
        <button type="button" class="btn" @click="labelTarget = ''">Cancel</button>
      </div>
    </form>

    <form class="card space-y-3" @submit.prevent="setPermissions">
      <h2 class="text-sm font-semibold text-muted-foreground">Mount Point Permissions</h2>
      <div class="grid grid-cols-1 gap-2 md:grid-cols-3">
        <input v-model.trim="permForm.path" class="field" placeholder="/mnt/data" spellcheck="false" required />
        <input v-model.trim="permForm.mode" class="field" placeholder="chmod mode (e.g. 775)" spellcheck="false" />
        <input v-model.trim="permForm.owner" class="field" placeholder="owner or owner:group" spellcheck="false" />
      </div>
      <button type="submit" class="btn" :disabled="!!busy">Apply permissions</button>
    </form>

    <section v-if="usage.length" aria-label="Filesystem usage">
      <h2 class="mb-3 text-sm font-semibold text-muted-foreground">Usage</h2>
      <div class="card overflow-x-auto p-0">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border text-muted-foreground">
            <tr>
              <th class="px-4 py-2 font-medium">Mounted on</th>
              <th class="px-4 py-2 font-medium">Type</th>
              <th class="px-4 py-2 font-medium">Used</th>
              <th class="px-4 py-2 font-medium">Free</th>
              <th class="px-4 py-2 font-medium">Use</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="u in usage" :key="u.mounted_on" class="border-b border-border/50 last:border-0">
              <td class="px-4 py-2 font-mono text-xs">{{ u.mounted_on }}</td>
              <td class="px-4 py-2 text-muted-foreground">{{ u.type }}</td>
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
              <th class="px-4 py-2 font-medium">Device</th>
              <th class="px-4 py-2 font-medium">Mount point</th>
              <th class="px-4 py-2 font-medium">Type</th>
              <th class="px-4 py-2 font-medium">Options</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="f in fstab" :key="f.device + f.mount" class="border-b border-border/50 last:border-0">
              <td class="max-w-[14rem] truncate px-4 py-2 font-mono text-xs" :title="f.device">{{ f.device }}</td>
              <td class="px-4 py-2 font-mono text-xs">{{ f.mount }}</td>
              <td class="px-4 py-2 text-muted-foreground">{{ f.type }}</td>
              <td class="max-w-xs truncate px-4 py-2 text-muted-foreground" :title="f.options">{{ f.options }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <section aria-label="Create partition">
      <h2 class="mb-3 text-sm font-semibold text-muted-foreground">Create Partition</h2>
      <div class="card space-y-3">
        <div class="grid grid-cols-1 gap-2 md:grid-cols-2 lg:grid-cols-4">
          <input v-model.trim="createForm.disk" class="field" placeholder="Disk path (/dev/sda)" spellcheck="false" />
          <select v-model="createForm.tableType" class="field">
            <option value="">Keep current table</option>
            <option value="gpt">GPT (mklabel)</option>
            <option value="msdos">MBR / msdos (mklabel)</option>
          </select>
          <input v-model.trim="createForm.start" class="field" placeholder="Start (e.g. 1MiB)" spellcheck="false" />
          <input v-model.trim="createForm.end" class="field" placeholder="End (e.g. 100%)" spellcheck="false" />
          <select v-model="createForm.partitionType" class="field">
            <option value="primary">primary</option>
            <option value="logical">logical</option>
            <option value="extended">extended</option>
          </select>
          <select v-model="createForm.filesystemHint" class="field">
            <option value="">No filesystem hint</option>
            <option v-for="f in filesystems" :key="f" :value="f">{{ f }}</option>
          </select>
          <input v-model.trim="createForm.name" class="field" placeholder="Optional GPT partition name" spellcheck="false" />
          <input v-model.trim="createForm.confirm" class="field" placeholder="Type disk path if changing table" spellcheck="false" />
        </div>
        <button type="button" class="btn btn-primary" :disabled="!!busy || !createForm.disk || !createForm.start || !createForm.end" @click="createPartition">
          Create Partition
        </button>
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
const tools = ref([])
const loading = ref(false)
const busy = ref('')
const error = ref('')
const notice = ref('')
const mountTarget = ref(null)
const formatTarget = ref('')
const labelTarget = ref('')

const filesystems = ['ext4', 'xfs', 'btrfs', 'exfat', 'vfat', 'ntfs']
const SYSTEM_MOUNTS = ['/', '/boot', '/boot/efi', '/boot/firmware', '/usr', '/var']
const VIRTUAL_FS = /^(squashfs|overlay|tmpfs|devtmpfs|efivarfs)$/

const createForm = ref({
  disk: '',
  tableType: '',
  partitionType: 'primary',
  filesystemHint: '',
  start: '',
  end: '',
  name: '',
  confirm: '',
})

const formatForm = ref({ filesystem: 'ext4', label: '', confirm: '' })
const labelForm = ref({ filesystem: '', label: '', partName: '' })
const permForm = ref({ path: '', mode: '', owner: '' })

const devices = computed(() => rawDevices.value.filter((d) => d.type === 'disk' || d.type === 'part'))
const toolStatus = computed(() => tools.value.map((t) => `${t.filesystem}:${t.available ? 'ok' : 'missing'}`).join(' | ') || 'Unknown')

const errMsg = (e, fallback) => e.response?.data?.error || e.message || fallback
const percent = (s) => parseInt(s, 10) || 0
const realMount = (d) => !!d.mount_point && !d.mount_point.startsWith('[')
const isSystem = (d) => SYSTEM_MOUNTS.includes(d.mount_point)
const canUnmount = (d) => realMount(d) && !isSystem(d)
const canMount = (d) => d.type === 'part' && !d.mount_point && !!d.filesystem && d.filesystem !== 'swap'

async function load() {
  loading.value = true
  error.value = ''
  const [dev, use, tab, t] = await Promise.allSettled([
    axios.get('/api/disks'),
    axios.get('/api/disks/usage'),
    axios.get('/api/disks/fstab'),
    axios.get('/api/disks/tools'),
  ])
  if (dev.status === 'fulfilled') rawDevices.value = dev.value.data.devices ?? []
  else error.value = errMsg(dev.reason, 'Could not list disks (is lsblk installed?).')
  if (use.status === 'fulfilled') usage.value = (use.value.data.usage ?? []).filter((u) => !VIRTUAL_FS.test(u.type))
  if (tab.status === 'fulfilled') fstab.value = tab.value.data.entries ?? []
  if (t.status === 'fulfilled') tools.value = t.value.data.format_tools ?? []
  loading.value = false
}

async function act(label, request, done) {
  busy.value = label
  error.value = ''
  notice.value = ''
  try {
    await request()
    notice.value = done
    await load()
  } catch (e) {
    error.value = errMsg(e, `${label} failed.`)
  } finally {
    busy.value = ''
  }
}

function mount() {
  const { name, path } = mountTarget.value
  return act('Mounting', async () => {
    await axios.post('/api/disks/mount', { device: `/dev/${name}`, mount_point: path })
    if (mountTarget.value.persist) {
      await axios.post('/api/disks/fstab', {
        device: `/dev/${name}`,
        mount: path,
        type: 'auto',
        options: 'defaults,nofail',
        dump: 0,
        pass: 2,
      })
    }
  }, `Mounted /dev/${name} at ${path}.`).finally(() => {
    mountTarget.value = null
  })
}

function unmount(d) {
  if (!window.confirm(`Unmount ${d.mount_point}? Anything using it will lose access.`)) return
  return act('Unmounting', () => axios.post('/api/disks/unmount', { mount_point: d.mount_point }), `Unmounted ${d.mount_point}.`)
}

function createPartition() {
  if (createForm.value.tableType && createForm.value.confirm !== createForm.value.disk) {
    error.value = `Type ${createForm.value.disk} in confirmation to change partition table.`
    return
  }
  return act(
    'Creating partition',
    () => axios.post('/api/disks/partition/create', {
      disk: createForm.value.disk,
      table_type: createForm.value.tableType,
      partition_type: createForm.value.partitionType,
      filesystem_hint: createForm.value.filesystemHint,
      start: createForm.value.start,
      end: createForm.value.end,
      name: createForm.value.name,
      confirm_target: createForm.value.confirm,
    }),
    'Partition created.'
  )
}

function openFormat(d) {
  formatTarget.value = `/dev/${d.name}`
  formatForm.value = { filesystem: d.filesystem || 'ext4', label: d.label || '', confirm: '' }
}

function formatPartition() {
  if (formatForm.value.confirm !== formatTarget.value) {
    error.value = `Type ${formatTarget.value} in confirmation to format.`
    return
  }
  return act(
    'Formatting partition',
    () => axios.post('/api/disks/partition/format', {
      partition: formatTarget.value,
      filesystem: formatForm.value.filesystem,
      label: formatForm.value.label,
      confirm_target: formatForm.value.confirm,
    }),
    `${formatTarget.value} formatted as ${formatForm.value.filesystem}.`
  ).finally(() => {
    formatTarget.value = ''
  })
}

function openLabel(d) {
  labelTarget.value = `/dev/${d.name}`
  labelForm.value = { filesystem: d.filesystem || '', label: d.label || '', partName: '' }
}

async function setLabel() {
  await act(
    'Updating labels',
    async () => {
      await axios.post('/api/disks/partition/label', {
        partition: labelTarget.value,
        filesystem: labelForm.value.filesystem,
        label: labelForm.value.label,
      })
      if (labelForm.value.partName) {
        await axios.post('/api/disks/partition/name', {
          partition: labelTarget.value,
          name: labelForm.value.partName,
        })
      }
    },
    `Label updated for ${labelTarget.value}.`
  )
  labelTarget.value = ''
}

function deletePartition(d) {
  const target = `/dev/${d.name}`
  const typed = window.prompt(`Destructive action: type ${target} to delete this partition.`) || ''
  if (typed !== target) return
  return act(
    'Deleting partition',
    () => axios.post('/api/disks/partition/delete', { partition: target, confirm_target: typed }),
    `${target} deleted.`
  )
}

function setPermissions() {
  return act(
    'Applying permissions',
    () => axios.post('/api/disks/permissions', {
      path: permForm.value.path,
      mode: permForm.value.mode,
      owner: permForm.value.owner,
    }),
    `Permissions updated for ${permForm.value.path}.`
  )
}

onMounted(load)
</script>
