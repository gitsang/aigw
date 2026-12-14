<script>
  import { onMount } from 'svelte';
  import { api, fmtLatency, fmtTime } from '$lib/api';
  import { t } from '$lib/i18n/index.svelte.js';
  import { toast } from 'svelte-sonner';

  import PlusIcon from '@lucide/svelte/icons/plus';
  import PencilIcon from '@lucide/svelte/icons/pencil';
  import Trash2Icon from '@lucide/svelte/icons/trash-2';
  import RouteIcon from '@lucide/svelte/icons/route';
  import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';
  import CheckIcon from '@lucide/svelte/icons/check';

  import * as Card from '$lib/components/ui/card/index.js';
  import { Button } from '$lib/components/ui/button/index.js';
  import { Input } from '$lib/components/ui/input/index.js';
  import { Label } from '$lib/components/ui/label/index.js';
  import { Switch } from '$lib/components/ui/switch/index.js';
  import * as Select from '$lib/components/ui/select/index.js';
  import * as Dialog from '$lib/components/ui/dialog/index.js';
  import * as Empty from '$lib/components/ui/empty/index.js';
  import { Skeleton } from '$lib/components/ui/skeleton/index.js';
  import { Alert, AlertDescription } from '$lib/components/ui/alert/index.js';
  import { Separator } from '$lib/components/ui/separator/index.js';
  import { Spinner } from '$lib/components/ui/spinner/index.js';

  import PageHeader from '$lib/components/app/page-header.svelte';
  import StatusBadge from '$lib/components/app/status-badge.svelte';
  import ConfirmDialog from '$lib/components/app/confirm-dialog.svelte';
  import CelEditor from '$lib/components/app/cel-editor.svelte';

  const blankTarget = (role = 'lb') => ({
    role,
    provider_id: '',
    model: '',
    // Bookkeeping for edits: not sent to the API, see save().
    original_model_id: '',
    original_model_text: '',
    weight: 50,
    priority: 0,
    enabled: true
  });
  const blankRouting = () => ({
    name: '',
    description: '',
    rules: '',
    priority: null,
    enabled: true,
    targets: [blankTarget('lb'), blankTarget('fallback')]
  });

  const targetRoleOptions = [
    { value: 'lb', label: 'LB' },
    { value: 'fallback', label: 'Fallback' }
  ];

  const targetRoleItems = $derived(
    targetRoleOptions.map((option) => ({ value: option.value, label: option.label }))
  );

  const labelOf = (items, value) => items.find((item) => item.value === value)?.label ?? value;

  let routings = $state([]);
  let providers = $state([]);
  let providerModels = $state({});
  let loading = $state(true);
  let error = $state('');

  const providerItems = $derived(
    providers.map((provider) => ({ value: provider.id, label: provider.name }))
  );

  let modalOpen = $state(false);
  let editingId = $state(null);
  let form = $state(blankRouting());
  let saving = $state(false);

  let deleteTarget = $state(null);
  let deleting = $state(false);

  async function load() {
    loading = true;
    error = '';
    try {
      [routings, providers] = await Promise.all([
        api('/api/admin/routings'),
        api('/api/admin/providers')
      ]);
    } catch (e) {
      error = e.message;
    } finally {
      loading = false;
    }
  }

  async function openCreate() {
    editingId = null;
    form = blankRouting();
    for (const provider of providers) await ensureModels(provider.id);
    if (providers.length) {
      form.targets[0].provider_id = providers[0].id;
      form.targets[0].model = modelsFor(providers[0].id)[0]?.model_id || '';
      if (providers[1]) {
        form.targets[1].provider_id = providers[1].id;
        form.targets[1].model = modelsFor(providers[1].id)[0]?.model_id || '';
      }
    }
    modalOpen = true;
  }

  async function openEdit(routing) {
    editingId = routing.id;
    const targets = [];
    for (const target of routing.targets) {
      if (target.provider_id) await ensureModels(target.provider_id);
      // Catalog model → its model_id; manual target → the stored upstream model text.
      const list = modelsFor(target.provider_id);
      const catalog = target.provider_model_id
        ? list.find((model) => model.id === target.provider_model_id)
        : null;
      // The catalog could not be loaded, so the existing link cannot be re-verified:
      // remember it and keep it as long as the user does not change the text.
      const unverified = target.provider_model_id && !catalog && !list.length;
      targets.push({
        id: target.id,
        role: target.role,
        provider_id: target.provider_id,
        model: catalog ? catalog.model_id : target.upstream_model || '',
        original_model_id: unverified ? target.provider_model_id : '',
        original_model_text: unverified ? target.upstream_model || '' : '',
        weight: target.weight,
        priority: target.priority,
        enabled: target.enabled
      });
    }
    form = {
      name: routing.name,
      description: routing.description || '',
      rules: routing.rules || '',
      priority: routing.priority ?? null,
      enabled: routing.enabled,
      targets
    };
    modalOpen = true;
  }

  async function addTarget(role) {
    const target = blankTarget(role);
    if (providers.length) {
      target.provider_id = providers[0].id;
      const list = await ensureModels(target.provider_id);
      target.model = list[0]?.model_id || '';
    }
    closeSuggestions();
    form.targets = [...form.targets, target];
  }

  function removeTarget(index) {
    closeSuggestions();
    form.targets = form.targets.filter((_, i) => i !== index);
  }

  async function ensureModels(providerID) {
    if (!providerID) return [];
    if (!providerModels[providerID]) {
      try {
        providerModels[providerID] = await api(`/api/admin/providers/${providerID}/models`);
      } catch (e) {
        providerModels[providerID] = [];
        toast.error(t('routing.toast.modelsLoadFailed', { error: e.message }));
      }
    }
    return providerModels[providerID];
  }

  function modelsFor(providerID) {
    return providerModels[providerID] || [];
  }
  function updateTarget(index, patch) {
    form.targets = form.targets.map((target, i) =>
      i === index ? { ...target, ...patch } : target
    );
  }

  // A catalog model whose model_id matches the typed text (exact first, then case-insensitive).
  function catalogModel(providerID, text) {
    const value = text.trim();
    if (!value) return null;
    const list = modelsFor(providerID);
    return (
      list.find((model) => model.model_id === value) ??
      list.find((model) => (model.model_id || '').toLowerCase() === value.toLowerCase()) ??
      null
    );
  }
  function isManualModel(target) {
    const value = (target.model || '').trim();
    if (!value) return false;
    if (catalogModel(target.provider_id, value)) return false;
    // An unchanged catalog-backed target stays catalog-backed even if the list did not load.
    return !(target.original_model_id && target.original_model_text === value);
  }
  function suggestModels(providerID, text) {
    const needle = (text || '').trim().toLowerCase();
    const list = modelsFor(providerID);
    const matched = needle
      ? list.filter(
          (model) =>
            (model.model_id || '').toLowerCase().includes(needle) ||
            (model.display_name || '').toLowerCase().includes(needle)
        )
      : list;
    return matched.slice(0, 50);
  }

  let openModelIndex = $state(-1);
  let activeModelIndex = $state(-1);

  function closeSuggestions() {
    openModelIndex = -1;
    activeModelIndex = -1;
  }
  function pickModel(index, modelID) {
    updateTarget(index, { model: modelID });
    closeSuggestions();
  }
  function onModelKeydown(event, index) {
    const target = form.targets[index];
    const suggestions = suggestModels(target.provider_id, target.model);
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      if (!suggestions.length) return;
      const step = event.key === 'ArrowDown' ? 1 : -1;
      const base = openModelIndex === index ? activeModelIndex : -1;
      activeModelIndex = (base + step + suggestions.length) % suggestions.length;
      openModelIndex = index;
    } else if (event.key === 'Enter') {
      if (openModelIndex === index && suggestions[activeModelIndex]) {
        event.preventDefault();
        pickModel(index, suggestions[activeModelIndex].model_id);
      }
    } else if (event.key === 'Escape' && openModelIndex === index) {
      event.preventDefault();
      event.stopPropagation();
      closeSuggestions();
    }
  }
  function onModelBlur(event) {
    if (!event.currentTarget.contains(event.relatedTarget)) closeSuggestions();
  }

  async function onProviderChange(index) {
    updateTarget(index, { model: '', original_model_id: '', original_model_text: '' });
    const target = form.targets[index];
    const list = await ensureModels(target.provider_id);
    if (!list.length) return;
    updateTarget(index, { model: list[0].model_id });
  }

  async function save() {
    if (!form.name.trim()) return toast.error(t('routing.toast.nameRequired'));
    if (!form.targets.length) return toast.error(t('routing.toast.targetRequired'));
    if (form.targets.some((target) => !target.provider_id || !(target.model || '').trim())) {
      return toast.error(t('routing.toast.targetIncomplete'));
    }
    saving = true;
    try {
      const priority =
        form.priority === null || form.priority === '' ? null : Number(form.priority);
      if (priority !== null && !Number.isInteger(priority)) {
        saving = false;
        return toast.error(t('routing.toast.priorityInvalid'));
      }
      const payload = {
        ...form,
        priority,
        targets: form.targets.map((target) => {
          const text = target.model.trim();
          const catalog = catalogModel(target.provider_id, text);
          // Unchanged text of a catalog-backed target keeps its link even when the
          // provider's model list could not be loaded (otherwise it would degrade to manual).
          const keepOriginal =
            !catalog &&
            target.original_model_id &&
            target.original_model_text === text;
          return {
            id: target.id,
            role: target.role,
            provider_id: target.provider_id,
            provider_model_id: catalog ? catalog.id : keepOriginal ? target.original_model_id : '',
            upstream_model: catalog ? '' : keepOriginal ? '' : text,
            weight: target.weight,
            priority: target.priority,
            enabled: target.enabled
          };
        })
      };
      if (editingId) {
        await api(`/api/admin/routings/${editingId}`, { method: 'PUT', body: JSON.stringify(payload) });
      } else {
        await api('/api/admin/routings', { method: 'POST', body: JSON.stringify(payload) });
      }
      toast.success(editingId ? t('routing.toast.updated') : t('routing.toast.created'));
      modalOpen = false;
      await load();
    } catch (e) {
      toast.error(e.message);
    } finally {
      saving = false;
    }
  }

  async function remove() {
    deleting = true;
    try {
      await api(`/api/admin/routings/${deleteTarget.id}`, { method: 'DELETE' });
      toast.success(t('routing.toast.deleted'));
      deleteTarget = null;
      await load();
    } catch (e) {
      toast.error(e.message);
    } finally {
      deleting = false;
    }
  }

  onMount(load);
