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
    successRate: '成功率 {rate}%',
    totalTokens: 'Token 总量',
    tokenBreakdown: '输入 {input} / 输出 {output}',
    totalCost: '总成本',
    costHint: '按模型单价估算',
    avgLatency: '平均延迟',
    p95: 'P95 {value}',
    failedRequests: '失败请求',
    failedHint: '可在日志页中排查',
    allSucceeded: '全部请求成功'
  },
  trend: {
    title: '请求趋势',
    description: '按小时聚合的请求量',
    descriptionDaily: '按天聚合的请求量',
    window: '{from} → {to}',
    emptyTitle: '暂无趋势数据',
    emptyDescription: '当前时间窗口内暂无请求。'
  },
  chart: {
    requests: '请求数',
    requestCount: '{count} 次'
  },
  models: {
    title: '模型分布',
    description: '请求量 Top 6',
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
      model: 'Model / Provider',
      apiSchema: 'API Schema',
      apiKey: 'API Key',
      latency: '延迟',
      usage: '用量',
      cost: '成本',
      status: '状态',
      attemptCount: '尝试'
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
