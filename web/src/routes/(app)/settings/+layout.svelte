<script>
  import { page } from '$app/state';
  import { settingsItemFor, settingsNav } from '$lib/settings-nav.js';
  import { t } from '$lib/i18n/index.svelte.js';
  import { cn } from '$lib/utils.js';
  import PageHeader from '$lib/components/app/page-header.svelte';

  let { children } = $props();

  const activeHref = $derived(settingsItemFor(page.url.pathname)?.href ?? '');
</script>

<PageHeader title={t('settings.heading')} description={t('settings.description')} />

<div class="flex flex-col gap-4 md:flex-row md:gap-5">
  <aside class="md:w-44 md:shrink-0">
    <nav class="flex flex-row gap-1 overflow-x-auto md:flex-col md:overflow-visible">
      {#each settingsNav as item (item.href)}
        {@const Icon = item.icon}
        <a
          href={item.href}
          class={cn(
            'flex shrink-0 items-center gap-1.5 rounded-md px-2.5 py-1.5 text-xs transition-colors',
            activeHref === item.href
              ? 'bg-accent text-accent-foreground font-medium'
              : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'
          )}
          aria-current={activeHref === item.href ? 'page' : undefined}
        >
          <Icon class="size-3.5 shrink-0" />
          <span class="truncate">{t(item.labelKey)}</span>
        </a>
      {/each}
    </nav>
  </aside>

  <div class="min-w-0 flex-1">
    {@render children?.()}
  </div>
</div>
