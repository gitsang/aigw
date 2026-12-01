import { api } from '$lib/api';
import { t } from '$lib/i18n/index.svelte.js';
import { formatPrice } from '$lib/i18n/format.js';
import { formatTokenBudget, parseTokenBudget } from '$lib/model-form.js';

function priceNumber(value) {
  const number = Number(value);
  return Number.isFinite(number) && number >= 0 ? number : 0;
}

export function isBlankTokenBudget(value) {
  return String(value ?? '').trim() === '';
}

export function lookupModelsDev(providerId, modelId) {
  const id = String(modelId ?? '').trim();
  if (!id) return Promise.reject(new Error(t('models.dev.modelIdRequired')));
  const query = new URLSearchParams({ model_id: id });
  return api(`/api/admin/providers/${encodeURIComponent(providerId)}/models/modelsdev?${query}`);
}

export function syncModelPrices(
  providerId,
  { dryRun = true, overwrite = false, sourceProvider = '' } = {}
) {
  return api(`/api/admin/providers/${encodeURIComponent(providerId)}/models/sync-prices`, {
    method: 'POST',
    body: JSON.stringify({
      dry_run: Boolean(dryRun),
      overwrite: Boolean(overwrite),
      source_provider: String(sourceProvider || '').trim()
    })
  });
}

export function shouldPreferExplicitSource(payload) {
  const counts = payload?.counts || {};
  const attention = (Number(counts.unmatched) || 0) + (Number(counts.ambiguous) || 0);
  if (attention === 0) return false;
  const usable =
    (Number(counts.update) || 0) +
    (Number(counts.skip_has_price) || 0) +
    (Number(counts.unchanged) || 0);
  return attention >= usable;
}

export function modelsDevSourceOptionLabel(source) {
  if (!source) return '';
  const provider = source.provider_name || source.provider_id || '—';
  return t('models.dev.sourceOption', {
    provider,
    id: source.provider_id || '—',
    count: Number(source.models) || 0
  });
}

export function modelsDevSourceName(sources, providerId) {
  const id = String(providerId || '').trim();
  if (!id) return '';
  const found = (Array.isArray(sources) ? sources : []).find((source) => source?.provider_id === id);
  return found?.provider_name || id;
}

export function modelsDevPriceSummary(cost) {
  const source = cost || {};
  const parts = [`in ${formatPrice(source.input)}`, `out ${formatPrice(source.output)}`];
  if (priceNumber(source.cache_read) > 0) parts.push(`cr ${formatPrice(source.cache_read)}`);
  if (priceNumber(source.cache_write) > 0) parts.push(`cw ${formatPrice(source.cache_write)}`);
  if (Array.isArray(source.tiers) && source.tiers.length > 0) {
    parts.push(t('models.dev.tiers', { count: source.tiers.length }));
  }
  return `${String(source.currency || 'USD').toUpperCase()} ${parts.join(' / ')} · 1M`;
}

export function modelsDevCostText(cost) {
  if (!cost) return '—';
  const keys = ['input', 'output', 'cache_read', 'cache_write'];
  const zero = keys.every((key) => priceNumber(cost[key]) === 0);
  const hasTiers = Array.isArray(cost.tiers) && cost.tiers.length > 0;
  if (zero && !hasTiers) return t('models.dev.notSet');
  return modelsDevPriceSummary(cost);
}

export function modelsDevSourceLabel(match) {
  if (!match) return '';
  const provider = match.provider_name || match.provider_id || '—';
  return `${provider} · ${match.model_id || '—'}`;
}

export function modelsDevScoreMeta(score) {
  if (score === 0) return { label: t('models.dev.score.provider'), tone: 'success' };
  if (score === 1) return { label: t('models.dev.score.baseUrl'), tone: 'info' };
  if (score === 2) return { label: t('models.dev.score.name'), tone: 'info' };
  return { label: t('models.dev.score.modelOnly'), tone: 'neutral' };
}

const ACTION_META = {
  update: { labelKey: 'models.dev.action.update', tone: 'success' },
  skip_has_price: { labelKey: 'models.dev.action.skipHasPrice', tone: 'warning' },
  unmatched: { labelKey: 'models.dev.action.unmatched', tone: 'neutral' },
  ambiguous: { labelKey: 'models.dev.action.ambiguous', tone: 'warning' },
  unchanged: { labelKey: 'models.dev.action.unchanged', tone: 'neutral' },
  error: { labelKey: 'models.dev.action.error', tone: 'danger' }
};

export const MODELSDEV_ACTIONS = Object.keys(ACTION_META);

export function modelsDevActionMeta(action) {
  const meta = ACTION_META[action];
  if (meta) return { label: t(meta.labelKey), tone: meta.tone };
  return { label: String(action ?? t('models.dev.unknown')), tone: 'neutral' };
}

export function modelsDevFormPatch(form, match) {
  const source = match?.cost || {};
  const patch = {
    cost: {
      currency: 'USD',
      input: priceNumber(source.input),
      output: priceNumber(source.output),
      cache_read: priceNumber(source.cache_read),
      cache_write: priceNumber(source.cache_write),
      tiers: (Array.isArray(source.tiers) ? source.tiers : [])
        .map((tier) => ({
          input_tokens_above: formatTokenBudget(Number(tier?.input_tokens_above) || 0),
          input: priceNumber(tier?.input),
          output: priceNumber(tier?.output),
          cache_read: priceNumber(tier?.cache_read),
          cache_write: priceNumber(tier?.cache_write)
        }))
        .filter((tier) => tier.input_tokens_above !== '')
        .sort(
          (a, b) => (parseTokenBudget(a.input_tokens_above) || 0) - (parseTokenBudget(b.input_tokens_above) || 0)
        )
    }
  };

  const contextWindow = Number(match?.context_window) || 0;
  if (contextWindow > 0 && isBlankTokenBudget(form?.context_window)) {
    patch.context_window = formatTokenBudget(contextWindow);
  }

  const maxOutputTokens = Number(match?.max_output_tokens) || 0;
  if (maxOutputTokens > 0 && isBlankTokenBudget(form?.max_output_tokens)) {
    patch.max_output_tokens = formatTokenBudget(maxOutputTokens);
  }

  return patch;
}
