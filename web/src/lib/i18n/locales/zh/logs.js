export default {
  pages: {
    stats: {
      title: '统计 · aigw',
      heading: '统计',
      description: '所选时间窗口内的请求量、Token 用量、成本与延迟，支持 CEL 过滤。'
    },
    logs: {
      title: '日志 · aigw',
      heading: '日志',
      description: '查看所有 API 调用、路由尝试与错误，支持 CEL 过滤。'
    }
  },
  updatedAt: '更新于 {time}',
  range: {
    '1h': '近 1 小时',
    '24h': '近 24 小时',
    '7d': '近 7 天',
    '30d': '近 30 天',
    today: '今天',
    week: '本周',
    weekHint: '从本周一 00:00（本地时间）到现在',
    month: '本月',
    custom: '自定义范围',
    picker: '选择时间范围',
    from: '开始',
    to: '结束',
    invalidEmpty: '请同时选择开始和结束时间。',
    invalidOrder: '结束时间不能早于开始时间。'
  },
  stats: {
    totalRequests: '总请求',
    successRateLabel: '成功率',
    successRatio: '{success} / {total}',
    totalTokens: 'Token 总量',
    tokensInput: '输入 {value}',
    tokensOutput: '输出 {value}',
    totalCost: '总成本',
    costHint: '按模型单价估算',
    avgLatency: '平均延迟',
    p95: 'P95 {value}',
    failedRequests: '失败请求',
    errorCount: '错误 {count}',
    cancelledCount: '已取消 {count}',
    allSucceeded: '全部请求成功'
  },
  charts: {
    window: '{from} → {to}',
    emptyTitle: '暂无数据',
    emptyDescription: '当前时间窗口内暂无请求。',
    cost: {
      title: '成本',
      description: '每小时估算成本',
      descriptionDaily: '每天估算成本'
    },
    requests: {
      title: '请求数',
      description: '每小时请求量（按结果）',
      descriptionDaily: '每天请求量（按结果）',
      success: '成功',
      error: '错误',
      cancelled: '已取消'
    },
    tokens: {
      title: 'Token 用量',
      description: '每小时 Token 用量',
      descriptionDaily: '每天 Token 用量',
      input: '输入',
      output: '输出',
      cached: '缓存'
    },
    latency: {
      title: '延迟',
      description: '每小时延迟分位',
      descriptionDaily: '每天延迟分位',
      avg: '平均',
      p90: 'P90',
      p95: 'P95',
      p99: 'P99'
    },
    speed: {
      title: '速度',
      description: '每小时生成速度',
      descriptionDaily: '每天生成速度',
      tooltip: '{value} tok/s'
    },
    cache: {
      title: '缓存命中率',
      description: '命中缓存的输入 Token 占比',
      cachedPrompt: '缓存 {cached} / 输入 {prompt}',
      emptyTitle: '暂无缓存数据'
    }
  },
  models: {
    byRequests: {
      title: '请求量 Top 6 模型',
      description: '按请求数排序'
    },
    byTokens: {
      title: 'Token 用量 Top 6 模型',
      description: '按 Token 用量排序'
    },
    byCost: {
      title: '成本 Top 6 模型',
      description: '按估算成本排序'
    },
    emptyTitle: '暂无模型数据'
  },
  table: {
    title: '调用日志',
    totalCount: '共 {count} 条',
    pageInfo: '第 {page} / {pages} 页 · 每页 {limit} 条',
    searchPlaceholder: 'model == "gpt-4o" && status >= 400',
    searchHint:
      '基于 CEL 的日志过滤：model、upstream_model、provider、routing、api_key、api_schema、provider_id、routing_id、api_key_id、status、latency_ms、ttft_ms、cost、time 等字段',
    audioSeconds: '{value} 秒音频',
    audioCharacters: '{value} 音频字符',
    column: {
      time: '时间',
      routing: '路由',
      requestModel: '请求 Model',
      model: 'Model',
      apiSchema: 'API Schema',
      apiKey: 'API Key',
      latency: '延迟',
      usage: '用量',
      cost: '成本',
      status: '状态'
    },
    ttft: 'TTFT {value}',
    speed: '{value} tok/s',
    resizeColumn: '拖动调整列宽',
    fallback: 'fallback',
    stream: 'stream',
    emptyTitle: '暂无日志',
    emptyDescription: '网关调用记录展示在这里。',
    footerInfo: '共 {total} 条 · 当前 {shown} 条',
    previous: '上一页',
    next: '下一页'
  }
};
