<script>
  import { browser } from '$app/environment';
  import { onMount, untrack } from 'svelte';

  import ArrowLeftIcon from '@lucide/svelte/icons/arrow-left';
  import ArrowRightIcon from '@lucide/svelte/icons/arrow-right';
  import InboxIcon from '@lucide/svelte/icons/inbox';
  import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
  import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';

  import { fmtCost, fmtLatency, fmtNumber, fmtTime, fmtTimeOfDay } from '$lib/api';
  import { t } from '$lib/i18n/index.svelte.js';
  import { apiSchemaKind, apiSchemaLabel, ensureAPISchemas } from '$lib/api-schema.svelte.js';
  import { DEFAULT_RANGE, REFRESH_INTERVAL_MS, fetchLogs, resolveWindow } from '$lib/observability.js';
  import * as Card from '$lib/components/ui/card/index.js';
  import { Button } from '$lib/components/ui/button/index.js';
  import * as Table from '$lib/components/ui/table/index.js';
  import * as Empty from '$lib/components/ui/empty/index.js';
  import { Skeleton } from '$lib/components/ui/skeleton/index.js';
  import { Alert, AlertDescription } from '$lib/components/ui/alert/index.js';

  import PageHeader from '$lib/components/app/page-header.svelte';
  import CelEditor from '$lib/components/app/cel-editor.svelte';
  import StatusBadge from '$lib/components/app/status-badge.svelte';
  import RangePicker from '$lib/components/app/range-picker.svelte';

  const COLUMNS = [
    { key: 'time', labelKey: 'logs.table.column.time', width: 138, min: 95 },
    { key: 'routing', labelKey: 'logs.table.column.routing', width: 96, min: 80 },
    { key: 'request_model', labelKey: 'logs.table.column.requestModel', width: 112, min: 95 },
    { key: 'routed_model', labelKey: 'logs.table.column.model', width: 132, min: 115 },
    { key: 'api_schema', labelKey: 'logs.table.column.apiSchema', width: 156, min: 110 },
    { key: 'api_key', labelKey: 'logs.table.column.apiKey', width: 112, min: 90 },
    { key: 'latency', labelKey: 'logs.table.column.latency', width: 158, min: 115, align: 'right' },
    { key: 'usage', labelKey: 'logs.table.column.usage', width: 100, min: 85, align: 'right' },
    { key: 'cost', labelKey: 'logs.table.column.cost', width: 88, min: 70, align: 'right' },
    { key: 'status', labelKey: 'logs.table.column.status', width: 74, min: 70 },
    { key: 'attempt_count', labelKey: 'logs.table.column.attemptCount', width: 74, min: 70 }
  ];
  const DEFAULT_WIDTHS = Object.fromEntries(COLUMNS.map((col) => [col.key, col.width]));
  // v2: column keys changed shape (split request/routed model, usage), so old
  // saved widths no longer describe this table. They are simply re-defaulted.
  const WIDTHS_STORAGE_KEY = 'aigw_logs_table_columns_v2';
  const MAX_COLUMN_WIDTH = 720;

  let range = $state(DEFAULT_RANGE);
  let customRange = $state(null);
  let activeWindow = $state(null);
  let logs = $state([]);
  let total = $state(0);
  let limit = $state(50);
  let offset = $state(0);
  let loading = $state(false);
  let error = $state('');
  let search = $state('');
  let lastUpdated = $state(null);
  let colWidths = $state({ ...DEFAULT_WIDTHS });
  let drag = null;

  const tableMinWidth = $derived(
    COLUMNS.reduce((sum, col) => sum + (colWidths[col.key] ?? col.width), 0)
  );
  const pages = $derived(Math.max(1, Math.ceil(total / limit)));
  const page = $derived(Math.floor(offset / limit) + 1);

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

  async function loadLogs(win) {
    loading = true;
    error = '';
    try {
      const data = await fetchLogs(win, { limit, offset, search });
      logs = data.items || [];
      total = data.total || 0;
      lastUpdated = new Date();
    } catch (e) {
      error = e.message;
    } finally {
      loading = false;
    }
  }

  async function applyWindow(win) {
    if (!win) return;
    activeWindow = win;
    await loadLogs(win);
  }

  async function refresh() {
    await applyWindow(resolveWindow(range, customRange));
  }

  // Filters and pagination reuse the active window instead of re-resolving "now".
  function reload() {
    return loadLogs(activeWindow ?? resolveWindow(range, customRange));
  }

  function applyFilters(event) {
    event?.preventDefault?.();
    offset = 0;
    reload();
  }

  function resetFilters() {
    search = '';
    offset = 0;
    reload();
  }

  function goPage(next) {
    offset = Math.max(0, Math.min(offset + next * limit, (pages - 1) * limit));
    reload();
  }

  onMount(() => {
    colWidths = loadColumnWidths();
    // The table falls back to raw api_schema ids while the registry loads.
    ensureAPISchemas().catch(() => {});
    const timer = setInterval(refresh, REFRESH_INTERVAL_MS);
    return () => {
      clearInterval(timer);
      endResize();
    };
  });

  $effect(() => {
    // Track the selected window only; loading itself must not re-trigger the effect.
    const win = resolveWindow(range, customRange);
    if (win) untrack(() => applyWindow(win));
  });

  const isOk = (code) => code >= 200 && code < 400;

  // Routed model: what the request was finally rewritten to. Falls back to the
  // requested model when the upstream kept it unchanged.
  function routedModel(log) {
    return log.upstream_model || log.model || '—';
  }

  function routedProvider(log) {
    return log.provider_name ? `-> ${log.provider_name}` : '—';
  }

  // Generation speed only makes sense for a streamed LLM response: completion
  // tokens produced after the first token, over the remaining time.
  function tokensPerSecond(log) {
    const ttft = Number(log.ttft_ms);
    const generateMs = Number(log.latency_ms) - ttft;
    const tokens = Number(log.completion_tokens);
    if (!(ttft > 0) || !(generateMs > 0) || !(tokens > 0)) return null;
    const speed = (tokens * 1000) / generateMs;
    return speed >= 100
      ? fmtNumber(speed, { maximumFractionDigits: 0 })
      : fmtNumber(speed, { maximumFractionDigits: 1 });
  }

  // Second latency line: TTFT, plus generation speed when it is derivable.
  function latencyNote(log) {
    const parts = [t('logs.table.ttft', { value: fmtLatency(log.ttft_ms) })];
    const speed = tokensPerSecond(log);
    if (speed) parts.push(t('logs.table.speed', { value: speed }));
    return parts.join(' · ');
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
  <title>{t('logs.pages.logs.title')}</title>
</svelte:head>

<PageHeader title={t('logs.pages.logs.heading')} description={t('logs.pages.logs.description')}>
  <span class="flex items-center gap-1.5 text-[11px] text-muted-foreground">
    <span class="size-1.5 rounded-full bg-emerald-500 shadow-[0_0_0_3px] shadow-emerald-500/20"
    ></span>
    {lastUpdated
      ? t('logs.updatedAt', { time: fmtTimeOfDay(lastUpdated) })
      : t('common.state.loading')}
  </span>
  <RangePicker bind:range bind:customRange {activeWindow} busy={loading} idPrefix="logs" />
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

    <form class="flex items-center gap-2" onsubmit={applyFilters}>
      <div class="min-w-0 flex-1" title={t('logs.table.searchHint')}>
        <CelEditor
          id="logs-search"
          env="logs"
          bind:value={search}
          placeholder={t('logs.table.searchPlaceholder')}
        />
      </div>
      <Button type="submit" size="sm" class="h-[38px] px-3" disabled={loading}>
        {t('common.action.search')}
      </Button>
      <Button type="button" size="sm" variant="outline" class="h-[38px] px-3" onclick={resetFilters}>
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
              </Table.Cell>
              <Table.Cell class="overflow-hidden">
                <div class="truncate font-mono text-[11px] font-medium">{routedModel(log)}</div>
                <div class="truncate font-mono text-[10px] text-muted-foreground">
                  {routedProvider(log)}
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
                <div>{fmtLatency(log.latency_ms)}</div>
                {#if log.ttft_ms > 0}
                  <div class="truncate text-[10px] text-muted-foreground">
                    {latencyNote(log)}
                  </div>
                {/if}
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
