<script>
  import { onMount } from 'svelte';
  import { EditorView, keymap, placeholder as cmPlaceholder } from '@codemirror/view';
  import { EditorState, Compartment } from '@codemirror/state';
  import { defaultKeymap, history, historyKeymap } from '@codemirror/commands';
  import { autocompletion, completionKeymap, closeBrackets, closeBracketsKeymap } from '@codemirror/autocomplete';
  import { lintKeymap } from '@codemirror/lint';
  import { HighlightStyle, syntaxHighlighting } from '@codemirror/language';
  import { tags } from '@lezer/highlight';
  import {
    LanguageServerClient,
    WebSocketTransport,
    languageServerWithClient
  } from '@marimo-team/codemirror-languageserver';
  import { API_BASE, getToken } from '$lib/api';

  // env selects the CEL environment served at /api/admin/lsp/cel?env=...;
  // '' keeps the routing environment (provider, model, api_schema).
  let { value = $bindable(''), id = 'cel-editor', placeholder = '', env = '' } = $props();

  let container;
  let view;
  let client;
  let transport;
  const languageConf = new Compartment();

  const theme = EditorView.theme({
    '&': { fontSize: '12px', backgroundColor: 'transparent' },
    '.cm-scroller': { fontFamily: 'var(--font-mono, ui-monospace, monospace)', lineHeight: '1.6' },
    '&.cm-focused': { outline: 'none' },
    '.cm-content': { padding: '8px 12px', caretColor: 'var(--foreground)' },
    '.cm-line': { padding: '0' },
    '.cm-tooltip': {
      backgroundColor: 'var(--popover)',
      color: 'var(--popover-foreground)',
      border: '1px solid var(--border)',
      borderRadius: '6px',
      fontSize: '11px'
    },
    '.cm-tooltip.cm-tooltip-autocomplete > ul > li': { padding: '3px 8px' },
    '.cm-tooltip.cm-tooltip-autocomplete > ul > li[aria-selected]': {
      backgroundColor: 'var(--accent)',
      color: 'var(--accent-foreground)'
    },
    '.cm-completionIcon': { opacity: 0.6 },
    '.cm-diagnostic': { padding: '4px 8px', fontSize: '11px' },
    '.cm-placeholder': { color: 'var(--muted-foreground)' }
  });

  const highlight = syntaxHighlighting(
    HighlightStyle.define([
      { tag: tags.string, color: 'var(--chart-2, #16a34a)' },
      { tag: tags.bool, color: 'var(--chart-4, #d97706)' },
      { tag: tags.operator, color: 'var(--muted-foreground)' },
      { tag: tags.variableName, color: 'var(--foreground)' }
    ])
  );

  function lspURL() {
    const base = API_BASE || location.origin;
    const url = new URL('/api/admin/lsp/cel', base);
    url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
    url.searchParams.set('token', getToken());
    if (env) url.searchParams.set('env', env);
    return url.toString();
  }

  const operators = [
    { label: '==', detail: 'equal' },
    { label: '!=', detail: 'not equal' },
    { label: '&&', detail: 'and' },
    { label: '||', detail: 'or' },
    { label: 'in', detail: 'membership' },
    { label: '<', detail: 'less than' },
    { label: '<=', detail: 'less or equal' },
    { label: '>', detail: 'greater than' },
    { label: '>=', detail: 'greater or equal' },
    { label: '!', detail: 'not' },
    { label: '? :', detail: 'ternary', apply: '? ' }
  ];

  function variablePattern() {
    const names =
      env === 'logs'
        ? [
            'model', 'upstream_model', 'provider', 'routing', 'api_key', 'api_schema',
            'provider_id', 'routing_id', 'api_key_id',
            'request_id', 'client_ip', 'error', 'status', 'stream', 'fallback', 'latency_ms',
            'ttft_ms', 'prompt_tokens', 'completion_tokens', 'cache_read_tokens', 'total_tokens', 'attempt_count',
            'audio_seconds', 'audio_characters', 'cost', 'time'
          ]
        : ['model', 'provider', 'api_schema'];
    return new RegExp(`\\b(${names.join('|')})$`);
  }

  function operatorCompletion(context) {
    const upto = context.state.doc.sliceString(0, context.pos);
    if (!context.explicit && !/\s$/.test(upto)) return null;
    const trimmed = upto.trimEnd();
    if (!trimmed) return null;
    const quotes = (trimmed.match(/(?<!\\)"/g) || []).length;
    if (quotes % 2 === 1) return null;
    const partial = trimmed.match(/[=!<>|&]+$/);
    if (partial) {
      const from = context.pos - partial[0].length;
      const head = trimmed.slice(0, -partial[0].length).trimEnd();
      if (variablePattern().test(head) || /["')\]]$/.test(head)) {
        return { from, options: operators, validFor: /^[=!<>&|?]*$/ };
      }
      return null;
    }
    if (/[(&+\-*/,:.]$/.test(trimmed)) return null;
    if (variablePattern().test(trimmed) || /["')\]]$/.test(trimmed)) {
      return { from: context.pos, options: operators, validFor: /^[=!<>&|?]*$/ };
    }
    return null;
  }

  function connectLSP() {
    const documentUri = `file:///rule-${Math.random().toString(36).slice(2)}.cel`;
    transport = new WebSocketTransport(lspURL());
    client = new LanguageServerClient({
      transport,
      rootUri: 'file:///',
      workspaceFolders: [{ name: 'workspace', uri: 'file:///' }],
      documentUri,
      languageId: 'cel',
      // Give the language server the same environment the web socket asked
      // for, so hover/completion match the editor's CEL variables.
      initializationOptions: env ? { config: `cel-${env}.yaml` } : undefined
    });
    const extensions = languageServerWithClient({
      client,
      documentUri,
      languageId: 'cel',
      allowHTMLContent: false,
      renameEnabled: false,
      definitionEnabled: false,
      codeActionsEnabled: false,
      completionMatchBefore: /(\w+|\w+\.|\/|,|\s|[=!<>|&])$/,
      completionConfig: { override: [operatorCompletion] }
    });
    view.dispatch({ effects: languageConf.reconfigure(extensions) });
  }

  onMount(() => {
    view = new EditorView({
      parent: container,
      state: EditorState.create({
        doc: value,
        extensions: [
          keymap.of([
            ...closeBracketsKeymap,
            ...defaultKeymap.filter((b) => b.key !== 'Enter' && b.key !== 'Shift-Enter'),
            ...historyKeymap,
            ...completionKeymap,
            ...lintKeymap
          ]),
          history(),
          closeBrackets(),
          autocompletion(),
          EditorView.lineWrapping,
          cmPlaceholder(placeholder),
          theme,
          highlight,
          languageConf.of([]),
          EditorView.updateListener.of((update) => {
            if (update.docChanged) value = update.state.doc.toString();
          })
        ]
      })
    });
    connectLSP();
    return () => {
      client?.close();
      view?.destroy();
    };
  });

  $effect(() => {
    if (view && value !== view.state.doc.toString()) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value } });
    }
  });
</script>

<div
  {id}
  bind:this={container}
  class="min-h-[38px] w-full rounded-md border border-input bg-transparent shadow-xs focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50"
></div>
