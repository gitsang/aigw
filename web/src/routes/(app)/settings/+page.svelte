<script>
  import { onMount } from 'svelte';
  import { api, apiDownload } from '$lib/api';
  import { toast } from 'svelte-sonner';

  import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';
  import SettingsIcon from '@lucide/svelte/icons/settings';
  import LayersIcon from '@lucide/svelte/icons/layers';
  import DatabaseBackupIcon from '@lucide/svelte/icons/database-backup';
  import DownloadIcon from '@lucide/svelte/icons/download';
  import UploadIcon from '@lucide/svelte/icons/upload';
  import FileJsonIcon from '@lucide/svelte/icons/file-json';

  import * as Card from '$lib/components/ui/card/index.js';
  import { Button } from '$lib/components/ui/button/index.js';
  import { Input } from '$lib/components/ui/input/index.js';
  import { Switch } from '$lib/components/ui/switch/index.js';
  import { Skeleton } from '$lib/components/ui/skeleton/index.js';
  import { Alert, AlertDescription } from '$lib/components/ui/alert/index.js';
  import { Separator } from '$lib/components/ui/separator/index.js';
  import { Spinner } from '$lib/components/ui/spinner/index.js';

  import PageHeader from '$lib/components/app/page-header.svelte';
  import StatusBadge from '$lib/components/app/status-badge.svelte';
  import ConfirmDialog from '$lib/components/app/confirm-dialog.svelte';
  import { t } from '$lib/i18n/index.svelte.js';

  let settings = $state({ auto_model_match: false });
  let loading = $state(true);
  let saving = $state(false);
  let error = $state('');

  let exporting = $state(false);
  let importing = $state(false);
  let backupError = $state('');
  let fileInput = $state(null);
  let selectedName = $state('');
  let backupDoc = $state(null);
  let confirmOpen = $state(false);

  const backupSummary = $derived(backupDoc ? summarize(backupDoc) : null);

  function summarize(doc) {
    const list = (v) => (Array.isArray(v) ? v : []);
    const routings = list(doc.routings);
    return {
      exportedAt: typeof doc.exported_at === 'string' ? doc.exported_at : '',
      hasSettings: !!doc.settings,
      autoModelMatch: !!doc.settings?.auto_model_match,
      providers: list(doc.providers).length,
      models: list(doc.provider_models).length,
      routings: routings.length,
      targets: routings.reduce((n, r) => n + list(r?.targets).length, 0),
      keys: list(doc.api_keys).length
    };
  }

  async function load() {
    loading = true;
    error = '';
    try {
      settings = await api('/api/admin/settings');
    } catch (e) {
      error = e.message;
    } finally {
      loading = false;
    }
  }

  async function toggleAutoModelMatch(next) {
    if (saving) return;
    const previous = settings.auto_model_match;
    settings = { ...settings, auto_model_match: next };
    saving = true;
    try {
      settings = await api('/api/admin/settings', {
        method: 'PUT',
        body: JSON.stringify(settings)
      });
      toast.success(next ? t('settings.autoMatch.enabledToast') : t('settings.autoMatch.disabledToast'));
    } catch (e) {
      settings = { ...settings, auto_model_match: previous };
      toast.error(e.message);
    } finally {
      saving = false;
    }
  }

  function stamp(date = new Date()) {
    const pad = (n) => String(n).padStart(2, '0');
    return `${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}-${pad(
      date.getHours()
    )}${pad(date.getMinutes())}${pad(date.getSeconds())}`;
  }

  async function exportBackup() {
    if (exporting || importing) return;
    exporting = true;
    backupError = '';
    try {
      const res = await apiDownload('/api/admin/backup');
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = url;
      anchor.download = `aigw-backup-${stamp()}.json`;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      URL.revokeObjectURL(url);
      toast.success(t('settings.backup.export.success'));
    } catch (e) {
      backupError = e.message;
      toast.error(e.message);
    } finally {
      exporting = false;
    }
  }

  function resetSelection() {
    backupDoc = null;
    selectedName = '';
    if (fileInput) fileInput.value = '';
  }

  async function onFileSelected(event) {
    backupError = '';
    backupDoc = null;
    selectedName = '';
    const input = event.currentTarget;
    const file = input?.files?.[0] || null;
    if (!file) return;
    try {
      const doc = JSON.parse(await file.text());
      if (doc?.format !== 'aigw.backup') {
        throw new Error(t('settings.backup.import.formatError'));
      }
      if (doc.version !== 1) {
        throw new Error(t('settings.backup.import.versionError', { version: doc.version }));
      }
      backupDoc = doc;
      selectedName = file.name;
    } catch (e) {
      backupError =
        e instanceof SyntaxError ? t('settings.backup.import.parseError') : e.message;
      if (input) input.value = '';
    }
  }

  function requestImport() {
    if (!backupDoc || importing) return;
    confirmOpen = true;
  }

  async function runImport() {
    if (!backupDoc || importing) return;
    importing = true;
    backupError = '';
    try {
      const result = await api('/api/admin/backup', {
        method: 'POST',
        body: JSON.stringify(backupDoc)
      });
      toast.success(
        t('settings.backup.import.success', {
          providers: result.providers ?? 0,
          models: result.provider_models ?? 0,
          routings: result.routings ?? 0,
          targets: result.routing_targets ?? 0,
          keys: result.api_keys ?? 0
        })
      );
      confirmOpen = false;
      resetSelection();
      await load();
    } catch (e) {
      backupError = e.message;
      confirmOpen = false;
      resetSelection();
    } finally {
      importing = false;
    }
  }

  onMount(load);
