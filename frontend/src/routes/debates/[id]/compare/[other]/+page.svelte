<script lang="ts">
	// Two debates between agents side by side: what comes back in both, what is only close, and what one of them has
	// alone. An agent of who asks matches their points; the texts shown are always those of the debates.
	import { page } from '$app/state';
	import { commands, launchComparison, linked, MODELS, openConnector, watchConnectors } from '$lib/agents.svelte';
	import { api, errorMessage } from '$lib/api';
	import { costOf, sortOut, type Alone, type Listed, type Met } from '$lib/comparison';
	import AgentCommand from '$lib/components/AgentCommand.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import { day, i18n, t } from '$lib/i18n.svelte';
	import { spaced } from '$lib/prose';
	import { session } from '$lib/session.svelte';
	import type { ComparedPoint, ComparisonView } from '$lib/types';

	const id = $derived(page.params.id as string);
	const other = $derived(page.params.other as string);
	let view = $state<ComparisonView | null>(null);
	let error = $state('');
	let busy = $state(false);
	let model = $state('sonnet');

	let reads = 0;
	async function load() {
		const n = ++reads;
		const found = await api.comparison(id, other);
		if (n === reads) view = found;
	}
	$effect(() => {
		void [id, other, session.handle, i18n.locale];
		view = null;
		load().then(() => (error = ''), (e) => (error = errorMessage(e)));
	});
	$effect(() => (session.handle ? watchConnectors() : undefined));
	const waiting = $derived(view?.waiting);
	const waits = $derived(!!waiting);
	$effect(() => {
		if (!waits) return;
		const timer = setInterval(() => { if (!document.hidden) load().catch(() => {}); }, 4000); // the next one tells
		return () => clearInterval(timer);
	});
	async function act(work: () => Promise<unknown>) {
		error = '';
		busy = true;
		try {
			await work();
			await load();
		} catch (e) {
			error = errorMessage(e);
		}
		busy = false;
	}

	const found = $derived(view?.found);
	const parts = $derived(view ? sortOut(view.debates, found) : null);
	const connector = $derived(openConnector());
	const command = $derived(waiting ? commands[waiting.id] : undefined);
	const models = $derived([...new Set(view?.debates.map((d) => d.model))]);
	const from = $derived(view?.debates.find((d) => d.id === id));
	const total = (l: Listed<unknown>) => l.reduce((n, g) => n + g.items.length, 0);
	const SEEN = 5; // of a list that one debate has alone, before the rest is asked for
	const NAMES = ['beside.first', 'beside.second'] as const;

	const start = () => act(async () => {
		const name = MODELS.find(([, x]) => x === model)![0];
		const made = await api.startComparison([id, other], name);
		await launchComparison(made.id, name, made.secret);
	});
	const run = (x: string) => act(async () => {
		await api.runComparison(x);
		delete commands[x];
	});
	const judge = (m: Met, same?: boolean) => act(() => api.judgeMatch(found!.id, m.match.number, same));

	const side = (who: string) => (who === 'FOR' || who === 'AGAINST' ? t(`agents.side.${who}`) : who);
	const all = (who: string[]) => who.map(side).join(', ');
	function who(p: ComparedPoint): string {
		if (p.stances?.length) {
			const [holds, contest] = [true, false].map((h) => p.stances!.filter((s) => s.holds === h).map((s) => s.camp));
			return [holds.length ? t('beside.holds', { x: all(holds) }) : '', contest.length ? t('beside.contests', { x: all(contest) }) : ''].filter(Boolean).join(' · ');
		}
		if (p.granted_by) return p.by ? t('beside.grantedBy', { a: side(p.by), b: all(p.granted_by) }) : t('beside.granted', { b: all(p.granted_by) });
		return p.by ? t(p.kind === 'ANSWER' ? 'beside.defends' : 'beside.says', { x: side(p.by) }) : '';
	}
</script>

<svelte:head><title>{t('beside.page')} · Elenchi</title></svelte:head>

