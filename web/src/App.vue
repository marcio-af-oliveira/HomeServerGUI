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
        <img src="/logo.svg" alt="HomeServerUI" class="h-8 w-8 rounded-md object-cover" />
        <span v-if="!ui.collapsed" class="truncate text-lg font-semibold tracking-tight">{{ branding.title }}</span>
      </div>

      <SidebarNav :items="displayedNavItems" :collapsed="ui.collapsed" />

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
          <img src="/logo.svg" alt="HomeServerUI" class="h-8 w-8 rounded-md object-cover" />
          <span class="flex-1 truncate text-lg font-semibold tracking-tight">{{ branding.title }}</span>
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
        <SidebarNav :items="displayedNavItems" @navigate="closeDrawer" />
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
          <router-link to="/settings" class="icon-btn" title="Settings" aria-label="Settings">
            <Icon name="settings" :size="18" />
          </router-link>
          <button
            v-if="auth.user?.reboot"
            type="button"
            class="icon-btn"
            :class="{ 'text-amber-600 dark:text-amber-400': system.rebootRequired }"
            title="Reboot system"
            aria-label="Reboot system"
            @click="openRebootDialog"
          >
            <Icon name="rotate-cw" :size="18" />
          </button>
          <button
            v-if="auth.user?.shutdown"
            type="button"
            class="icon-btn text-danger hover:bg-danger/10"
            title="Shut down system"
            aria-label="Shut down system"
            @click="openShutdownDialog"
          >
            <Icon name="power-off" :size="18" />
          </button>

          <div class="ml-2 flex items-center gap-2 border-l border-border pl-3">
            <span class="hidden items-center gap-1.5 text-sm sm:flex">
              <Icon name="user" :size="16" class="text-muted-foreground" />
              <span class="max-w-[10rem] truncate font-medium">{{ auth.user?.username }}</span>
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

      <div
        v-if="system.rebootRequired"
        role="alert"
        class="flex flex-wrap items-center gap-3 border-b border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-800 dark:text-amber-300 sm:px-6 lg:px-8"
      >
        <Icon name="triangle-alert" :size="18" class="shrink-0" />
        <p class="min-w-0 flex-1">
          Recent package updates (such as a new kernel version) require a reboot to be fully applied.
          <span v-if="system.rebootPackages.length" class="opacity-80">
            Requested by: {{ system.rebootPackages.join(', ') }}.
          </span>
        </p>
        <button v-if="auth.user?.reboot" type="button" class="btn" @click="openRebootDialog">
          <Icon name="rotate-cw" :size="16" /> Reboot now
        </button>
      </div>

      <main id="main" tabindex="-1" class="flex-1 px-4 py-6 outline-none sm:px-6 lg:px-8">
        <router-view />
      </main>
    </div>

    <div
      v-if="system.rebooting"
      role="alertdialog"
      aria-modal="true"
      aria-label="Rebooting"
      class="fixed inset-0 z-50 flex items-center justify-center bg-background/90 p-4"
    >
      <div class="card max-w-sm space-y-2 text-center">
        <Icon name="rotate-cw" :size="28" class="mx-auto text-primary" />
        <p class="font-medium">Rebooting...</p>
        <p class="text-sm text-muted-foreground">
          This page reloads by itself when the server is back. You will need to sign in again.
        </p>
      </div>
    </div>

    <div
      v-if="system.shuttingDown"
      role="alertdialog"
      aria-modal="true"
      aria-label="Shutting down"
      class="fixed inset-0 z-50 flex items-center justify-center bg-background/90 p-4"
    >
      <div class="card max-w-sm space-y-2 text-center">
        <Icon name="power-off" :size="28" class="mx-auto text-danger" />
        <p class="font-medium">Shutting down...</p>
        <p class="text-sm text-muted-foreground">
          The server is powering off completely. It must be powered on again physically or via Wake-on-LAN.
        </p>
      </div>
    </div>

    <div
      v-if="shutdownDialogOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
      role="dialog"
      aria-modal="true"
      aria-labelledby="shutdown-title"
    >
      <div class="card w-full max-w-lg space-y-4">
        <div class="flex items-start gap-3">
          <span class="chip bg-danger/10 text-danger"><Icon name="power-off" :size="20" /></span>
          <div class="min-w-0 flex-1">
            <h2 id="shutdown-title" class="text-lg font-semibold">Shut down server?</h2>
            <p class="text-sm text-muted-foreground">
              This powers the machine off completely. Services, containers, and signed-in sessions will be interrupted.
            </p>
            <p class="mt-1 text-sm text-muted-foreground">
              You will need physical access or Wake-on-LAN to power it on again.
            </p>
          </div>
        </div>

        <p v-if="shutdownConfirmStep === 2" class="rounded-md border border-danger/30 bg-danger/5 p-3 text-sm text-danger">
          Final confirmation: proceed only if you are ready for a full power-off now.
        </p>

        <div class="flex justify-end gap-2">
          <button type="button" class="btn" @click="closeShutdownDialog">Cancel</button>
          <button
            v-if="shutdownConfirmStep === 1"
            type="button"
            class="btn"
            @click="shutdownConfirmStep = 2"
          >
            Continue
          </button>
          <button
            v-else
            type="button"
            class="btn btn-danger"
            @click="confirmShutdown"
          >
            <Icon name="power-off" :size="16" /> Shut down now
          </button>
        </div>
      </div>
    </div>

    <div
      v-if="rebootDialogOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
      role="dialog"
      aria-modal="true"
      aria-labelledby="reboot-title"
    >
      <div class="card w-full max-w-lg space-y-4">
        <div class="flex items-start gap-3">
          <span class="chip bg-primary/10 text-primary"><Icon name="rotate-cw" :size="20" /></span>
          <div class="min-w-0 flex-1">
            <h2 id="reboot-title" class="text-lg font-semibold">Reboot server?</h2>
            <p class="text-sm text-muted-foreground">
              This restarts the machine. Services, containers, and signed-in sessions will be interrupted.
            </p>
            <p class="mt-1 text-sm text-muted-foreground">
              The page will automatically reload when the server is back.
            </p>
          </div>
        </div>

        <p v-if="rebootConfirmStep === 2" class="rounded-md border border-primary/30 bg-primary/5 p-3 text-sm text-primary">
          Final confirmation: proceed only if you are ready to restart now.
        </p>

        <div class="flex justify-end gap-2">
          <button type="button" class="btn" @click="closeRebootDialog">Cancel</button>
          <button
            v-if="rebootConfirmStep === 1"
            type="button"
            class="btn"
            @click="rebootConfirmStep = 2"
          >
            Continue
          </button>
          <button
            v-else
            type="button"
            class="btn btn-primary"
            @click="confirmReboot"
          >
            <Icon name="rotate-cw" :size="16" /> Reboot now
          </button>
        </div>
      </div>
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
import { useBrandingStore } from './store/branding'
import { useSystemStore } from './store/system'
import { useThemeStore } from './store/theme'
import { useUiStore } from './store/ui'
import { usePackagesStore } from './store/packages'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const branding = useBrandingStore()
const system = useSystemStore()
const themeStore = useThemeStore()
const ui = useUiStore()
const packagesStore = usePackagesStore()

