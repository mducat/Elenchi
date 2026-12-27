<script lang="ts">
	// On the page of a debate whose sides made predictions: what they are about and where they stand.
	import { t } from '$lib/i18n.svelte';
	import { stateOf } from '$lib/predictions';
	import type { Prediction } from '$lib/types';

	let { debateId, predictions }: { debateId: string; predictions: Prediction[] } = $props();
</script>

<section class="card">
	<h2>{t('pred.title')}</h2>
	<ul>{#each predictions.slice(0, 4) as p (p.id)}<li><a href={`/debates/${debateId}/predictions#p-${p.id}`}>{p.measure}</a><span>{stateOf(p)}</span></li>{/each}</ul>
	<a class="btn" href={`/debates/${debateId}/predictions`}>{t('pred.open')}</a>
</section>

<style>
	ul { list-style: none; max-width: 46rem; margin: 0 0 14px; padding: 0; }
	li { display: grid; gap: 2px; padding: 10px 0; border-top: 1px solid var(--rule); overflow-wrap: anywhere; }
	li:first-child { border: none; }
	span { font-size: .92rem; color: var(--ink-3); }
</style>
