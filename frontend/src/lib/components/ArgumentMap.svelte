<script lang="ts">
	import type { Graph, GraphEdge, GraphNode } from '$lib/types';
	import { t, tOr } from '$lib/i18n.svelte';

	let { graph, onquestions }: { graph: Graph; onquestions?: () => void } = $props();

	const ATTACKS = new Set(['REBUT', 'UNDERCUT', 'UNDERMINE']);

	type Objection = { id: string; kind: string; pending: boolean; text: string; sourceId: string };
	type Argument = { id: string; scheme: string; status?: string; premises: GraphNode[]; objections: Objection[]; openQuestions: number };
	type Claim = { node: GraphNode; args: Argument[]; objections: Objection[]; usedAsPremise: boolean };

	const model = $derived.by(() => {
		const byId = new Map(graph.nodes.map((n) => [n.id, n]));
		const premisesOf = new Map<string, string[]>();
		const conclusionOf = new Map<string, string>();
		const qcsOf = new Map<string, string[]>();
		const attacks: GraphEdge[] = [];
		const answers = new Set<string>();
		for (const e of graph.edges) {
			if (e.type === 'HAS_PREMISE') premisesOf.set(e.target, [...(premisesOf.get(e.target) ?? []), e.source]);
			else if (e.type === 'HAS_CONCLUSION') conclusionOf.set(e.source, e.target);
			else if (e.type === 'HAS_QC') qcsOf.set(e.source, [...(qcsOf.get(e.source) ?? []), e.target]);
			else if (e.type === 'ANSWERS') answers.add(e.source);
			else if (ATTACKS.has(e.type) && e.status !== 'REJECTED' && e.status !== 'RETRACTED') attacks.push(e);
		}
		// An objection made by an inference is shown through that inference's conclusion.
		const textOf = (id: string) => {
			const n = byId.get(id);
			if (!n) return '—';
			if (n.type === 'INFERENCE') return byId.get(conclusionOf.get(id) ?? '')?.label ?? n.label;
			return n.label;
		};
		const objectionsOn = (id: string): Objection[] =>
			attacks
				.filter((a) => a.target === id)
				.map((a) => ({ id: a.id, kind: a.type, pending: a.status === 'PROPOSED', text: textOf(a.source), sourceId: a.source }));

		const attackSources = new Set(attacks.map((a) => a.source));
		const premiseIds = new Set([...premisesOf.values()].flat());
		const claims = new Map<string, Claim>();
		for (const n of graph.nodes) {
			if (n.type !== 'INFERENCE') continue;
			const c = conclusionOf.get(n.id);
			const cn = c ? byId.get(c) : undefined;
			if (!cn) continue;
			const claim = claims.get(cn.id) ?? { node: cn, args: [], objections: objectionsOn(cn.id), usedAsPremise: premiseIds.has(cn.id) };
			claim.args.push({
				id: n.id,
				scheme: n.label,
				status: n.status,
				premises: (premisesOf.get(n.id) ?? []).map((p) => byId.get(p)).filter((p): p is GraphNode => !!p),
				objections: objectionsOn(n.id),
				openQuestions: (qcsOf.get(n.id) ?? []).filter((q) => byId.get(q)?.status === 'OPEN').length
			});
			claims.set(cn.id, claim);
		}
		const ordered = [...claims.values()].sort(
			(a, b) => Number(a.usedAsPremise) - Number(b.usedAsPremise) || b.args.length - a.args.length
		);
		const loose = graph.nodes.filter(
			(n) => n.type === 'STATEMENT' && !claims.has(n.id) && !premiseIds.has(n.id) && !attackSources.has(n.id) && !answers.has(n.id)
		);
		return { claims: ordered, loose, objectionsOn };
	});
</script>

