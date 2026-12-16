import { api } from './api.js';

// The api_schema registry comes from the backend (GET /api/admin/api-schemas).
// Both exported lists are module state mutated in place, so components reading
// them re-render once the registry arrives.
export const API_SCHEMAS = $state([]);
export const API_SCHEMA_VALUES = $state([]);

let pending = null;
let loaded = false;

function normalize(spec) {
  return {
    value: spec.id,
    label: spec.label || spec.id,
    kind: spec.kind || '',
    defaultEndpoint: spec.default_endpoint || '',
    defaultEnabled: Boolean(spec.default_enabled),
    billingUnit: spec.billing_unit || ''
  };
}

// ensureAPISchemas loads the registry once and caches it. Concurrent callers
// share one request, and a failed load is not cached so a later call retries.
export function ensureAPISchemas() {
  if (loaded) return Promise.resolve(API_SCHEMAS);
  if (!pending) {
    pending = api('/api/admin/api-schemas')
      .then((items) => {
        const schemas = (items || []).map(normalize);
        API_SCHEMAS.splice(0, API_SCHEMAS.length, ...schemas);
        API_SCHEMA_VALUES.splice(
          0,
          API_SCHEMA_VALUES.length,
          ...schemas.map((apiSchema) => apiSchema.value)
        );
        loaded = true;
        return API_SCHEMAS;
      })
      .finally(() => {
        pending = null;
      });
  }
  return pending;
}

export function apiSchemaLabel(value) {
  return API_SCHEMAS.find((apiSchema) => apiSchema.value === value)?.label ?? value;
}

export function apiSchemaDefaultEndpoint(value) {
  return API_SCHEMAS.find((apiSchema) => apiSchema.value === value)?.defaultEndpoint ?? '';
}

export function apiSchemaKind(value) {
  return API_SCHEMAS.find((apiSchema) => apiSchema.value === value)?.kind ?? '';
}

function hasEntries(schema) {
  return !!schema && typeof schema === 'object' && Object.keys(schema).length > 0;
}

export function blankAPISchema() {
  return Object.fromEntries(
    API_SCHEMAS.map((apiSchema) => [
      apiSchema.value,
      { enabled: apiSchema.defaultEnabled, endpoint: '' }
    ])
  );
}

export function apiSchemaToForm(schema) {
  if (!hasEntries(schema)) return blankAPISchema();
  return Object.fromEntries(
    API_SCHEMAS.map((apiSchema) => [
      apiSchema.value,
      {
        enabled: Boolean(schema[apiSchema.value]?.enabled),
        endpoint: schema[apiSchema.value]?.endpoint ?? ''
      }
    ])
  );
}

export function formToAPISchema(formSchema) {
  return Object.fromEntries(
    API_SCHEMAS.map((apiSchema) => [
      apiSchema.value,
      {
        enabled: Boolean(formSchema?.[apiSchema.value]?.enabled),
        endpoint: String(formSchema?.[apiSchema.value]?.endpoint ?? '').trim()
      }
    ])
  );
}

export function effectiveAPISchema(modelSchema, providerSchema) {
  const supportSchema = hasEntries(modelSchema)
    ? modelSchema
    : hasEntries(providerSchema)
      ? providerSchema
      : null;
  const resolved = {};
  for (const apiSchema of API_SCHEMAS) {
    const enabled = supportSchema
      ? Boolean(supportSchema[apiSchema.value]?.enabled)
      : apiSchema.defaultEnabled;
    let endpoint = '';
    if (enabled) {
      endpoint =
        String(modelSchema?.[apiSchema.value]?.endpoint ?? '').trim() ||
        String(providerSchema?.[apiSchema.value]?.endpoint ?? '').trim() ||
        apiSchema.defaultEndpoint;
    }
    resolved[apiSchema.value] = { enabled, endpoint };
  }
  return resolved;
}

export function enabledAPISchemas(schema) {
  return API_SCHEMAS.filter((apiSchema) => schema?.[apiSchema.value]?.enabled).map(
    (apiSchema) => apiSchema.value
  );
}
