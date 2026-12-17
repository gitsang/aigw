<script>
  import { onMount, untrack } from 'svelte';
  import { BarChart } from 'layerchart';

  import ActivityIcon from '@lucide/svelte/icons/activity';
  import CircleCheckIcon from '@lucide/svelte/icons/circle-check';
  import CoinsIcon from '@lucide/svelte/icons/coins';
  import GaugeIcon from '@lucide/svelte/icons/gauge';
  import HashIcon from '@lucide/svelte/icons/hash';
  import InboxIcon from '@lucide/svelte/icons/inbox';
  import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
  import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';

  import { fmtCost, fmtLatency, fmtNumber, fmtTime, fmtTimeOfDay } from '$lib/api';
  import { formatCompactNumber, formatHourMinute } from '$lib/i18n/format.js';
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

  const COLOR_SUCCESS = 'var(--chart-2)';
  const COLOR_ERROR = 'var(--destructive)';
  const COLOR_CANCELLED = 'oklch(0.769 0.188 70.08)';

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

  const activeRange = $derived(RANGES.find((item) => item.value === range) ?? null);
  const activeRangeLabel = $derived(
    activeRange ? t(activeRange.labelKey) : t('logs.range.custom')
  );

  const totalRequests = $derived(Number(stats?.total_requests || 0));
  const successRequests = $derived(Number(stats?.success_requests || 0));
  const successRatePct = $derived(totalRequests ? (successRequests / totalRequests) * 100 : 0);

  const apiLines = $derived(
    Object.entries(stats?.requests_by_api ?? {})
      .map(([name, count]) => [name, Number(count || 0)])
      .sort((a, b) => b[1] - a[1])
      .map(([name, count]) => `${name} · ${fmtNumber(count)}`)
  );

  const failedLines = $derived.by(() => {
    const lines = [];
    const errored = Number(stats?.error_requests || 0);
    const cancelled = Number(stats?.cancelled_requests || 0);
    if (errored) lines.push(t('logs.stats.errorCount', { count: fmtNumber(errored) }));
    if (cancelled) lines.push(t('logs.stats.cancelledCount', { count: fmtNumber(cancelled) }));
    return lines;
  });

  const rawSeries = $derived(Array.isArray(stats?.recent_series) ? stats.recent_series : []);
  const series = $derived(
    rawSeries.map((point) => ({
      date: point.time,
      cost: Number(point.cost || 0),
      success_requests: Number(point.success_requests || 0),
      error_requests: Number(point.error_requests || 0),
      cancelled_requests: Number(point.cancelled_requests || 0),
      prompt_tokens: Number(point.prompt_tokens || 0),
      completion_tokens: Number(point.completion_tokens || 0),
      cache_read_tokens: Number(point.cache_read_tokens || 0),
      avg_latency_ms: Number(point.avg_latency_ms || 0),
      p90_latency_ms: Number(point.p90_latency_ms || 0),
      p95_latency_ms: Number(point.p95_latency_ms || 0),
      p99_latency_ms: Number(point.p99_latency_ms || 0),
      speed: Number(point.speed || 0)
    }))
  );

  const cacheRate = $derived(
    Math.min(1, Math.max(0, Number(stats?.cache_hit_rate || 0)))
  );
  const cachePct = $derived(cacheRate * 100);

  const modelRows = $derived(
    (Array.isArray(stats?.model_stats) ? stats.model_stats : []).map((row) => ({
      model: row?.model ?? '',
      requests: Number(row?.requests || 0),
      tokens: Number(row?.tokens || 0),
      cost: Number(row?.cost || 0)
    }))
  );
  const topByRequests = $derived(
    [...modelRows].sort((a, b) => b.requests - a.requests).slice(0, 6)
  );
  const topByTokens = $derived([...modelRows].sort((a, b) => b.tokens - a.tokens).slice(0, 6));
  const topByCost = $derived([...modelRows].sort((a, b) => b.cost - a.cost).slice(0, 6));
  const maxRequests = $derived(Math.max(1, ...topByRequests.map((row) => row.requests)));
  const maxTokens = $derived(Math.max(1, ...topByTokens.map((row) => row.tokens)));
  const maxCost = $derived(Math.max(1, ...topByCost.map((row) => row.cost)));

  const costConfig = $derived({
    cost: { label: t('logs.charts.cost.title'), color: 'var(--chart-3)' }
  });
  const requestsConfig = $derived({
    success_requests: { label: t('logs.charts.requests.success'), color: COLOR_SUCCESS },
    error_requests: { label: t('logs.charts.requests.error'), color: COLOR_ERROR },
    cancelled_requests: { label: t('logs.charts.requests.cancelled'), color: COLOR_CANCELLED }
  });
  const tokensConfig = $derived({
    prompt_tokens: { label: t('logs.charts.tokens.input'), color: 'var(--chart-2)' },
    completion_tokens: { label: t('logs.charts.tokens.output'), color: 'var(--chart-4)' },
    cache_read_tokens: { label: t('logs.charts.tokens.cached'), color: 'var(--chart-1)' }
  });
  const latencyConfig = $derived({
    avg_latency_ms: { label: t('logs.charts.latency.avg'), color: 'var(--chart-2)' },
    p90_latency_ms: { label: t('logs.charts.latency.p90'), color: 'var(--chart-3)' },
    p95_latency_ms: { label: t('logs.charts.latency.p95'), color: 'var(--chart-4)' },
    p99_latency_ms: { label: t('logs.charts.latency.p99'), color: 'var(--chart-5)' }
  });
  const speedConfig = $derived({
    speed: { label: t('logs.charts.speed.title'), color: 'var(--chart-2)' }
  });

  function chartDescription(name) {
    return stats?.series_granularity === 'day'
      ? t(`logs.charts.${name}.descriptionDaily`)
      : t(`logs.charts.${name}.description`);
  }

  function percent(value, max) {
    const v = Number(value || 0);
    const m = Number(max || 0);
    return m > 0 ? Math.min(100, (v / m) * 100) : 0;
  }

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

