<script lang="ts">
	// The theses of a debate as threads: a list, then one of them from its start to now, with the
	// objections it answered beside its steps.
	import { onMount, tick } from 'svelte';
	import { t } from '$lib/i18n.svelte';
	import { before, campOf, changes, colours, families } from '$lib/theses';
	import type { FactCheck, Standing, Thesis, ThesisObjection } from '$lib/types';

	let { theses, standing, checks = [], named, chosen, onchoose }: { theses: Thesis[]; standing: Standing | null; checks?: FactCheck[]; named?: string[]; chosen: string; onchoose: (id: string) => void } = $props();

	const colour = $derived(colours(theses, named));
	const by = $derived(new Map(theses.map((x) => [x.id, x])));
	const shown = $derived(by.get(chosen));
	/** The objection beside a step is the one that the next step answers. Those that wait come last. */
	const rows = $derived.by(() => {
		if (!shown) return [];
		return [null, ...shown.steps].map((step, i) => {
			const text = step?.text ?? shown.first, was = i ? before(shown, i - 1) : '';
			const next = shown.steps[i];
			return { step, n: i + 1, parts: !step || text !== was ? (step ? changes(was, text) : [{ text, added: false }]) : null,
				answered: next?.objection, waiting: next ? [] : shown.objections,
				kind: !step ? t('threads.start') : text !== was ? t(step.granted ? 'threads.limited' : 'threads.reworded') : t(step.granted ? 'threads.granted' : 'threads.same') };
		});
	});
	const grants = $derived(shown?.steps.flatMap((s) => (s.granted ? [s.granted] : [])) ?? []);

	let root = $state<HTMLElement>();
	// A step on the map leads here.
	onMount(() => document.getElementById(location.hash.slice(1))?.scrollIntoView({ block: 'center' }));
	async function choose(id: string) {
		onchoose(id);
		await tick();
		root?.scrollIntoView({ block: 'start' });
		root?.querySelector<HTMLElement>('h2')?.focus({ preventScroll: true });
	}
</script>

