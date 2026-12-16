<script>
  import { t } from '$lib/i18n/index.svelte.js';
  import PageHeader from '$lib/components/app/page-header.svelte';

  let { children } = $props();
</script>

<PageHeader title={t('settings.heading')} description={t('settings.description')} />

<div class="min-w-0">
  {@render children?.()}
</div>
