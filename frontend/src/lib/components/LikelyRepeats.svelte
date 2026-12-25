<script lang="ts">
	// The claims of the debate that the rules read as the same. Nothing is one until somebody says so.
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { LikelyRepeat } from '$lib/types';
	import { writer } from '$lib/writing.svelte';
	import ArgumentFigure from './ArgumentFigure.svelte';

	let { debateId, onchange }: { debateId: string; onchange: () => unknown } = $props();

	const FEW = 5;
	let found = $state<LikelyRepeat[]>([]);
	let all = $state(false);
	let error = $state('');
	let busy = $state(false);
	const canReview = $derived(writer.user?.capabilities?.review ?? true);
	const key = (r: LikelyRepeat) => `${r.claim.id} ${r.of.id}`;

	const read = async () => (found = await api.likelyRepeats(debateId));
	$effect(() => {
		if (writer.handle) read().catch(() => {}); // the rest of the page does without
		else found = [];
	});

	async function say(r: LikelyRepeat, same: boolean) {
		error = '';
		busy = true;
		try {
			await api.compareClaims(debateId, r.claim.id, r.of.id, same);
			found = found.filter((x) => x !== r);
		} catch (e) {
			error = errorMessage(e);
		}
		await onchange();
		await read().catch(() => {}); // a claim that stands for another now can repeat a third one
		busy = false;
	}
	const box = (c: LikelyRepeat['of']) => ({ text: c.text, href: `/statements/${c.id}` });
</script>

{#if found.length || error}
<section aria-labelledby="likely-h">
	<h2 id="likely-h">{t('same.likely')}</h2>
	<p class="intro">{t('same.likelyHint')}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#each all ? found : found.slice(0, FEW) as r (key(r))}
		<article class="card" aria-label={r.claim.text}>
			<ArgumentFigure claim={box(r.of)} from={[box(r.claim)]} word={t('same.asked')} dashed />
			<div class="row">
				<button class="yes" disabled={busy} onclick={() => say(r, true)}>{t('same.yes')}</button>
				{#if canReview}<button disabled={busy} onclick={() => say(r, false)}>{t('same.no')}</button>{/if}
			</div>
		</article>
	{/each}
	{#if !all && found.length > FEW}<button class="more" onclick={() => (all = true)}>{t('same.more', { n: found.length - FEW })}</button>{/if}
</section>
{/if}

<style>
	section { display: grid; gap: 16px; margin-top: 28px; }
	h2, .intro, .card, .error { margin: 0; }
	.intro { margin-top: -8px; max-width: 46rem; color: var(--ink-3); }
	.row { margin-top: 20px; }
	.row button, .more { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
	.row .yes { border: 2px solid var(--ink); font-weight: 700; }
	.more { justify-self: start; }
</style>