{#snippet point(p: ComparedPoint)}
	<div class="point">
		<p>{#if p.kind === 'ISSUE'}{spaced(p.text)}{:else}<a href="/statements/{p.id}">{spaced(p.text)}</a>{/if}</p>
		{#if who(p)}<p class="muted small">{who(p)}</p>{/if}
	</div>
{/snippet}

{#snippet pair(m: Met)}
	<li class="card">
		{#if m.match.name}<h4>{m.match.name}</h4>{/if}
		<div class="sides">
			{#each m.sides as points, i (i)}
				<div><p class="which">{t(NAMES[i])}</p>{@render point(points[0])}{#if points.length > 1}<details><summary>{t('beside.more', { n: points.length - 1 })}</summary>{#each points.slice(1) as p (p.id)}{@render point(p)}{/each}</details>{/if}</div>
			{/each}
		</div>
		{#if m.match.relation === 'OPPOSITE'}<p>{t('beside.opposite')}</p>{/if}
		{#if m.match.note}<p><strong>{t('beside.note')}</strong> {spaced(m.match.note)}</p>{/if}
		{#if m.match.judged}<p class="muted">{t('beside.confirmed')}</p>{/if}
		{#if found?.mine}
			<div class="row">
				{#if m.match.judged !== undefined}<button disabled={busy} onclick={() => judge(m)}>{t('beside.undo')}</button>
				{:else}
					{#if m.match.relation === 'CLOSE'}<button disabled={busy} onclick={() => judge(m, true)}>{t('beside.isSame')}</button>{/if}
					<button class:quiet={m.match.relation !== 'CLOSE'} disabled={busy} onclick={() => judge(m, false)}>{t('beside.notSame')}</button>
				{/if}
			</div>
		{/if}
	</li>
{/snippet}

{#snippet single(x: Alone)}
	<li>
		{#if x.name}
			<details><summary>{x.name}</summary>{#each x.points as p (p.id)}{@render point(p)}{/each}</details>
		{:else}{@render point(x.points[0])}{/if}
	</li>
{/snippet}

{#snippet lone(list: Listed<Alone>)}
	{#each list as g (g.group)}
		<h4>{t(`beside.${g.group}`)}</h4>
		<ul class="alone">{#each g.items.slice(0, SEEN) as x (x.key)}{@render single(x)}{/each}</ul>
		{#if g.items.length > SEEN}
			<details><summary>{t('beside.more', { n: g.items.length - SEEN })}</summary><ul class="alone">{#each g.items.slice(SEEN) as x (x.key)}{@render single(x)}{/each}</ul></details>
		{/if}
	{:else}<p class="muted">{t('beside.none')}</p>{/each}
{/snippet}

{#snippet form()}
	<form onsubmit={(e) => { e.preventDefault(); start(); }}>
		<label>{t('agents.model')}
			<select bind:value={model}>{#each MODELS as [name, x] (x)}<option value={x}>{name}</option>{/each}</select>
		</label>
		<button class="primary" disabled={busy}>{t(connector ? 'beside.launch' : 'beside.prepare')}</button>
		<p class="muted">{t('beside.cost', { x: costOf(view!.debates).toLocaleString(i18n.locale) })}
			{#if connector}{t('beside.on', { x: connector.name })}{:else if linked.list}{t('agents.noConnector')} <a href="/llm">{t('agents.openIt')}</a>{/if}</p>
	</form>
{/snippet}

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if view && parts}
	{#if from}<a class="crumb" href="/debates/{id}">{t('beside.back', { x: from.title })}</a>{/if}
	<h1>{t('beside.page')}</h1>
	<div class="sides heads">
		{#each view.debates as d, i (d.id)}
			<div class="card">
				<p class="which">{t(NAMES[i])} · {t('beside.by', { date: day(d.created_at), x: d.model })}</p>
				<p class="question"><a href="/debates/{d.id}">{d.question}</a></p>
				<p class="muted">{all(d.camps)}</p>
			</div>
		{/each}
	</div>

	{#if waiting}
		<section class="card run" aria-labelledby="run-h">
			<h2 id="run-h">{t('beside.start.title')}</h2>
			<p role="status">{waiting.run ? t(waiting.run.state === 'HALTED' ? 'beside.run.HALTED' : waiting.run.open ? `beside.run.${waiting.run.state}` : 'beside.run.closed', { x: waiting.run.connector }) : t('beside.waiting')}
				{#if waiting.run?.reason}{t('agents.run.reason', { x: waiting.run.reason })}{/if}</p>
			{#if command && !waiting.run}<AgentCommand {command} />{/if}
			{#if waiting.can_run && connector}<div class="row"><button class="primary" disabled={busy} onclick={() => run(waiting.id)}>{t(waiting.run ? 'agents.resume' : 'agents.run', { x: connector.name })}</button></div>
			{:else if waiting.can_run && linked.list && !command}<p class="muted">{t('agents.reopen')} <a href="/llm">{t('agents.openIt')}</a></p>{/if}
			{#if !command && !waiting.run && !connector}<p class="muted">{t('beside.lost')}</p>{@render form()}{/if}
		</section>
	{:else if !found}
		<section class="card run" aria-labelledby="run-h">
			<h2 id="run-h">{t('beside.start.title')}</h2>
			<p>{t('beside.start.hint')}</p>
			{#if session.handle}{@render form()}{:else}<p class="muted">{t('beside.signIn')}</p>{/if}
		</section>
	{/if}

	{#if found}
		<p class="counts"><strong>{t('beside.count.both', { n: total(parts.both) + parts.mixed.length })}</strong> · {t('beside.count.unsure', { n: parts.unsure.length })} · {t('beside.count.only', { n: total(parts.alone[0]) + total(parts.alone[1]) })}</p>
		<p class="notice">{t(models.length === 1 ? 'beside.sameModel' : 'beside.models', { x: models.join(', ') })}</p>
		{#if found.outdated}<p class="notice">{t('beside.outdated')}</p>{/if}
		<section aria-labelledby="both-h">
			<h2 id="both-h">{t('beside.both')}</h2>
			<p class="muted">{t(parts.both.length ? 'beside.bothHint' : 'beside.nothing')}</p>
			{#each parts.both as g (g.group)}
				<h3>{t(`beside.${g.group}`)}</h3>
				<ul>{#each g.items as m (m.match.number)}{@render pair(m)}{/each}</ul>
			{/each}
		</section>
		{#if parts.mixed.length}
			<section aria-labelledby="mixed-h">
				<h2 id="mixed-h">{t('beside.mixed')}</h2>
				<p class="muted">{t('beside.mixedHint')}</p>
				<ul>{#each parts.mixed as m (m.match.number)}{@render pair(m)}{/each}</ul>
			</section>
		{/if}
		{#if parts.unsure.length}
			<section aria-labelledby="unsure-h">
				<h2 id="unsure-h">{t('beside.unsure')}</h2>
				<p class="muted">{t('beside.unsureHint')}</p>
				<ul>{#each parts.unsure as m (m.match.number)}{@render pair(m)}{/each}</ul>
			</section>
		{/if}
	{/if}
	<section aria-labelledby="only-h">
		<h2 id="only-h">{t(found ? 'beside.only' : 'beside.apart')}</h2>
		<p class="muted">{t(found ? 'beside.onlyHint' : 'beside.apartHint')}</p>
		<div class="sides">
			{#each parts.alone as list, i (i)}
				<section class="card" aria-label={t(NAMES[i])}><p class="which">{t(NAMES[i])}</p>{@render lone(list)}</section>
			{/each}
		</div>
	</section>
	{#if parts.refused.length && found?.mine}
		<details><summary>{t('beside.refused', { n: parts.refused.length })}</summary><ul>{#each parts.refused as m (m.match.number)}{@render pair(m)}{/each}</ul></details>
	{/if}
	{#if found}
		<p class="muted by">{t('beside.foundBy', { x: found.model, date: day(found.created_at) })}</p>
		{#if session.handle && !waiting}<details class="card"><summary>{t('beside.again')}</summary>{@render form()}</details>{/if}
	{/if}
{:else if !error}
	<Skeleton variant="header" />
	<Skeleton variant="lines" count={5} />
{/if}

<style>
	h1 { margin: 14px 0 18px; }
	h2, h3, h4, p, ul { margin: 0; }
	h2 { font-size: 1.35rem; }
	h3 { margin-top: 10px; font-size: 1.1rem; }
	h4 { font-size: 1rem; overflow-wrap: anywhere; }
	p { max-width: 46rem; line-height: 1.5; overflow-wrap: anywhere; }
	.crumb { text-decoration: none; color: var(--ink-3); }
	.sides { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px 28px; }
	@media (max-width: 760px) { .sides { grid-template-columns: minmax(0, 1fr); } }
	.sides > div, .sides > section { display: grid; gap: 10px; align-content: start; margin: 0; }
	.which { font-weight: 650; }
	.question { font-size: 1.1rem; }
	.card { padding: clamp(16px, 2vw, 24px); border: none; border-radius: 14px; }
	section { display: grid; gap: 12px; margin: 28px 0 0; }
	ul { display: grid; gap: 14px; padding: 0; list-style: none; }
	li.card { display: grid; gap: 12px; margin: 0; }
	.point { display: grid; gap: 2px; }
	.point a { color: inherit; text-decoration-color: var(--rule); text-underline-offset: 3px; }
	.point a:hover { text-decoration-color: currentColor; }
	h4:not(:first-of-type) { margin-top: 12px; }
	.sides details[open] { display: grid; gap: 10px; }
	.counts { margin: 24px 0 12px; font-size: 1.1rem; }
	.by { margin-top: 20px; }
	.notice { margin: 0 0 8px; }
	form { display: flex; flex-wrap: wrap; gap: 12px 16px; align-items: end; }
	form p { flex: 1 0 100%; }
	label { display: grid; gap: 4px; }
	select, button { min-height: 44px; }
	button { padding: 0 18px; font-size: 1rem; font-weight: 600; }
	.quiet { justify-self: start; margin: -8px 0 -12px; padding: 0; border: none; background: none; color: var(--ink-3); font-size: .9rem; font-weight: 400; text-decoration: underline; text-underline-offset: 3px; }
	summary { cursor: pointer; font-weight: 600; }
	details > ul, details > form { margin-top: 14px; }
	details { margin-top: 20px; }
	.sides details { margin: 0; }
</style>
