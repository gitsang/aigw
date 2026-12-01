import { browser } from '$app/environment';

import en from './locales/en/index.js';
import zh from './locales/zh/index.js';

export const LOCALES = [
  { id: 'en', intl: 'en-US' },
  { id: 'zh', intl: 'zh-CN' }
];

export const DEFAULT_LOCALE = 'en';

const DICTIONARIES = { en, zh };
const INTL_LOCALES = Object.fromEntries(LOCALES.map((locale) => [locale.id, locale.intl]));
const STORAGE_KEY = 'aigw_locale';

export const i18n = $state({ locale: DEFAULT_LOCALE });

function lookup(dictionary, key) {
  return key
    .split('.')
    .reduce(
      (node, part) => (node && typeof node === 'object' ? node[part] : undefined),
      dictionary
    );
}

export function t(key, params = {}) {
  const pluralKey =
    typeof params.count === 'number' ? `${key}_${params.count === 1 ? 'one' : 'other'}` : null;

  const resolve = (dictionary) => {
    if (pluralKey) {
      const plural = lookup(dictionary, pluralKey);
      if (typeof plural === 'string') return plural;
    }
    const plain = lookup(dictionary, key);
    return typeof plain === 'string' ? plain : undefined;
  };

  let message = resolve(DICTIONARIES[i18n.locale] ?? DICTIONARIES[DEFAULT_LOCALE]);
  if (message === undefined) message = resolve(DICTIONARIES[DEFAULT_LOCALE]);
  if (message === undefined) {
    if (import.meta.env.DEV && browser) {
      console.warn(`[i18n] missing message for key: ${key}`);
    }
    return key;
  }
  return message.replace(/\{(\w+)\}/g, (match, name) =>
    Object.prototype.hasOwnProperty.call(params, name) ? String(params[name]) : match
  );
}

export function setLocale(id) {
  const next = DICTIONARIES[id] ? id : DEFAULT_LOCALE;
  i18n.locale = next;
  if (!browser) return;
  try {
    localStorage.setItem(STORAGE_KEY, next);
  } catch {
  }
  document.documentElement.setAttribute('lang', INTL_LOCALES[next] ?? next);
}

export function initLocale() {
  if (!browser) return;
  let stored = '';
  try {
    stored = localStorage.getItem(STORAGE_KEY) || '';
  } catch {
    stored = '';
  }
  setLocale(stored || DEFAULT_LOCALE);
}

export function intlLocale() {
  return INTL_LOCALES[i18n.locale] ?? INTL_LOCALES[DEFAULT_LOCALE];
}

export function localeLabel(id) {
  return t(`common.language.${id}`);
}
