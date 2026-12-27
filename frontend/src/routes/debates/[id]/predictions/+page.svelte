<script lang="ts">
	// What each side of a debate expects to see by some date, and what came of it.
	import { tick } from 'svelte';
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { followDebate } from '$lib/live.svelte';
	import { i18n, t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { Debate, DebatePredictions, NewPrediction } from '$lib/types';
	import PredictionCard from '$lib/components/PredictionCard.svelte';
	import PredictionForm from '$lib/components/PredictionForm.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const id = $derived(page.params.id as string);
	let debate = $state<Debate | null>(null);
	let found = $state.raw<DebatePredictions | null>(null);
	let error = $state('');
	let writing = $state(false);
	let load = 0;

	$effect(() => {
		void [session.handle, i18n.locale];
		const [mine, debateId] = [++load, id];
		[debate, found, error, writing] = [null, null, '', false];
		Promise.all([api.getDebate(debateId), api.predictions(debateId)]).then(
			async (both) => {
				if (mine !== load) return;
				[debate, found] = both;
				await tick();
				if (location.hash) document.getElementById(location.hash.slice(1))?.scrollIntoView();
			},
			(e) => { if (mine === load) error = errorMessage(e); });
		return followDebate(debateId, () => api.predictions(debateId).then((p) => { if (mine === load) found = p; }, () => {}));
	});

	async function add(p: NewPrediction) {
		found = await api.addPrediction(id, p);
		writing = false;
		await tick();
		document.getElementById(`p-${found.predictions[found.predictions.length - 1].id}`)?.scrollIntoView({ block: 'start' });
	}
</script>

<svelte:head><title>{t('pred.title')}{debate ? ` · ${debate.title}` : ''} · Elenchi</title></svelte:head>

{#if debate && found}
	<a class="crumb" href={`/debates/${id}`}>← {debate.title}</a>
	<h1>{t('pred.title')}</h1>
	<p class="intro">{t('pred.intro')}</p>
	{#each found.predictions as p (p.id)}
		<PredictionCard debateId={id} prediction={p} sides={found.sides} onchange={(all) => (found = all)} />
	{:else}
		{#if !writing}
			<section class="card">
				<h2>{t('pred.none')}</h2>
				<ol>{#each ['one', 'two', 'three'] as const as n (n)}<li>{t(`pred.step.${n}`)}</li>{/each}</ol>
			</section>
		{/if}
	{/each}
	{#if writing}
		<section class="card"><h2>{t('pred.write')}</h2><PredictionForm onsend={add} oncancel={() => (writing = false)} /></section>
	{:else if found.can_add}<button class="primary" onclick={() => (writing = true)}>{t('pred.write')}</button>
	{:else if !session.handle}<p class="intro">{t('pred.signIn')}</p>{/if}
	{#if found.predictions.length}<p class="intro last">{t('pred.limits')}</p>{/if}
{:else if error}
	<p class="error" role="alert">{error}</p>
{:else}
	<Skeleton variant="header" />
	<Skeleton variant="cards" count={2} />
{/if}

<style>
	.crumb { color: var(--ink-3); text-decoration: none; }
	.crumb:hover { color: var(--ink); }
	h1 { margin: 14px 0 10px; font-size: clamp(2rem, 4vw, 2.8rem); letter-spacing: -.03em; }
	.intro { max-width: 46rem; margin-bottom: 22px; color: var(--ink-3); }
	.last { margin-top: 22px; }
	.card { padding: clamp(16px, 2.4vw, 26px); border: none; border-radius: 14px; }
	ol { max-width: 46rem; margin: 0; padding-left: 20px; }
	li { padding: 4px 0; }
	button { min-height: 44px; }
</style>
