<script>
  import { browser } from '$app/environment';
  import CalendarIcon from '@lucide/svelte/icons/calendar';
  import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
  import { CalendarDate, DateFormatter } from '@internationalized/date';

  import { DEFAULT_RANGE, RANGES, resolvePreset } from '$lib/observability.js';
  import { intlLocale, t } from '$lib/i18n/index.svelte.js';
  import { Button } from '$lib/components/ui/button/index.js';
  import { Input } from '$lib/components/ui/input/index.js';
  import * as Field from '$lib/components/ui/field/index.js';
  import * as Popover from '$lib/components/ui/popover/index.js';
  import { RangeCalendar } from '$lib/components/ui/range-calendar/index.js';

  let {
    range = $bindable(DEFAULT_RANGE),
    customRange = $bindable(null),
    activeWindow = null,
    busy = false,
    idPrefix = 'logs'
  } = $props();

  let open = $state(false);
  // pending holds the calendar selection until it is applied, so browsing
  // months or half-picking a range does not fire a request.
  let pending = $state(undefined);
  let startTime = $state('00:00:00');
  let endTime = $state('23:59:59');
  let rangeError = $state('');
  // Two months side by side only when the popover has room for them.
  let wide = $state(browser ? window.matchMedia('(min-width: 640px)').matches : true);

  const df = $derived(new DateFormatter(intlLocale(), { dateStyle: 'medium' }));
  const activePreset = $derived(RANGES.find((item) => item.value === range) ?? null);

  const label = $derived.by(() => {
    if (activePreset) return t(activePreset.labelKey);
    if (!customRange) return t('logs.range.custom');
    return `${df.format(customRange.from)} - ${df.format(customRange.to)}`;
  });

  const pad = (n) => String(n).padStart(2, '0');

  function toCalendarDate(date) {
    return new CalendarDate(date.getFullYear(), date.getMonth() + 1, date.getDate());
  }

  function timeOf(date) {
    return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
  }

  function dateAt(calendarDate, time) {
    const [h = 0, m = 0, s = 0] = time.split(':').map(Number);
    return new Date(calendarDate.year, calendarDate.month - 1, calendarDate.day, h, m, s, 0);
  }

  function handleOpenChange(next) {
    open = next;
    if (!next) return;
    rangeError = '';
    const win = customRange ?? activeWindow ?? resolvePreset(range, new Date());
    pending = { start: toCalendarDate(win.from), end: toCalendarDate(win.to) };
    startTime = timeOf(win.from);
    endTime = timeOf(win.to);
  }

  $effect(() => {
    if (!browser) return;
    const query = window.matchMedia('(min-width: 640px)');
    const sync = () => (wide = query.matches);
    sync();
    query.addEventListener('change', sync);
    return () => query.removeEventListener('change', sync);
  });

  function selectPreset(value) {
    rangeError = '';
    range = value;
    open = false;
  }

  function applyCustom(event) {
    event?.preventDefault?.();
    rangeError = '';
    if (!pending?.start || !pending?.end) {
      rangeError = t('logs.range.invalidEmpty');
      return;
    }
    // The time inputs are precise to the second; include the whole end second.
    const from = dateAt(pending.start, startTime);
    const to = new Date(dateAt(pending.end, endTime).getTime() + 999);
    if (Number.isNaN(from.getTime()) || Number.isNaN(to.getTime())) {
      rangeError = t('logs.range.invalidEmpty');
      return;
    }
    if (to.getTime() < from.getTime()) {
      rangeError = t('logs.range.invalidOrder');
      return;
    }
    customRange = { from, to };
    range = 'custom';
    open = false;
  }

  function resetCustom() {
    rangeError = '';
    customRange = null;
    range = DEFAULT_RANGE;
    open = false;
  }
</script>

<Popover.Root bind:open onOpenChange={handleOpenChange}>
  <Popover.Trigger id={`${idPrefix}-range-picker`}>
    {#snippet child({ props })}
      <Button
        {...props}
        variant="outline"
        size="sm"
        class="justify-start font-normal"
        aria-label={t('logs.range.picker')}
        title={t('logs.range.picker')}
      >
        <CalendarIcon data-icon="inline-start" />
        <span class="tabular-nums">{label}</span>
        <ChevronDownIcon data-icon="inline-end" class="text-muted-foreground" />
      </Button>
    {/snippet}
  </Popover.Trigger>

  <Popover.Content class="w-auto max-w-[calc(100vw-1rem)] p-0" align="end">
    <div class="flex flex-col sm:flex-row">
      <div class="grid grid-cols-2 gap-1 border-b p-2 sm:flex sm:flex-col sm:border-r sm:border-b-0">
        {#each RANGES as item (item.value)}
          <Button
            variant={range === item.value ? 'secondary' : 'ghost'}
            size="sm"
            class="justify-start font-normal"
            title={item.hintKey ? t(item.hintKey) : undefined}
            onclick={() => selectPreset(item.value)}
          >
            {t(item.labelKey)}
          </Button>
        {/each}
      </div>

      <div class="flex flex-col">
        <!-- w-fit + self-center keeps the month grid (and its nav arrows) as
             wide as the days themselves instead of stretching to the form width. -->
        <RangeCalendar
          class="w-fit self-center"
          bind:value={pending}
          numberOfMonths={wide ? 2 : 1}
          locale={intlLocale()}
        />

        <form
          class="flex flex-col gap-2 border-t p-2 sm:flex-row sm:items-center"
          onsubmit={applyCustom}
        >
          <div class="flex flex-wrap items-center gap-2">
            <Field.Field orientation="horizontal" class="w-auto">
              <Field.Label for={`${idPrefix}-range-from`} class="text-[11px] text-muted-foreground">
                {t('logs.range.from')}
              </Field.Label>
              <Input
                id={`${idPrefix}-range-from`}
                type="time"
                step="1"
                lang={intlLocale()}
                bind:value={startTime}
                class="h-7 w-[8.5rem] appearance-none bg-background text-[11px] tabular-nums [&::-webkit-calendar-picker-indicator]:hidden [&::-webkit-calendar-picker-indicator]:appearance-none"
              />
            </Field.Field>
            <Field.Field orientation="horizontal" class="w-auto">
              <Field.Label for={`${idPrefix}-range-to`} class="text-[11px] text-muted-foreground">
                {t('logs.range.to')}
              </Field.Label>
              <Input
                id={`${idPrefix}-range-to`}
                type="time"
                step="1"
                lang={intlLocale()}
                bind:value={endTime}
                class="h-7 w-[8.5rem] appearance-none bg-background text-[11px] tabular-nums [&::-webkit-calendar-picker-indicator]:hidden [&::-webkit-calendar-picker-indicator]:appearance-none"
              />
            </Field.Field>
          </div>
          <div class="flex items-center gap-1.5 sm:ml-auto">
            <Button type="submit" size="sm" disabled={busy}>
              {t('common.action.apply')}
            </Button>
            <Button type="button" size="sm" variant="ghost" onclick={resetCustom}>
              {t('common.action.reset')}
            </Button>
          </div>
        </form>
        {#if rangeError}
          <p class="px-2 pb-2 text-[11px] text-destructive">{rangeError}</p>
        {/if}
      </div>
    </div>
  </Popover.Content>
</Popover.Root>
