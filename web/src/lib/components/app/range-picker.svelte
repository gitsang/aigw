<script>
  import { DEFAULT_RANGE, RANGES, resolvePreset, toLocalInput } from '$lib/observability.js';
  import { t } from '$lib/i18n/index.svelte.js';
  import * as Card from '$lib/components/ui/card/index.js';
  import { Button } from '$lib/components/ui/button/index.js';
  import { Input } from '$lib/components/ui/input/index.js';
  import * as Tabs from '$lib/components/ui/tabs/index.js';

  let {
    range = $bindable(DEFAULT_RANGE),
    customRange = $bindable(null),
    activeWindow = null,
    busy = false,
    idPrefix = 'logs',
    children
  } = $props();

  let customOpen = $state(false);
  let customFrom = $state('');
  let customTo = $state('');
  let rangeError = $state('');

  function toggleCustom() {
    customOpen = !customOpen;
    rangeError = '';
    if (customOpen && (!customFrom || !customTo)) {
      const base = activeWindow ?? resolvePreset(DEFAULT_RANGE, new Date());
      customFrom = toLocalInput(base.from);
      customTo = toLocalInput(base.to);
    }
  }

  function applyCustomRange(event) {
    event?.preventDefault?.();
    rangeError = '';
    const from = customFrom ? new Date(customFrom) : null;
    const to = customTo ? new Date(customTo) : null;
    if (!from || !to || Number.isNaN(from.getTime()) || Number.isNaN(to.getTime())) {
      rangeError = t('logs.range.invalidEmpty');
      return;
    }
    if (to.getTime() < from.getTime()) {
      rangeError = t('logs.range.invalidOrder');
      return;
    }
    // The picker is precise to the second; include the whole end second.
    const end = new Date(to.getTime() + 999);
    customRange = { from, to: end };
    range = 'custom';
  }

  function resetCustomRange() {
    rangeError = '';
    customFrom = '';
    customTo = '';
    customRange = null;
    range = DEFAULT_RANGE;
  }
</script>

<div class="flex flex-wrap items-center justify-between gap-2">
  <div class="flex flex-wrap items-center gap-2">
    <Tabs.Root bind:value={range} class="w-fit">
      <Tabs.List>
        {#each RANGES as item (item.value)}
          <Tabs.Trigger
            value={item.value}
            class="px-2.5"
            title={item.hintKey ? t(item.hintKey) : undefined}
          >
            {t(item.labelKey)}
          </Tabs.Trigger>
        {/each}
      </Tabs.List>
    </Tabs.Root>
    <Button
      variant={range === 'custom' ? 'default' : 'outline'}
      size="sm"
      onclick={toggleCustom}
      aria-expanded={customOpen}
    >
      {t('logs.range.custom')}
    </Button>
  </div>
  {@render children?.()}
</div>

{#if customOpen}
  <Card.Root class="gap-2">
    <Card.Content class="pt-3">
      <form class="flex flex-wrap items-end gap-2" onsubmit={applyCustomRange}>
        <div class="grid gap-1">
          <label for={`${idPrefix}-range-from`} class="text-[11px] text-muted-foreground">
            {t('logs.range.from')}
          </label>
          <Input
            id={`${idPrefix}-range-from`}
            type="datetime-local"
            step={1}
            class="w-[210px] font-mono text-[11px]"
            bind:value={customFrom}
          />
        </div>
        <div class="grid gap-1">
          <label for={`${idPrefix}-range-to`} class="text-[11px] text-muted-foreground">
            {t('logs.range.to')}
          </label>
          <Input
            id={`${idPrefix}-range-to`}
            type="datetime-local"
            step={1}
            class="w-[210px] font-mono text-[11px]"
            bind:value={customTo}
          />
        </div>
        <Button type="submit" size="sm" disabled={busy}>
          {t('logs.range.apply')}
        </Button>
        <Button type="button" size="sm" variant="ghost" onclick={resetCustomRange}>
          {t('common.action.reset')}
        </Button>
        <span class="text-[11px] text-muted-foreground">{t('logs.range.customHint')}</span>
      </form>
      {#if rangeError}
        <p class="mt-1.5 text-[11px] text-destructive">{rangeError}</p>
      {/if}
    </Card.Content>
  </Card.Root>
{/if}
