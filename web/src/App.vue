<template>
  <router-view v-if="ready && route.meta.public" />
  <div v-else-if="ready" class="min-h-screen bg-background text-foreground">
    <a
      href="#main"
      class="sr-only rounded-md bg-primary px-3 py-2 text-white focus:not-sr-only focus:fixed focus:left-2 focus:top-2 focus:z-50"
    >
      Skip to content
    </a>

    <!-- Desktop sidebar -->
    <aside
      class="fixed inset-y-0 left-0 z-30 hidden flex-col border-r border-border bg-card transition-[width] duration-150 lg:flex"
      :class="ui.collapsed ? 'w-16' : 'w-60'"
    >
      <div class="flex h-16 shrink-0 items-center gap-3 border-b border-border px-4">
        <span class="chip"><Icon name="server" :size="22" /></span>
        <span v-if="!ui.collapsed" class="truncate text-lg font-semibold tracking-tight">HomeServerUI</span>
      </div>

      <SidebarNav :items="visibleNav" :collapsed="ui.collapsed" />

      <div class="border-t border-border p-2">
        <button
          type="button"
          class="nav-item"
          :class="ui.collapsed ? 'justify-center' : 'gap-3'"
          :title="collapseLabel"
          :aria-label="collapseLabel"
          :aria-expanded="!ui.collapsed"
          @click="ui.toggleCollapsed()"
        >
          <Icon :name="ui.collapsed ? 'panel-left-open' : 'panel-left-close'" :size="20" />
          <span v-if="!ui.collapsed">Collapse</span>
        </button>
      </div>
    </aside>

    <!-- Mobile drawer -->
    <div v-if="ui.mobileOpen" class="fixed inset-0 z-40 lg:hidden">
      <div class="absolute inset-0 bg-black/50" aria-hidden="true" @click="closeDrawer"></div>
      <aside
        id="mobile-nav"
        role="dialog"
        aria-modal="true"
        aria-label="Navigation menu"
        class="absolute inset-y-0 left-0 flex w-64 max-w-[85vw] flex-col border-r border-border bg-card shadow-xl"
      >
        <div class="flex h-16 shrink-0 items-center gap-3 border-b border-border px-4">
          <span class="chip"><Icon name="server" :size="22" /></span>
          <span class="flex-1 truncate text-lg font-semibold tracking-tight">HomeServerUI</span>
          <button
            ref="closeButton"
            type="button"
            class="icon-btn"
            title="Close menu"
            aria-label="Close navigation menu"
            @click="closeDrawer"
          >
            <Icon name="x" :size="20" />
          </button>
        </div>
        <SidebarNav :items="visibleNav" @navigate="closeDrawer" />
      </aside>
    </div>

    <div
      class="flex min-h-screen flex-col transition-[padding] duration-150"
      :class="ui.collapsed ? 'lg:pl-16' : 'lg:pl-60'"
    >
      <header
        class="sticky top-0 z-20 flex h-16 items-center gap-3 border-b border-border bg-background px-4 sm:px-6 lg:px-8"
      >
        <button
          ref="menuButton"
          type="button"
          class="icon-btn lg:hidden"
          title="Open menu"
          aria-label="Open navigation menu"
          aria-controls="mobile-nav"
          :aria-expanded="ui.mobileOpen"
          @click="openDrawer"
        >
          <Icon name="menu" :size="20" />
        </button>

        <h1 class="truncate text-lg font-semibold">{{ pageTitle }}</h1>

        <div class="ml-auto flex items-center gap-1">
          <button
            type="button"
            class="icon-btn"
            :title="themeLabel"
            :aria-label="themeLabel"
            @click="toggleTheme"
          >
            <Icon :name="themeStore.darkMode ? 'moon' : 'sun'" :size="18" />
          </button>
          <router-link
            v-if="auth.isAdmin"
            to="/settings"
            class="icon-btn"
            title="Settings"
            aria-label="Settings"
          >
            <Icon name="settings" :size="18" />
          </router-link>

          <div class="ml-2 flex items-center gap-2 border-l border-border pl-3">
            <span class="hidden items-center gap-1.5 text-sm sm:flex" :title="roleTitle">
              <Icon name="user" :size="16" class="text-muted-foreground" />
              <span class="max-w-[10rem] truncate font-medium">{{ auth.user?.username }}</span>
              <span class="rounded bg-muted px-1.5 py-0.5 text-[10px] uppercase tracking-wide text-muted-foreground">
                {{ auth.isAdmin ? 'Admin' : 'User' }}
              </span>
            </span>
            <button
              type="button"
              class="icon-btn"
              title="Sign out"
              aria-label="Sign out"
              @click="signOut"
            >
              <Icon name="log-out" :size="18" />
            </button>
          </div>
        </div>
      </header>

      <main id="main" tabindex="-1" class="flex-1 px-4 py-6 outline-none sm:px-6 lg:px-8">
        <router-view />
      </main>

      <footer class="border-t border-border px-4 py-4 text-sm text-muted-foreground sm:px-6 lg:px-8">
        HomeServerUI
      </footer>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Icon from './components/Icon.vue'
import SidebarNav from './components/SidebarNav.vue'
import { navItems } from './nav'
import { useAuthStore } from './store/auth'
import { useThemeStore } from './store/theme'
import { useUiStore } from './store/ui'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const themeStore = useThemeStore()
const ui = useUiStore()

// Render nothing until the first navigation (and its auth check) has finished.
const ready = ref(false)
router.isReady().then(() => {
  ready.value = true
})

const visibleNav = computed(() => navItems.filter((item) => !item.admin || auth.isAdmin))
const roleTitle = computed(() =>
  auth.isAdmin ? 'Administrator (root or sudo/wheel/admin group)' : 'Standard user (files limited to home directory)'
)

const signOut = async () => {
  ui.mobileOpen = false
  await auth.logout()
  router.replace({ name: 'login' })
}

const menuButton = ref(null)
const closeButton = ref(null)

const pageTitle = computed(() => route.meta.title || 'HomeServerUI')
const collapseLabel = computed(() => (ui.collapsed ? 'Expand sidebar' : 'Collapse sidebar'))
const themeLabel = computed(() => (themeStore.darkMode ? 'Switch to light theme' : 'Switch to dark theme'))

const toggleTheme = () => {
  themeStore.darkMode = !themeStore.darkMode
}

watch(
  () => themeStore.darkMode,
  (isDark) => {
    document.documentElement.classList.toggle('dark', isDark)
    document.documentElement.style.setProperty('--dark-mode', isDark ? 'true' : 'false')
  },
  { immediate: true }
)

const openDrawer = async () => {
  ui.mobileOpen = true
  await nextTick()
  closeButton.value?.focus()
}

const closeDrawer = () => {
  if (!ui.mobileOpen) return
  ui.mobileOpen = false
  nextTick(() => menuButton.value?.focus())
}

watch(() => route.fullPath, () => {
  ui.mobileOpen = false
})

const onKeydown = (event) => {
  if (event.key === 'Escape') closeDrawer()
}

// Close the drawer if the window grows to the desktop layout.
const desktopQuery = window.matchMedia('(min-width: 1024px)')
const onBreakpoint = (event) => {
  if (event.matches) ui.mobileOpen = false
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
  desktopQuery.addEventListener('change', onBreakpoint)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  desktopQuery.removeEventListener('change', onBreakpoint)
})
</script>