// Render nothing until the first navigation (and its auth check) has finished.
const ready = ref(false)
router.isReady().then(() => {
  ready.value = true
})

const signOut = async () => {
  ui.mobileOpen = false
  await auth.logout()
  router.replace({ name: 'login' })
}

const rebootDialogOpen = ref(false)
const rebootConfirmStep = ref(1)

const openRebootDialog = () => {
  rebootConfirmStep.value = 1
  rebootDialogOpen.value = true
}

const closeRebootDialog = () => {
  rebootDialogOpen.value = false
  rebootConfirmStep.value = 1
}

const confirmReboot = async () => {
  const error = await system.reboot()
  if (error) {
    window.alert(error)
    return
  }
  closeRebootDialog()
}

const shutdownDialogOpen = ref(false)
const shutdownConfirmStep = ref(1)

const openShutdownDialog = () => {
  shutdownConfirmStep.value = 1
  shutdownDialogOpen.value = true
}

const closeShutdownDialog = () => {
  shutdownDialogOpen.value = false
  shutdownConfirmStep.value = 1
}

const confirmShutdown = async () => {
  const error = await system.shutdown()
  if (error) {
    window.alert(error)
    return
  }
  closeShutdownDialog()
}

const displayedNavItems = computed(() =>
  navItems.map((item) =>
    item.label === 'Packages'
      ? { ...item, badgeCount: packagesStore.updatesAvailableCount > 0 ? packagesStore.updatesAvailableCount : 0 }
      : item
  )
)

// Keep the reboot notice current while someone is signed in.
let rebootTimer = null
let pkgStatusTimer = null
watch(
  () => auth.isAuthenticated,
  (signedIn) => {
    clearInterval(rebootTimer)
    clearInterval(pkgStatusTimer)
    if (!signedIn) return
    system.checkReboot()
    packagesStore.fetchStatus().catch(() => {})
    rebootTimer = setInterval(() => system.checkReboot(), 5 * 60 * 1000)
    pkgStatusTimer = setInterval(() => packagesStore.fetchStatus().catch(() => {}), 30 * 1000)
  },
  { immediate: true }
)

const menuButton = ref(null)
const closeButton = ref(null)

const pageTitle = computed(() => route.meta.title || branding.title)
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
  clearInterval(rebootTimer)
  clearInterval(pkgStatusTimer)
  window.removeEventListener('keydown', onKeydown)
  desktopQuery.removeEventListener('change', onBreakpoint)
})
</script>
