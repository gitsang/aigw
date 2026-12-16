import SlidersHorizontalIcon from '@lucide/svelte/icons/sliders-horizontal';
import DatabaseBackupIcon from '@lucide/svelte/icons/database-backup';
import DatabaseZapIcon from '@lucide/svelte/icons/database-zap';

// Second-level Settings entries, rendered as a sidebar group (see lib/nav.js).
export const settingsNav = [
  { href: '/settings/routing', labelKey: 'settings.nav.routing', icon: SlidersHorizontalIcon },
  { href: '/settings/backup', labelKey: 'settings.nav.backup', icon: DatabaseBackupIcon },
  { href: '/settings/migration', labelKey: 'settings.nav.migration', icon: DatabaseZapIcon }
];
