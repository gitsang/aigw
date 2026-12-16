import ChartLineIcon from '@lucide/svelte/icons/chart-line';
import ChartColumnIcon from '@lucide/svelte/icons/chart-column';
import ScrollTextIcon from '@lucide/svelte/icons/scroll-text';
import LayersIcon from '@lucide/svelte/icons/layers';
import BoxesIcon from '@lucide/svelte/icons/boxes';
import RouteIcon from '@lucide/svelte/icons/route';
import KeyRoundIcon from '@lucide/svelte/icons/key-round';
import SettingsIcon from '@lucide/svelte/icons/settings';

import { settingsNav } from './settings-nav.js';

// Items may carry `children`; those render as collapsible groups in the sidebar.
export const navItems = [
  {
    href: '/observability',
    labelKey: 'nav.observability',
    icon: ChartLineIcon,
    children: [
      { href: '/observability/stats', labelKey: 'nav.stats', icon: ChartColumnIcon },
      { href: '/observability/logs', labelKey: 'nav.logs', icon: ScrollTextIcon }
    ]
  },
  { href: '/models', labelKey: 'nav.models', icon: LayersIcon },
  { href: '/providers', labelKey: 'nav.providers', icon: BoxesIcon },
  { href: '/routing', labelKey: 'nav.routing', icon: RouteIcon },
  { href: '/keys', labelKey: 'nav.keys', icon: KeyRoundIcon },
  { href: '/settings', labelKey: 'nav.settings', icon: SettingsIcon, children: settingsNav }
];

export function navItemFor(pathname) {
  return navItems.find((item) => pathname === item.href || pathname.startsWith(`${item.href}/`));
}

export function navChildFor(item, pathname) {
  return (
    item?.children?.find(
      (child) => pathname === child.href || pathname.startsWith(`${child.href}/`)
    ) ?? null
  );
}
