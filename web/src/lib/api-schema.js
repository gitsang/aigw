export const API_PROTOCOLS = [
  { value: 'chat.completions', label: 'Chat Completions', defaultEndpoint: '/v1/chat/completions' },
  { value: 'responses', label: 'Responses', defaultEndpoint: '/v1/responses' },
  { value: 'messages', label: 'Messages', defaultEndpoint: '/v1/messages' },
  {
    value: 'interactions',
    label: 'Interactions',
    defaultEndpoint: '/v1beta/interactions'
  }
];

export const API_PROTOCOL_VALUES = API_PROTOCOLS.map((protocol) => protocol.value);

export function apiSchemaLabel(value) {
  return API_PROTOCOLS.find((protocol) => protocol.value === value)?.label ?? value;
}

export function apiSchemaDefaultEndpoint(value) {
  return API_PROTOCOLS.find((protocol) => protocol.value === value)?.defaultEndpoint ?? '';
}

function hasEntries(schema) {
  return !!schema && typeof schema === 'object' && Object.keys(schema).length > 0;
}

export function blankAPISchema() {
  return Object.fromEntries(
    API_PROTOCOLS.map((protocol) => [protocol.value, { enabled: true, endpoint: '' }])
  );
}

export function apiSchemaToForm(schema) {
  if (!hasEntries(schema)) return blankAPISchema();
  return Object.fromEntries(
    API_PROTOCOLS.map((protocol) => [
      protocol.value,
      {
        enabled: Boolean(schema[protocol.value]?.enabled),
        endpoint: schema[protocol.value]?.endpoint ?? ''
      }
    ])
  );
}

export function formToAPISchema(formSchema) {
  return Object.fromEntries(
    API_PROTOCOLS.map((protocol) => [
      protocol.value,
      {
        enabled: Boolean(formSchema?.[protocol.value]?.enabled),
        endpoint: String(formSchema?.[protocol.value]?.endpoint ?? '').trim()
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
  for (const protocol of API_PROTOCOLS) {
    const enabled = supportSchema ? Boolean(supportSchema[protocol.value]?.enabled) : true;
    let endpoint = '';
    if (enabled) {
      endpoint =
        String(modelSchema?.[protocol.value]?.endpoint ?? '').trim() ||
        String(providerSchema?.[protocol.value]?.endpoint ?? '').trim() ||
        protocol.defaultEndpoint;
    }
    resolved[protocol.value] = { enabled, endpoint };
  }
  return resolved;
}

export function apiSchemaProtocols(schema) {
  return API_PROTOCOLS.filter((protocol) => schema?.[protocol.value]?.enabled).map(
    (protocol) => protocol.value
  );
}
