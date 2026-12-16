export default {
  title: 'Models · aigw',
  heading: 'Models',
  description: 'Every provider model the gateway can serve.',
  stats: {
    all: 'All models',
    allHint: 'Provider models in the catalog',
    providers: 'Providers',
    providersHint: 'Unique providers with models',
    disabled: 'Disabled',
    disabledHint: 'Models not available for routing'
  },
  searchPlaceholder: 'Search model ID / name / provider',
  column: {
    modelId: 'Model ID',
    source: 'Source',
    providerName: 'Provider / name',
    apiSchema: 'API Schema',
    context: 'Context Window',
    price: 'Price / 1M',
    status: 'Status',
    createdAt: 'Created'
  },
  source: {
    discovered: 'Synced',
    manual: 'Manual'
  },
  tiers: '{count} tiers',
  tiers_one: '{count} tier',
  priceHint: 'Input / output',
  status: {
    available: 'Available',
    providerDisabled: 'Provider disabled',
    disabled: 'Disabled'
  },
  empty: {
    noMatchTitle: 'No matching models',
    noMatchDescription: 'Adjust the search term and try again.',
    noneTitle: 'No models available yet',
    noneDescription: 'Add a provider and its models under Model Provider.'
  },
  form: {
    modelId: 'Model ID',
    modelIdRequired: 'Model ID is required',
    contextWindow: 'Context window',
    maxOutput: 'Max output tokens',
    invalidBudget: '{label} has an invalid format; use 131072, 256K or 1M',
    currency: 'Currency',
    currencyInvalid: 'Currency must be a 3-letter ISO 4217 code, e.g. USD or CNY',
    price: {
      input: 'Input',
      output: 'Output',
      cacheRead: 'Cache read',
      cacheWrite: 'Cache write',
      inputCostPerSecond: 'Input per second',
      inputCostPerCharacter: 'Input per character'
    },
    negativePrice: '{name} price cannot be negative',
    tierThresholdInvalid: 'Tier {index}: invalid input token threshold',
    tierThresholdsAscending: 'Tier thresholds must increase'
  },
  dev: {
    modelIdRequired: 'Enter a model ID first',
    sourceOption: '{provider} ({id}) · covers {count} models',
    sourceOption_one: '{provider} ({id}) · covers {count} model',
    tiers: '{count} tiers',
    tiers_one: '{count} tier',
    notSet: 'Not set',
    score: {
      provider: 'Provider match',
      baseUrl: 'API URL match',
      name: 'Name match',
      modelOnly: 'Model-only match'
    },
    action: {
      update: 'Updatable',
      skipHasPrice: 'Price already set',
      unmatched: 'Unmatched',
      ambiguous: 'Several matches',
      unchanged: 'Unchanged',
      error: 'Failed'
    },
    unknown: 'Unknown'
  }
};