{#snippet objection(o: Objection)}
	<li class="objection" class:pending={o.pending}>
		<span class="verb">{tOr(`attack.${o.kind}`, t('attack.other'))}</span>
		<a href={`/statements/${o.sourceId}`}>{o.text}</a>
		{#if o.pending}<span class="tag">{t('map.awaitingReview')}</span>{/if}
	</li>
{/snippet}

{#snippet statement(n: GraphNode)}
	<a class="stmt" href={`/statements/${n.id}`}>{n.label}</a>
	{#if n.kind && n.kind !== 'FACT'}<span class={`kind k-${n.kind}`}>{tOr(`kindWord.${n.kind}`, n.kind)}</span>{/if}
{/snippet}

{#if model.claims.length === 0 && model.loose.length === 0}
	<div class="empty">
		<p><strong>{t('map.noArgs')}</strong></p>
		<p class="muted">{t('map.noArgsHint')}</p>
	</div>
{/if}

<div class="claims">
	{#each model.claims as c (c.node.id)}
		<article class="claim" class:sub={c.usedAsPremise}>
			<header>
				<span class="eyebrow">{c.node.kind === 'NORM' ? t('map.proposal') : c.usedAsPremise ? t('map.intermediate') : t('map.claim')}</span>
				{#if c.objections.length + c.args.reduce((s, a) => s + a.objections.length, 0)}
					<span class="contested">{t('map.contested')}</span>
				{/if}
			</header>
			<h3>{@render statement(c.node)}</h3>
			{#if c.objections.length}<ul class="objections">{#each c.objections as o (o.id)}{@render objection(o)}{/each}</ul>{/if}

			{#each c.args as a, i (a.id)}
				<section class="argument" class:dim={a.status === 'REJECTED'}>
					<div class="arg-head">
						<span class="because">{i === 0 ? t('map.because') : t('map.alsoBecause')}</span>
						<span class="scheme" title={t('map.pattern')}>{tOr(`scheme.${a.scheme}`, a.scheme)}</span>
						{#if a.status === 'PROPOSED'}<span class="tag">{t('map.awaitingReview')}</span>{/if}
						{#if a.status === 'REJECTED'}<span class="tag">{t('map.rejected')}</span>{/if}
						{#if a.openQuestions}
							<button class="questions" onclick={() => onquestions?.()}>{t('count.openQuestions', { n: a.openQuestions })}</button>
						{/if}
					</div>
					<ul class="premises">
						{#each a.premises as p (p.id)}
							<li>
								{@render statement(p)}
								{#if model.objectionsOn(p.id).length}
									<ul class="objections">{#each model.objectionsOn(p.id) as o (o.id)}{@render objection(o)}{/each}</ul>
								{/if}
							</li>
						{/each}
					</ul>
					{#if a.objections.length}<ul class="objections">{#each a.objections as o (o.id)}{@render objection(o)}{/each}</ul>{/if}
				</section>
			{/each}
		</article>
	{/each}
</div>

{#if model.loose.length}
	<section class="loose">
		<h3>{t('map.other')} <span class="muted">{t('map.otherNote')}</span></h3>
		<ul>
			{#each model.loose as n (n.id)}<li>{@render statement(n)}</li>{/each}
		</ul>
	</section>
{/if}

<style>
	.claims { display: grid; gap: 1rem; }
	.claim {
		background: var(--surface); border: 1px solid var(--rule); border-radius: 10px; padding: 1.1rem 1.25rem;
		border-left: 4px solid var(--accent);
	}
	.claim.sub { border-left-color: var(--rule); }
	.claim header { display: flex; align-items: center; gap: .5rem; margin-bottom: .2rem; }
	.eyebrow { font-size: .72rem; letter-spacing: .07em; text-transform: uppercase; color: var(--ink-3); }
	.contested { font-size: .72rem; font-weight: 600; color: var(--attack); margin-left: auto; }
	.claim h3 { font-size: 1.25rem; margin: 0 0 .6rem; }
	.claim h3 .stmt { color: var(--ink); }

	.stmt { color: inherit; text-decoration: none; }
	.stmt:hover { text-decoration: underline; text-decoration-color: var(--ink-3); }
	.kind { font-family: var(--sans); font-size: .7rem; font-weight: 600; margin-left: .35rem; vertical-align: middle; white-space: nowrap; }

	.argument { margin-top: .8rem; padding-top: .7rem; border-top: 1px dashed var(--rule); }
	.argument.dim { opacity: .55; }
	.arg-head { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; margin-bottom: .35rem; }
	.because { font-weight: 600; font-size: .9rem; }
	.scheme { font-size: .78rem; color: var(--ink-3); border: 1px solid var(--rule); border-radius: 999px; padding: 0 .5rem; }
	.questions {
		margin-left: auto; font-size: .8rem; padding: .1rem .55rem; border-radius: 999px;
		border: 1px solid color-mix(in srgb, var(--warn) 50%, transparent); color: var(--warn); background: transparent;
	}
	.premises { margin: 0; padding-left: 1.2rem; display: grid; gap: .3rem; }
	.premises li::marker { color: var(--ink-3); }

	.objections { list-style: none; margin: .35rem 0 0; padding: 0; display: grid; gap: .25rem; }
	.objection { font-size: .9rem; padding: .3rem .6rem; border-left: 3px solid var(--attack); background: color-mix(in srgb, var(--attack) 6%, transparent); border-radius: 0 6px 6px 0; }
	.objection.pending { border-left-style: dashed; }
	.objection .verb { color: var(--attack); font-weight: 600; font-size: .8rem; margin-right: .3rem; }
	.objection a { color: var(--ink); text-decoration: none; }
	.tag { font-size: .72rem; color: var(--warn); margin-left: .3rem; white-space: nowrap; }

	.loose { margin-top: 1.5rem; }
	.loose h3 { font-family: var(--sans); font-size: .95rem; }
	.loose ul { padding-left: 1.2rem; display: grid; gap: .3rem; }
	.empty { text-align: center; padding: 2.5rem 1rem; border: 1px dashed var(--rule); border-radius: 10px; }
</style>
