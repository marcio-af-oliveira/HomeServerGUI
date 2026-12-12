export interface NavItem {
  label: string
  icon: string
  /** Route path. Items without one are shown disabled as "coming soon". */
  to?: string
}

// One entry per backend feature; every entry has a page.
export const navItems: NavItem[] = [
  { label: 'Dashboard', icon: 'layout-dashboard', to: '/' },
  { label: 'Files', icon: 'folder', to: '/files' },
  { label: 'Users', icon: 'users', to: '/users' },
  { label: 'Packages', icon: 'package', to: '/packages' },
  { label: 'Disks', icon: 'hard-drive', to: '/disks' },
  { label: 'Docker', icon: 'container', to: '/docker' },
  { label: 'Settings', icon: 'settings', to: '/settings' },
]
