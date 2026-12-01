/** Chinese messages for the routing console page. */
export default {
  title: 'Routing · aigw',
  heading: 'Routing',
  description:
    'CEL 规则匹配请求的 model，按 priority 从高到低依次匹配（相同则按创建顺序），第一个命中的 routing 生效：先按权重 LB，再按 priority 依次 fallback。健康检查每分钟执行，不健康的 LB 自动移出，全部下线时使用 fallback。',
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
    description: '创建一个 Routing，用 CEL 规则匹配请求的 model，并转发到一个或多个上游 Provider。'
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
    noModels: '该 Provider 还没有模型，请先在 Provider 详情添加。',
    deleteAria: '删除 target'
  },
  dialog: {
    createTitle: '添加 Routing',
    editTitle: '编辑 Routing',
    description: 'Routing 用 CEL 规则匹配请求，命中后转发到其 target：LB 按权重负载均衡，再按 priority 依次使用 Fallback。',
    enabledLabel: '启用该 Routing',
    enabledHint: '停用后该 Routing 立即不可用'
  },
  form: {
    name: '名称',
    nameHint: '（必填，唯一；写入日志 routing_name）',
    description: '描述',
    descriptionHint: '（可选）',
    descriptionPlaceholder: '可选，便于团队识别该 Routing',
    rules: '规则',
    rulesHint: '（CEL 表达式，留空匹配全部请求）',
    rulesVars: '可用变量（均为字符串）：',
    rulesVarProvider: '— 请求 model 中第一个 "/" 之前的前缀，没有 "/" 时为空',
    rulesVarModel: '— 第一个 "/" 之后的剩余部分（没有 "/" 时为整个字符串）',
    rulesVarApiSchema: '— 入口协议 ID，如 chat.completions',
    rulesExamples: '示例：',
    priority: 'Priority',
    priorityHint: '（可选，默认为规则长度）',
    priorityHelp: '数值越大越优先匹配，相同则按创建顺序。留空使用 len(rules)：更长、更具体的规则自然优先，空规则的兜底 routing 最后匹配。'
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
    description: '确定删除 Routing {name}？当前由它承接的请求将立即不再命中。'
  }
};