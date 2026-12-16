import { api } from './api';

// Preset windows shared by the observability stats and logs pages.
export const RANGES = [
  { value: '1h', labelKey: 'logs.range.1h' },
  { value: '24h', labelKey: 'logs.range.24h' },
  { value: '7d', labelKey: 'logs.range.7d' },
  { value: '30d', labelKey: 'logs.range.30d' },
  { value: 'today', labelKey: 'logs.range.today' },
  { value: 'week', labelKey: 'logs.range.week', hintKey: 'logs.range.weekHint' },
  { value: 'month', labelKey: 'logs.range.month' }
];
export const DEFAULT_RANGE = '24h';
export const REFRESH_INTERVAL_MS = 15000;

function localMidnight(date) {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate(), 0, 0, 0, 0);
}

// ISO week: Monday 00:00 local time.
function startOfWeek(date) {
  const start = localMidnight(date);
  const offset = (start.getDay() + 6) % 7;
  start.setDate(start.getDate() - offset);
  return start;
}

export function resolvePreset(preset, now) {
  switch (preset) {
    case '1h':
      return { from: new Date(now.getTime() - 60 * 60 * 1000), to: now };
    case '7d':
      return { from: new Date(now.getTime() - 7 * 24 * 60 * 60 * 1000), to: now };
    case '30d':
      return { from: new Date(now.getTime() - 30 * 24 * 60 * 60 * 1000), to: now };
    case 'today':
      return { from: localMidnight(now), to: now };
    case 'week':
      return { from: startOfWeek(now), to: now };
    case 'month':
      return { from: new Date(now.getFullYear(), now.getMonth(), 1, 0, 0, 0, 0), to: now };
    default:
      return { from: new Date(now.getTime() - 24 * 60 * 60 * 1000), to: now };
  }
}

// Resolve the window that requests should use right now. Relative presets
// re-evaluate "now" on every call; custom ranges keep their fixed bounds.
export function resolveWindow(range, customRange, now = new Date()) {
  if (range === 'custom') return customRange;
  return resolvePreset(range, now);
}

// Format a Date as a local datetime-local value with second precision.
export function toLocalInput(date) {
  const pad = (n) => String(n).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

export function windowParams(win) {
  const q = new URLSearchParams();
  if (!win) return q;
  q.set('from', win.from.toISOString());
  q.set('to', win.to.toISOString());
  return q;
}

// search is an optional CEL expression over request_logs fields; both the logs
// and stats endpoints translate it server-side.
export function fetchStats(win, search = '') {
  const q = windowParams(win);
  const expr = search.trim();
  if (expr) q.set('search', expr);
  return api(`/api/admin/stats?${q}`);
}

export function logsQuery(win, { limit, offset, search = '' }) {
  const q = new URLSearchParams({ limit: String(limit), offset: String(offset) });
  for (const [key, value] of windowParams(win)) q.set(key, value);
  const expr = search.trim();
  if (expr) q.set('search', expr);
  return q;
}

export function fetchLogs(win, options) {
  return api(`/api/admin/logs?${logsQuery(win, options)}`);
}