</script>

<svelte:head>
  <title>{t('settings.title')}</title>
</svelte:head>

<PageHeader
  title={t('settings.heading')}
  description={t('settings.description')}
/>

{#if error}
  <Alert variant="destructive">
    <TriangleAlertIcon />
    <AlertDescription>{error}</AlertDescription>
  </Alert>
{/if}

{#if loading}
  <Skeleton class="h-48 w-full rounded-lg" />
{:else}
  <div class="space-y-4">
    <Card.Root class="gap-0">
      <Card.Header class="border-b">
        <div class="flex items-center gap-1.5">
          <SettingsIcon class="size-3.5 text-muted-foreground" />
          <Card.Title class="text-sm">{t('settings.autoMatch.title')}</Card.Title>
        </div>
        <Card.Description class="text-[11px]">
          {t('settings.autoMatch.description')}
        </Card.Description>
      </Card.Header>
      <Card.Content class="space-y-3 pt-3">
        <div class="flex flex-wrap items-start justify-between gap-3 rounded-lg border p-3">
          <div class="min-w-0 space-y-1">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="text-xs font-medium">{t('settings.autoMatch.label')}</span>
              <StatusBadge tone={settings.auto_model_match ? 'success' : 'neutral'} dot>
                {settings.auto_model_match ? t('settings.autoMatch.on') : t('settings.autoMatch.off')}
              </StatusBadge>
              {#if saving}
                <Spinner class="size-3" />
              {/if}
            </div>
            <p class="max-w-2xl text-[11px] leading-relaxed text-muted-foreground">
              {t('settings.autoMatch.body')}
            </p>
          </div>
          <Switch
            checked={settings.auto_model_match}
            onCheckedChange={toggleAutoModelMatch}
            disabled={saving}
            aria-label={t('settings.autoMatch.label')}
          />
        </div>

        <Separator />

        <Alert>
          <LayersIcon />
          <AlertDescription>
            {t('settings.note')}<span class="font-mono">routing_name</span>{t(
              'settings.noteKey'
            )}<span class="font-mono">auto-match</span>{t('settings.noteTail')}
          </AlertDescription>
        </Alert>
      </Card.Content>
      <Card.Footer class="justify-end border-t">
        <Button variant="outline" size="sm" onclick={load} disabled={loading || saving}>
          {t('common.action.reload')}
        </Button>
      </Card.Footer>
    </Card.Root>

    <Card.Root class="gap-0">
      <Card.Header class="border-b">
        <div class="flex items-center gap-1.5">
          <DatabaseBackupIcon class="size-3.5 text-muted-foreground" />
          <Card.Title class="text-sm">{t('settings.backup.title')}</Card.Title>
        </div>
        <Card.Description class="text-[11px]">
          {t('settings.backup.description')}
        </Card.Description>
      </Card.Header>
      <Card.Content class="space-y-3 pt-3">
        {#if backupError}
          <Alert variant="destructive">
            <TriangleAlertIcon />
            <AlertDescription>{backupError}</AlertDescription>
          </Alert>
        {/if}

        <div class="flex flex-wrap items-start justify-between gap-3 rounded-lg border p-3">
          <div class="min-w-0 space-y-1">
            <span class="text-xs font-medium">{t('settings.backup.export.label')}</span>
            <p class="max-w-2xl text-[11px] leading-relaxed text-muted-foreground">
              {t('settings.backup.export.body')}
            </p>
          </div>
          <Button
            variant="outline"
            size="sm"
            onclick={exportBackup}
            disabled={exporting || importing}
          >
            {#if exporting}
              <Spinner class="size-3.5" />
              {t('settings.backup.export.busy')}
            {:else}
              <DownloadIcon />
              {t('settings.backup.export.action')}
            {/if}
          </Button>
        </div>

        <div class="space-y-2 rounded-lg border p-3">
          <div class="min-w-0 space-y-1">
            <span class="text-xs font-medium">{t('settings.backup.import.label')}</span>
            <p class="max-w-2xl text-[11px] leading-relaxed text-muted-foreground">
              {t('settings.backup.import.body')}
            </p>
          </div>
          <Input
            bind:ref={fileInput}
            type="file"
            accept="application/json,.json"
            class="h-8 max-w-md py-1 text-[11px]"
            disabled={importing}
            onchange={onFileSelected}
            aria-label={t('settings.backup.import.label')}
          />
          {#if selectedName && backupSummary}
            <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
              <FileJsonIcon class="size-3.5 text-muted-foreground" />
              <span class="font-mono">{selectedName}</span>
              <StatusBadge tone="neutral">
                {t('settings.backup.import.countProviders')}: {backupSummary.providers}
              </StatusBadge>
              <StatusBadge tone="neutral">
                {t('settings.backup.import.countModels')}: {backupSummary.models}
              </StatusBadge>
              <StatusBadge tone="neutral">
                {t('settings.backup.import.countRoutings')}: {backupSummary.routings}
              </StatusBadge>
              <StatusBadge tone="neutral">
                {t('settings.backup.import.countTargets')}: {backupSummary.targets}
              </StatusBadge>
              <StatusBadge tone="neutral">
                {t('settings.backup.import.countKeys')}: {backupSummary.keys}
              </StatusBadge>
              {#if backupSummary.hasSettings}
                <StatusBadge tone="neutral">
                  {t('settings.backup.import.countSettings')}:
                  {backupSummary.autoModelMatch
                    ? t('settings.backup.import.settingsOn')
                    : t('settings.backup.import.settingsOff')}
                </StatusBadge>
              {/if}
              {#if backupSummary.exportedAt}
                <span class="text-muted-foreground">
                  {t('settings.backup.import.exportedAt')}:
                  {backupSummary.exportedAt}
                </span>
              {/if}
            </div>
          {/if}
          <div class="flex items-center gap-2">
            <Button
              variant="destructive"
              size="sm"
              onclick={requestImport}
              disabled={!backupDoc || importing || exporting}
            >
              {#if importing}
                <Spinner class="size-3.5" />
                {t('settings.backup.import.busy')}
              {:else}
                <UploadIcon />
                {t('settings.backup.import.action')}
              {/if}
            </Button>
            {#if selectedName}
              <Button
                variant="ghost"
                size="sm"
                onclick={resetSelection}
                disabled={importing}
              >
                {t('settings.backup.import.clear')}
              </Button>
            {/if}
          </div>
        </div>

        <Alert variant="destructive">
          <TriangleAlertIcon />
          <AlertDescription>
            {t('settings.backup.warning')}
          </AlertDescription>
        </Alert>
      </Card.Content>
    </Card.Root>
  </div>
{/if}

<ConfirmDialog
  bind:open={confirmOpen}
  title={t('settings.backup.confirm.title')}
  description={backupSummary
    ? t('settings.backup.confirm.description', {
        providers: backupSummary.providers,
        models: backupSummary.models,
        routings: backupSummary.routings,
        targets: backupSummary.targets,
        keys: backupSummary.keys
      })
    : t('settings.backup.confirm.descriptionFallback')}
  confirmText={t('settings.backup.confirm.confirmText')}
  busy={importing}
  onconfirm={runImport}
/>
