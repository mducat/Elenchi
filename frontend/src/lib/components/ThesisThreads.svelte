<script lang="ts">
	// The theses of a debate as threads: the most discussed ones under each answer, then one of them round by round,
	// with who objects, who replies, and what the thesis becomes.
	import { onMount, tick } from 'svelte';
	import { t } from '$lib/i18n.svelte';
	import ObjectionTag from './ObjectionTag.svelte';
	import StepShift from './StepShift.svelte';
	import { spaced } from '$lib/prose';
	import { campOf, colours, groups, rounds, turnAt, turnsAfter, type Group, type Root, type Round } from '$lib/theses';
	import type { ArgumentHint, Exchange, FactCheck, Standing, Thesis } from '$lib/types';

	let { theses, standing, checks = [], named, hints = [], roots, exchange, chosen, onchoose }: {
		theses: Thesis[]; standing: Standing | null; checks?: FactCheck[]; named?: string[];
		/** What rules notice in the arguments of the debate. */
		hints?: ArgumentHint[];
		/** The answers of the debate, with the camps that defend them. */
		roots: Root[];
		/** The last exchange between agents. */
		exchange?: Exchange; chosen: string; onchoose: (id: string) => void;
	} = $props();

	const TOP = 3; // threads shown under an answer, until the reader asks for the rest
	const colour = $derived(colours(theses, named));
	const by = $derived(new Map(theses.map((x) => [x.id, x])));
	const shown = $derived(by.get(chosen));
	const all = $derived(groups(theses, roots));
	let whole = $state<Record<string, boolean>>({}); // the answers whose threads are all shown

	const every = $derived(shown ? rounds(shown, by) : []);
	const met = $derived([...new Set(every.map((r) => campOf(r.objection)))].filter((x) => x));
	let only = $state(''); // the rounds with one camp
	const list = $derived(met.includes(only) ? every.filter((r) => campOf(r.objection) === only) : every);
	const grants = $derived(shown?.steps.filter((s) => s.granted).length ?? 0);
	const backing = (id: string) => theses.filter((x) => x.about.some((a) => a.claim.id === id && a.side === 'FOR'));
	/** Whether a thesis is what another takes for granted, rather than a reason for it. */
	const unsaid = (x: Thesis, id: string) => x.about.some((a) => a.claim.id === id && a.assumed);
	/** Whether the thread of a thesis tells more than what is read in this one. */
	const more = (x: Thesis | undefined) => !!x && [...x.steps.map((s) => s.objection), ...x.objections].some((o) => o.thesis !== shown?.id);
	const turn = (at: string) => turnAt(exchange, at);
	function silence(r: Round) {
		const left = turnsAfter(exchange, shown!, r.at);
		return left === undefined ? { title: t('threads.waiting') } : { title: t('threads.unanswered'), why: t(left === 0 ? 'threads.tooLate' : left === 1 ? 'threads.lastWord' : 'threads.ignored') };
	}

	let root = $state<HTMLElement>();
	// A step on the map leads here.
	onMount(() => document.getElementById(location.hash.slice(1))?.scrollIntoView({ block: 'center' }));
	async function choose(id: string) {
		const from = chosen;
		only = '';
		onchoose(id);
		await tick();
		const entry = id ? null : root?.querySelector<HTMLElement>(`[data-thesis="${from}"]`); // back where the reader was
		if (entry) entry.scrollIntoView({ block: 'center' });
		else root?.scrollIntoView({ block: 'start' });
		(entry ?? root?.querySelector<HTMLElement>('h2'))?.focus({ preventScroll: true });
	}
	const name = (g: Group) => g.root?.id ?? '';
</script>

