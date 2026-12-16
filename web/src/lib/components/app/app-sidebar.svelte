<script>
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { setToken } from '$lib/api';
  import { navItems } from '$lib/nav.js';
  import { t } from '$lib/i18n/index.svelte.js';
  import { cn } from '$lib/utils.js';
  import * as Sidebar from '$lib/components/ui/sidebar/index.js';
  import LogOutIcon from '@lucide/svelte/icons/log-out';
  import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';

  const current = $derived(page.url.pathname);
  const sidebar = Sidebar.useSidebar();

  // Expanded groups, keyed by the parent href.
  let openGroups = $state({});

  const isCurrent = (href) => current === href || current.startsWith(`${href}/`);
  const hasActiveChild = (item) => item.children?.some((child) => isCurrent(child.href)) ?? false;
  // Icon-only sidebar: submenus are hidden, so groups fall back to a flyout tooltip.
  const collapsed = $derived(sidebar.state === 'collapsed' && !sidebar.isMobile);

  // Keep the group that owns the active route expanded.
  $effect(() => {
    for (const item of navItems) {
      if (item.children?.length && hasActiveChild(item)) openGroups[item.href] = true;
    }
  });

  function toggleGroup(item) {
    // In icon mode the flyout handles navigation; expand the sidebar instead.
    if (collapsed) {
      openGroups[item.href] = true;
      sidebar.toggle();
      return;
    }
    openGroups[item.href] = !openGroups[item.href];
  }

  function logout() {
    setToken('');
    goto('/login');
  }

  const flyoutProps = {
    class:
      'bg-popover text-popover-foreground ring-foreground/10 z-50 w-fit origin-(--bits-tooltip-content-transform-origin) rounded-lg p-1 shadow-md ring-1 duration-100 data-open:animate-in data-open:fade-in-0 data-open:zoom-in-95 data-closed:animate-out data-closed:fade-out-0 data-closed:zoom-out-95',
    arrowClasses: 'bg-popover fill-popover',
    sideOffset: 8
  };
</script>

<Sidebar.Root collapsible="icon">
  <Sidebar.Header class="border-b border-sidebar-border">
    <Sidebar.Menu>
      <Sidebar.MenuItem>
        <Sidebar.MenuButton size="lg" class="data-active:bg-transparent" tooltipContent="aigw">
          {#snippet child({ props })}
            <a href="/observability/logs" {...props}>
              <div
                class="grid size-8 shrink-0 place-items-center rounded-md bg-primary text-primary-foreground shadow-sm"
              >
                <span class="text-sm font-bold">A</span>
              </div>
              <div class="grid flex-1 text-left leading-tight">
                <span class="truncate text-sm font-semibold text-sidebar-foreground">aigw</span>
                <span
                  class="truncate text-[10px] uppercase tracking-[0.14em] text-muted-foreground"
                >
                  {t('app.brand')}
                </span>
              </div>
            </a>
          {/snippet}
        </Sidebar.MenuButton>
      </Sidebar.MenuItem>
    </Sidebar.Menu>
  </Sidebar.Header>

  <Sidebar.Content>
    <Sidebar.Group>
      <Sidebar.GroupLabel>{t('app.sidebarGroup')}</Sidebar.GroupLabel>
      <Sidebar.GroupContent>
        <Sidebar.Menu>
          {#each navItems as item (item.href)}
            <Sidebar.MenuItem>
              {#if item.children?.length}
                {@const open = openGroups[item.href] ?? false}
                {#snippet groupFlyout()}
                  <div class="flex min-w-36 flex-col gap-0.5">
                    <div class="px-2 py-1 text-[11px] font-medium text-muted-foreground">
                      {t(item.labelKey)}
                    </div>
                    {#each item.children as child (child.href)}
                      <a
                        href={child.href}
                        class={cn(
                          'flex items-center gap-2 rounded-md px-2 py-1 text-xs transition-colors',
                          isCurrent(child.href)
                            ? 'bg-accent font-medium text-accent-foreground'
                            : 'text-popover-foreground hover:bg-muted'
                        )}
                        aria-current={isCurrent(child.href) ? 'page' : undefined}
                      >
                        <child.icon class="size-3.5 shrink-0" />
                        <span class="truncate">{t(child.labelKey)}</span>
                      </a>
                    {/each}
                  </div>
                {/snippet}
                <Sidebar.MenuButton
                  isActive={hasActiveChild(item)}
                  tooltipContent={groupFlyout}
                  tooltipContentProps={flyoutProps}
                  aria-expanded={open}
                  data-open={open}
                  onclick={() => toggleGroup(item)}
                >
                  <item.icon />
                  <span>{t(item.labelKey)}</span>
                  <ChevronRightIcon
                    class={cn(
                      'ml-auto size-3.5 shrink-0 text-muted-foreground transition-transform',
                      open && 'rotate-90'
                    )}
                  />
                </Sidebar.MenuButton>
                {#if open}
                  <Sidebar.MenuSub>
                    {#each item.children as child (child.href)}
                      <Sidebar.MenuSubItem>
                        <Sidebar.MenuSubButton
                          href={child.href}
                          isActive={isCurrent(child.href)}
                          aria-current={isCurrent(child.href) ? 'page' : undefined}
                        >
                          <child.icon />
                          <span>{t(child.labelKey)}</span>
                        </Sidebar.MenuSubButton>
                      </Sidebar.MenuSubItem>
                    {/each}
                  </Sidebar.MenuSub>
                {/if}
              {:else}
                <Sidebar.MenuButton isActive={isCurrent(item.href)} tooltipContent={t(item.labelKey)}>
                  {#snippet child({ props })}
                    <a href={item.href} {...props}>
                      <item.icon />
                      <span>{t(item.labelKey)}</span>
                    </a>
                  {/snippet}
                </Sidebar.MenuButton>
              {/if}
            </Sidebar.MenuItem>
          {/each}
        </Sidebar.Menu>
      </Sidebar.GroupContent>
    </Sidebar.Group>
  </Sidebar.Content>

  <Sidebar.Footer class="border-t border-sidebar-border">
    <Sidebar.Menu>
      <Sidebar.MenuItem>
        <Sidebar.MenuButton size="sm" tooltipContent={t('app.logout')} onclick={logout}>
          <LogOutIcon />
          <span>{t('app.logout')}</span>
        </Sidebar.MenuButton>
      </Sidebar.MenuItem>
    </Sidebar.Menu>
  </Sidebar.Footer>
  <Sidebar.Rail />
</Sidebar.Root>