</script>

<svelte:head>
  <title>{t('routing.title')}</title>
</svelte:head>

<PageHeader title={t('routing.heading')} description={t('routing.description')}>
  <Button onclick={openCreate} disabled={!providers.length}>
    <PlusIcon />
    {t('routing.action.create')}
  </Button>
</PageHeader>

{#if !providers.length && !loading}
  <Alert>
    <TriangleAlertIcon />
    <AlertDescription>
      {t('routing.setup.before')}
      <a href="/providers" class="font-medium underline underline-offset-2"
        >{t('routing.setup.link')}</a
      >
      {t('routing.setup.after')}
    </AlertDescription>
  </Alert>
{/if}
{#if error}
  <Alert variant="destructive">
    <TriangleAlertIcon />
    <AlertDescription>{error}</AlertDescription>
  </Alert>
{/if}

{#if loading}
  <div class="space-y-2.5">
    {#each Array(2) as _, i (i)}
      <Skeleton class="h-[184px] w-full rounded-lg" />
    {/each}
  </div>
{:else if !routings.length}
  <Card.Root>
    <Card.Content>
      <Empty.Root class="py-10">
        <Empty.Header>
          <Empty.Media variant="icon"><RouteIcon /></Empty.Media>
          <Empty.Title>{t('routing.empty.title')}</Empty.Title>
          <Empty.Description>
            {t('routing.empty.description')}
          </Empty.Description>
        </Empty.Header>
        <Empty.Content>
          <Button variant="outline" onclick={openCreate} disabled={!providers.length}>
            <PlusIcon />
            {t('routing.action.createEmpty')}
          </Button>
        </Empty.Content>
      </Empty.Root>
    </Card.Content>
  </Card.Root>
{:else}
  <section class="space-y-2.5">
    {#each routings as routing (routing.id)}
      <Card.Root class="gap-2">
        <Card.Header>
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0 space-y-1.5">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="text-sm font-semibold tracking-tight">{routing.name}</span>
                <StatusBadge tone={routing.enabled ? 'success' : 'neutral'} dot>
                  {routing.enabled ? t('routing.state.enabled') : t('routing.state.disabled')}
                </StatusBadge>
                <StatusBadge tone="neutral">
                  {t('routing.card.targets', { count: routing.targets.length })}
                </StatusBadge>
                <StatusBadge tone="info">
                  {t('routing.card.priority', { value: routing.priority ?? 0 })}
                </StatusBadge>
              </div>
              <div class="truncate text-[11px]">
                {#if routing.rules}
                  <span class="font-mono text-muted-foreground" title={routing.rules}>
                    {routing.rules}
                  </span>
                {:else}
                  <span class="text-muted-foreground">{t('routing.card.matchAll')}</span>
                {/if}
              </div>
              {#if routing.description}
                <div class="text-[11px] text-muted-foreground">{routing.description}</div>
              {/if}
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <Button variant="outline" size="sm" onclick={() => openEdit(routing)}>
                <PencilIcon />
                {t('common.action.edit')}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                class="text-destructive hover:bg-destructive/10 hover:text-destructive"
                onclick={() => (deleteTarget = routing)}
              >
                <Trash2Icon />
                {t('common.action.delete')}
              </Button>
            </div>
          </div>
        </Card.Header>

        <Card.Content>
          <div class="overflow-x-auto">
            <div class="min-w-[560px] overflow-hidden rounded-lg border">
              <div
                class="grid grid-cols-[70px_minmax(200px,1.6fr)_60px_minmax(160px,1fr)] gap-2 bg-muted/50 px-2.5 py-1.5 text-[10px] font-medium uppercase tracking-wide text-muted-foreground"
              >
                <span>{t('routing.column.role')}</span>
                <span>{t('routing.column.providerUpstream')}</span>
                <span class="text-right">{t('routing.column.weight')}</span>
                <span>{t('routing.column.health')}</span>
              </div>
              {#each routing.targets as target, index (target.id ?? index)}
                <div
                  class="grid grid-cols-[70px_minmax(200px,1.6fr)_60px_minmax(160px,1fr)] items-center gap-2 border-t px-2.5 py-1.5 text-[11px]"
                  class:opacity-60={!target.enabled}
                >
                  <div>
                    <StatusBadge tone={target.role === 'fallback' ? 'warning' : 'primary'}>
                      {labelOf(targetRoleItems, target.role)}
                    </StatusBadge>
                  </div>
                  <div class="min-w-0">
                    <div class="truncate font-medium">{target.provider_name}</div>
                    <div class="truncate font-mono text-[10px] text-muted-foreground">
                      {target.upstream_model}
                    </div>
                  </div>
                  <div class="text-right font-mono tabular-nums">
                    {target.role === 'fallback' ? '—' : target.weight}
                  </div>
                  <div class="min-w-0 space-y-0.5">
                    {#if target.role === 'fallback'}
                      <StatusBadge tone="neutral">{t('routing.target.fallbackOnly')}</StatusBadge>
                    {:else if target.health?.healthy}
                      <StatusBadge tone="success" dot>{t('routing.health.healthy')}</StatusBadge>
                    {:else}
                      <StatusBadge tone="danger" dot>{t('routing.health.unhealthy')}</StatusBadge>
                    {/if}
                    {#if target.health?.checked_at}
                      <div class="truncate text-[10px] text-muted-foreground">
                        {fmtLatency(target.health.latency_ms)} · {fmtTime(target.health.checked_at)}
                      </div>
                    {/if}
                    {#if target.health && !target.health.healthy && target.health.error}
                      <div
                        class="truncate text-[10px] text-destructive"
                        title={target.health.error}
                      >
                        {target.health.error}
                      </div>
                    {/if}
                  </div>
                </div>
              {/each}
            </div>
          </div>
        </Card.Content>
      </Card.Root>
    {/each}
  </section>
{/if}

<Dialog.Root bind:open={modalOpen}>
  <Dialog.Content class="max-h-[88vh] overflow-y-auto sm:max-w-4xl">
    <Dialog.Header>
      <Dialog.Title>
        {editingId ? t('routing.dialog.editTitle') : t('routing.dialog.createTitle')}
      </Dialog.Title>
      <Dialog.Description>
        {t('routing.dialog.description')}
      </Dialog.Description>
    </Dialog.Header>

    <div class="flex items-center justify-between gap-2 rounded-lg border px-3 py-2">
      <div class="space-y-0.5">
        <div class="text-xs font-medium">{t('routing.dialog.enabledLabel')}</div>
        <div class="text-[10.5px] text-muted-foreground">
          {t('routing.dialog.enabledHint')}
        </div>
      </div>
      <Switch bind:checked={form.enabled} />
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div class="grid gap-1.5">
        <Label for="r-name">
          {t('routing.form.name')}
          <span class="text-[10px] font-normal text-muted-foreground"
            >{t('routing.form.nameHint')}</span
          >
        </Label>
        <Input id="r-name" bind:value={form.name} placeholder="gpt-4o-lb" />
      </div>
      <div class="grid gap-1.5">
        <Label for="r-priority">
          {t('routing.form.priority')}
          <span class="text-[10px] font-normal text-muted-foreground"
            >{t('routing.form.priorityHint')}</span
          >
        </Label>
        <Input
          id="r-priority"
          type="number"
          step="1"
          bind:value={form.priority}
          placeholder={String(form.rules?.trim().length ?? 0)}
        />
      </div>
    </div>

    <div class="grid gap-1.5">
      <Label for="r-description">
        {t('routing.form.description')}
        <span class="text-[10px] font-normal text-muted-foreground"
          >{t('routing.form.descriptionHint')}</span
        >
      </Label>
      <Input
        id="r-description"
        bind:value={form.description}
        placeholder={t('routing.form.descriptionPlaceholder')}
      />
    </div>

    <div class="grid gap-1.5">
      <Label for="r-rules">
        {t('routing.form.rules')}
        <span class="text-[10px] font-normal text-muted-foreground"
          >{t('routing.form.rulesHint')}</span
        >
      </Label>
      <CelEditor id="r-rules" bind:value={form.rules} placeholder={'model == "gpt-4o"'} />
      <p class="text-[10.5px] text-muted-foreground">{t('routing.form.rulesVars')}</p>
    </div>

    <Separator />

    <div class="space-y-2">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h3 class="text-xs font-semibold">{t('routing.targets.title')}</h3>
        <div class="flex items-center gap-1.5">
          <Button variant="outline" size="sm" onclick={() => addTarget('lb')}>
            <PlusIcon />
            LB
          </Button>
          <Button variant="outline" size="sm" onclick={() => addTarget('fallback')}>
            <PlusIcon />
            Fallback
          </Button>
        </div>
      </div>

      {#each form.targets as target, index (index)}
        {@const suggestions = suggestModels(target.provider_id, target.model)}
        {@const manual = isManualModel(target)}
        <div class="space-y-2 rounded-lg border bg-muted/30 p-2.5">
          <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-[110px_1fr_1.3fr_90px_32px]">
            <div class="grid gap-1">
              <Label for={`t-role-${index}`} class="text-[10px] text-muted-foreground"
                >{t('routing.target.role')}</Label
              >
              <Select.Root type="single" bind:value={target.role} items={targetRoleItems}>
                <Select.Trigger class="w-full" id={`t-role-${index}`}>
                  <Select.Value placeholder={targetRoleItems[0]?.label} />
                </Select.Trigger>
                <Select.Content>
                  {#each targetRoleItems as option (option.value)}
                    <Select.Item value={option.value} label={option.label}>
                      {option.label}
                    </Select.Item>
                  {/each}
                </Select.Content>
              </Select.Root>
            </div>
            <div class="grid gap-1">
              <Label for={`t-provider-${index}`} class="text-[10px] text-muted-foreground">
                {t('routing.target.provider')}
              </Label>
              <Select.Root
                type="single"
                bind:value={target.provider_id}
                items={providerItems}
                onValueChange={() => onProviderChange(index)}
              >
                <Select.Trigger class="w-full" id={`t-provider-${index}`}>
                  <Select.Value placeholder={t('routing.target.selectProvider')} />
                </Select.Trigger>
                <Select.Content>
                  {#each providerItems as option (option.value)}
                    <Select.Item value={option.value} label={option.label}>
                      {option.label}
                    </Select.Item>
                  {/each}
                </Select.Content>
              </Select.Root>
            </div>
            <div class="grid gap-1">
              <Label for={`t-model-${index}`} class="text-[10px] text-muted-foreground"
                >{t('routing.target.model')}</Label
              >
              <div onfocusout={onModelBlur}>
                <Input
                  id={`t-model-${index}`}
                  bind:value={target.model}
                  placeholder={t('routing.target.modelPlaceholder')}
                  autocomplete="off"
                  spellcheck="false"
                  class="font-mono text-[11px]"
                  role="combobox"
                  aria-autocomplete="list"
                  aria-expanded={openModelIndex === index}
                  aria-controls={`t-model-list-${index}`}
                  aria-activedescendant={openModelIndex === index && activeModelIndex >= 0
                    ? `t-model-option-${index}-${activeModelIndex}`
                    : undefined}
                  oninput={() => (openModelIndex = index)}
                  onfocus={() => (openModelIndex = index)}
                  onkeydown={(event) => onModelKeydown(event, index)}
                />
                {#if openModelIndex === index && suggestions.length}
                  <div
                    id={`t-model-list-${index}`}
                    role="listbox"
                    class="mt-1 max-h-44 overflow-y-auto rounded-md border bg-popover p-1 text-popover-foreground shadow-sm"
                  >
                    {#each suggestions as suggestion, suggestionIndex (suggestion.id)}
                      <button
                        type="button"
                        id={`t-model-option-${index}-${suggestionIndex}`}
                        role="option"
                        aria-selected={suggestionIndex === activeModelIndex}
                        tabindex="-1"
                        class="flex w-full items-baseline justify-between gap-2 rounded-sm px-2 py-1 text-left text-[11px] hover:bg-accent hover:text-accent-foreground data-[active=true]:bg-accent data-[active=true]:text-accent-foreground"
                        data-active={suggestionIndex === activeModelIndex}
                        onmousedown={(event) => event.preventDefault()}
                        onclick={() => pickModel(index, suggestion.model_id)}
                      >
                        <span class="truncate font-mono">{suggestion.model_id}</span>
                        {#if suggestion.display_name && suggestion.display_name !== suggestion.model_id}
                          <span class="shrink-0 truncate text-[10px] text-muted-foreground"
                            >{suggestion.display_name}</span
                          >
                        {/if}
                      </button>
                    {/each}
                  </div>
                {/if}
              </div>
              {#if manual}
                <span
                  class="inline-flex w-fit items-center rounded-full border border-amber-500/40 bg-amber-500/10 px-1.5 py-px text-[10px] text-amber-700 dark:text-amber-400"
                  title={t('routing.target.manualModel')}
                >
                  {t('routing.target.manualModelShort')}
                </span>
              {/if}
            </div>
            <div class="grid gap-1">
              <Label for={`t-weight-${index}`} class="text-[10px] text-muted-foreground"
                >{t('routing.target.weight')}</Label
              >
              <Input id={`t-weight-${index}`} type="number" min="1" bind:value={target.weight} />
            </div>
            <div class="flex items-end justify-end">
              <Button
                variant="ghost"
                size="xs"
                class="text-destructive hover:bg-destructive/10 hover:text-destructive"
                onclick={() => removeTarget(index)}
                aria-label={t('routing.target.deleteAria')}
              >
                <Trash2Icon />
              </Button>
            </div>
          </div>

          {#if target.provider_id && !modelsFor(target.provider_id).length}
            <div class="text-[10px] text-amber-600 dark:text-amber-400">
              {t('routing.target.noModels')}
            </div>
          {/if}
        </div>
      {/each}
    </div>

    <Dialog.Footer>
      <Button variant="outline" onclick={() => (modalOpen = false)} disabled={saving}
        >{t('common.action.cancel')}</Button
      >
      <Button onclick={save} disabled={saving}>
        {#if saving}
          <Spinner class="size-3.5" />
          {t('common.state.saving')}
        {:else}
          <CheckIcon />
          {t('common.action.save')}
        {/if}
      </Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>

<ConfirmDialog
  bind:open={() => !!deleteTarget, (value) => !value && (deleteTarget = null)}
  title={t('routing.delete.title')}
  description={t('routing.delete.description', {
    name: deleteTarget?.name || ''
  })}
  busy={deleting}
  onconfirm={remove}
/>