{#snippet who(x: { model?: string; person: boolean })}{#if campOf(x)}<span class="camp" style={colour(x)}>{campOf(x)}</span>{/if}{#if x.person}{' '}<span class="dim">({t('seat.aPerson')})</span>{/if}{/snippet}

{#snippet checked(claim: string)}
	{#each checks.filter((c) => c.claim.id === claim) as c (c.id)}<p class="fact {c.verdict}"><a href="?tab=overview#fact-{c.id}">{t(`facts.mark.${c.verdict}`)}</a></p>{/each}
{/snippet}

{#snippet entry({ thesis: x, against }: Group['theses'][number], g: Group)}
	{@const facing = [...new Set([...x.steps.map((s) => s.objection), ...x.objections].map(campOf))].filter((c) => c)}
	{@const size = x.steps.length + x.objections.length}
	<li><button class="entry" data-thesis={x.id} onclick={() => choose(x.id)}>
		<span class="says">{spaced(x.text)}</span>
		<span class="tally">
			{#if campOf(x) !== g.root?.name}{@render who(x)}{#if against}{' '}{t('threads.against')}{/if}{#if campOf(x) || against}{' · '}{/if}{/if}
			{size ? t('threads.count', { n: size }) : t('threads.untouched')}{#if facing.length && named?.length}{' '}{t('threads.with', { x: facing.join(', ') })}{/if}{#if x.objections.length}, <span class="waits">{t('threads.waits', { n: x.objections.length })}</span>{/if}
		</span>
	</button></li>
{/snippet}

<section bind:this={root}>
	{#if shown}
		<button class="follow" onclick={() => choose('')}>← {t('threads.all')}</button>
		<div class="top" style={colour(shown)}>
			<p>{t(shown.text === shown.first ? 'threads.unmoved' : 'threads.now')}{#if campOf(shown)}{' · '}<strong class="name">{campOf(shown)}</strong>{#if shown.person}{' '}({t('seat.aPerson')}){/if}{/if}</p>
			<h2 tabindex="-1">{spaced(shown.text)}</h2>
			{@render checked(shown.id)}
			<p>
				{#if standing?.statuses[shown.id] === 'ACCEPTED' || standing?.statuses[shown.id] === 'REJECTED' || standing?.statuses[shown.id] === 'UNDECIDED'}{t(`threads.holds.${standing.statuses[shown.id] as 'ACCEPTED'}`)}{' · '}{/if}{t('threads.sum', { n: shown.steps.length })}{#if grants}, {t('threads.sumGranted', { n: grants })}{/if}, {shown.objections.length ? t('threads.waits', { n: shown.objections.length }) : t('threads.none')}
			</p>
			{#each shown.about as a (a.claim.id)}
				{@const answer = roots.find((r) => r.id === a.claim.id)}
				<p>{a.assumed ? t('threads.assumedBy') : answer || by.has(a.claim.id) ? t(a.side === 'FOR' ? 'threads.for' : 'threads.contra') : t('threads.about')}{#if answer?.name}{' '}({answer.name}){/if}{' : '}{#if by.has(a.claim.id)}<button class="inline" onclick={() => choose(a.claim.id)}>{a.claim.text}</button>{:else}<a href="/statements/{a.claim.id}">{a.claim.text}</a>{/if}</p>
				{#if a.side === 'FOR'}{#each hints.filter((h) => h.conclusion === a.claim.id && h.premises.includes(shown.id)) as h (h.argument + h.kind)}<p>{t(`hint.${h.kind}`, { x: h.words })}</p>{/each}{/if}
			{/each}
		</div>
		{#if met.length > 1}
			<div class="between" role="group" aria-label={t('threads.between')}>
				<span>{t('threads.between')}</span>
				{#each ['', ...met] as m (m)}<button aria-pressed={m === (met.includes(only) ? only : '')} onclick={() => (only = m)}>{m || t('threads.everybody')}</button>{/each}
			</div>
		{/if}
		<ol>
			<li id="step-1" class="part">
				<h3>{t('threads.begins')}</h3>
				<p class="line">{@render who(shown)}{#if turn(shown.created_at)}{' '}<span class="dim">{t('threads.turn', { n: turn(shown.created_at)! })}</span>{/if}</p>
				<p class="words"><a href="/statements/{shown.id}">{spaced(shown.first)}</a></p>
				{#each backing(shown.id) as x (x.id)}
					<div class="reply"><p class="line">{@render who(x)} <span class="dim">{t(unsaid(x, shown.id) ? 'threads.assumed' : 'threads.backed')}</span></p><p>{spaced(x.first)}</p>{@render checked(x.id)}{#if more(x)}<button class="inline" onclick={() => choose(x.id)}>{t('threads.follow')}</button>{/if}</div>
				{/each}
				{#if !every.length}<p class="dim">{t('threads.none')}</p>{/if}
			</li>
			{#each list as r (r.n)}
				{@const from = by.get(r.objection.thesis)}
				{@const quiet = r.step ? null : silence(r)}
				<li id="step-{r.n + 1}" class="part">
					<h3>{t('threads.round', { n: r.n })}</h3>
					<div class="round">
						<div class="talk">
							<div>
								<p class="line">{@render who(r.objection)} <span class="dim">{r.again ? t('threads.again', { n: r.again }) : t('threads.objects')}{#if turn(r.at)}, {t('threads.turn', { n: turn(r.at)! })}{/if}</span></p>
								{#if r.objection.objection_type}<p><ObjectionTag type={r.objection.objection_type} effect /></p>{/if}
								<p><a href="/statements/{r.objection.claim.id}">{spaced(r.text)}</a></p>
								{@render checked(r.objection.claim.id)}
								{#if !r.again}{#each backing(r.objection.thesis) as x (x.id)}<p class="reply"><span class="dim">{t(unsaid(x, r.objection.thesis) ? 'threads.assumes' : 'threads.backing')}</span> {spaced(x.first)}</p>{@render checked(x.id)}{/each}{/if}
								{#if from && more(from)}<button class="inline" onclick={() => choose(from.id)}>{t('threads.follow')}</button>{/if}
							</div>
							{#if r.step}
								<div class="reply">
									<p class="line">{@render who({ ...shown, person: r.step.person })} <span class="dim">{t('threads.answers')}</span>{#if r.step.reply_type}{' '}<ObjectionTag type={r.step.reply_type} />{/if}</p>
									{#if r.step.granted}<p><strong>{t('threads.grants')}</strong> {spaced(r.step.granted)}</p>{/if}
									<p>{#if r.step.granted}<strong>{t('threads.but')}</strong>{' '}{/if}<a href="/statements/{r.step.words.id}">{spaced(r.step.words.text)}</a></p>
									{@render checked(r.step.words.id)}
								</div>
							{/if}
						</div>
						<div class="effect" class:waits={!r.step} style={colour(shown)}>
							{#if quiet}
								<h4>{quiet.title}</h4>
								{#if quiet.why}<p>{quiet.why}</p>{/if}
							{:else}
								<h4>{t(!r.parts ? 'threads.stays' : r.whole ? 'threads.rewritten' : 'threads.changes')}</h4>
								<StepShift shifts={r.step!.shifts} />
								{#if r.parts}<p>{#if r.whole}{spaced(r.step!.text)}{:else}{#each r.parts as p, i (i)}{#if i}{' '}{/if}{#if p.added}<ins>{p.text}</ins>{:else}{p.text}{/if}{/each}{/if}</p>{/if}
							{/if}
						</div>
					</div>
				</li>
			{/each}
		</ol>
	{:else}
		<div>
			<h2 tabindex="-1">{t('threads.title')}</h2>
			<p class="dim hint">{t('threads.hint')}</p>
		</div>
		{#each all as g (name(g))}
			{@const top = !g.root && all.length > 1 ? 0 : g.theses.length === TOP + 1 ? TOP + 1 : TOP}
			<div class="part group">
				{#if g.root?.name}<h3><span class="camp" style={colour({ model: `(${g.root.name})` })}>{g.root.name}</span></h3><p class="dim">{spaced(g.root.text)}</p>
				{:else}<h3>{g.root ? spaced(g.root.text) : all.length > 1 ? t('threads.others.title') : t('threads.title')}</h3>{/if}
				<ul>{#each whole[name(g)] ? g.theses : g.theses.slice(0, top) as x (x.thesis.id)}{@render entry(x, g)}{/each}</ul>
				{#if g.theses.length > top}
					<button class="rest" aria-expanded={!!whole[name(g)]} onclick={() => (whole[name(g)] = !whole[name(g)])}>{whole[name(g)] ? t('threads.fewer') : t(top ? 'threads.rest' : 'threads.some', { n: g.theses.length - top })}</button>
				{/if}
			</div>
		{/each}
	{/if}
</section>

<style>
	section { display: grid; gap: 18px; scroll-margin-top: 76px; line-height: 1.5; overflow-wrap: anywhere; }
	p, h2, h3, h4, ul, ol { margin: 0; }
	ul, ol { padding: 0; list-style: none; }
	.dim { color: var(--ink-3); }
	h2 { font-size: 1.45rem; line-height: 1.3; font-weight: 650; text-wrap: pretty; }
	h2:focus { outline: none; }
	h3 { font-size: 1.1rem; line-height: 1.35; }
	h4 { font-size: 1rem; }
	.fact { font-weight: 600; }
	.fact.CONFIRMED a { color: var(--ok); }
	.fact.CONTRADICTED a { color: var(--attack); }
	.hint { max-width: 46rem; margin-top: 4px; }
	.camp { display: inline-block; max-width: 100%; padding: 2px 10px; border-radius: 12px; background: var(--camp); color: var(--claim-ink); font-weight: 600; line-height: 1.35; }
	.camp::first-letter { text-transform: uppercase; }
	.name { display: inline-block; }
	.name::first-letter { text-transform: uppercase; }
	.part { padding: clamp(18px, 2.2vw, 26px) clamp(16px, 2.4vw, 28px); border-radius: 14px; background: var(--surface); }

	.group { display: grid; gap: 8px; padding-bottom: 8px; }
	.group > p { max-width: 54rem; }
	.group ul { margin-top: 6px; }
	.entry { display: grid; gap: 6px; width: 100%; padding: 14px 4px; border: none; border-top: 1px solid var(--rule); border-radius: 0; background: none; font-size: 1rem; text-align: left; }
	.entry:hover .says { text-decoration: underline; text-underline-offset: 3px; }
	.says { max-width: 56rem; font-weight: 500; }
	.tally { color: var(--ink-3); font-size: .95rem; font-weight: 400; }
	.tally .camp { font-weight: 500; }
	.tally .waits { color: var(--attack); }
	.rest { min-height: 48px; padding: 0 4px; border: none; border-top: 1px solid var(--rule); border-radius: 0; background: none; color: var(--accent); font-size: 1rem; text-align: left; }
	.rest:hover { text-decoration: underline; }

	.follow, .inline { justify-self: start; padding: 0; border: none; background: none; color: var(--accent); font-size: 1rem; text-align: left; text-decoration: underline; text-underline-offset: 3px; }
	.follow { min-height: 44px; }
	.top { display: grid; gap: 10px; padding: clamp(18px, 2.4vw, 28px); border-radius: 14px; background: var(--camp); color: var(--claim-ink); }
	.top h2, .top p { max-width: 60rem; }
	.top a, .top .inline { color: inherit; }
	.between { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
	.between button { min-height: 44px; }
	.between button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
	ol { display: grid; gap: 16px; }
	li[id] { display: grid; gap: 12px; scroll-margin-top: 76px; }
	li a { color: inherit; text-decoration: none; }
	li a:hover { text-decoration: underline; }
	.words { max-width: 54rem; font-size: 1.06rem; }
	.round { display: flex; flex-wrap: wrap; gap: 20px 36px; }
	.talk { flex: 3 1 26rem; min-width: 0; display: grid; gap: 18px; align-content: start; }
	.talk > div, .reply { display: grid; gap: 6px; align-content: start; }
	.reply { margin-left: clamp(14px, 3vw, 36px); }
	p.reply { display: block; }
	.effect { flex: 2 1 18rem; min-width: 0; align-self: start; display: grid; gap: 6px; padding: 14px 18px; border-radius: 10px; background: color-mix(in srgb, var(--camp) 30%, var(--surface)); }
	.effect.waits { background: color-mix(in srgb, var(--attack) 12%, var(--surface)); }
	ins { font-weight: 700; text-decoration: underline; text-decoration-thickness: 2px; text-underline-offset: 4px; }
</style>
