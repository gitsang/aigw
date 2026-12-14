export default {
  title: 'API Keys · aigw',
  heading: 'API Keys',
  description: 'Keys clients use to call the gateway.',
  create: 'Create API Key',
  list: {
    title: 'Key list',
    count: '{count} keys',
    count_one: '{count} key'
  },
  column: {
    name: 'Name',
    keyPrefix: 'Key Prefix',
    allowedModels: 'Allowed models',
    status: 'Status',
    lastUsed: 'Last used',
    expiresAt: 'Expires at',
    createdAt: 'Created at',
    actions: 'Actions'
  },
  empty: {
    title: 'No API Keys yet',
    descriptionBefore: 'Once created, call the gateway with',
    descriptionAfter: '.'
  },
  allModels: 'All models',
  never: 'Never',
  noExpiry: 'Never expires',
  toast: {
    updated: 'API Key updated',
    copied: 'Copied to clipboard',
    copyFailed: 'Copy failed, please select and copy it manually',
    deleted: 'API Key deleted'
  },
  dialog: {
    createdTitle: 'API Key created',
    editTitle: 'Edit API Key',
    createTitle: 'Create API Key',
    createdDescription: 'The full key is shown only once.',
    formDescription: 'Name, allowed models and expiry.',
    copied: 'Copied',
    example: 'Example request',
    done: 'Done'
  },
  form: {
    name: 'Name',
    namePlaceholder: 'production-app',
    allowedModels: 'Allowed models (comma-separated, leave empty to allow all)',
    expiresAt: 'Expires at (optional)',
    enabled: 'Enable this key',
    enabledHint: 'Disabled keys lose access immediately.'
  },
  delete: {
    title: 'Delete API Key',
    description: 'Delete {name}? This cannot be undone.'
  }
};
