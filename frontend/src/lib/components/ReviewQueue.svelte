<script lang="ts">
	// What awaits the opinion of somebody else than its author, as argument boxes. A refusal says why.
	import { api, errorMessage } from '$lib/api';
	import { barred, toCheck } from '$lib/reviews';
	import type { Graph, GraphEdge, GraphNode } from '$lib/types';
	import { t, tOr } from '$lib/i18n.svelte';
	import { onScreen, writer } from '$lib/writing.svelte';
	import ArgumentFigure from './ArgumentFigure.svelte';
	import ObjectionTag from './ObjectionTag.svelte';
	import ReviewHistory from './ReviewHistory.svelte';
	import SayWhy from './SayWhy.svelte';

	let { debateId, graph, onchange }: { debateId: string; graph: Graph; onchange: () => unknown } = $props();
	const nodes = $derived(new Map(graph.nodes.map((n) => [n.id, n])));
	const inferences = $derived(graph.nodes.filter((n) => n.type === 'INFERENCE'));
	const attacks = $derived(graph.edges.filter((e) => ['REBUT', 'UNDERCUT', 'UNDERMINE'].includes(e.type)));
	const repeats = $derived(graph.edges.filter((e) => e.type === 'DUPLICATE_OF'));
	const proposed = (x: GraphNode | GraphEdge) => x.status === 'PROPOSED';
	const groups = $derived([
		{ title: t('rq.inferences'), inferences: inferences.filter(proposed), attacks: [], repeats: [] },
		{ title: t('rq.objections'), inferences: [], attacks: attacks.filter(proposed), repeats: [] },
		{ title: t('rq.repeats'), hint: t('rq.repeatsHint'), inferences: [], attacks: [], repeats: repeats.filter(proposed) },
		{ title: t('rq.toCheck'), hint: t('rq.toCheckHint'), inferences: inferences.filter(toCheck), attacks: attacks.filter(toCheck), repeats: repeats.filter(toCheck) }
	].filter((g) => g.inferences.length || g.attacks.length || g.repeats.length));

	let refusing = $state(''); // the one being refused, until its reason is written
	let error = $state('');
	async function accept(review: Promise<unknown>) {
		error = '';
		try {
			await review;
			await onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	async function refuse(review: Promise<unknown>) {
		await review;
		refusing = '';
		await onchange();
	}
	// The API enforces the review policy; this only explains it up front.
	const caps = $derived(writer.user?.capabilities);
	const canReview = $derived(!onScreen.closed && (!caps || caps.review));
	const premisesOf = (id: string) => graph.edges.filter((e) => e.type === 'HAS_PREMISE' && e.target === id);
	const conclusionOf = (id: string) => nodes.get(graph.edges.find((e) => e.type === 'HAS_CONCLUSION' && e.source === id)?.target ?? '');

	// An argument is read through its claim, whether it objects or is objected to.
	const claim = (id: string) => (nodes.get(id)?.type === 'INFERENCE' ? conclusionOf(id) : nodes.get(id));
	const box = (n: GraphNode | undefined, type = '', own?: string) =>
		({ text: n?.label ?? '—', type: own ?? type, own: !!own, href: n && `/statements/${n.id}` });
</script>

{#snippet origin(claims: (GraphNode | undefined)[])}
	{#each claims as c (c?.id)}
		{#if c?.llm !== undefined}<p class="step">{t('llm.origin', { model: c.llm || t('llm.someModel'), x: c.label })}</p>{/if}
	{/each}
{/snippet}

{#snippet verdict(x: GraphNode | GraphEdge, yes: string, no: string, review: (d: 'VALIDATE' | 'REJECT', reason?: string) => Promise<unknown>)}
	{@const why = barred(x, writer.user?.id)}
	{#if x.reviews?.length}<div class="past"><ReviewHistory reviews={x.reviews} /></div>{/if}
	{#if why}<p class="note">{t(`rq.barred.${why}`)}</p>
	{:else if canReview && refusing === x.id}
		<div class="why">
			<SayWhy label={t('refuse.why')} hint={t('refuse.hint')} submit={t('refuse.submit')} onclose={() => (refusing = '')}
				onsay={(reason) => refuse(review('REJECT', reason))} />
		</div>
	{:else if canReview}
		<div class="row">
			<button class="yes" onclick={() => accept(review('VALIDATE'))}>{yes}</button>
			<button onclick={() => (refusing = x.id)}>{no}</button>
		</div>
	{/if}
{/snippet}

<section class="queue">
	{#if !onScreen.closed}<p class="intro">{t('rq.intro')}</p>{/if}
	{#if !canReview && caps}<p class="notice">{t('rq.cannotReview', { reason: caps?.review_reason ?? '' })}</p>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#each groups as g (g.title)}
		<h2>{g.title}</h2>
		{#if g.hint}<p class="intro">{g.hint}</p>{/if}
		{#each g.inferences as n (n.id)}
			<div class="card">
				<p class="scheme">{tOr(`scheme.${n.label}`, n.label)}</p>
				<ArgumentFigure claim={box(conclusionOf(n.id))} from={premisesOf(n.id).map((e) => box(nodes.get(e.source), n.label, e.scheme))} word={t('steps.supports')} />
				{@render origin(premisesOf(n.id).map((e) => nodes.get(e.source)))}
				{@render verdict(n, t('rq.wellFormed'), t('rq.malformed'), (d, reason) => api.reviewInference(n.id, d, reason))}
			</div>
		{/each}
		{#each g.attacks as e (e.id)}
			<div class="card">
				<ArgumentFigure claim={box(claim(e.target))} from={[box(claim(e.source), 'objection')]}
					word={t(nodes.get(e.target)?.type === 'INFERENCE' ? 'steps.undercuts' : 'steps.objects')} dashed />
				{#if nodes.get(e.target)?.type === 'INFERENCE'}
					<!-- What is contested is the step from these reasons to the claim. -->
					<p class="step">{t('rq.reasoning')} {premisesOf(e.target).map((p) => nodes.get(p.source)?.label).join(' + ')}</p>
				{/if}
				{@render origin([claim(e.source)])}
				{#if e.objection_type}<p class="step"><ObjectionTag type={e.objection_type} effect /></p>{/if}
				{#if e.rationale}<p class="step">{t('steps.why', { x: e.rationale })}</p>{/if}
				{@render verdict(e, t('rq.onTarget'), t('rq.offTarget'), (d, reason) => api.reviewConflict(e.id.slice(2), d, reason))}
			</div>
		{/each}
		{#each g.repeats as e (e.id)}
			{@const why = barred(e, writer.user?.id)}
			<div class="card">
				<ArgumentFigure claim={box(nodes.get(e.target))} from={[box(nodes.get(e.source))]} word={t('same.asked')} dashed />
				{@render origin([nodes.get(e.source), nodes.get(e.target)])}
				{#if why}
					<p class="note">{t(`rq.barred.${why}`)}
						{#if proposed(e)}<button class="linkish" onclick={() => accept(api.separateClaims(debateId, e.id.slice(2)))}>{t('same.takeBack')}</button>{/if}</p>
				{:else if canReview}
					<div class="row">
						<button class="yes" onclick={() => accept(api.reviewRepeat(debateId, e.id.slice(2), true))}>{t('same.yes')}</button>
						<button onclick={() => accept(api.reviewRepeat(debateId, e.id.slice(2), false))}>{t('same.no')}</button>
					</div>
				{/if}
			</div>
		{/each}
	{:else}
		<p class="card none">{t('rq.none')}</p>
	{/each}
</section>

<style>
	.queue { display: grid; gap: 16px; }
	.intro { margin: 0; max-width: 46rem; color: var(--ink-3); }
	h2 { margin: 12px 0 0; }
	h2 + .intro { margin-top: -8px; }
	.card { margin: 0; }
	.none { color: var(--ink-3); }
	.scheme { margin: 0 0 14px; color: var(--ink-3); }
	.scheme::first-letter { text-transform: uppercase; }
	.step { margin: 16px 0 0; color: var(--ink-3); overflow-wrap: anywhere; }
	.past, .why { margin-top: 20px; }
	.note { margin: 20px 0 0; color: var(--ink-3); }
	.note .linkish { margin-left: 8px; padding: 0; border: none; background: none; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	.row { margin-top: 20px; }
	.row button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
	.row .yes { border: 2px solid var(--ink); font-weight: 700; }
</style>
