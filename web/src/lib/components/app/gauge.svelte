<script>
  import { ArcChart, Text } from 'layerchart';

  import * as Chart from '$lib/components/ui/chart/index.js';

  // Gauge: a single-value arc following the shadcn-svelte radial chart recipe,
  // so the colours, tooltip and theme variables come from Chart.Container and
  // the registry chart style rather than a hand-drawn SVG.
  let {
    value = 0,
    max = 1,
    label = '',
    caption = '',
    config = { value: { label: 'Value', color: 'var(--chart-2)' } }
  } = $props();

  const clamped = $derived(Math.min(Number(max) || 0, Math.max(0, Number(value) || 0)));
  const percent = $derived(max > 0 ? (clamped / max) * 100 : 0);
  const series = $derived([
    {
      key: 'value',
      label,
      color: config.value?.color ?? 'var(--chart-2)',
      data: [{ key: 'value', value: clamped }]
    }
  ]);
</script>

<Chart.Container {config} class="mx-auto aspect-[2/1] h-[210px] w-full">
  <ArcChart
    label="key"
    value="value"
    innerRadius={-22}
    outerRadius={-14}
    range={[-90, 90]}
    maxValue={max || 1}
    cornerRadius={8}
    padding={12}
    {series}
    tooltip={false}
    props={{
      arc: { track: { fill: 'var(--muted)' }, motion: 'tween' }
    }}
  >
    {#snippet aboveMarks()}
      <Text
        value={`${percent.toFixed(1)}%`}
        textAnchor="middle"
        verticalAnchor="middle"
        class="fill-foreground text-2xl! font-semibold"
        dy={-4}
      />
      {#if caption}
        <Text
          value={caption}
          textAnchor="middle"
          verticalAnchor="middle"
          class="fill-muted-foreground! text-[11px]!"
          dy={18}
        />
      {/if}
    {/snippet}
  </ArcChart>
</Chart.Container>
