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
  noteTail: '.',
  backup: {
    title: 'Backup & restore',
    description: 'Move the whole gateway configuration between instances.',
    export: {
      label: 'Export configuration',
      body: 'Downloads settings, providers, provider models, routings and API key records as one JSON file.',
      action: 'Export',
      busy: 'Exporting…',
      success: 'Backup downloaded'
    },
    import: {
      label: 'Restore from backup',
      body: 'Replaces the sections present in the file and leaves the others untouched. Pick a backup JSON file to review it before restoring.',
      action: 'Restore',
      busy: 'Restoring…',
      clear: 'Clear',
      success:
        'Restored {providers} providers, {models} provider models, {routings} routings, {targets} targets and {keys} API keys',
      countProviders: 'Providers',
      countModels: 'Models',
      countRoutings: 'Routings',
      countTargets: 'Targets',
      countKeys: 'API keys',
      countSettings: 'Model auto-match',
      settingsOn: 'On',
      settingsOff: 'Off',
      exportedAt: 'Exported',
      parseError: 'That file is not valid JSON.',
      formatError: 'That file is not an aigw backup (expected "format": "aigw.backup").',
      versionError: 'Unsupported backup version {version}; this build understands version 1.'
    },
    warning:
      'The backup file holds provider secrets encrypted under this instance keys and API key hashes — never plaintext. Restoring requires the same security.encryption_key (AIGW_ENCRYPTION_KEY) as the exporting instance. Restore overwrites configuration, but request logs are left untouched.',
    confirm: {
      title: 'Restore this backup?',
      description:
        'This overwrites the existing configuration: {providers} providers, {models} provider models, {routings} routings, {targets} targets and {keys} API keys will replace the stored rows (sections missing from the file are kept). Request logs are not touched. This cannot be undone.',
      descriptionFallback:
        'This overwrites the existing configuration. Sections missing from the file are kept. Request logs are not touched. This cannot be undone.',
      confirmText: 'Restore'
    }
  }
};
