export default {
  title: 'Settings · aigw',
  heading: 'Settings',
  description: 'Gateway-wide runtime configuration.',
  autoMatch: {
    title: 'Automatic model matching',
    description: 'Fallback for requests that match no routing.',
    label: 'Automatic model matching',
    on: 'On',
    off: 'Off',
    body: 'Unmatched requests go to the first provider model whose public id contains the requested name.',
    enabledToast: 'Automatic model matching enabled',
    disabledToast: 'Automatic model matching disabled'
  },
  note: 'Matched auto-requests are logged as ',
  noteKey: ' in ',
  noteTail: '.'
};