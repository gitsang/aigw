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

  const blankTarget = (role = 'lb') => ({
    role,
    provider_id: '',
    provider_model_id: '',
    upstream_model: '',
    weight: 50,
    priority: 0,
    enabled: true
  });
  const blankRouting = () => ({
    name: '',
    description: '',
    rules: '',
    // null = let the backend default it to len(rules); a number is an explicit
    // override. Higher priority matches first.
    priority: null,
    enabled: true,
    targets: [blankTarget('lb'), blankTarget('fallback')]
  });

  /* Select options are defined once per select and reused for the closed
   * trigger (`items`), the option list and the read-only card badges, so the
   * three can never drift apart. The two target roles are protocol jargon and
   * keep a literal label in every locale. */
  const targetRoleOptions = [
    { value: 'lb', label: 'LB' },
    { value: 'fallback', label: 'Fallback' }
  ];

  const targetRoleItems = $derived(
    targetRoleOptions.map((option) => ({ value: option.value, label: option.label }))
  );

  /** Label of a raw backend value for read-only badges; unknown values fall
   * back to the raw value so data written by an older backend stays visible. */
  const labelOf = (items, value) => items.find((item) => item.value === value)?.label ?? value;

  let routings = $state([]);
  let providers = $state([]);
  let providerModels = $state({});
  let loading = $state(true);
  let error = $state('');

  /** Provider options for the target selects, derived from the loaded provider
   * list so a closed trigger resolves the name from data. */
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
      form.targets[0].provider_model_id = providerModels[providers[0].id]?.[0]?.id || '';
      if (providers[1]) {
        form.targets[1].provider_id = providers[1].id;
        form.targets[1].provider_model_id = providerModels[providers[1].id]?.[0]?.id || '';
      }
    }
    modalOpen = true;
  }

  async function openEdit(routing) {
    editingId = routing.id;
    form = {
      name: routing.name,
      description: routing.description || '',
      rules: routing.rules || '',
      priority: routing.priority ?? null,
      enabled: routing.enabled,
      targets: routing.targets.map((target) => ({
        id: target.id,
        role: target.role,
        provider_id: target.provider_id,
        provider_model_id: target.provider_model_id || '',
        upstream_model: target.upstream_model,
        weight: target.weight,
        priority: target.priority,
        enabled: target.enabled
      }))
    };
    for (const target of form.targets) {
      if (target.provider_id) await ensureModels(target.provider_id);
    }
    modalOpen = true;
  }

  async function addTarget(role) {
    const target = blankTarget(role);
    if (providers.length) {
      target.provider_id = providers[0].id;
      const list = await ensureModels(target.provider_id);
      target.provider_model_id = list[0]?.id || '';
    }
    form.targets = [...form.targets, target];
  }

  function removeTarget(index) {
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
  async function onProviderChange(index) {
    updateTarget(index, { provider_model_id: '', upstream_model: '' });
    const target = form.targets[index];
    const list = await ensureModels(target.provider_id);
    const next = { ...form.targets[index] };
    if (list.length) next.provider_model_id = list[0].id;
    updateTarget(index, next);
  }

  async function save() {
    if (!form.name.trim()) return toast.error(t('routing.toast.nameRequired'));
    if (!form.targets.length) return toast.error(t('routing.toast.targetRequired'));
    if (form.targets.some((target) => !target.provider_id || !target.provider_model_id)) {
      return toast.error(t('routing.toast.targetIncomplete'));
    }
    saving = true;
    try {
      // An empty priority input stays null so the backend applies len(rules).
      const priority =
        form.priority === null || form.priority === '' ? null : Number(form.priority);
      if (priority !== null && !Number.isInteger(priority)) {
        saving = false;
        return toast.error(t('routing.toast.priorityInvalid'));
      }
      const payload = {
        ...form,
        priority,
        targets: form.targets.map((target) => ({ ...target }))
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
    </div>

    <div class="grid gap-1.5">
      <Label for="r-rules">
        {t('routing.form.rules')}
        <span class="text-[10px] font-normal text-muted-foreground"
          >{t('routing.form.rulesHint')}</span
        >
      </Label>
      <Input
        id="r-rules"
        class="font-mono"
        bind:value={form.rules}
        placeholder={'model == "gpt-4o"'}
      />
      <div class="space-y-0.5 text-[10.5px] leading-relaxed text-muted-foreground">
        <p>{t('routing.form.rulesVars')}</p>
        <ul class="space-y-0.5 pl-3">
          <li>
            <code class="rounded bg-muted px-1 font-mono text-[10px]">provider</code>
            {t('routing.form.rulesVarProvider')}
          </li>
          <li>
            <code class="rounded bg-muted px-1 font-mono text-[10px]">model</code>
            {t('routing.form.rulesVarModel')}
          </li>
          <li>
            <code class="rounded bg-muted px-1 font-mono text-[10px]">api_schema</code>
            {t('routing.form.rulesVarApiSchema')}
          </li>
        </ul>
        <p>
          {t('routing.form.rulesExamples')}
          <code class="rounded bg-muted px-1 font-mono text-[10px]">model == "gpt-4o"</code>
          <code class="rounded bg-muted px-1 font-mono text-[10px]"
            >provider == "openai" && api_schema == "responses"</code
          >
        </p>
      </div>
    </div>

    <div class="grid gap-1.5 sm:max-w-xs">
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
      <p class="text-[10.5px] leading-relaxed text-muted-foreground">
        {t('routing.form.priorityHelp')}
      </p>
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
        {@const targetModelItems = modelsFor(target.provider_id).map((model) => ({
          value: model.id,
          label: model.model_id
        }))}
        <div class="space-y-2 rounded-lg border bg-muted/30 p-2.5">
          <div class="flex items-center justify-between gap-2">
            <StatusBadge tone={target.role === 'fallback' ? 'warning' : 'primary'}>
              {labelOf(targetRoleItems, target.role)}
            </StatusBadge>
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

          <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-[110px_1fr_1.3fr_90px]">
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
              <Select.Root
                type="single"
                bind:value={target.provider_model_id}
                items={targetModelItems}
              >
                <Select.Trigger class="w-full" id={`t-model-${index}`}>
                  <Select.Value placeholder={t('routing.target.selectModel')} />
                </Select.Trigger>
                <Select.Content>
                  {#each targetModelItems as option (option.value)}
                    <Select.Item value={option.value} label={option.label}>
                      {option.label}
                    </Select.Item>
                  {/each}
                </Select.Content>
              </Select.Root>
            </div>
            <div class="grid gap-1">
              <Label for={`t-weight-${index}`} class="text-[10px] text-muted-foreground"
                >{t('routing.target.weight')}</Label
              >
              <Input id={`t-weight-${index}`} type="number" min="1" bind:value={target.weight} />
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