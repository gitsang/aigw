<script>
  import { onMount, untrack } from 'svelte';
  import { AreaChart } from 'layerchart';
  import { scaleTime } from 'd3-scale';

  import ActivityIcon from '@lucide/svelte/icons/activity';
  import CoinsIcon from '@lucide/svelte/icons/coins';
  import GaugeIcon from '@lucide/svelte/icons/gauge';
  import HashIcon from '@lucide/svelte/icons/hash';
  import InboxIcon from '@lucide/svelte/icons/inbox';
  import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
  import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';

  import { fmtCost, fmtLatency, fmtNumber, fmtTime, fmtTimeOfDay } from '$lib/api';
  import { formatHourMinute } from '$lib/i18n/format.js';
  import { intlLocale, t } from '$lib/i18n/index.svelte.js';
  import {
    DEFAULT_RANGE,
    RANGES,
    REFRESH_INTERVAL_MS,
    fetchStats,
    resolveWindow
  } from '$lib/observability.js';
  import * as Card from '$lib/components/ui/card/index.js';
  import { Button } from '$lib/components/ui/button/index.js';
  import * as Chart from '$lib/components/ui/chart/index.js';
  import * as Empty from '$lib/components/ui/empty/index.js';
  import { Skeleton } from '$lib/components/ui/skeleton/index.js';
  import { Progress } from '$lib/components/ui/progress/index.js';
  import { Alert, AlertDescription } from '$lib/components/ui/alert/index.js';

  import PageHeader from '$lib/components/app/page-header.svelte';
  import CelEditor from '$lib/components/app/cel-editor.svelte';
  import StatCard from '$lib/components/app/stat-card.svelte';
  import StatusBadge from '$lib/components/app/status-badge.svelte';
  import RangePicker from '$lib/components/app/range-picker.svelte';

  const chartConfig = $derived({
    requests: { label: t('logs.chart.requests'), color: 'var(--chart-2)' }
  });

  let range = $state(DEFAULT_RANGE);
  let customRange = $state(null);
  let activeWindow = $state(null);
  let stats = $state(null);
  let loading = $state(false);
  let error = $state('');
  let lastUpdated = $state(null);
  // search is what the user is typing; appliedSearch is the CEL expression
  // baked into the last request (applied on submit / reset, not per keystroke).
  let search = $state('');
  let appliedSearch = $state('');

  const successRate = $derived(
    stats?.total_requests
      ? ((stats.success_requests / stats.total_requests) * 100).toFixed(1)
      : '0.0'
  );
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

  async function loadStats(win, expr = appliedSearch) {
    loading = true;
    error = '';
    try {
      stats = await fetchStats(win, expr);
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
    await loadStats(win);
  }

  async function refresh() {
    await applyWindow(resolveWindow(range, customRange));
  }

  function applyFilters(event) {
    event?.preventDefault?.();
    appliedSearch = search;
    refresh();
  }

  function resetFilters() {
    search = '';
    appliedSearch = '';
    refresh();
  }

  onMount(() => {
    const timer = setInterval(refresh, REFRESH_INTERVAL_MS);
    return () => clearInterval(timer);
  });

  $effect(() => {
    // Track the selected window only; loading itself must not re-trigger the effect.
    const win = resolveWindow(range, customRange);
    if (win) untrack(() => applyWindow(win));
  });

  function formatBucket(v) {
    if (stats?.series_granularity === 'day') {
      return new Intl.DateTimeFormat(intlLocale(), { month: '2-digit', day: '2-digit' }).format(
        new Date(v)
      );
    }
    return formatHourMinute(v);
  }
</script>

<svelte:head>
  <title>{t('logs.pages.stats.title')}</title>
</svelte:head>

<PageHeader title={t('logs.pages.stats.heading')} description={t('logs.pages.stats.description')}>
  <span class="flex items-center gap-1.5 text-[11px] text-muted-foreground">
    <span class="size-1.5 rounded-full bg-emerald-500 shadow-[0_0_0_3px] shadow-emerald-500/20"
    ></span>
    {lastUpdated
      ? t('logs.updatedAt', { time: fmtTimeOfDay(lastUpdated) })
      : t('common.state.loading')}
  </span>
  <RangePicker bind:range bind:customRange {activeWindow} busy={loading} idPrefix="stats" />
  <Button variant="outline" size="sm" onclick={refresh} disabled={loading}>
    <RefreshCwIcon class={loading ? 'animate-spin' : ''} />
    {t('common.action.refresh')}
  </Button>
</PageHeader>

<form class="flex items-center gap-2" onsubmit={applyFilters}>
  <div class="min-w-0 flex-1" title={t('logs.table.searchHint')}>
    <CelEditor
      id="stats-search"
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

{#if error}
  <Alert variant="destructive">
    <TriangleAlertIcon />
    <AlertDescription>{error}</AlertDescription>
  </Alert>
{/if}

{#if apiRows.length}
  <div class="flex flex-wrap items-center gap-1.5">
    {#each apiRows as [name, count] (name)}
      <StatusBadge tone="info">{name} · {fmtNumber(count)}</StatusBadge>
    {/each}
  </div>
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
      {#if loading && !series.length}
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
