<script>
  import { browser } from '$app/environment';
  import { onMount } from 'svelte';
  import { AreaChart } from 'layerchart';
  import { scaleTime } from 'd3-scale';

  import ArrowLeftIcon from '@lucide/svelte/icons/arrow-left';
  import ArrowRightIcon from '@lucide/svelte/icons/arrow-right';
  import ActivityIcon from '@lucide/svelte/icons/activity';
  import CoinsIcon from '@lucide/svelte/icons/coins';
  import GaugeIcon from '@lucide/svelte/icons/gauge';
  import HashIcon from '@lucide/svelte/icons/hash';
  import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
  import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';
  import InboxIcon from '@lucide/svelte/icons/inbox';

  import { api, fmtCost, fmtLatency, fmtNumber, fmtTime, fmtTimeOfDay } from '$lib/api';
  import { formatHourMinute } from '$lib/i18n/format.js';
  import { intlLocale, t } from '$lib/i18n/index.svelte.js';
  import {
    apiSchemaKind,
    apiSchemaLabel,
    API_SCHEMAS,
    ensureAPISchemas
  } from '$lib/api-schema.svelte.js';
  import * as Card from '$lib/components/ui/card/index.js';
  import { Button } from '$lib/components/ui/button/index.js';
  import { Input } from '$lib/components/ui/input/index.js';
  import * as Table from '$lib/components/ui/table/index.js';
  import * as Tabs from '$lib/components/ui/tabs/index.js';
  import * as Select from '$lib/components/ui/select/index.js';
  import * as Chart from '$lib/components/ui/chart/index.js';
  import * as Empty from '$lib/components/ui/empty/index.js';
  import { Skeleton } from '$lib/components/ui/skeleton/index.js';
  import { Progress } from '$lib/components/ui/progress/index.js';
  import { Alert, AlertDescription } from '$lib/components/ui/alert/index.js';

  import PageHeader from '$lib/components/app/page-header.svelte';
  import StatCard from '$lib/components/app/stat-card.svelte';
  import CelEditor from '$lib/components/app/cel-editor.svelte';
  import StatusBadge from '$lib/components/app/status-badge.svelte';

  const RANGES = [
    { value: '1h', labelKey: 'logs.range.1h' },
    { value: '24h', labelKey: 'logs.range.24h' },
    { value: '7d', labelKey: 'logs.range.7d' },
    { value: '30d', labelKey: 'logs.range.30d' },
    { value: 'today', labelKey: 'logs.range.today' },
    { value: 'week', labelKey: 'logs.range.week', hintKey: 'logs.range.weekHint' },
    { value: 'month', labelKey: 'logs.range.month' }
  ];
  const DEFAULT_RANGE = '24h';

  function localMidnight(date) {
    return new Date(date.getFullYear(), date.getMonth(), date.getDate(), 0, 0, 0, 0);
  }

  // ISO week: Monday 00:00 local time.
  function startOfWeek(date) {
    const start = localMidnight(date);
    const offset = (start.getDay() + 6) % 7;
    start.setDate(start.getDate() - offset);
    return start;
  }

  function resolvePreset(preset, now) {
    switch (preset) {
      case '1h':
        return { from: new Date(now.getTime() - 60 * 60 * 1000), to: now };
      case '7d':
        return { from: new Date(now.getTime() - 7 * 24 * 60 * 60 * 1000), to: now };
      case '30d':
        return { from: new Date(now.getTime() - 30 * 24 * 60 * 60 * 1000), to: now };
      case 'today':
        return { from: localMidnight(now), to: now };
      case 'week':
        return { from: startOfWeek(now), to: now };
      case 'month':
        return { from: new Date(now.getFullYear(), now.getMonth(), 1, 0, 0, 0, 0), to: now };
      default:
        return { from: new Date(now.getTime() - 24 * 60 * 60 * 1000), to: now };
    }
  }

  // Format a Date as a local datetime-local value with second precision.
  function toLocalInput(date) {
    const pad = (n) => String(n).padStart(2, '0');
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
  }

  const COLUMNS = [
    { key: 'time', labelKey: 'logs.table.column.time', width: 140, min: 90 },
    { key: 'routing', labelKey: 'logs.table.column.routing', width: 130, min: 80 },
    { key: 'model', labelKey: 'logs.table.column.model', width: 230, min: 130 },
    { key: 'api_schema', labelKey: 'logs.table.column.apiSchema', width: 140, min: 90 },
    { key: 'caller', labelKey: 'logs.table.column.caller', width: 150, min: 90 },
    { key: 'latency', labelKey: 'logs.table.column.latency', width: 90, min: 70, align: 'right' },
    { key: 'tokens', labelKey: 'logs.table.column.usage', width: 130, min: 90, align: 'right' },
    { key: 'cost', labelKey: 'logs.table.column.cost', width: 100, min: 70, align: 'right' },
    { key: 'status', labelKey: 'logs.table.column.status', width: 100, min: 70 },
    { key: 'attempts', labelKey: 'logs.table.column.attempts', width: 90, min: 70 }
  ];
  const DEFAULT_WIDTHS = Object.fromEntries(COLUMNS.map((col) => [col.key, col.width]));
  const WIDTHS_STORAGE_KEY = 'aigw_logs_table_columns';
  const MAX_COLUMN_WIDTH = 720;

  const API_SCHEMA_ITEMS = $derived([
    { value: '', label: t('logs.table.allApis') },
    ...API_SCHEMAS.map((apiSchema) => ({ value: apiSchema.value, label: apiSchema.label }))
  ]);

  const chartConfig = $derived({
    requests: { label: t('logs.chart.requests'), color: 'var(--chart-2)' }
  });

  let range = $state(DEFAULT_RANGE);
  let customOpen = $state(false);
  let customFrom = $state('');
  let customTo = $state('');
  let customRange = $state(null);
  let rangeError = $state('');
  let activeWindow = $state(null);
  let stats = $state(null);
  let logs = $state([]);
  let total = $state(0);
  let limit = $state(50);
  let offset = $state(0);
  let loading = $state(false);
  let statsLoading = $state(false);
  let error = $state('');
  let filters = $state({ search: '', api_schema: '', model: '', status: '' });
  let lastUpdated = $state(null);
  let colWidths = $state({ ...DEFAULT_WIDTHS });
  let drag = null;

  const tableMinWidth = $derived(
    COLUMNS.reduce((sum, col) => sum + (colWidths[col.key] ?? col.width), 0)
  );

  function loadColumnWidths() {
    const next = { ...DEFAULT_WIDTHS };
    if (!browser) return next;
    try {
      const raw = localStorage.getItem(WIDTHS_STORAGE_KEY);
      if (!raw) return next;
      const parsed = JSON.parse(raw);
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return next;
      for (const col of COLUMNS) {
        const value = Number(parsed[col.key]);
        if (Number.isFinite(value) && value >= col.min && value <= MAX_COLUMN_WIDTH) {
          next[col.key] = Math.round(value);
        }
      }
    } catch {
      // malformed or unavailable storage falls back to defaults
    }
    return next;
  }

  function saveColumnWidths() {
    if (!browser) return;
    try {
      const data = {};
      for (const col of COLUMNS) data[col.key] = colWidths[col.key] ?? col.width;
      localStorage.setItem(WIDTHS_STORAGE_KEY, JSON.stringify(data));
    } catch {
      // ignore storage failures (private mode / quota)
    }
  }

  function onResizeMove(event) {
    if (!drag) return;
    const col = COLUMNS.find((item) => item.key === drag.key);
    if (!col) return;
    const next = Math.min(
      MAX_COLUMN_WIDTH,
      Math.max(col.min, drag.startWidth + (event.clientX - drag.startX))
    );
    const rounded = Math.round(next);
    if (colWidths[col.key] !== rounded) colWidths = { ...colWidths, [col.key]: rounded };
  }

  function endResize() {
    if (!drag) return;
    drag = null;
    if (browser) document.body.classList.remove('select-none');
    window.removeEventListener('pointermove', onResizeMove);
    window.removeEventListener('pointerup', endResize);
    window.removeEventListener('pointercancel', endResize);
    saveColumnWidths();
  }

  function startResize(event, key) {
    if (event.button !== undefined && event.button !== 0) return;
    const col = COLUMNS.find((item) => item.key === key);
    if (!col) return;
    event.preventDefault();
    event.stopPropagation();
    drag = { key, startX: event.clientX, startWidth: colWidths[key] ?? col.width };
    document.body.classList.add('select-none');
    window.addEventListener('pointermove', onResizeMove);
    window.addEventListener('pointerup', endResize);
    window.addEventListener('pointercancel', endResize);
  }

  const successRate = $derived(
    stats?.total_requests
      ? ((stats.success_requests / stats.total_requests) * 100).toFixed(1)
      : '0.0'
  );
  const pages = $derived(Math.max(1, Math.ceil(total / limit)));
  const page = $derived(Math.floor(offset / limit) + 1);
  const activeRange = $derived(RANGES.find((item) => item.value === range) ?? null);
  const activeRangeLabel = $derived(
    activeRange ? t(activeRange.labelKey) : t('logs.range.custom')
  );
  const series = $derived(
    (stats?.recent_series || []).map((point) => ({
      date: new Date(point.time),
      requests: point.requests
    }))
  );
  const modelRows = $derived(
    Object.entries(stats?.requests_by_model || {})
      .sort((a, b) => b[1] - a[1])
      .slice(0, 6)
  );
  const apiRows = $derived(Object.entries(stats?.requests_by_api || {}));
  const maxModel = $derived(Math.max(1, ...modelRows.map(([, count]) => count)));

  // Resolve the window that requests should use right now. Relative presets
  // re-evaluate "now" on every call; custom ranges keep their fixed bounds.
  function currentWindow() {
    if (range === 'custom') return customRange;
    return resolvePreset(range, new Date());
  }

  function windowParams(q, win) {
    if (!win) return;
    q.set('from', win.from.toISOString());
    q.set('to', win.to.toISOString());
  }

  async function loadStats(win) {
    statsLoading = true;
    try {
      const q = new URLSearchParams();
      windowParams(q, win);
      stats = await api(`/api/admin/stats?${q}`);
    } catch (e) {
      error = e.message;
    } finally {
      statsLoading = false;
    }
  }

  async function loadLogs(win) {
    loading = true;
    error = '';
    try {
      const q = new URLSearchParams({ limit: String(limit), offset: String(offset) });
      windowParams(q, win);
      for (const [k, v] of Object.entries(filters)) if (v) q.set(k, v);
      const data = await api(`/api/admin/logs?${q}`);
      logs = data.items || [];
      total = data.total || 0;
      lastUpdated = new Date();
    } catch (e) {
      error = e.message;
    } finally {
      loading = false;
    }
  }

  async function loadWindow() {
    const win = currentWindow();
    if (!win) return;
    activeWindow = win;
    await Promise.all([loadStats(win), loadLogs(win)]);
  }

  async function refresh() {
    await loadWindow();
  }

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
    const wasCustom = range === 'custom';
    customRange = { from, to: end };
    range = 'custom';
    if (wasCustom) loadWindow();
  }

  function resetCustomRange() {
    rangeError = '';
    customFrom = '';
    customTo = '';
    customRange = null;
    range = DEFAULT_RANGE;
  }

  function applyFilters(event) {
    event?.preventDefault?.();
    offset = 0;
    loadLogs(activeWindow);
  }

  function resetFilters() {
    filters = { search: '', api_schema: '', model: '', status: '' };
    offset = 0;
    loadLogs(activeWindow);
  }

  function goPage(next) {
    offset = Math.max(0, Math.min(offset + next * limit, (pages - 1) * limit));
    loadLogs(activeWindow);
  }

  onMount(() => {
    colWidths = loadColumnWidths();
    // The logs table falls back to raw api_schema ids while the registry loads.
    ensureAPISchemas().catch(() => {});
    const timer = setInterval(refresh, 15000);
    return () => {
      clearInterval(timer);
      endResize();
    };
  });

  $effect(() => {
    range;
    loadWindow();
  });

  function formatBucket(v) {
    if (stats?.series_granularity === 'day') {
      return new Intl.DateTimeFormat(intlLocale(), { month: '2-digit', day: '2-digit' }).format(
        new Date(v)
      );
    }
    return formatHourMinute(v);
  }

  const isOk = (code) => code >= 200 && code < 400;

  function modelTarget(log) {
    const target = log.upstream_model || log.model || '—';
    return log.provider_name ? `-> ${log.provider_name}/${target}` : `-> ${target}`;
  }

  // Audio requests report seconds (ASR) or characters (TTS) instead of tokens.
  function usageKind(log) {
    const kind = apiSchemaKind(log.api_schema);
    if (kind) return kind;
    if (Number(log.audio_seconds) > 0) return 'asr';
    if (Number(log.audio_characters) > 0) return 'tts';
    return 'llm';
  }
