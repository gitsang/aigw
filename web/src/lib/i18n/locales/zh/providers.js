export default {
  title: 'Model Provider · aigw',
  heading: 'Model Provider',
  description: '上游服务及其模型目录。',
  optional: '可选',
  keepExisting: '留空表示不修改',
  action: {
    revert: '还原',
    revertToast: '已还原为已保存的配置',
    addProvider: '添加 Provider',
    createdToast: 'Provider 已创建',
    savedToast: 'Provider 已保存',
    deletedToast: 'Provider 已删除',
    deleteProvider: '删除 Provider',
    unsavedSwitchConfirm: '当前改动尚未保存，确定切换 Provider 吗？'
  },
  list: {
    title: 'Provider',
    searchPlaceholder: '搜索名称 / 地址',
    noResults: '没有匹配的 Provider',
    empty: '还没有 Provider'
  },
  status: {
    enabled: '启用',
    disabled: '停用',
    unsaved: '未保存'
  },
  tabs: {
    basic: '基础',
    request: '请求',
    proxy: '代理',
    models: '模型'
  },
  empty: {
    noProvidersDescription: '包含模型的上游服务。',
    selectTitle: '选择左侧 Provider',
    selectDescription: '或者新建一个上游服务。'
  },
  basic: {
    name: '名称',
    namePlaceholder: 'deepseek-official',
    id: 'Slug',
    idPlaceholder: '留空则由名称自动生成',
    baseUrl: 'Base URL',
    baseUrlPlaceholder: 'https://api.example.com',
    description: '描述',
    descriptionPlaceholder: '该上游的简短说明',
    authType: '认证方式',
    authPlaceholder: '选择认证方式',
    auth: {
      bearer: 'Authorization: Bearer',
      xApiKey: 'x-api-key',
      xGoogApiKey: 'x-goog-api-key（Google）',
      none: '无认证'
    },
    apiKey: 'API Key',
    apiKeyConfigured: '（已配置 ••••{last4}）',
    apiKeyNotRequired: '「无认证」无需填写。',
    apiKeyPlaceholder: 'sk-...',
    showApiKey: '显示 API Key',
    hideApiKey: '隐藏 API Key'
  },
  apiSchemas: {
    title: '上游 API Schema',
    description: '该上游支持的 API Schema；Endpoint 留空使用默认值。',
    endpointAria: '{apiSchema} Endpoint'
  },
  request: {
    timeout: '请求超时 (ms)',
    timeoutHint: '{duration} · 单次上游调用',
    retryTitle: '重试规则',
    retryDescription: 'Provider 级重试；0 表示关闭。',
    attempts: '共 {count} 次尝试',
    retryDisabled: '未启用',
    retryCount: '重试次数',
    backoff: '退避策略',
    backoffExponential: '指数退避 (exponential)',
    backoffLinear: '线性退避 (linear)',
    retryInitial: '基础退避 (ms)',
    retryMax: '最大退避 (ms)',
    retryLinearInterval: '退避间隔 (ms)',
    retryLinearHint: '重试间隔固定 {duration}'
  },
  headers: {
    label: '额外 Header',
    description: '附加到每个上游请求的额外 Header。'
  },
  proxy: {
    type: '代理类型',
    typeHint: '访问该上游的出站路径',
    options: {
      none: '不使用代理',
      http: 'HTTP / HTTPS',
      socks5: 'SOCKS5'
    },
    url: 'URL',
    urlPlaceholderHttp: 'http://127.0.0.1:7890',
    urlPlaceholderSocks5: 'socks5://127.0.0.1:1080',
    username: 'Username',
    password: 'Password',
    passwordConfigured: '（已配置 ••••{last4}）',
    showPassword: '显示代理密码',
    hidePassword: '隐藏代理密码',
    encryptedNotice: '代理密码加密存储（AES-256-GCM）。',
    disabledNotice: '网关直连该上游。'
  },
  create: {
    title: '添加 Provider',
    description: '以名称标识的新上游服务。'
  },
  delete: {
    title: '删除 Provider',
    description: '确定删除 {name} 及其模型？此操作不可撤销。'
  },
  duration: {
    minutes: '{value} 分钟'
  },
  price: {
    in: '输入',
    out: '输出',
    cacheRead: '缓存读',
    cacheWrite: '缓存写',
    perMillion: '1M'
  },
  model: {
    listTitle: '模型（{count}）',
    listDescription: '每个上游模型一行。',
    addTitle: '添加模型',
    editTitle: '编辑模型',
    collapseAria: '收起编辑',
    id: '模型 ID',
    idPlaceholder: 'deepseek/deepseek-flash',
    name: '显示名称',
    contextWindow: '上下文窗口',
    contextPlaceholder: '256K / 1M / 131072',
    tokenHint: '1K = 1024，1M = 1024K',
    maxOutput: '最大输出 Token',
    maxOutputPlaceholder: '8K / 64K',
    maxOutputHint: '留空 = 上游默认',
    contextWindowValue: '上下文 {value}',
    maxOutputValue: '输出 {value}',
    enabled: '启用该模型',
    deleteAria: '删除模型',
    sourceDiscovered: '自动同步',
    sourceManual: '手动',
    tiersCount: '{count} 个阶梯',
    emptyTitle: '还没有模型',
    emptyDescription: '从 /models 同步或手动添加的模型。',
    discoverButton: '从 /models 同步',
    discoverSuccess: '已同步 {count} 个模型',
    discoverFailed: '同步失败：{error}',
    syncPricesButton: '同步价格',
    syncPricesTitle: '从 models.dev 预览并同步全部模型价格',
    collapse: '收起',
    updatedToast: '模型已更新',
    addedToast: '模型已添加',
    deletedToast: '模型已删除',
    cost: {
      title: '计费',
      description: '每 100 万 tokens 的价格。',
      currencyPlaceholder: 'USD',
      currencyAria: '币种',
      syncAria: '从 models.dev 同步价格',
      lookupBusy: '查询中…',
      syncButton: '从 models.dev 同步',
      applied: '已填入',
      source: '来源：{source}',
      unit: 'USD / 1M tokens',
      multipleMatches: '多个来源匹配，请选择',
      applyAria: '应用 {provider} 的价格',
      snapshot: '数据快照：{time}',
      input: '输入',
      output: '输出',
      cacheRead: '缓存读取',
      cacheWrite: '缓存写入',
      tiersTitle: '阶梯计价',
      addTier: '添加阶梯',
      tierThreshold: '输入 >',
      tierInput: '输入',
      tierOutput: '输出',
      tierCacheRead: '缓存读',
      tierCacheWrite: '缓存写',
      tierThresholdAria: '阶梯 {index} 阈值',
      tierValueAria: '阶梯 {index} {field}',
      removeTierAria: '删除阶梯',
      noTiers: '无阶梯，使用基础价。'
    }
  },
  modelsDev: {
    modelIdRequired: '请先填写模型 ID',
    notFound: 'models.dev 未收录该模型',
    lookupFailed: 'models.dev 查询失败：{error}',
    applied: '已填入 models.dev 价格（USD / 1M），保存后生效'
  },
  sync: {
    title: '同步 models.dev 价格',
    description: 'models.dev 价格预览（USD / 1M tokens）。',
    sourceLabel: '价格来源',
    autoMatch: '自动匹配',
    sourceHint: '多个来源匹配时请选择。',
    overwrite: '覆盖已有价格',
    overwriteHint: '关闭 = 只填充空价格。',
    loading: '正在从 models.dev 拉取价格…',
    retry: '重试',
    summary: '共 {count} 个模型 · 快照 {time}',
    columns: {
      model: '模型',
      currentPrice: '当前价格',
      after: '同步后',
      source: '来源',
      status: '状态'
    },
    empty: '该 Provider 下没有模型。',
    footer: '来源：{source}',
    footerWithCount: '来源：{source} · 将更新 {count} 项',
    applying: '应用中…',
    apply: '应用 {count} 项',
    applied: '已更新 {count} 个模型价格',
    appliedWithSource: '已按 {source} 更新 {count} 个模型价格',
    failedCount: '{count} 个模型写入失败，请检查后重试',
    failed: '同步失败：{error}'
  },
  validation: {
    nameRequired: '请填写名称',
    baseUrlRequired: '请填写 Base URL',
    baseUrlScheme: 'Base URL 必须以 http:// 或 https:// 开头',
    apiSchemasRequired: '至少启用一种上游 API Schema',
    proxyUrlRequired: '启用代理时必须填写代理 URL',
    retryCountRange: '重试次数必须在 0-20 之间',
    backoffNonNegative: '退避时间不能为负数',
    backoffMaxLessThanInitial: '最大退避不能小于基础退避'
  }
};
