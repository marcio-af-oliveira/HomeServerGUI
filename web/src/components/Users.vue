<template>
  <div class="space-y-4">
    <label class="inline-flex cursor-pointer items-center gap-2 text-sm">
      <input
        v-model="includeSystem"
        type="checkbox"
        class="h-4 w-4 cursor-pointer rounded border-border accent-primary"
        @change="load"
      />
      Show system accounts
    </label>

    <p v-if="error" role="alert" class="card border-red-500/50 p-3 text-sm text-red-600 dark:text-red-400">
      {{ error }}
    </p>

    <div class="card overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-border text-muted-foreground">
          <tr>
            <th scope="col" class="px-4 py-2 font-medium">User</th>
            <th scope="col" class="px-4 py-2 font-medium">UID</th>
            <th scope="col" class="hidden px-4 py-2 font-medium sm:table-cell">GID</th>
            <th scope="col" class="hidden px-4 py-2 font-medium md:table-cell">Home</th>
            <th scope="col" class="hidden px-4 py-2 font-medium md:table-cell">Shell</th>
            <th scope="col" class="hidden px-4 py-2 font-medium lg:table-cell">Groups</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading">
            <td colspan="6" class="px-4 py-6 text-center text-muted-foreground">Loading...</td>
          </tr>
          <tr v-else-if="!users.length && !error">
            <td colspan="6" class="px-4 py-6 text-center text-muted-foreground">No users found.</td>
          </tr>
          <tr v-for="u in users" :key="u.username" class="border-b border-border/50 last:border-0">
            <td class="px-4 py-2 font-medium">{{ u.username }}</td>
            <td class="px-4 py-2 text-muted-foreground">{{ u.uid }}</td>
            <td class="hidden px-4 py-2 text-muted-foreground sm:table-cell">{{ u.gid }}</td>
            <td class="hidden px-4 py-2 font-mono text-xs text-muted-foreground md:table-cell">{{ u.home_dir }}</td>
            <td class="hidden px-4 py-2 font-mono text-xs text-muted-foreground md:table-cell">{{ u.shell }}</td>
            <td class="hidden px-4 py-2 text-muted-foreground lg:table-cell">{{ groupsFor(u.username) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import axios from 'axios'

const users = ref([])
const groups = ref([])
const includeSystem = ref(false)
const loading = ref(false)
const error = ref('')

const groupsFor = (username) =>
  groups.value
    .filter((g) => (g.members ?? []).includes(username))
    .map((g) => g.name)
    .join(', ') || '-'

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [u, g] = await Promise.all([
      axios.get('/api/users', { params: { include_system: includeSystem.value } }),
      axios.get('/api/users/groups'),
    ])
    users.value = u.data.users ?? []
    groups.value = g.data.groups ?? []
  } catch (e) {
    users.value = []
    error.value = e.response?.data?.error || 'Could not load users.'
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
