export interface NavItem {
  label: string
  icon: string
  /** Route path. Items without one are shown disabled as "coming soon". */
  to?: string
}

// One entry per backend feature. Packages, Disks and Docker have API routes
// but no page yet, so they are listed disabled instead of being hidden.
export const navItems: NavItem[] = [
  { label: 'Dashboard', icon: 'layout-dashboard', to: '/' },
  { label: 'Files', icon: 'folder', to: '/files' },
  { label: 'Users', icon: 'users', to: '/users' },
  { label: 'Packages', icon: 'package' },
  { label: 'Disks', icon: 'hard-drive' },
  { label: 'Docker', icon: 'container' },
  { label: 'Settings', icon: 'settings', to: '/settings' },
]