<section class="grid grid-cols-2 gap-2.5 md:grid-cols-3 xl:grid-cols-6">
  <StatCard
    label={t('logs.stats.totalRequests')}
    value={fmtNumber(stats?.total_requests)}
    lines={apiLines}
    icon={ActivityIcon}
  />
  <StatCard
    label={t('logs.stats.successRateLabel')}
    value={`${successRatePct.toFixed(1)}%`}
    lines={[
      t('logs.stats.successRatio', {
        success: fmtNumber(successRequests),
        total: fmtNumber(totalRequests)
      })
    ]}
    icon={CircleCheckIcon}
  />
  <StatCard
    label={t('logs.stats.totalTokens')}
    value={fmtNumber(stats?.total_tokens)}
    lines={[
      t('logs.stats.tokensInput', { value: fmtNumber(stats?.prompt_tokens) }),
      t('logs.stats.tokensOutput', { value: fmtNumber(stats?.completion_tokens) })
    ]}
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
    lines={[t('logs.stats.p95', { value: fmtLatency(stats?.p95_latency_ms) })]}
    icon={GaugeIcon}
  />
  <StatCard
    label={t('logs.stats.failedRequests')}
    value={fmtNumber(stats?.failed_requests)}
    hint={failedLines.length ? '' : t('logs.stats.allSucceeded')}
    lines={failedLines}
    icon={TriangleAlertIcon}
  />
</section>

