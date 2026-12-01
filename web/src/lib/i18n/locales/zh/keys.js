export default {
  title: 'API Keys · aigw',
  heading: 'API Keys',
  description: '客户端调用网关使用的 Key。',
  create: '创建 API Key',
  list: {
    title: '密钥列表',
    count: '{count} 个'
  },
  column: {
    name: '名称',
    app: 'App',
    keyPrefix: 'Key Prefix',
    allowedModels: '允许模型',
    status: '状态',
    lastUsed: '最后使用',
    expiresAt: '过期时间',
    createdAt: '创建时间',
    actions: '操作'
  },
  empty: {
    title: '还没有 API Key',
    descriptionBefore: '创建后即可通过',
    descriptionAfter: '调用网关。'
  },
  allModels: '全部模型',
  never: '从未',
  noExpiry: '永不过期',
  toast: {
    updated: 'API Key 已更新',
    copied: '已复制到剪贴板',
    copyFailed: '复制失败，请手动选择复制',
    deleted: 'API Key 已删除'
  },
  dialog: {
    createdTitle: 'API Key 已创建',
    editTitle: '编辑 API Key',
    createTitle: '创建 API Key',
    createdDescription: '完整 Key 仅展示一次。',
    formDescription: '名称、业务标识、可用模型与有效期。',
    copied: '已复制',
    example: '调用示例',
    done: '完成'
  },
  form: {
    name: '名称',
    namePlaceholder: 'production-app',
    app: 'App / 业务标识',
    appPlaceholder: 'my-app',
    appHint: '展示在日志与统计中。',
    allowedModels: '允许的模型（逗号分隔，留空允许全部）',
    expiresAt: '过期时间（可选）',
    enabled: '启用该 Key',
    enabledHint: '停用后立即无法访问。'
  },
  delete: {
    title: '删除 API Key',
    description: '确定删除 {name}？此操作不可撤销。'
  }
};
