<script lang="ts">
	import { api, errorMessage } from '$lib/api';
	import type { Graph, GraphNode } from '$lib/types';
	import { t, tOr } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import ArgumentFigure from './ArgumentFigure.svelte';

	let { graph, onchange }: { graph: Graph; onchange: () => void } = $props();
	let error = $state('');
	const nodes = $derived(new Map(graph.nodes.map((n) => [n.id, n])));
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
	const premisesOf = (id: string) => graph.edges.filter((e) => e.type === 'HAS_PREMISE' && e.target === id);
	const conclusionOf = (id: string) => nodes.get(graph.edges.find((e) => e.type === 'HAS_CONCLUSION' && e.source === id)?.target ?? '');

	// An argument is read through its claim, whether it objects or is objected to.
	const claim = (id: string) => (nodes.get(id)?.type === 'INFERENCE' ? conclusionOf(id) : nodes.get(id));
	const box = (n: GraphNode | undefined, type = '', own?: string) =>
		({ text: n?.label ?? '—', type: own ?? type, own: !!own, href: n && `/statements/${n.id}` });
</script>

{#snippet verdict(yes: string, no: string, review: (d: 'VALIDATE' | 'REJECT') => Promise<unknown>)}
	{#if canReview}
		<div class="row">
			<button class="yes" onclick={() => act(() => review('VALIDATE'))}>{yes}</button>
			<button onclick={() => act(() => review('REJECT'))}>{no}</button>
		</div>
	{/if}
{/snippet}

<section class="queue">
	<p class="intro">{t('rq.intro')}</p>
	{#if !canReview}<p class="notice">{t('rq.cannotReview', { reason: caps?.review_reason ?? '' })}</p>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#if !proposedInferences.length && !proposedAttacks.length}<p class="card none">{t('rq.none')}</p>{/if}

	{#if proposedInferences.length}
		<h2>{t('rq.inferences')}</h2>
		{#each proposedInferences as n (n.id)}
			<div class="card">
				<p class="scheme">{tOr(`scheme.${n.label}`, n.label)}</p>
				<ArgumentFigure claim={box(conclusionOf(n.id))} from={premisesOf(n.id).map((e) => box(nodes.get(e.source), n.label, e.scheme))} word={t('steps.supports')} />
				{@render verdict(t('rq.wellFormed'), t('rq.malformed'), (d) => api.reviewInference(n.id, d))}
			</div>
		{/each}
	{/if}

	{#if proposedAttacks.length}
		<h2>{t('rq.objections')}</h2>
		{#each proposedAttacks as e (e.id)}
			<div class="card">
				<ArgumentFigure claim={box(claim(e.target))} from={[box(claim(e.source), 'objection')]}
					word={t(nodes.get(e.target)?.type === 'INFERENCE' ? 'steps.undercuts' : 'steps.objects')} dashed />
				{#if nodes.get(e.target)?.type === 'INFERENCE'}
					<!-- What is contested is the step from these reasons to the claim. -->
					<p class="step">{t('rq.reasoning')} {premisesOf(e.target).map((p) => nodes.get(p.source)?.label).join(' + ')}</p>
				{/if}
				{@render verdict(t('rq.onTarget'), t('rq.offTarget'), (d) => api.reviewConflict(e.id.slice(2), d))}
			</div>
		{/each}
	{/if}
</section>

<style>
	.queue { display: grid; gap: 16px; }
	.intro { margin: 0; max-width: 46rem; color: var(--ink-3); }
	h2 { margin: 12px 0 0; }
	.card { margin: 0; }
	.none { color: var(--ink-3); }
	.scheme { margin: 0 0 14px; color: var(--ink-3); }
	.scheme::first-letter { text-transform: uppercase; }
	.step { margin: 16px 0 0; color: var(--ink-3); }
	.row { margin-top: 20px; }
	.row button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
	.row .yes { border: 2px solid var(--ink); font-weight: 700; }
</style>
