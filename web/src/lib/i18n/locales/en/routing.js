export default {
  title: 'Routing · aigw',
  heading: 'Routing',
  description: 'CEL rules dispatch requests to upstream targets.',
  action: {
    create: 'Add routing',
    createEmpty: 'Create routing'
  },
  setup: {
    before: 'Please add at least one upstream service in',
    link: 'Model Provider',
    after: 'first.'
  },
  empty: {
    title: 'No routings yet',
    description: 'A routing maps matched requests to upstream targets.'
  },
  state: {
    enabled: 'Enabled',
    disabled: 'Disabled'
  },
  card: {
    matchAll: 'Empty rules — matches all requests',
    targets: '{count} targets',
    priority: 'Priority {value}',
    targets_one: '{count} target'
  },
  column: {
    role: 'Role',
    providerUpstream: 'Provider / Upstream',
    weight: 'Weight',
    health: 'Health'
  },
  health: {
    healthy: 'Healthy',
    unhealthy: 'Unhealthy'
  },
  target: {
    fallbackOnly: 'Fallback only',
    role: 'Role',
    provider: 'Provider',
    model: 'Model',
    weight: 'Weight',
    selectProvider: 'Select…',
    selectModel: 'Select model…',
    modelPlaceholder: 'Type or pick a model id…',
    manualModel: 'Manual upstream model — not in this Provider\'s catalog',
    manualModelShort: 'manual',
    noModels: 'No models found for this Provider — type a model id manually.',
    deleteAria: 'Delete target'
  },
  dialog: {
    createTitle: 'Add routing',
    editTitle: 'Edit routing',
    description: 'A routing matches requests and dispatches them to its targets.',
    enabledLabel: 'Enable this routing',
    enabledHint: 'Disabled routings are unavailable immediately.'
  },
  form: {
    name: 'Name',
    nameHint: '(required, unique)',
    description: 'Description',
    descriptionHint: '(optional)',
    descriptionPlaceholder: 'Short note for this routing',
    rules: 'Rules',
    rulesHint: '(CEL expression, empty = match all)',
    rulesVars: 'Variables: provider, model, api_schema (strings).',
    priority: 'Priority',
    priorityHint: '(optional)'
  },
  targets: {
    title: 'Targets'
  },
  toast: {
    modelsLoadFailed: 'Failed to load models: {error}',
    nameRequired: 'Enter a name',
    targetRequired: 'Configure at least one target',
    targetIncomplete: 'Every target needs a provider and a model',
    priorityInvalid: 'Priority must be an integer',
    created: 'Routing created',
    updated: 'Routing updated',
    deleted: 'Routing deleted'
  },
  delete: {
    title: 'Delete routing',
    description: 'Delete routing {name}? This cannot be undone.'
  }
};