{#snippet checked(claim: string)}
	{#each checks.filter((c) => c.claim.id === claim) as c (c.id)}<p class="fact {c.verdict}"><a href="?tab=overview#fact-{c.id}">{t(`facts.mark.${c.verdict}`)}</a></p>{/each}
{/snippet}

{#snippet entry(x: Thesis)}
	<button class="entry" style={colour(x)} onclick={() => choose(x.id)}>
		<span class="camp">{campOf(x)}</span>
		<span class="says">{x.text}</span>
		<span class="tally">{t('threads.count', { n: x.steps.length + 1 })}, <span class:waits={x.objections.length}>{x.objections.length ? t('threads.waits', { n: x.objections.length }) : t('threads.none')}</span></span>
	</button>
{/snippet}

{#snippet objection(o: ThesisObjection, after: string, waits: boolean)}
	<div class="against" class:waits>
		<p class="dim">{o.step ? t('threads.objectionAt', { n: o.step + 1 }) : t('threads.objection')}</p>
		<p><a href="/statements/{o.claim.id}">{o.step ? o.claim.text : (by.get(o.thesis)?.first ?? o.claim.text)}</a></p>
		{@render checked(o.claim.id)}
		{#if by.has(o.thesis)}<button class="follow" onclick={() => choose(o.thesis)}>{t('threads.follow')}</button>{/if}
	</div>
	<p class="after" class:waits>{after}</p>
{/snippet}

<section class="card" bind:this={root}>
	{#if shown}
		<button class="follow" onclick={() => choose('')}>← {t('threads.all')}</button>
		<div class="top" style={colour(shown)}>
			<div class="now">
				<p class="dim">{t(shown.text === shown.first ? 'threads.unmoved' : 'threads.now')}{#if campOf(shown)}{' '}<span class="camp">{campOf(shown)}</span>{/if}</p>
				<h2 tabindex="-1">{shown.text}</h2>
				{@render checked(shown.id)}
				<p class="state" class:waits={shown.objections.length}>
					{#if standing?.statuses[shown.id] === 'ACCEPTED' || standing?.statuses[shown.id] === 'REJECTED' || standing?.statuses[shown.id] === 'UNDECIDED'}{t(`threads.holds.${standing.statuses[shown.id] as 'ACCEPTED'}`)},{' '}{/if}{shown.objections.length ? t('threads.waits', { n: shown.objections.length }) : t('threads.none')}
				</p>
			</div>
			<div class="since">
				{#if shown.text !== shown.first}<p><span class="dim">{t('threads.first')}</span>{shown.first}</p>{/if}
				{#each shown.about as a (a.claim.id)}
					<p><span class="dim">{t(`threads.${a.side}`)}</span>{#if by.has(a.claim.id)}<button class="follow" onclick={() => choose(a.claim.id)}>{a.claim.text}</button>{:else}<a href="/statements/{a.claim.id}">{a.claim.text}</a>{/if}</p>
				{/each}
			</div>
		</div>
		{#if grants.length}
			<div class="gave"><p class="dim">{t('threads.gave')}</p><ul>{#each grants as g, i (i)}<li>{g}</li>{/each}</ul></div>
		{/if}
		<ol style={colour(shown)}>
			{#each rows as r (r.n)}
				<li id="step-{r.n}">
					<span class="n" aria-hidden="true">{r.n}</span>
					<div class="said">
						<h3><span class="hidden">{t('threads.step', { n: r.n })}, </span>{r.kind}</h3>
						{#if r.parts}<p class="thesis">{#each r.parts as p, i (i)}{#if i}{' '}{/if}{#if p.added}<ins>{p.text}</ins>{:else}{p.text}{/if}{/each}</p>{/if}
						{#if r.step}
							<p><span class="dim">{t('threads.words')}</span> <a href="/statements/{r.step.words.id}">{r.step.words.text}</a></p>
							{@render checked(r.step.words.id)}
							{#if r.step.granted}<p><span class="dim">{t('threads.grants')}</span> {r.step.granted}</p>{/if}
						{/if}
					</div>
					<div class="beside">
						{#if r.answered}{@render objection(r.answered, t('threads.answered', { n: r.n + 1 }), false)}{/if}
						{#each r.waiting as o (o.id)}{@render objection(o, t('threads.waiting'), true)}{/each}
						{#if !r.answered && !r.waiting.length}<p class="dim">{t('threads.nobody')}</p>{/if}
					</div>
				</li>
			{/each}
		</ol>
	{:else}
		<h2 tabindex="-1">{t('threads.title')}</h2>
		<p class="dim hint">{t('threads.hint')}</p>
		<ul class="list">
			{#each families(theses) as f (f.thesis.id)}
				<li>
					{@render entry(f.thesis)}
					{#if f.facing.length}
						<ul aria-label={t('threads.facing')}>{#each f.facing as x (x.id)}<li>{@render entry(x)}</li>{/each}</ul>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	section { display: grid; gap: 22px; scroll-margin-top: 76px; overflow-wrap: anywhere; }
	p, h2, h3, ul, ol { margin: 0; }
	ul, ol { padding: 0; list-style: none; }
	.dim { color: var(--ink-3); }
	h2 { font-size: 1.45rem; line-height: 1.3; font-weight: 650; text-wrap: pretty; }
	h2:focus { outline: none; }
	.fact a { color: var(--ink-3); font-weight: 600; }
	.fact.CONFIRMED a { color: var(--ok); }
	.fact.CONTRADICTED a { color: var(--attack); }
	.hint { max-width: 46rem; margin-top: -16px; }
	.camp { display: inline-block; padding: 2px 10px; border-radius: 12px; line-height: 1.35; text-align: left; background: var(--camp); color: var(--claim-ink); font-size: .9rem; }
	.camp:empty { display: none; }
	.camp::first-letter { text-transform: uppercase; }
	.waits { color: var(--attack); }
	.follow { justify-self: start; min-height: 44px; padding: 0; border: none; background: none; color: var(--accent); font-size: 1rem; text-align: left; text-decoration: underline; text-underline-offset: 3px; }

	.list, .list ul { display: grid; gap: 10px; }
	.list { gap: 22px; }
	.list ul { margin: 10px 0 0 14px; padding-left: 18px; border-left: 3px solid var(--rule); }
	.entry { display: grid; justify-items: start; gap: 4px; width: 100%; padding: 12px 16px; border: 1px solid var(--rule); border-radius: 10px; background: none; font-size: 1rem; text-align: left; }
	.entry:hover { border-color: var(--ink); }
	.says { font-weight: 600; }
	.tally { color: var(--ink-3); }

	.top { display: flex; flex-wrap: wrap; gap: 20px 40px; }
	.now { flex: 999 1 26rem; min-width: 0; display: grid; gap: 8px; align-content: start; }
	.since { flex: 1 1 16rem; min-width: 0; display: grid; gap: 14px; align-content: start; }
	.since .dim { display: block; }
	.since .follow { min-height: 0; }
	.state { font-weight: 600; color: var(--ok); }
	.state.waits { color: var(--attack); }
	.gave { display: grid; gap: 4px; padding: 14px 18px; border-radius: 10px; background: var(--paper); }
	.gave ul { padding-left: 1.2rem; list-style: disc; }

	li[id] { position: relative; display: grid; grid-template-columns: 34px minmax(0, 1fr) minmax(0, 19rem); gap: 0 18px; padding-bottom: 28px; }
	li[id]:not(:last-child)::before { content: ''; position: absolute; left: 15px; top: 34px; bottom: 0; width: 4px; background: var(--camp); }
	.n { display: grid; place-items: center; width: 34px; height: 34px; border-radius: 50%; background: var(--camp); color: var(--claim-ink); font-weight: 700; }
	.said, .beside { display: grid; gap: 8px; align-content: start; min-width: 0; }
	h3 { display: flex; align-items: center; min-height: 34px; font-size: 1rem; }
	.thesis { padding: 12px 16px; border-radius: 10px; background: var(--camp); color: var(--claim-ink); font-size: 1.06rem; }
	ins { font-weight: 700; text-decoration: underline; text-decoration-thickness: 2px; text-underline-offset: 4px; }
	.said a, .against a { color: inherit; text-decoration: none; }
	.said a:hover, .against a:hover { text-decoration: underline; }
	.beside { padding-top: 42px; }
	.against { display: grid; gap: 4px; padding: 12px 16px; border: 2px dashed var(--field); border-radius: 10px; color: var(--ink); }
	.against.waits { border-color: var(--attack); }
	.after { font-weight: 600; color: var(--ink-3); }
	.after.waits { color: var(--attack); }
	.hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
	@media (max-width: 860px) {
		li[id] { grid-template-columns: 34px minmax(0, 1fr); gap: 0 14px; }
		.beside { grid-column: 2; padding-top: 14px; }
	}
</style>
