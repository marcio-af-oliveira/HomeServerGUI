export interface NavItem {
  label: string
  icon: string
  /** Route path. Items without one are shown disabled as "coming soon". */
  to?: string
  /** Only shown to administrators (root or sudo/wheel/admin members). */
  admin?: boolean
}

// One entry per backend feature. Packages, Disks and Docker have API routes
// but no page yet, so they are listed disabled instead of being hidden.
export const navItems: NavItem[] = [
  { label: 'Dashboard', icon: 'layout-dashboard', to: '/' },
  { label: 'Files', icon: 'folder', to: '/files' },
  { label: 'Users', icon: 'users', to: '/users', admin: true },
  { label: 'Packages', icon: 'package', admin: true },
  { label: 'Disks', icon: 'hard-drive', admin: true },
  { label: 'Docker', icon: 'container', admin: true },
  { label: 'Settings', icon: 'settings', to: '/settings', admin: true },
]
