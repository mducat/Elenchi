<script lang="ts">
	// Invitation link: /groups/join/<code> joins the group, then opens it.
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { t } from '$lib/i18n.svelte';

	let error = $state('');
	$effect(() => {
		if (!session.handle) return;
		api.joinGroup((page.params as Record<string, string>).code)
			.then((g) => goto(`/groups/${g.id}`, { replaceState: true }))
			.catch((e) => (error = errorMessage(e)));
	});
</script>

<h1>{t('groups.joining')}</h1>
{#if !session.handle && session.mode !== 'unknown'}
	<p class="muted">{t('groups.signIn')}</p>
{:else if error}
	<p class="error" role="alert">{error}</p>
	<p><a href="/groups">← {t('groups.title')}</a></p>
{:else}
	<p class="muted" role="status">{t('common.loading')}</p>
{/if}