</script>

<svelte:head>
  <title>{t('logs.title')}</title>
</svelte:head>

<PageHeader
  title={t('logs.heading')}
  description={t('logs.description')}
>
  <span class="flex items-center gap-1.5 text-[11px] text-muted-foreground">
    <span class="size-1.5 rounded-full bg-emerald-500 shadow-[0_0_0_3px] shadow-emerald-500/20"
    ></span>
    {lastUpdated
      ? t('logs.updatedAt', { time: fmtTimeOfDay(lastUpdated) })
      : t('common.state.loading')}
  </span>
  <Button variant="outline" size="sm" onclick={refresh} disabled={loading}>
    <RefreshCwIcon class={loading ? 'animate-spin' : ''} />
    {t('common.action.refresh')}
  </Button>
</PageHeader>

{#if error}
  <Alert variant="destructive">
    <TriangleAlertIcon />
    <AlertDescription>{error}</AlertDescription>
  </Alert>
{/if}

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
  <div class="flex items-center gap-1.5">
    {#each apiRows as [name, count] (name)}
      <StatusBadge tone="info">{name} · {fmtNumber(count)}</StatusBadge>
    {/each}
  </div>
</div>

{#if customOpen}
  <Card.Root class="gap-2">
    <Card.Content class="pt-3">
      <form class="flex flex-wrap items-end gap-2" onsubmit={applyCustomRange}>
        <div class="grid gap-1">
          <label for="logs-range-from" class="text-[11px] text-muted-foreground">
            {t('logs.range.from')}
          </label>
          <Input
            id="logs-range-from"
            type="datetime-local"
            step={1}
            class="w-[210px] font-mono text-[11px]"
            bind:value={customFrom}
          />
        </div>
        <div class="grid gap-1">
          <label for="logs-range-to" class="text-[11px] text-muted-foreground">
            {t('logs.range.to')}
          </label>
          <Input
            id="logs-range-to"
            type="datetime-local"
            step={1}
            class="w-[210px] font-mono text-[11px]"
            bind:value={customTo}
          />
        </div>
        <Button type="submit" size="sm" disabled={loading || statsLoading}>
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

<section class="grid grid-cols-2 gap-2.5 md:grid-cols-3 xl:grid-cols-5">
  <StatCard
    label={t('logs.stats.totalRequests')}
    value={fmtNumber(stats?.total_requests)}
    hint={t('logs.stats.successRate', { rate: successRate })}
    icon={ActivityIcon}
  />
  <StatCard
    label={t('logs.stats.totalTokens')}
    value={fmtNumber(stats?.total_tokens)}
    hint={t('logs.stats.tokenBreakdown', {
      input: fmtNumber(stats?.prompt_tokens),
      output: fmtNumber(stats?.completion_tokens)
    })}
    icon={HashIcon}
  />
  <StatCard
    label={t('logs.stats.totalCost')}
    value={fmtCost(stats?.total_cost)}
    hint={t('logs.stats.costHint')}
    icon={CoinsIcon}
  />
  <StatCard
    label={t('logs.stats.avgLatency')}
    value={fmtLatency(stats?.avg_latency_ms)}
    hint={t('logs.stats.p95', { value: fmtLatency(stats?.p95_latency_ms) })}
    icon={GaugeIcon}
  />
  <StatCard
    label={t('logs.stats.failedRequests')}
    value={fmtNumber(stats?.failed_requests)}
    hint={stats?.failed_requests ? t('logs.stats.failedHint') : t('logs.stats.allSucceeded')}
    icon={TriangleAlertIcon}
  />
</section>

<section class="grid gap-2.5 lg:grid-cols-[1.55fr_1fr]">
  <Card.Root class="gap-2">
    <Card.Header>
      <div class="flex items-start justify-between gap-2">
        <div class="space-y-0.5">
          <Card.Title class="text-sm">{t('logs.trend.title')}</Card.Title>
          <Card.Description class="text-[11px]">
            {stats?.series_granularity === 'day'
              ? t('logs.trend.descriptionDaily')
              : t('logs.trend.description')}
            {#if activeWindow}
              · {t('logs.trend.window', {
                from: fmtTime(activeWindow.from),
                to: fmtTime(activeWindow.to)
              })}
            {/if}
          </Card.Description>
        </div>
        <StatusBadge tone="primary">{activeRangeLabel}</StatusBadge>
      </div>
    </Card.Header>
    <Card.Content>
      {#if statsLoading && !series.length}
        <Skeleton class="h-[210px] w-full" />
      {:else if series.length}
        <Chart.Container config={chartConfig} class="aspect-auto h-[210px] w-full">
          <AreaChart
            data={series}
            x="date"
            xScale={scaleTime()}
            series={[{ key: 'requests', label: t('logs.chart.requests'), color: 'var(--chart-2)' }]}
            axis="x"
            props={{
              area: { fillOpacity: 0.3, line: { class: 'stroke-1' }, motion: 'tween' },
              xAxis: {
                format: (v) => formatBucket(v)
              }
            }}
          >
            {#snippet tooltip()}
              <Chart.Tooltip
                indicator="line"
                labelFormatter={(v) => fmtTime(v)}
                formatter={(value) =>
                  t('logs.chart.requestCount', { count: fmtNumber(value) })}
              />
            {/snippet}
          </AreaChart>
        </Chart.Container>
      {:else}
        <Empty.Root class="h-[210px] border">
          <Empty.Header>
            <Empty.Media variant="icon"><InboxIcon /></Empty.Media>
            <Empty.Title>{t('logs.trend.emptyTitle')}</Empty.Title>
            <Empty.Description>{t('logs.trend.emptyDescription')}</Empty.Description>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>

  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.models.title')}</Card.Title>
        <Card.Description class="text-[11px]">{t('logs.models.description')}</Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if modelRows.length}
        <div class="space-y-2.5">
          {#each modelRows as [model, count] (model)}
            <div class="space-y-1">
              <div class="flex items-baseline justify-between gap-2">
                <span class="truncate font-mono text-[11px] text-foreground">{model}</span>
                <span class="shrink-0 text-[11px] tabular-nums text-muted-foreground">
                  {fmtNumber(count)}
                </span>
              </div>
              <Progress value={(count / maxModel) * 100} class="h-1.5" />
            </div>
          {/each}
        </div>
      {:else}
        <Empty.Root class="border py-8">
          <Empty.Header>
            <Empty.Media variant="icon"><ActivityIcon /></Empty.Media>
            <Empty.Title>{t('logs.models.emptyTitle')}</Empty.Title>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>
</section>

<Card.Root class="gap-3">
  <Card.Header class="gap-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <Card.Title class="text-sm">{t('logs.table.title')}</Card.Title>
        <StatusBadge tone="neutral">{t('logs.table.totalCount', { count: fmtNumber(total) })}</StatusBadge>
      </div>
      <span class="text-[11px] text-muted-foreground">
        {t('logs.table.pageInfo', { page, pages, limit })}
      </span>
    </div>

    <form class="grid gap-2 md:grid-cols-2 xl:grid-cols-[minmax(200px,1.6fr)_minmax(150px,1fr)_minmax(120px,1fr)_auto_auto]" onsubmit={applyFilters}>
      <div title={t('logs.table.searchHint')}>
        <CelEditor
          id="logs-search"
          env="logs"
          bind:value={filters.search}
          placeholder={t('logs.table.searchPlaceholder')}
        />
      </div>

      <Select.Root type="single" bind:value={filters.api_schema} items={API_SCHEMA_ITEMS}>
        <Select.Trigger class="w-full">
          <Select.Value placeholder={t('logs.table.allApis')} />
        </Select.Trigger>
        <Select.Content>
          {#each API_SCHEMA_ITEMS as option (option.value)}
            <Select.Item value={option.value} label={option.label}>{option.label}</Select.Item>
          {/each}
        </Select.Content>
      </Select.Root>

      <Input placeholder="model" bind:value={filters.model} />

      <Button type="submit" disabled={loading}>{t('common.action.search')}</Button>
      <Button type="button" variant="ghost" onclick={resetFilters}>
        {t('common.action.reset')}
      </Button>
    </form>
  </Card.Header>

  <Card.Content class="px-0">
    <Table.Root class="table-fixed" style={`min-width: ${tableMinWidth}px`}>
      <Table.Header>
        <Table.Row>
          {#each COLUMNS as col (col.key)}
            <Table.Head
              class={`group/head relative overflow-hidden ${col.align === 'right' ? 'text-right' : ''}`}
              style={`width: ${colWidths[col.key] ?? col.width}px`}
            >
              <span class="block truncate">{t(col.labelKey)}</span>
              <button
                type="button"
                class="absolute inset-y-0 right-0 z-10 flex w-2 cursor-col-resize touch-none items-center justify-end bg-transparent"
                aria-label={t('logs.table.resizeColumn')}
                title={t('logs.table.resizeColumn')}
                onpointerdown={(event) => startResize(event, col.key)}
                onclick={(event) => event.stopPropagation()}
              >
                <span
                  class="h-5 w-px rounded bg-border transition-colors group-hover/head:bg-muted-foreground/60"
                ></span>
              </button>
            </Table.Head>
          {/each}
        </Table.Row>
      </Table.Header>
      <Table.Body>
        {#if loading && !logs.length}
          {#each Array(6) as _, i (i)}
            <Table.Row>
              {#each COLUMNS as col (col.key)}
                <Table.Cell><Skeleton class="h-4 w-full" /></Table.Cell>
              {/each}
            </Table.Row>
          {/each}
        {:else if !logs.length}
          <Table.Row class="hover:bg-transparent">
            <Table.Cell colspan={COLUMNS.length}>
              <Empty.Root class="border-0 py-10">
                <Empty.Header>
                  <Empty.Media variant="icon"><InboxIcon /></Empty.Media>
                  <Empty.Title>{t('logs.table.emptyTitle')}</Empty.Title>
                  <Empty.Description>
                    {t('logs.table.emptyDescription')}
                  </Empty.Description>
                </Empty.Header>
              </Empty.Root>
            </Table.Cell>
          </Table.Row>
        {:else}
          {#each logs as log (log.id)}
            <Table.Row>
              <Table.Cell class="overflow-hidden whitespace-nowrap font-mono text-[11px] text-muted-foreground">
                {fmtTime(log.time)}
              </Table.Cell>
              <Table.Cell class="overflow-hidden">
                <div class="truncate text-[11px]">
                  {log.routing_name || '—'}
                  {#if log.fallback_used}<span class="text-amber-600 dark:text-amber-400">· {t('logs.table.fallback')}</span>{/if}
                </div>
              </Table.Cell>
              <Table.Cell class="overflow-hidden">
                <div class="truncate font-mono text-[11px] font-medium">{log.model}</div>
                <div class="truncate font-mono text-[10px] text-muted-foreground">
                  {modelTarget(log)}
                </div>
              </Table.Cell>
              <Table.Cell class="overflow-hidden">
                <div class="flex min-w-0 items-center gap-1">
                  <StatusBadge tone="info">{apiSchemaLabel(log.api_schema) || '—'}</StatusBadge>
                  {#if log.stream}
                    <StatusBadge tone="violet">{t('logs.table.stream')}</StatusBadge>
                  {/if}
                </div>
              </Table.Cell>
              <Table.Cell class="overflow-hidden">
                <div class="truncate text-[11px]">{log.api_key_name || '—'}</div>
              </Table.Cell>
              <Table.Cell class="overflow-hidden text-right font-mono text-[11px] tabular-nums">
                {fmtLatency(log.latency_ms)}
              </Table.Cell>
              <Table.Cell class="overflow-hidden text-right font-mono text-[11px] tabular-nums">
                {#if usageKind(log) === 'asr'}
                  <div>
                    {t('logs.table.audioSeconds', { value: fmtNumber(log.audio_seconds) })}
                  </div>
                {:else if usageKind(log) === 'tts'}
                  <div>
                    {t('logs.table.audioCharacters', { value: fmtNumber(log.audio_characters) })}
                  </div>
                {:else}
                  <div>{fmtNumber(log.total_tokens)}</div>
                  <div class="truncate text-[10px] text-muted-foreground">
                    {fmtNumber(log.prompt_tokens)} / {fmtNumber(log.completion_tokens)}
                  </div>
                {/if}
              </Table.Cell>
              <Table.Cell class="overflow-hidden text-right font-mono text-[11px] tabular-nums">
                {fmtCost(log.cost)}
              </Table.Cell>
              <Table.Cell class="overflow-hidden">
                <StatusBadge tone={isOk(log.status_code) ? 'success' : 'danger'} dot>
                  {log.status_code}
                </StatusBadge>
              </Table.Cell>
              <Table.Cell class="overflow-hidden">
                <span class="font-mono text-[11px] tabular-nums">{log.attempt_count}</span>
              </Table.Cell>
            </Table.Row>
            {#if log.error}
              <Table.Row class="hover:bg-transparent">
                <Table.Cell colspan={COLUMNS.length} class="bg-destructive/5 py-1.5">
                  <div class="flex items-start gap-1.5 text-[11px] text-destructive">
                    <TriangleAlertIcon class="mt-0.5 size-3 shrink-0" />
                    <span class="break-all">{log.error}</span>
                  </div>
                </Table.Cell>
              </Table.Row>
            {/if}
          {/each}
        {/if}
      </Table.Body>
    </Table.Root>
  </Card.Content>

  <Card.Footer class="justify-between">
    <span class="text-[11px] text-muted-foreground">
      {t('logs.table.footerInfo', { total: fmtNumber(total), shown: fmtNumber(logs.length) })}
    </span>
    <div class="flex items-center gap-1.5">
      <Button variant="outline" size="sm" disabled={offset === 0 || loading} onclick={() => goPage(-1)}>
        <ArrowLeftIcon />
        {t('logs.table.previous')}
      </Button>
      <Button
        variant="outline"
        size="sm"
        disabled={offset + limit >= total || loading}
        onclick={() => goPage(1)}
      >
        {t('logs.table.next')}
        <ArrowRightIcon />
      </Button>
    </div>
  </Card.Footer>
</Card.Root>