<div class="flex flex-wrap items-center gap-2">
  <StatusBadge tone="primary">{activeRangeLabel}</StatusBadge>
  {#if activeWindow}
    <span class="text-[11px] text-muted-foreground">
      {t('logs.charts.window', {
        from: fmtTime(activeWindow.from),
        to: fmtTime(activeWindow.to)
      })}
    </span>
  {/if}
</div>

<section class="grid gap-2.5 lg:grid-cols-2">
  <!-- Cost -->
  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.charts.cost.title')}</Card.Title>
        <Card.Description class="text-[11px]">{chartDescription('cost')}</Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if loading && !series.length}
        <Skeleton class="h-[210px] w-full" />
      {:else if series.length}
        <Chart.Container config={costConfig} class="aspect-auto h-[210px] w-full">
          <BarChart
            data={series}
            x="date"
            axis="both"
            padding={{ left: 52 }}
            series={[{ key: 'cost', label: t('logs.charts.cost.title'), color: 'var(--chart-3)' }]}
            props={{
              xAxis: { format: (v) => formatBucket(v) },
              yAxis: { format: (v) => fmtCost(v) }
            }}
          >
            {#snippet tooltip()}
              <Chart.Tooltip indicator="line" labelFormatter={(v) => fmtTime(v)}>
                {#snippet formatter({ value, name })}
                  <div class="flex w-full items-center justify-between gap-3">
                    <span class="text-muted-foreground">{name}</span>
                    <span class="font-mono font-medium tabular-nums text-foreground">
                      {fmtCost(value)}
                    </span>
                  </div>
                {/snippet}
              </Chart.Tooltip>
            {/snippet}
          </BarChart>
        </Chart.Container>
      {:else}
        <Empty.Root class="h-[210px] border">
          <Empty.Header>
            <Empty.Media variant="icon"><InboxIcon /></Empty.Media>
            <Empty.Title>{t('logs.charts.emptyTitle')}</Empty.Title>
            <Empty.Description>{t('logs.charts.emptyDescription')}</Empty.Description>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>

  <!-- Requests -->
  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.charts.requests.title')}</Card.Title>
        <Card.Description class="text-[11px]">{chartDescription('requests')}</Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if loading && !series.length}
        <Skeleton class="h-[210px] w-full" />
      {:else if series.length}
        <Chart.Container config={requestsConfig} class="aspect-auto h-[210px] w-full">
          <BarChart
            data={series}
            x="date"
            axis="both"
            padding={{ left: 52 }}
            seriesLayout="stack"
            series={[
              {
                key: 'success_requests',
                label: t('logs.charts.requests.success'),
                color: COLOR_SUCCESS
              },
              {
                key: 'error_requests',
                label: t('logs.charts.requests.error'),
                color: COLOR_ERROR
              },
              {
                key: 'cancelled_requests',
                label: t('logs.charts.requests.cancelled'),
                color: COLOR_CANCELLED
              }
            ]}
            props={{
              xAxis: { format: (v) => formatBucket(v) },
              yAxis: { format: (v) => fmtNumber(v) }
            }}
          >
            {#snippet tooltip()}
              <Chart.Tooltip indicator="line" labelFormatter={(v) => fmtTime(v)}>
                {#snippet formatter({ value, name })}
                  <div class="flex w-full items-center justify-between gap-3">
                    <span class="text-muted-foreground">{name}</span>
                    <span class="font-mono font-medium tabular-nums text-foreground">
                      {fmtNumber(value)}
                    </span>
                  </div>
                {/snippet}
              </Chart.Tooltip>
            {/snippet}
          </BarChart>
        </Chart.Container>
      {:else}
        <Empty.Root class="h-[210px] border">
          <Empty.Header>
            <Empty.Media variant="icon"><InboxIcon /></Empty.Media>
            <Empty.Title>{t('logs.charts.emptyTitle')}</Empty.Title>
            <Empty.Description>{t('logs.charts.emptyDescription')}</Empty.Description>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>

  <!-- Tokens -->
  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.charts.tokens.title')}</Card.Title>
        <Card.Description class="text-[11px]">{chartDescription('tokens')}</Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if loading && !series.length}
        <Skeleton class="h-[210px] w-full" />
      {:else if series.length}
        <Chart.Container config={tokensConfig} class="aspect-auto h-[210px] w-full">
          <BarChart
            data={series}
            x="date"
            axis="both"
            padding={{ left: 52 }}
            seriesLayout="stack"
            series={[
              {
                key: 'prompt_tokens',
                label: t('logs.charts.tokens.input'),
                color: 'var(--chart-2)'
              },
              {
                key: 'completion_tokens',
                label: t('logs.charts.tokens.output'),
                color: 'var(--chart-4)'
              },
              {
                key: 'cache_read_tokens',
                label: t('logs.charts.tokens.cached'),
                color: 'var(--chart-1)'
              }
            ]}
            props={{
              xAxis: { format: (v) => formatBucket(v) },
              yAxis: { format: (v) => formatCompactNumber(v) }
            }}
          >
            {#snippet tooltip()}
              <Chart.Tooltip indicator="line" labelFormatter={(v) => fmtTime(v)}>
                {#snippet formatter({ value, name })}
                  <div class="flex w-full items-center justify-between gap-3">
                    <span class="text-muted-foreground">{name}</span>
                    <span class="font-mono font-medium tabular-nums text-foreground">
                      {fmtNumber(value)}
                    </span>
                  </div>
                {/snippet}
              </Chart.Tooltip>
            {/snippet}
          </BarChart>
        </Chart.Container>
      {:else}
        <Empty.Root class="h-[210px] border">
          <Empty.Header>
            <Empty.Media variant="icon"><HashIcon /></Empty.Media>
            <Empty.Title>{t('logs.charts.emptyTitle')}</Empty.Title>
            <Empty.Description>{t('logs.charts.emptyDescription')}</Empty.Description>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>

  <!-- Latency -->
  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.charts.latency.title')}</Card.Title>
        <Card.Description class="text-[11px]">{chartDescription('latency')}</Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if loading && !series.length}
        <Skeleton class="h-[210px] w-full" />
      {:else if series.length}
        <Chart.Container config={latencyConfig} class="aspect-auto h-[210px] w-full">
          <BarChart
            data={series}
            x="date"
            axis="both"
            padding={{ left: 52 }}
            seriesLayout="group"
            series={[
              {
                key: 'avg_latency_ms',
                label: t('logs.charts.latency.avg'),
                color: 'var(--chart-2)'
              },
              {
                key: 'p90_latency_ms',
                label: t('logs.charts.latency.p90'),
                color: 'var(--chart-3)'
              },
              {
                key: 'p95_latency_ms',
                label: t('logs.charts.latency.p95'),
                color: 'var(--chart-4)'
              },
              {
                key: 'p99_latency_ms',
                label: t('logs.charts.latency.p99'),
                color: 'var(--chart-5)'
              }
            ]}
            props={{
              xAxis: { format: (v) => formatBucket(v) },
              yAxis: { format: (v) => fmtLatency(v) }
            }}
          >
            {#snippet tooltip()}
              <Chart.Tooltip indicator="line" labelFormatter={(v) => fmtTime(v)}>
                {#snippet formatter({ value, name })}
                  <div class="flex w-full items-center justify-between gap-3">
                    <span class="text-muted-foreground">{name}</span>
                    <span class="font-mono font-medium tabular-nums text-foreground">
                      {fmtLatency(value)}
                    </span>
                  </div>
                {/snippet}
              </Chart.Tooltip>
            {/snippet}
          </BarChart>
        </Chart.Container>
      {:else}
        <Empty.Root class="h-[210px] border">
          <Empty.Header>
            <Empty.Media variant="icon"><GaugeIcon /></Empty.Media>
            <Empty.Title>{t('logs.charts.emptyTitle')}</Empty.Title>
            <Empty.Description>{t('logs.charts.emptyDescription')}</Empty.Description>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>

  <!-- Speed -->
  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.charts.speed.title')}</Card.Title>
        <Card.Description class="text-[11px]">{chartDescription('speed')}</Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if loading && !series.length}
        <Skeleton class="h-[210px] w-full" />
      {:else if series.length}
        <Chart.Container config={speedConfig} class="aspect-auto h-[210px] w-full">
          <BarChart
            data={series}
            x="date"
            axis="both"
            padding={{ left: 52 }}
            series={[
              { key: 'speed', label: t('logs.charts.speed.title'), color: 'var(--chart-2)' }
            ]}
            props={{
              xAxis: { format: (v) => formatBucket(v) },
              yAxis: { format: (v) => fmtNumber(v) }
            }}
          >
            {#snippet tooltip()}
              <Chart.Tooltip indicator="line" labelFormatter={(v) => fmtTime(v)}>
                {#snippet formatter({ value, name })}
                  <div class="flex w-full items-center justify-between gap-3">
                    <span class="text-muted-foreground">{name}</span>
                    <span class="font-mono font-medium tabular-nums text-foreground">
                      {t('logs.charts.speed.tooltip', {
                        value: Number(value || 0).toFixed(1)
                      })}
                    </span>
                  </div>
                {/snippet}
              </Chart.Tooltip>
            {/snippet}
          </BarChart>
        </Chart.Container>
      {:else}
        <Empty.Root class="h-[210px] border">
          <Empty.Header>
            <Empty.Media variant="icon"><ActivityIcon /></Empty.Media>
            <Empty.Title>{t('logs.charts.emptyTitle')}</Empty.Title>
            <Empty.Description>{t('logs.charts.emptyDescription')}</Empty.Description>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>

  <!-- Cache hit rate gauge -->
  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.charts.cache.title')}</Card.Title>
        <Card.Description class="text-[11px]">{t('logs.charts.cache.description')}</Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if loading && !stats}
        <Skeleton class="h-[210px] w-full" />
      {:else if stats}
        <div class="flex h-[210px] w-full flex-col items-center justify-center gap-2">
          <div class="relative w-full max-w-[240px]">
            <svg
              viewBox="0 0 120 68"
              class="h-auto w-full"
              role="img"
              aria-label={t('logs.charts.cache.title')}
            >
              <path
                d="M 10 58 A 50 50 0 0 1 110 58"
                fill="none"
                stroke="var(--muted)"
                stroke-width="10"
                stroke-linecap="round"
              />
              <path
                d="M 10 58 A 50 50 0 0 1 110 58"
                fill="none"
                stroke={cachePct > 0 ? "var(--chart-2)" : "none"}
                stroke-width="10"
                stroke-linecap="round"
                pathLength="100"
                stroke-dasharray={cachePct > 0 ? `${cachePct.toFixed(2)} 100` : undefined}
              />
            </svg>
            <div class="absolute inset-0 flex items-end justify-center pb-[8%]">
              <span class="text-2xl font-semibold tracking-tight tabular-nums text-foreground">
                {cachePct.toFixed(1)}%
              </span>
            </div>
          </div>
          <div class="text-[11px] tabular-nums text-muted-foreground">
            {t('logs.charts.cache.cachedPrompt', {
              cached: fmtNumber(stats?.cache_read_tokens),
              prompt: fmtNumber(stats?.prompt_tokens)
            })}
          </div>
        </div>
      {:else}
        <Empty.Root class="h-[210px] border">
          <Empty.Header>
            <Empty.Media variant="icon"><GaugeIcon /></Empty.Media>
            <Empty.Title>{t('logs.charts.cache.emptyTitle')}</Empty.Title>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>
</section>

<section class="grid gap-2.5 lg:grid-cols-3">
  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.models.byRequests.title')}</Card.Title>
        <Card.Description class="text-[11px]">
          {t('logs.models.byRequests.description')}
        </Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if topByRequests.length}
        <div class="space-y-2.5">
          {#each topByRequests as row (row.model)}
            <div class="space-y-1">
              <div class="flex items-baseline justify-between gap-2">
                <span class="truncate font-mono text-[11px] text-foreground">{row.model}</span>
                <span class="shrink-0 text-[11px] tabular-nums text-muted-foreground">
                  {fmtNumber(row.requests)}
                </span>
              </div>
              <Progress value={percent(row.requests, maxRequests)} class="h-1.5" />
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

  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.models.byTokens.title')}</Card.Title>
        <Card.Description class="text-[11px]">
          {t('logs.models.byTokens.description')}
        </Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if topByTokens.length}
        <div class="space-y-2.5">
          {#each topByTokens as row (row.model)}
            <div class="space-y-1">
              <div class="flex items-baseline justify-between gap-2">
                <span class="truncate font-mono text-[11px] text-foreground">{row.model}</span>
                <span class="shrink-0 text-[11px] tabular-nums text-muted-foreground">
                  {fmtNumber(row.tokens)}
                </span>
              </div>
              <Progress value={percent(row.tokens, maxTokens)} class="h-1.5" />
            </div>
          {/each}
        </div>
      {:else}
        <Empty.Root class="border py-8">
          <Empty.Header>
            <Empty.Media variant="icon"><HashIcon /></Empty.Media>
            <Empty.Title>{t('logs.models.emptyTitle')}</Empty.Title>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>

  <Card.Root class="gap-2">
    <Card.Header>
      <div class="space-y-0.5">
        <Card.Title class="text-sm">{t('logs.models.byCost.title')}</Card.Title>
        <Card.Description class="text-[11px]">{t('logs.models.byCost.description')}</Card.Description>
      </div>
    </Card.Header>
    <Card.Content>
      {#if topByCost.length}
        <div class="space-y-2.5">
          {#each topByCost as row (row.model)}
            <div class="space-y-1">
              <div class="flex items-baseline justify-between gap-2">
                <span class="truncate font-mono text-[11px] text-foreground">{row.model}</span>
                <span class="shrink-0 text-[11px] tabular-nums text-muted-foreground">
                  {fmtCost(row.cost)}
                </span>
              </div>
              <Progress value={percent(row.cost, maxCost)} class="h-1.5" />
            </div>
          {/each}
        </div>
      {:else}
        <Empty.Root class="border py-8">
          <Empty.Header>
            <Empty.Media variant="icon"><CoinsIcon /></Empty.Media>
            <Empty.Title>{t('logs.models.emptyTitle')}</Empty.Title>
          </Empty.Header>
        </Empty.Root>
      {/if}
    </Card.Content>
  </Card.Root>
</section>
