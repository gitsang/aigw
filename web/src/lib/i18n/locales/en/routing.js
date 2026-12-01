/** Routing console page: the routing list, editor dialog and delete confirmation. */
export default {
  title: 'Routing · aigw',
  heading: 'Routing',
  description:
    'CEL rules match the requested model; routings are evaluated by priority (higher first, ties by creation order) and the first match dispatches to its targets: weighted LB first, then fallback by priority. Health checks run every minute; unhealthy LB targets are removed automatically, and the fallback target is used when all of them are offline.',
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
    description: 'Create a routing to match requested models with CEL rules and dispatch them to one or more upstream providers.'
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
    noModels: 'This Provider has no models yet. Add one on the Provider detail page first.',
    deleteAria: 'Delete target'
  },
  dialog: {
    createTitle: 'Add routing',
    editTitle: 'Edit routing',
    description:
      'A routing matches requests with a CEL rule and dispatches them to its targets: weighted load balancing across LB targets, then fallback targets by priority.',
    enabledLabel: 'Enable this routing',
    enabledHint: 'Disabling it makes the routing unavailable immediately'
  },
  form: {
    name: 'Name',
    nameHint: '(required, unique; written to the log as routing_name)',
    description: 'Description',
    descriptionHint: '(optional)',
    descriptionPlaceholder: 'Optional, helps the team identify this routing',
    rules: 'Rules',
    rulesHint: '(CEL expression, empty matches all requests)',
    rulesVars: 'Available variables (all strings):',
    rulesVarProvider: '— prefix of the requested model before the first "/", empty if there is no slash',
    rulesVarModel: '— the remainder after the first "/" (the whole string if there is no slash)',
    rulesVarApiSchema: '— inbound protocol id, e.g. chat.completions',
    rulesExamples: 'Examples:',
    priority: 'Priority',
    priorityHint: '(optional, defaults to the rule length)',
    priorityHelp: 'Higher priority matches first; ties break by creation order. Leave empty to use len(rules), so longer, more specific rules win and an empty catch-all matches last.'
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
    description: 'Delete routing {name}? Requests it currently serves will stop matching immediately.'
  }
};