<script lang="ts">
	import { api, errorMessage } from '$lib/api';
	import type { Graph } from '$lib/types';
	import { t, tOr } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';

	let { graph, onchange }: { graph: Graph; onchange: () => void } = $props();
	let error = $state('');
	const nodes = $derived(Object.fromEntries(graph.nodes.map((n) => [n.id, n])));
	const proposedInferences = $derived(graph.nodes.filter((n) => n.type === 'INFERENCE' && n.status === 'PROPOSED'));
	const proposedAttacks = $derived(graph.edges.filter((e) => ['REBUT', 'UNDERCUT', 'UNDERMINE'].includes(e.type) && e.status === 'PROPOSED'));

	async function act(fn: () => Promise<unknown>) {
		error = '';
		try {
			await fn();
			onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	// The API enforces the review policy; this only explains it up front.
	const caps = $derived(session.user?.capabilities);
	const canReview = $derived(!caps || caps.review);
	const premisesOf = (id: string) => graph.edges.filter((e) => e.type === 'HAS_PREMISE' && e.target === id).map((e) => nodes[e.source]?.label);
	const conclusionOf = (id: string) => nodes[graph.edges.find((e) => e.type === 'HAS_CONCLUSION' && e.source === id)?.target ?? '']?.label;
</script>

<section class="stack">
	<p class="small muted">{t('rq.intro')}</p>
	{#if !canReview}<p class="notice small">{t('rq.cannotReview', { reason: caps?.review_reason ?? '' })}</p>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<h3>{t('rq.inferences')}</h3>
	{#each proposedInferences as n (n.id)}
		<div class="card small">
			<p><strong>{tOr(`scheme.${n.label}`, n.label)}</strong>: {premisesOf(n.id).join(' + ')} ⟹ {conclusionOf(n.id)}</p>
			<div class="row" hidden={!canReview}>
				<button class="primary" onclick={() => act(() => api.reviewInference(n.id, 'VALIDATE'))}>{t('rq.wellFormed')}</button>
				<button class="danger" onclick={() => act(() => api.reviewInference(n.id, 'REJECT'))}>{t('rq.malformed')}</button>
			</div>
		</div>
	{:else}<p class="muted small">{t('rq.none')}</p>{/each}

	<h3>{t('rq.objections')}</h3>
	{#each proposedAttacks as e (e.id)}
		{@const conflictId = e.id.slice(2)}
		<div class="card small">
			<p><span class="badge">{tOr(`conflict.${e.type}`, e.type)}</span> “{nodes[e.source]?.label}” → “{nodes[e.target]?.label}”</p>
			<div class="row" hidden={!canReview}>
				<button class="primary" onclick={() => act(() => api.reviewConflict(conflictId, 'VALIDATE'))}>{t('rq.onTarget')}</button>
				<button class="danger" onclick={() => act(() => api.reviewConflict(conflictId, 'REJECT'))}>{t('rq.offTarget')}</button>
			</div>
		</div>
	{:else}<p class="muted small">{t('rq.none')}</p>{/each}
</section>
