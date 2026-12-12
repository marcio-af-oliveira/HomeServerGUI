<template>
  <div class="flex min-h-screen items-center justify-center bg-background p-4 text-foreground">
    <form class="card w-full max-w-sm space-y-5 p-6" @submit.prevent="submit">
      <div class="flex items-center gap-3">
        <span class="chip"><Icon name="server" :size="22" /></span>
        <div>
          <h1 class="text-lg font-semibold tracking-tight">{{ branding.title }}</h1>
          <p class="text-xs text-muted-foreground">Sign in with your Linux account</p>
        </div>
      </div>

      <div>
        <label for="login-user" class="mb-2 block text-sm font-medium">Username</label>
        <div class="relative">
          <Icon name="user" :size="16" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground" />
          <input
            id="login-user"
            v-model.trim="username"
            class="w-full rounded-lg border border-border bg-background py-2 pl-9 pr-3"
            autocomplete="username"
            autocapitalize="none"
            spellcheck="false"
            required
          />
        </div>
      </div>

      <div>
        <label for="login-pass" class="mb-2 block text-sm font-medium">Password</label>
        <div class="relative">
          <Icon name="lock" :size="16" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground" />
          <input
            id="login-pass"
            v-model="password"
            type="password"
            class="w-full rounded-lg border border-border bg-background py-2 pl-9 pr-3"
            autocomplete="current-password"
            required
            autofocus
          />
        </div>
      </div>

      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>

      <button
        type="submit"
        :disabled="busy || !username || !password"
        class="w-full rounded-md bg-primary px-4 py-2 font-medium text-white transition-colors hover:bg-primary/90 disabled:opacity-60"
      >
        {{ busy ? 'Signing in...' : 'Sign in' }}
      </button>
    </form>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Icon from './Icon.vue'
import { useAuthStore } from '../store/auth'
import { useBrandingStore } from '../store/branding'

const auth = useAuthStore()
const branding = useBrandingStore()
const route = useRoute()
const router = useRouter()

const username = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

// Only follow same-site, in-app redirects.
const target = () => {
  const r = route.query.redirect
  return typeof r === 'string' && r.startsWith('/') && !r.startsWith('//') ? r : '/'
}

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await auth.login(username.value, password.value)
    password.value = ''
    await router.replace(target())
  } catch (e) {
    password.value = ''
    error.value =
      e.response?.status === 429
        ? 'Too many failed attempts. Try again in a few minutes.'
        : e.response?.data?.error || 'Could not reach the server.'
  } finally {
    busy.value = false
  }
}
</script>
