export default {
  pages: {
    stats: {
      title: 'Stats · aigw',
      heading: 'Stats',
      description:
        'Request volume, token usage, cost and latency for the selected time window.'
    },
    logs: {
      title: 'Logs · aigw',
      heading: 'Logs',
      description: 'Inspect every API call, routing attempt and error, filtered with CEL.'
    }
  },
  updatedAt: 'Updated at {time}',
  range: {
    '1h': 'Last hour',
    '24h': 'Last 24 hours',
    '7d': 'Last 7 days',
    '30d': 'Last 30 days',
    today: 'Today',
    week: 'This Week',
    weekHint: 'From Monday 00:00 (local time) until now',
    month: 'This Month',
    custom: 'Custom range',
    picker: 'Select time range',
    from: 'Start (local time · seconds)',
    to: 'End (local time · seconds)',
    apply: 'Apply range',
    customHint: 'Precise to the second, interpreted in your local timezone.',
    invalidEmpty: 'Pick both a start and an end date-time.',
    invalidOrder: 'The end must not be before the start.'
  },
  stats: {
    totalRequests: 'Total requests',
    successRate: 'Success rate {rate}%',
    totalTokens: 'Total tokens',
    tokenBreakdown: 'Input {input} / Output {output}',
    totalCost: 'Total cost',
    costHint: 'Estimated from model pricing',
    avgLatency: 'Average latency',
    p95: 'P95 {value}',
    failedRequests: 'Failed requests',
    failedHint: 'Inspect the logs page for details',
    allSucceeded: 'All requests succeeded'
  },
  trend: {
    title: 'Request trend',
    description: 'Requests aggregated by hour',
    descriptionDaily: 'Requests aggregated by day',
    window: '{from} → {to}',
    emptyTitle: 'No trend data yet',
    emptyDescription: 'No requests in this time window.'
  },
  chart: {
    requests: 'Requests',
    requestCount: '{count} requests',
    requestCount_one: '{count} request'
  },
  models: {
    title: 'Model distribution',
    description: 'Top 6 by request count',
    emptyTitle: 'No model data yet'
  },
  table: {
    title: 'Request logs',
    totalCount: '{count} entries',
    totalCount_one: '{count} entry',
    pageInfo: 'Page {page} of {pages} · {limit} per page',
    searchPlaceholder: 'model == "gpt-4o" && status >= 400',
    searchHint:
      'CEL filter over request logs: model, upstream_model, provider, routing, api_key, api_schema, status, latency_ms, cost, time, ...',
    allApis: 'All API Schemas',
    audioSeconds: '{value} audio seconds',
    audioCharacters: '{value} audio characters',
    column: {
      time: 'Time',
      routing: 'Routing',
      model: 'Model / Provider',
      apiSchema: 'API Schema',
      apiKey: 'API Key',
      latency: 'Latency',
      tokens: 'Tokens',
      usage: 'Usage',
      cost: 'Cost',
      status: 'Status',
      attemptCount: 'Attempt Count'
    },
    resizeColumn: 'Drag to resize column',
    fallback: 'fallback',
    stream: 'stream',
    emptyTitle: 'No logs yet',
    emptyDescription: 'Gateway calls appear here.',
    footerInfo: '{total} total · {shown} shown',
    previous: 'Previous',
    next: 'Next'
  }
};
