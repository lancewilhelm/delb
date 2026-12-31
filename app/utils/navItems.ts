/** Where the main navigation sits: the top bar, or a sidebar on the left. */
export const NAVIGATION_LAYOUTS = ['top', 'sidebar'] as const;
export type NavigationLayout = (typeof NAVIGATION_LAYOUTS)[number];

export type NavItem = {
  label: string;
  to: string;
  icon: string;
};

/** The dashboard. Only the sidebar lists it; the top bar links it from the logo. */
export const HOME_NAV_ITEM: NavItem = {
  label: 'Home',
  to: '/',
  icon: 'lucide:house',
};

export const PRIMARY_NAV_ITEMS: NavItem[] = [
  { label: 'Books', to: '/books', icon: 'lucide:book' },
  { label: 'Shelves', to: '/shelves', icon: 'lucide:library' },
  { label: 'To be read', to: '/to-be-read', icon: 'lucide:list-ordered' },
  { label: 'Wishlist', to: '/wishlist', icon: 'lucide:bookmark' },
];

export const CATALOG_NAV_ITEMS: NavItem[] = [
  { label: 'Authors', to: '/authors', icon: 'lucide:user' },
  { label: 'Series', to: '/series', icon: 'lucide:layers' },
  { label: 'Publishers', to: '/publishers', icon: 'lucide:building-2' },
  { label: 'Genres', to: '/genres', icon: 'lucide:shapes' },
  { label: 'Tags', to: '/tags', icon: 'lucide:tag' },
  { label: 'Highlights', to: '/highlights', icon: 'lucide:highlighter' },
];

/** Whether `path` is the item's page or one of the pages beneath it. */
export function isNavItemActive(path: string, item: NavItem): boolean {
  if (item.to === '/') return path === '/';
  return path === item.to || path.startsWith(`${item.to}/`);
}
