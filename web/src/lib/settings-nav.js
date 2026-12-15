import SlidersHorizontalIcon from '@lucide/svelte/icons/sliders-horizontal';
import DatabaseBackupIcon from '@lucide/svelte/icons/database-backup';
import DatabaseZapIcon from '@lucide/svelte/icons/database-zap';

export const settingsNav = [
  { href: '/settings/routing', labelKey: 'settings.nav.routing', icon: SlidersHorizontalIcon },
  { href: '/settings/backup', labelKey: 'settings.nav.backup', icon: DatabaseBackupIcon },
  { href: '/settings/migration', labelKey: 'settings.nav.migration', icon: DatabaseZapIcon }
];

export function settingsItemFor(pathname) {
  return settingsNav.find(
    (item) => pathname === item.href || pathname.startsWith(`${item.href}/`)
  );
}
