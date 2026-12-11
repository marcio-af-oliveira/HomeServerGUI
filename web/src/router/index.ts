import { createRouter, createWebHistory } from 'vue-router'
import Dashboard from '@/components/Dashboard.vue'
import Files from '@/components/Files.vue'
import Users from '@/components/Users.vue'
import Settings from '@/components/Settings.vue'

const routes = [
  { path: '/', name: 'dashboard', component: Dashboard, meta: { title: 'Dashboard' } },
  { path: '/files', name: 'files', component: Files, meta: { title: 'Files' } },
  { path: '/users', name: 'users', component: Users, meta: { title: 'Users' } },
  { path: '/settings', name: 'settings', component: Settings, meta: { title: 'Settings' } },
]

const router = createRouter({
  history: createWebHistory('/'),
  routes,
})

export default router
