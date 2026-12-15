<script>
  import { onMount } from 'svelte';
  import { api, fmtTime } from '$lib/api';
  import { toast } from 'svelte-sonner';

  import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
  import Trash2Icon from '@lucide/svelte/icons/trash-2';
  import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';
  import DatabaseZapIcon from '@lucide/svelte/icons/database-zap';

  import * as Card from '$lib/components/ui/card/index.js';
  import { Button } from '$lib/components/ui/button/index.js';
  import * as Table from '$lib/components/ui/table/index.js';
  import * as Empty from '$lib/components/ui/empty/index.js';
  import { Skeleton } from '$lib/components/ui/skeleton/index.js';
  import { Alert, AlertDescription } from '$lib/components/ui/alert/index.js';
  import { Spinner } from '$lib/components/ui/spinner/index.js';

  import PageHeader from '$lib/components/app/page-header.svelte';
  import StatusBadge from '$lib/components/app/status-badge.svelte';
  import ConfirmDialog from '$lib/components/app/confirm-dialog.svelte';
  import { t } from '$lib/i18n/index.svelte.js';

  const COLUMNS = 5;

  const STATUS_TONES = {
    success: 'success',
    failed: 'danger',
    running: 'info',
    pending: 'warning'
  };

  let tasks = $state([]);
  let info = $state(null);
  let loading = $state(true);
  let error = $state('');
  let deleteTarget = $state(null);
  let deleting = $state(false);

  function statusTone(status) {
    return STATUS_TONES[status] ?? 'neutral';
  }

  function statusLabel(status) {
    const key = `settings.migration.status.${status}`;
    const label = t(key);
    return label === key ? String(status ?? '') : label;
  }

  function canDelete(task) {
    return task?.status !== 'pending' && task?.status !== 'running';
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const [list, version] = await Promise.all([
        api('/api/admin/migrations'),
        api('/api/admin/migrations/version')
      ]);
      tasks = Array.isArray(list) ? list : [];
      info = version || null;
    } catch (e) {
      error = e.message;
    } finally {
      loading = false;
    }
  }

  function requestDelete(task) {
    if (!canDelete(task) || deleting) return;
    deleteTarget = task;
  }

  async function runDelete() {
    if (!deleteTarget || deleting) return;
    const task = deleteTarget;
    deleting = true;
    error = '';
    try {
      await api(`/api/admin/migrations/${encodeURIComponent(task.task_id)}`, {
        method: 'DELETE'
      });
      toast.success(t('settings.migration.delete.success', { id: task.task_id }));
      deleteTarget = null;
      await load();
    } catch (e) {
      error = e.message;
      toast.error(e.message);
      deleteTarget = null;
    } finally {
      deleting = false;
    }
  }

  onMount(load);
</script>

<svelte:head>
  <title>{t('settings.migration.pageTitle')}</title>
</svelte:head>

<PageHeader
  title={t('settings.migration.heading')}
  description={t('settings.migration.description')}
>
  <Button variant="outline" size="sm" onclick={load} disabled={loading}>
    <RefreshCwIcon class={loading ? 'animate-spin' : ''} />
    {t('common.action.refresh')}
  </Button>
</PageHeader>

{#if error}
  <Alert variant="destructive">
    <TriangleAlertIcon />
    <AlertDescription>{error}</AlertDescription>
  </Alert>
{/if}

<div class="flex flex-wrap items-center gap-x-4 gap-y-1.5 rounded-lg border px-3 py-2 text-[11px]">
  <div class="flex items-center gap-1.5">
    <span class="text-muted-foreground">{t('settings.migration.version.app')}</span>
    <span class="font-mono">{info?.version || '—'}</span>
  </div>
  <div class="flex items-center gap-1.5">
    <span class="text-muted-foreground">{t('settings.migration.version.schema')}</span>
    <span class="font-mono">{info?.schema || '—'}</span>
  </div>
  <div class="flex items-center gap-1.5">
    <span class="text-muted-foreground">{t('settings.migration.version.migratedAt')}</span>
    <span class="font-mono">{fmtTime(info?.migrated_at)}</span>
  </div>
  {#if info?.floor !== null && info?.floor !== undefined && info?.floor !== ''}
    <div class="flex items-center gap-1.5">
      <span class="text-muted-foreground">{t('settings.migration.version.floor')}</span>
      <span class="font-mono">{info.floor}</span>
    </div>
  {/if}
</div>

<Card.Root class="gap-0">
  <Card.Content class="px-0">
    <Table.Root>
      <Table.Header>
        <Table.Row>
          <Table.Head>{t('settings.migration.columns.taskId')}</Table.Head>
          <Table.Head>{t('settings.migration.columns.status')}</Table.Head>
          <Table.Head>{t('settings.migration.columns.version')}</Table.Head>
          <Table.Head>{t('settings.migration.columns.completedAt')}</Table.Head>
          <Table.Head class="text-right">{t('settings.migration.columns.action')}</Table.Head>
        </Table.Row>
      </Table.Header>
      <Table.Body>
        {#if loading && !tasks.length}
          {#each Array(5) as _, i (i)}
            <Table.Row>
              {#each Array(COLUMNS) as __, j (j)}
                <Table.Cell><Skeleton class="h-4 w-full" /></Table.Cell>
              {/each}
            </Table.Row>
          {/each}
        {:else if !tasks.length}
          <Table.Row class="hover:bg-transparent">
            <Table.Cell colspan={COLUMNS}>
              <Empty.Root class="border-0 py-10">
                <Empty.Header>
                  <Empty.Media variant="icon"><DatabaseZapIcon /></Empty.Media>
                  <Empty.Title>{t('settings.migration.empty.title')}</Empty.Title>
                  <Empty.Description>
                    {t('settings.migration.empty.description')}
                  </Empty.Description>
                </Empty.Header>
              </Empty.Root>
            </Table.Cell>
          </Table.Row>
        {:else}
          {#each tasks as task (task.task_id)}
            <Table.Row>
              <Table.Cell class="font-mono text-[11px]">{task.task_id}</Table.Cell>
              <Table.Cell>
                <StatusBadge tone={statusTone(task.status)} dot>
                  {statusLabel(task.status)}
                </StatusBadge>
              </Table.Cell>
              <Table.Cell class="font-mono text-[11px] text-muted-foreground">
                {task.version || '—'}
              </Table.Cell>
              <Table.Cell class="font-mono text-[11px] text-muted-foreground">
                {fmtTime(task.completed_at)}
              </Table.Cell>
              <Table.Cell class="text-right">
                <Button
                  variant="ghost"
                  size="sm"
                  onclick={() => requestDelete(task)}
                  disabled={!canDelete(task) || deleting}
                  aria-label={t('settings.migration.delete.aria')}
                >
                  {#if deleting && deleteTarget?.task_id === task.task_id}
                    <Spinner class="size-3.5" />
                  {:else}
                    <Trash2Icon />
                  {/if}
                  {t('settings.migration.delete.action')}
                </Button>
              </Table.Cell>
            </Table.Row>
          {/each}
        {/if}
      </Table.Body>
    </Table.Root>
  </Card.Content>
</Card.Root>

<ConfirmDialog
  bind:open={() => !!deleteTarget, (value) => !value && (deleteTarget = null)}
  title={t('settings.migration.delete.title')}
  description={t('settings.migration.delete.description', {
    id: deleteTarget?.task_id || ''
  })}
  confirmText={t('settings.migration.delete.confirmText')}
  busy={deleting}
  onconfirm={runDelete}
/>
