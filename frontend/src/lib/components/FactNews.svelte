<script lang="ts">
	// Beside a debate or its conclusion: the facts found online that changed since, and what somebody decided about them.
	// The conclusion itself stays as it was written.
	import { api } from '$lib/api';
	import { day, i18n, t, quoted } from '$lib/i18n.svelte';
	import type { PageWatches } from '$lib/types';

	let { debateId, version = 0 }: { debateId: string; version?: number } = $props();

	let watches = $state<PageWatches | null>(null);
	$effect(() => {
		void [version, i18n.locale];
		const id = debateId;
		api.watches(id).then((w) => { if (id === debateId) watches = w; }).catch(() => {}); // the debate is read without it
	});
	const changed = $derived(watches?.facts.filter((f) => f.to_review).length ?? 0);
	const fallen = $derived(watches?.facts.filter((f) => !f.to_review && f.rulings[0]?.holds === false) ?? []);
</script>

{#if changed || fallen.length}
	<aside class="notice" aria-label={t('watch.title')}>
		{#if changed}<p><strong>{t('watch.news', { n: changed })}</strong> <a href={`/debates/${debateId}/facts`}>{t('watch.see')}</a></p>{/if}
		{#each fallen as f (f.id)}
			<p>{quoted(f.text)} {t('watch.ruled.false', { x: f.rulings[0].by ?? t('watch.somebody'), date: day(f.rulings[0].at) })} {f.rulings[0].note ?? ''} <a href={`/debates/${debateId}/facts`}>{t('watch.see')}</a></p>
		{/each}
	</aside>
{/if}

<style>
	aside { display: grid; gap: 8px; margin: 18px 0; }
	p { margin: 0; overflow-wrap: anywhere; }
</style>
