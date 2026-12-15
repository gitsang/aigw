export const API_SCHEMAS = [
  { value: 'chat.completions', label: 'Chat Completions', defaultEndpoint: '/v1/chat/completions' },
  { value: 'responses', label: 'Responses', defaultEndpoint: '/v1/responses' },
  { value: 'messages', label: 'Messages', defaultEndpoint: '/v1/messages' },
  {
    value: 'interactions',
    label: 'Interactions',
    defaultEndpoint: '/v1beta/interactions'
  }
];

export const API_SCHEMA_VALUES = API_SCHEMAS.map((apiSchema) => apiSchema.value);

export function apiSchemaLabel(value) {
  return API_SCHEMAS.find((apiSchema) => apiSchema.value === value)?.label ?? value;
}

export function apiSchemaDefaultEndpoint(value) {
  return API_SCHEMAS.find((apiSchema) => apiSchema.value === value)?.defaultEndpoint ?? '';
}

function hasEntries(schema) {
  return !!schema && typeof schema === 'object' && Object.keys(schema).length > 0;
}

export function blankAPISchema() {
  return Object.fromEntries(
    API_SCHEMAS.map((apiSchema) => [apiSchema.value, { enabled: true, endpoint: '' }])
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
    const enabled = supportSchema ? Boolean(supportSchema[apiSchema.value]?.enabled) : true;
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
