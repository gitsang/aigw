import { intlLocale } from './index.svelte.js';

const EMPTY = '—';

export function formatNumber(value, options) {
  return new Intl.NumberFormat(intlLocale(), options).format(Number(value || 0));
}

export function formatMoney(value, digits = 6) {
  return `$${Number(value || 0).toFixed(digits)}`;
}

export function formatPrice(value) {
  return formatNumber(value, { minimumFractionDigits: 0, maximumFractionDigits: 6 });
}

export function formatTime(value) {
  if (!value) return EMPTY;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return EMPTY;
  return date.toLocaleString(intlLocale(), { hour12: false });
}

export function formatTimeOfDay(value) {
  if (!value) return EMPTY;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return EMPTY;
  return date.toLocaleTimeString(intlLocale(), { hour12: false });
}

export function formatHourMinute(value) {
  if (!value) return EMPTY;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return EMPTY;
  return date.toLocaleTimeString(intlLocale(), {
    hour: '2-digit',
    minute: '2-digit',
    hour12: false
  });
}

export function formatLatency(ms) {
  const value = Number(ms || 0);
  return value >= 1000 ? `${(value / 1000).toFixed(2)}s` : `${Math.round(value)}ms`;
}

export function formatCompactNumber(value) {
  return new Intl.NumberFormat(intlLocale(), {
    notation: 'compact',
    maximumFractionDigits: 1
  }).format(Number(value || 0));
}
