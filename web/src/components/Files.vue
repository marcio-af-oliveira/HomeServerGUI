<template>
  <div class="space-y-4">
    <div v-if="editing" class="card space-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <Icon name="file-text" :size="18" class="text-primary" />
        <h2 class="min-w-0 flex-1 truncate font-mono text-sm" :title="editing.path">{{ editing.path }}</h2>
        <span v-if="dirty" class="text-xs text-muted-foreground">Unsaved changes</span>
        <span v-else-if="saved" role="status" class="text-xs text-green-600 dark:text-green-400">Saved</span>
        <button type="button" class="btn btn-primary" :disabled="editorBusy || !dirty" @click="saveFile">
          <Icon name="save" :size="16" /> {{ editorBusy ? 'Saving...' : 'Save' }}
        </button>
        <button type="button" class="btn" @click="closeEditor">
          <Icon name="x" :size="16" /> Close
        </button>
      </div>
      <p v-if="editorError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ editorError }}</p>
      <label for="file-editor" class="sr-only">Contents of {{ editing.name }}</label>
      <textarea
        id="file-editor"
        v-model="editorText"
        class="field h-[65vh] w-full resize-y whitespace-pre font-mono text-sm leading-relaxed"
        wrap="off"
        spellcheck="false"
        autocapitalize="none"
        @keydown.ctrl.s.prevent="saveFile"
        @keydown.meta.s.prevent="saveFile"
      ></textarea>
      <p class="text-xs text-muted-foreground">Saved with your own account's permissions. Ctrl+S saves.</p>
    </div>

    <template v-else>
    <form class="flex items-center gap-2" @submit.prevent="load(pathInput)">
      <button
        type="button"
        class="icon-btn"
        title="Parent directory"
        aria-label="Go to parent directory"
        :disabled="currentPath === rootPath"
        @click="load(parentPath)"
      >
        <Icon name="arrow-up" :size="18" />
      </button>
      <label for="files-path" class="sr-only">Directory path</label>
      <input
        id="files-path"
        v-model="pathInput"
        class="min-w-0 flex-1 rounded-lg border border-border bg-background px-3 py-2 font-mono text-sm"
        spellcheck="false"
      />
      <button type="submit" class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary/90">
        Go
      </button>
      <button type="button" class="icon-btn" title="New file" aria-label="New file" @click="newFile">
        <Icon name="file-plus" :size="18" />
      </button>
      <button type="button" class="icon-btn" title="New folder" aria-label="New folder" @click="newFolder">
        <Icon name="folder-plus" :size="18" />
      </button>
      <button type="button" class="icon-btn" title="Reload" aria-label="Reload directory" @click="load(currentPath)">
        <Icon name="refresh-cw" :size="18" />
      </button>
    </form>

    <p v-if="error" role="alert" class="card border-red-500/50 p-3 text-sm text-red-600 dark:text-red-400">
      {{ error }}
    </p>

    <div class="card overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-border text-muted-foreground">
          <tr>
            <th scope="col" class="px-4 py-2 font-medium">Name</th>
            <th scope="col" class="hidden px-4 py-2 font-medium sm:table-cell">Size</th>
            <th scope="col" class="hidden px-4 py-2 font-medium md:table-cell">Modified</th>
            <th scope="col" class="hidden px-4 py-2 font-medium md:table-cell">Mode</th>
            <th scope="col" class="w-40 px-4 py-2"><span class="sr-only">Actions</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading">
            <td colspan="5" class="px-4 py-6 text-center text-muted-foreground">Loading...</td>
          </tr>
          <tr v-else-if="!sortedItems.length && !error">
            <td colspan="5" class="px-4 py-6 text-center text-muted-foreground">This directory is empty.</td>
          </tr>
          <tr v-for="item in sortedItems" :key="item.path" class="border-b border-border/50 last:border-0">
            <td class="px-4 py-2">
              <button
                v-if="item.is_dir"
                type="button"
                class="flex max-w-full items-center gap-2 text-left hover:text-primary"
                @click="load(item.path)"
              >
                <Icon name="folder" :size="18" class="text-primary" />
                <span class="truncate">{{ item.name }}</span>
              </button>
              <button
                v-else
                type="button"
                class="flex max-w-full items-center gap-2 text-left hover:text-primary"
                :title="`Edit ${item.name}`"
                @click="openFile(item)"
              >
                <Icon name="file" :size="18" class="text-muted-foreground" />
                <span class="truncate">{{ item.name }}</span>
              </button>
            </td>
            <td class="hidden px-4 py-2 text-muted-foreground sm:table-cell">
              {{ item.is_dir ? '-' : formatBytes(item.size) }}
            </td>
            <td class="hidden px-4 py-2 text-muted-foreground md:table-cell">{{ formatDate(item.modified) }}</td>
            <td class="hidden px-4 py-2 font-mono text-xs text-muted-foreground md:table-cell">{{ item.mode }}</td>
            <td class="px-4 py-2">
              <div class="flex justify-end">
                <button
                  v-if="!item.is_dir"
                  type="button"
                  class="icon-btn"
                  :title="`Edit ${item.name}`"
                  :aria-label="`Edit ${item.name}`"
                  @click="openFile(item)"
                >
                  <Icon name="pencil" :size="16" />
                </button>
                <a
                  v-if="!item.is_dir"
                  :href="downloadUrl(item.path)"
                  class="icon-btn"
                  :title="`Download ${item.name}`"
                  :aria-label="`Download ${item.name}`"
                  download
                >
                  <Icon name="download" :size="16" />
                </a>
                <button
                  type="button"
                  class="icon-btn"
                  :title="`Rename ${item.name}`"
                  :aria-label="`Rename ${item.name}`"
                  @click="renameItem(item)"
                >
                  <Icon name="text-cursor-input" :size="16" />
                </button>
                <button
                  type="button"
                  class="icon-btn"
                  :title="`Delete ${item.name}`"
                  :aria-label="`Delete ${item.name}`"
                  @click="deleteItem(item)"
                >
                  <Icon name="trash-2" :size="16" />
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    </template>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import axios from 'axios'
import Icon from './Icon.vue'
import { formatBytes } from '../utils/format'

