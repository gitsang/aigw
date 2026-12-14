export default {
  title: 'Routing · aigw',
  heading: 'Routing',
  description: 'CEL 规则将请求分发到上游 Target。',
  action: {
    create: '添加 Routing',
    createEmpty: '创建 Routing'
  },
  setup: {
    before: '请先在',
    link: 'Model Provider',
    after: '添加至少一个上游服务。'
  },
  empty: {
    title: '还没有 Routing',
    description: 'Routing 将命中的请求转发到上游 Target。'
  },
  state: {
    enabled: '启用',
    disabled: '停用'
  },
  card: {
    matchAll: '规则为空 — 匹配全部请求',
    targets: '{count} 个 target',
    priority: 'Priority {value}'
  },
  column: {
    role: '角色',
    providerUpstream: 'Provider / Upstream',
    weight: '权重',
    health: '健康'
  },
  health: {
    healthy: '健康',
    unhealthy: '不健康'
  },
  target: {
    fallbackOnly: '仅兜底',
    role: '角色',
    provider: 'Provider',
    model: 'Model',
    weight: '权重',
    selectProvider: '选择…',
    selectModel: '选择 Model…',
    modelPlaceholder: '输入或选择 Model ID…',
    manualModel: '手动上游 Model — 不在该 Provider 的模型库中',
    manualModelShort: '手动',
    noModels: '该 Provider 暂无可选模型 — 可直接手动输入 Model ID。',
    deleteAria: '删除 target'
  },
  dialog: {
    createTitle: '添加 Routing',
    editTitle: '编辑 Routing',
    description: 'Routing 匹配请求并转发到其 Target。',
    enabledLabel: '启用该 Routing',
    enabledHint: '停用后立即不可用。'
  },
  form: {
    name: '名称',
    nameHint: '（必填，唯一）',
    description: '描述',
    descriptionHint: '（可选）',
    descriptionPlaceholder: '该 Routing 的简短说明',
    rules: '规则',
    rulesHint: '（CEL 表达式，留空 = 匹配全部）',
    rulesVars: '变量：provider、model、api_schema（字符串）。',
    priority: 'Priority',
    priorityHint: '（可选）'
  },
  targets: {
    title: 'Targets'
  },
  toast: {
    modelsLoadFailed: '加载模型失败：{error}',
    nameRequired: '请填写名称',
    targetRequired: '至少配置一个 target',
    targetIncomplete: '每个 target 都需要 Provider 和 Model',
    priorityInvalid: 'Priority 必须是整数',
    created: 'Routing 已创建',
    updated: 'Routing 已更新',
    deleted: 'Routing 已删除'
  },
  delete: {
    title: '删除 Routing',
    description: '确定删除 Routing {name}？此操作不可撤销。'
  }
};