export default {
  pages: {
    stats: {
      title: 'Stats · aigw',
      heading: 'Stats',
      description:
        'Request volume, token usage, cost and latency for the selected time window, filtered with CEL.'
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
    from: 'Start',
    to: 'End',
    invalidEmpty: 'Pick both a start and an end date-time.',
    invalidOrder: 'The end must not be before the start.'
  },
  stats: {
    totalRequests: 'Total requests',
    successRateLabel: 'Success rate',
    successRatio: '{success} / {total}',
    totalTokens: 'Total tokens',
    tokensInput: 'Input {value}',
    tokensOutput: 'Output {value}',
    totalCost: 'Total cost',
    costHint: 'Estimated from model pricing',
    avgLatency: 'Average latency',
    p95: 'P95 {value}',
    failedRequests: 'Failed requests',
    errorCount: 'Error {count}',
    cancelledCount: 'Cancelled {count}',
    allSucceeded: 'All requests succeeded'
  },
  charts: {
    window: '{from} → {to}',
    emptyTitle: 'No data yet',
    emptyDescription: 'No requests in this time window.',
    cost: {
      title: 'Cost',
      description: 'Estimated cost per hour',
      descriptionDaily: 'Estimated cost per day'
    },
    requests: {
      title: 'Requests',
      description: 'Requests per hour by outcome',
      descriptionDaily: 'Requests per day by outcome',
      success: 'Success',
      error: 'Error',
      cancelled: 'Cancelled'
    },
    tokens: {
      title: 'Tokens',
      description: 'Token usage per hour',
      descriptionDaily: 'Token usage per day',
      input: 'Input',
      output: 'Output',
      cached: 'Cached'
    },
    latency: {
      title: 'Latency',
      description: 'Latency percentiles per hour',
      descriptionDaily: 'Latency percentiles per day',
      avg: 'Avg',
      p90: 'P90',
      p95: 'P95',
      p99: 'P99'
    },
    speed: {
      title: 'Speed',
      description: 'Generation speed per hour',
      descriptionDaily: 'Generation speed per day',
      tooltip: '{value} tok/s'
    },
    cache: {
      title: 'Cache hit rate',
      description: 'Cached share of prompt tokens',
      cachedPrompt: 'Cached {cached} / Prompt {prompt}',
      emptyTitle: 'No cache data yet'
    }
  },
  models: {
    byRequests: {
      title: 'Top models by requests',
      description: 'Top 6 by request count'
    },
    byTokens: {
      title: 'Top models by tokens',
      description: 'Top 6 by token usage'
    },
    byCost: {
      title: 'Top models by cost',
      description: 'Top 6 by estimated cost'
    },
    emptyTitle: 'No model data yet'
  },
  table: {
    title: 'Request logs',
    totalCount: '{count} entries',
    totalCount_one: '{count} entry',
    pageInfo: 'Page {page} of {pages} · {limit} per page',
    searchPlaceholder: 'model == "gpt-4o" && status >= 400',
    searchHint:
      'CEL filter over request logs: model, upstream_model, provider, routing, api_key, api_schema, provider_id, routing_id, api_key_id, status, latency_ms, ttft_ms, cost, time, ...',
    audioSeconds: '{value} audio seconds',
    audioCharacters: '{value} audio characters',
    column: {
      time: 'Time',
      routing: 'Routing',
      requestModel: 'Request Model',
      model: 'Model',
      apiSchema: 'API Schema',
      apiKey: 'API Key',
      latency: 'Latency',
      usage: 'Usage',
      cost: 'Cost',
      status: 'Status'
    },
    ttft: 'TTFT {value}',
    speed: '{value} tok/s',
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
