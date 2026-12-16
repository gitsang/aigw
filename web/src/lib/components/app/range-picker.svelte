<script>
  import CalendarIcon from '@lucide/svelte/icons/calendar';
  import CheckIcon from '@lucide/svelte/icons/check';
  import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';

  import { DEFAULT_RANGE, RANGES, resolvePreset, toLocalInput } from '$lib/observability.js';
  import { intlLocale, t } from '$lib/i18n/index.svelte.js';
  import { Button } from '$lib/components/ui/button/index.js';
  import { Input } from '$lib/components/ui/input/index.js';
  import { Separator } from '$lib/components/ui/separator/index.js';
  import * as Popover from '$lib/components/ui/popover/index.js';

  let {
    range = $bindable(DEFAULT_RANGE),
    customRange = $bindable(null),
    activeWindow = null,
    busy = false,
    idPrefix = 'logs'
  } = $props();

  let open = $state(false);
  let customFrom = $state('');
  let customTo = $state('');
  let rangeError = $state('');

  const activePreset = $derived(RANGES.find((item) => item.value === range) ?? null);

  function shortStamp(date) {
    return new Intl.DateTimeFormat(intlLocale(), {
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false
    }).format(date);
  }

  const label = $derived.by(() => {
    if (activePreset) return t(activePreset.labelKey);
    const win = customRange ?? activeWindow;
    if (!win) return t('logs.range.custom');
    return `${shortStamp(win.from)} → ${shortStamp(win.to)}`;
  });

  function syncCustomInputs() {
    rangeError = '';
    const base = customRange ?? activeWindow ?? resolvePreset(DEFAULT_RANGE, new Date());
    customFrom = toLocalInput(base.from);
    customTo = toLocalInput(base.to);
  }

  function handleOpenChange(next) {
    open = next;
    if (next) syncCustomInputs();
  }

  function selectPreset(value) {
    rangeError = '';
    range = value;
    open = false;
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
    open = false;
  }

  function resetCustomRange() {
    rangeError = '';
    customRange = null;
    range = DEFAULT_RANGE;
    open = false;
  }
</script>

<Popover.Root bind:open onOpenChange={handleOpenChange}>
  <Popover.Trigger>
    {#snippet child({ props })}
      <Button
        {...props}
        variant="outline"
        size="sm"
        aria-label={t('logs.range.picker')}
        title={t('logs.range.picker')}
      >
        <CalendarIcon />
        <span class="font-mono tabular-nums">{label}</span>
        <ChevronDownIcon class="text-muted-foreground" />
      </Button>
    {/snippet}
  </Popover.Trigger>
  <Popover.Content>
    <div class="grid gap-0.5">
      {#each RANGES as item (item.value)}
        <button
          type="button"
          class="flex h-7 w-full items-center justify-between gap-2 rounded-md px-2 text-left text-xs transition-colors hover:bg-muted"
          class:text-foreground={range === item.value}
          class:text-muted-foreground={range !== item.value}
          title={item.hintKey ? t(item.hintKey) : undefined}
          onclick={() => selectPreset(item.value)}
        >
          <span class="truncate">{t(item.labelKey)}</span>
          {#if range === item.value}
            <CheckIcon class="size-3.5 shrink-0" />
          {/if}
        </button>
      {/each}
    </div>

    <Separator class="my-2" />

    <form class="grid gap-2 px-0.5 pb-0.5" onsubmit={applyCustomRange}>
      <div class="grid gap-1">
        <label for={`${idPrefix}-range-from`} class="text-[11px] text-muted-foreground">
          {t('logs.range.from')}
        </label>
        <Input
          id={`${idPrefix}-range-from`}
          type="datetime-local"
          step={1}
          class="h-7 w-full font-mono text-[11px]"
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
          class="h-7 w-full font-mono text-[11px]"
          bind:value={customTo}
        />
      </div>
      {#if rangeError}
        <p class="text-[11px] text-destructive">{rangeError}</p>
      {/if}
      <div class="flex items-center gap-1.5">
        <Button
          type="submit"
          size="sm"
          variant={range === 'custom' ? 'default' : 'outline'}
          disabled={busy}
        >
          {t('logs.range.apply')}
        </Button>
        <Button type="button" size="sm" variant="ghost" onclick={resetCustomRange}>
          {t('common.action.reset')}
        </Button>
        <span class="ml-auto text-[11px] text-muted-foreground">{t('logs.range.customHint')}</span>
      </div>
    </form>
  </Popover.Content>
</Popover.Root>
