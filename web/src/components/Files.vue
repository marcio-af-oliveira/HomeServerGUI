<template>
  <div class="space-y-4">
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
            <th scope="col" class="w-12 px-4 py-2"><span class="sr-only">Actions</span></th>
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
              <span v-else class="flex max-w-full items-center gap-2">
                <Icon name="file" :size="18" class="text-muted-foreground" />
                <span class="truncate">{{ item.name }}</span>
              </span>
            </td>
            <td class="hidden px-4 py-2 text-muted-foreground sm:table-cell">
              {{ item.is_dir ? '-' : formatBytes(item.size) }}
            </td>
            <td class="hidden px-4 py-2 text-muted-foreground md:table-cell">{{ formatDate(item.modified) }}</td>
            <td class="hidden px-4 py-2 font-mono text-xs text-muted-foreground md:table-cell">{{ item.mode }}</td>
            <td class="px-4 py-2">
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
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import axios from 'axios'
import Icon from './Icon.vue'
import { formatBytes } from '../utils/format'

const currentPath = ref('')
const pathInput = ref('')
// Top of what this user may browse: "/" for admins, the home directory otherwise.
const rootPath = ref('')
const items = ref([])
const loading = ref(false)
const error = ref('')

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
    if (!rootPath.value) rootPath.value = data.path
    items.value = data.items ?? []
  } catch (e) {
    // Keep showing the last good directory so the user can still go back.
    pathInput.value = currentPath.value
    error.value = e.response?.data?.error || 'Could not read this directory.'
  } finally {
    loading.value = false
  }
}

onMounted(() => load(''))
</script>
