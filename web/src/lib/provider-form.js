import { t } from '$lib/i18n/index.svelte.js';
import { blankAPISchema, apiSchemaToForm, formToAPISchema } from './api-schema.svelte.js';

export function blankProvider() {
  return {
    slug: '',
    name: '',
    description: '',
    base_url: '',
    auth_type: 'bearer',
    api_key: '',

    api_schema: blankAPISchema(),
    headers: {},
    timeout_ms: 120000,
    retry_count: 0,
    retry_backoff: 'exponential',
    retry_initial_ms: 500,
    retry_max_ms: 10000,
    retry_linear_interval_ms: 5000,
    proxy_type: 'none',
    proxy_url: '',
    proxy_username: '',
    proxy_password: '',
    enabled: true
  };
}

export function providerToForm(provider) {
  const form = blankProvider();
  form.slug = provider.slug ?? '';
  form.name = provider.name ?? '';
  form.description = provider.description ?? '';
  form.base_url = provider.base_url ?? '';
  form.auth_type = provider.auth_type ?? 'bearer';
  form.headers = { ...(provider.headers || {}) };
  form.timeout_ms = provider.timeout_ms ?? 120000;
  form.retry_count = provider.retry_count ?? 0;
  form.retry_backoff = provider.retry_backoff || 'exponential';
  form.retry_initial_ms = provider.retry_initial_ms ?? 500;
  form.retry_max_ms = provider.retry_max_ms ?? 10000;
  form.retry_linear_interval_ms = provider.retry_linear_interval_ms ?? 5000;
  form.proxy_type = provider.proxy_type || 'none';
  form.proxy_url = provider.proxy_url || '';
  form.proxy_username = provider.proxy_username || '';
  form.enabled = provider.enabled;

  form.api_schema = apiSchemaToForm(provider.api_schema);
  return form;
}

export function formToPayload(form) {
  return {
    slug: (form.slug || '').trim(),
    name: form.name.trim(),
    description: form.description ?? '',
    base_url: form.base_url.trim(),
    auth_type: form.auth_type,
    api_key: form.api_key,
    headers: form.headers || {},
    timeout_ms: Number(form.timeout_ms) || 120000,
    retry_count: Number(form.retry_count) || 0,
    retry_backoff: form.retry_backoff,
    retry_initial_ms: Number(form.retry_initial_ms) || 0,
    retry_max_ms: Number(form.retry_max_ms) || 0,
    retry_linear_interval_ms: Number(form.retry_linear_interval_ms) || 0,
    proxy_type: form.proxy_type === 'none' ? '' : form.proxy_type || '',
    proxy_url: form.proxy_type && form.proxy_type !== 'none' ? (form.proxy_url || '').trim() : '',
    proxy_username:
      form.proxy_type && form.proxy_type !== 'none' ? (form.proxy_username || '').trim() : '',
    proxy_password: form.proxy_password || '',
    api_schema: formToAPISchema(form.api_schema),
    enabled: form.enabled
  };
}

export function validateProvider(form) {
  const errors = [];
  if (!form.name.trim()) {
    errors.push({ tab: 'basic', message: t('providers.validation.nameRequired') });
  }
  if (!form.base_url.trim()) {
    errors.push({ tab: 'basic', message: t('providers.validation.baseUrlRequired') });
  } else if (!/^https?:\/\//i.test(form.base_url.trim())) {
    errors.push({ tab: 'basic', message: t('providers.validation.baseUrlScheme') });
  }
  const enabledSchemas = Object.values(form.api_schema || {}).filter((entry) => entry.enabled);
  if (!enabledSchemas.length) {
    errors.push({ tab: 'basic', message: t('providers.validation.apiSchemasRequired') });
  }

  if (form.proxy_type && form.proxy_type !== 'none' && !form.proxy_url.trim()) {
    errors.push({ tab: 'proxy', message: t('providers.validation.proxyUrlRequired') });
  }
  if (form.retry_count < 0 || form.retry_count > 20) {
    errors.push({ tab: 'request', message: t('providers.validation.retryCountRange') });
  }
  if (form.retry_initial_ms < 0 || form.retry_max_ms < 0) {
    errors.push({ tab: 'request', message: t('providers.validation.backoffNonNegative') });
  }
  if (form.retry_backoff === 'exponential' && form.retry_max_ms < form.retry_initial_ms) {
    errors.push({ tab: 'request', message: t('providers.validation.backoffMaxLessThanInitial') });
  }
  return errors;
}

export function formSignature(form, headerRows) {
  return JSON.stringify({ form, headerRows });
}

export function mapToRows(map) {
  return Object.entries(map || {}).map(([name, value]) => ({ name, value: String(value) }));
}

export function rowsToMap(rows) {
  const out = {};
  for (const row of rows || []) {
    const name = (row.name || '').trim();
    if (!name) continue;
    out[name] = row.value ?? '';
  }
  return out;
}

export function formatDuration(ms) {
  const value = Number(ms) || 0;
  if (value <= 0) return '—';
  if (value < 1000) return `${value}ms`;
  if (value % 60000 === 0) {
    return t('providers.duration.minutes', { value: value / 60000 });
  }
  if (value < 60000) return `${Number((value / 1000).toFixed(1))}s`;
  return `${Math.round(value / 1000)}s`;
}
