export interface NavItem {
  label: string
  icon: string
  badgeCount?: number
  /** Route path. Items without one are shown disabled as "coming soon". */
  to?: string
}

// One entry per backend feature; every entry has a page. Settings is not listed
// here: it lives in the top bar.
export const navItems: NavItem[] = [
  { label: 'Dashboard', icon: 'layout-dashboard', to: '/' },
  { label: 'Files', icon: 'folder', to: '/files' },
  { label: 'Users', icon: 'users', to: '/users' },
  { label: 'Packages', icon: 'package', to: '/packages' },
  { label: 'Disks', icon: 'hard-drive', to: '/disks' },
  { label: 'Services', icon: 'settings', to: '/services' },
  { label: 'Terminal', icon: 'terminal', to: '/terminal' },
  { label: 'Docker', icon: 'container', to: '/docker' },
]
