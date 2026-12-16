import { createRouter, createWebHistory } from 'vue-router'
import Dashboard from '@/components/Dashboard.vue'
import Files from '@/components/Files.vue'
import Users from '@/components/Users.vue'
import Settings from '@/components/Settings.vue'
import Packages from '@/components/Packages.vue'
import Disks from '@/components/Disks.vue'
import Docker from '@/components/Docker.vue'
import Services from '@/components/Services.vue'
import Terminal from '@/components/Terminal.vue'
import Login from '@/components/Login.vue'
import { useAuthStore } from '@/store/auth'

const routes = [
  { path: '/login', name: 'login', component: Login, meta: { title: 'Sign in', public: true } },
  { path: '/', name: 'dashboard', component: Dashboard, meta: { title: 'Dashboard' } },
  { path: '/files', name: 'files', component: Files, meta: { title: 'Files' } },
  { path: '/users', name: 'users', component: Users, meta: { title: 'Users' } },
  { path: '/packages', name: 'packages', component: Packages, meta: { title: 'Packages' } },
  { path: '/disks', name: 'disks', component: Disks, meta: { title: 'Disks' } },
  { path: '/services', name: 'services', component: Services, meta: { title: 'Services' } },
  { path: '/terminal', name: 'terminal', component: Terminal, meta: { title: 'Terminal' } },
  { path: '/docker', name: 'docker', component: Docker, meta: { title: 'Docker' } },
  { path: '/settings', name: 'settings', component: Settings, meta: { title: 'Settings' } },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

const router = createRouter({
  history: createWebHistory('/'),
  routes,
})

// The server is the source of truth: every API call is checked there. This
// guard only decides which screen to show.
router.beforeEach(async (to) => {
  const auth = useAuthStore()
  await auth.ensureLoaded()

  if (to.meta.public) {
    return auth.isAuthenticated ? { path: '/' } : true
  }
  if (!auth.isAuthenticated) {
    return { name: 'login', query: to.fullPath === '/' ? {} : { redirect: to.fullPath } }
  }
  return true
})

export default router
