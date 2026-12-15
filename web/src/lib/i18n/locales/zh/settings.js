export default {
  title: '设置 · aigw',
  heading: 'Settings',
  description: '网关级运行配置。',
  autoMatch: {
    title: '模型自动匹配',
    description: '未命中 Routing 请求的兜底。',
    label: '自动模型匹配',
    on: '已开启',
    off: '已关闭',
    body: '未命中的请求转发到第一个对外 ID 包含请求模型名的 Provider 模型。',
    enabledToast: '已开启自动模型匹配',
    disabledToast: '已关闭自动模型匹配'
  },
  note: '自动匹配的请求在 ',
  noteKey: ' 中记录为 ',
  noteTail: '。',
  nav: {
    routing: '模型匹配',
    backup: '备份与恢复',
    migration: '数据迁移'
  },
  backup: {
    title: '备份与恢复',
    description: '在实例之间迁移整份网关配置。',
    export: {
      label: '导出配置',
      body: '将设置、Provider、Provider 模型、Routing 与 API Key 记录导出为一个 JSON 文件。',
      action: '导出',
      busy: '导出中…',
      success: '已下载备份文件'
    },
    import: {
      label: '从备份恢复',
      body: '文件中包含的配置段会被整段替换，未包含的配置段保持不变。选择备份 JSON 文件后可先确认内容再恢复。',
      action: '恢复',
      busy: '恢复中…',
      clear: '清除',
      success:
        '已恢复 {providers} 个 Provider、{models} 个 Provider 模型、{routings} 条 Routing、{targets} 个 Target 和 {keys} 个 API Key',
      countProviders: 'Provider',
      countModels: '模型',
      countRoutings: 'Routing',
      countTargets: 'Target',
      countKeys: 'API Key',
      countSettings: '模型自动匹配',
      settingsOn: '已开启',
      settingsOff: '已关闭',
      exportedAt: '导出时间',
      parseError: '该文件不是合法的 JSON。',
      formatError: '该文件不是 aigw 备份（需要 "format": "aigw.backup"）。',
      versionError: '不支持的备份版本 {version}，当前版本仅支持版本 1。'
    },
    warning:
      '备份文件中保存的是用本机密钥加密后的 Provider 密文与 API Key 哈希，不含任何明文。恢复要求目标实例使用与导出实例相同的 security.encryption_key（AIGW_ENCRYPTION_KEY）。恢复会覆盖现有配置，但不会改动请求日志。',
    confirm: {
      title: '确认恢复该备份？',
      description:
        '即将覆盖现有配置：{providers} 个 Provider、{models} 个 Provider 模型、{routings} 条 Routing、{targets} 个 Target 和 {keys} 个 API Key 会替换现有数据（文件中缺失的配置段会保留）。请求日志不受影响，此操作不可撤销。',
      descriptionFallback:
        '即将覆盖现有配置。文件中缺失的配置段会保留，请求日志不受影响，此操作不可撤销。',
      confirmText: '恢复'
    }
  },
  migration: {
    pageTitle: '数据迁移 · aigw',
    heading: '数据迁移',
    description: '网关实例执行过的幂等数据迁移记录。',
    version: {
      app: '应用版本',
      schema: 'Schema 版本',
      migratedAt: '最近迁移时间',
      floor: '最低版本'
    },
    columns: {
      taskId: '任务 ID',
      status: '状态',
      version: '完成版本',
      completedAt: '完成时间',
      action: '操作'
    },
    status: {
      pending: '待运行',
      running: '运行中',
      success: '已完成',
      failed: '失败'
    },
    empty: {
      title: '暂无迁移记录',
      description: '网关执行过 Schema 迁移任务后，记录会显示在这里。'
    },
    delete: {
      action: '删除记录',
      aria: '删除迁移记录',
      title: '确认删除该迁移记录？',
      description: '将删除任务 {id} 的迁移记录。后续启动可能会再次执行该迁移，此操作不可撤销。',
      confirmText: '删除',
      success: '已删除迁移记录 {id}',
      busy: '删除中…'
    }
  }
};
