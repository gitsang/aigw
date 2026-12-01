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
  noteTail: '。'
};