const currentPath = ref('')
const pathInput = ref('')
// Everything is browsed from "/"; the operating system decides what this user may open.
const rootPath = '/'
const items = ref([])
const loading = ref(false)
const error = ref('')

// Editor state. `editing` is null while browsing.
const editing = ref(null)
const editorText = ref('')
const editorOriginal = ref('')
const editorError = ref('')
const editorBusy = ref(false)
const saved = ref(false)
// Line ending of the opened file (a textarea always uses \n).
let eol = '\n'

const dirty = computed(() => !!editing.value && editorText.value !== editorOriginal.value)
watch(editorText, () => {
  saved.value = false
})

const errMsg = (e, fallback) => e.response?.data?.error || fallback
const join = (dir, name) => (dir === '/' ? '' : dir) + '/' + name

const sortedItems = computed(() =>
  [...items.value].sort((a, b) => {
    if (a.is_dir !== b.is_dir) return a.is_dir ? -1 : 1
    return a.name.localeCompare(b.name)
  })
)

const parentPath = computed(() => {
  const parts = currentPath.value.split('/').filter(Boolean)
  parts.pop()
  return '/' + parts.join('/')
})

const downloadUrl = (path) => `/api/files/download?path=${encodeURIComponent(path)}`

const formatDate = (value) => {
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? '-' : d.toLocaleString()
}

async function load(path) {
  loading.value = true
  error.value = ''
  try {
    const { data } = await axios.get('/api/files/browse', { params: { path: path || undefined } })
    currentPath.value = data.path
    pathInput.value = data.path
    items.value = data.items ?? []
    return true
  } catch (e) {
    // Keep showing the last good directory so the user can still go back.
    pathInput.value = currentPath.value
    error.value = errMsg(e, 'Could not read this directory.')
    return false
  } finally {
    loading.value = false
  }
}

async function openFile(item) {
  error.value = ''
  try {
    const { data } = await axios.get('/api/files/read', { params: { path: item.path } })
    eol = data.content.includes('\r\n') ? '\r\n' : '\n'
    editorOriginal.value = data.content.replace(/\r\n/g, '\n')
    editorText.value = editorOriginal.value
    editorError.value = ''
    saved.value = false
    editing.value = { path: item.path, name: item.name }
  } catch (e) {
    error.value = errMsg(e, 'Could not open this file.')
  }
}

async function saveFile() {
  if (!editing.value || editorBusy.value || !dirty.value) return
  editorBusy.value = true
  editorError.value = ''
  try {
    const content = eol === '\r\n' ? editorText.value.replace(/\n/g, '\r\n') : editorText.value
    await axios.post('/api/files/write', { path: editing.value.path, content })
    editorOriginal.value = editorText.value
    saved.value = true
  } catch (e) {
    editorError.value = errMsg(e, 'Could not save the file.')
  } finally {
    editorBusy.value = false
  }
}

const confirmDiscard = () => !dirty.value || window.confirm('Discard your unsaved changes?')

async function closeEditor() {
  if (!confirmDiscard()) return
  editing.value = null
  await load(currentPath.value)
}

onBeforeRouteLeave(() => confirmDiscard())

const validName = (name) => {
  if (!name || name === '.' || name === '..' || name.includes('/')) {
    error.value = 'A name cannot be empty or contain "/".'
    return false
  }
  return true
}

async function newFile() {
  const name = window.prompt('Name of the new file')?.trim()
  if (name === undefined || name === '') return
  if (!validName(name)) return
  const path = join(currentPath.value, name)
  try {
    await axios.post('/api/files/create', { path })
  } catch (e) {
    error.value = errMsg(e, 'Could not create the file.')
    return
  }
  await load(currentPath.value)
  await openFile({ path, name })
}

async function newFolder() {
  const name = window.prompt('Name of the new folder')?.trim()
  if (name === undefined || name === '') return
  if (!validName(name)) return
  try {
    await axios.post('/api/files/mkdir', { path: join(currentPath.value, name) })
  } catch (e) {
    error.value = errMsg(e, 'Could not create the folder.')
    return
  }
  await load(currentPath.value)
}

async function renameItem(item) {
  const name = window.prompt('New name', item.name)?.trim()
  if (name === undefined || name === '' || name === item.name) return
  if (!validName(name)) return
  try {
    await axios.post('/api/files/rename', { old_path: item.path, new_path: join(currentPath.value, name) })
  } catch (e) {
    error.value = errMsg(e, 'Could not rename.')
    return
  }
  await load(currentPath.value)
}

async function deleteItem(item) {
  const what = item.is_dir ? `the folder "${item.name}" and everything in it` : `"${item.name}"`
  if (!window.confirm(`Delete ${what}? This cannot be undone.`)) return
  try {
    await axios.post('/api/files/delete', { path: item.path })
  } catch (e) {
    error.value = errMsg(e, 'Could not delete.')
    return
  }
  await load(currentPath.value)
}

// Start in the user's home directory; fall back to "/" if it is not readable.
onMounted(async () => {
  if (!(await load(''))) await load('/')
})
</script>
