<script lang="ts">
	// The way out of a debate that agents had: what an agent that took no side recommends, with what is still held against
	// it, then how it came to that. It comes before the summary of the positions. Whoever ran the agents starts the search.
	import { untrack } from 'svelte';
	import { commands, launchResolution, linked, MODELS, openConnector, watchConnectors } from '$lib/agents.svelte';
	import { api, errorMessage } from '$lib/api';
	import { day, i18n, t } from '$lib/i18n.svelte';
	import { spaced } from '$lib/prose';
	import { costOf, readResolution } from '$lib/resolution';
	import { session } from '$lib/session.svelte';
	import type { Exchange, Resolution, ResolutionView, SourcedFact } from '$lib/types';
	import AgentCommand from './AgentCommand.svelte';
	import Cited from './Cited.svelte';
	import Prose from './Prose.svelte';
	import ProposedWayOut from './ProposedWayOut.svelte';
	import ResolutionPlan from './ResolutionPlan.svelte';
	import ResolutionTurn from './ResolutionTurn.svelte';

	/** `known`: what the page read, so that nothing moves once it is read again. */
	let { debateId, version, open, known, exchange }: { debateId: string; version: number; open: boolean; known: ResolutionView | null; exchange?: Exchange } = $props();

	let view = $state<ResolutionView | null>(untrack(() => known));
	let error = $state('');
	let busy = $state(false);
	let model = $state('sonnet');
	const found = $derived(view?.found);
	const waiting = $derived(open ? view?.waiting : undefined);
	const read = $derived(found ? readResolution(found) : null);
	const sofar = $derived(waiting ? readResolution(waiting) : null);
	const canStart = $derived(!!view?.can_start && open && session.stale !== 'api');
	const mine = $derived(!!waiting?.mine && !!waiting.next?.person && !waiting.outdated);
	const sides = $derived(!exchange ? [] : exchange.between_camps ? exchange.camps.filter((c) => c.joined && c.answer).map((c) => c.name) : ['FOR', 'AGAINST']);
	// The side that the reader held in the debate stays theirs.
	const held = $derived(exchange?.seats.find((s) => s.side && s.by === session.handle)?.side ?? '');
	let chosen = $state<string>();
	const defend = $derived(chosen ?? held);
	const name = (x: string) => (x === 'FOR' || x === 'AGAINST' ? t(`seat.${x}`) : x);
	const who = (x: { side: string; person: boolean }) => name(x.side) + (x.person ? ` (${t('resolve.person')})` : '');
	const site = (url: string) => new URL(url).hostname.replace(/^www\./, '');

	let reads = 0;
	async function load() {
		const n = ++reads;
		const got = await api.resolution(debateId);
		if (n === reads) view = got; // not what was read before an action, if it comes after
	}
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
	$effect(() => {
		void version;
		void session.handle;
		load().then(() => (error = ''), (e) => (error = errorMessage(e)));
	});
	const connector = $derived(openConnector());
	const command = $derived(waiting ? commands[waiting.id] : undefined);
	const runs = $derived(canStart || !!waiting?.can_run || !!waiting?.run); // here, by the reader
	$effect(() => (runs ? watchConnectors() : undefined));
	const connected = $derived(connector?.id);
	$effect(() => {
		if (connected === undefined && !linked.list) return; // not known yet
		if (untrack(() => waiting?.run)) load().catch(() => {}); // whether it still runs
	});

	const start = () => act(async () => {
		const as = MODELS.find(([, id]) => id === model)![0];
		const made = await api.startResolution(debateId, { model: as, defend: defend || undefined });
		await launchResolution(debateId, made.id, as, made.secret);
	});
	const run = (r: Resolution) => act(async () => {
		await api.runResolution(debateId, r.id);
		delete commands[r.id];
	});
	const stop = (r: Resolution) => act(async () => {
		await api.stopResolution(debateId, r.id);
		delete commands[r.id];
	});
</script>

{#snippet form()}
	{@const [least, most] = costOf(view!.turns)}
	<form onsubmit={(e) => { e.preventDefault(); start(); }}>
		<label>{t('resolve.who')}
			<select value={defend} onchange={(e) => (chosen = e.currentTarget.value)}><option value="">{t('resolve.agents')}</option>{#each sides as s (s)}<option value={s}>{t('resolve.me', { x: name(s) })}</option>{/each}</select>
		</label>
		<label>{t('agents.model')}
			<select bind:value={model}>{#each MODELS as [as, id] (id)}<option value={id}>{as}</option>{/each}</select>
		</label>
		<p class="muted">{t('resolve.cost', { n: view!.turns, a: least.toLocaleString(i18n.locale), b: most.toLocaleString(i18n.locale) })}</p>
		<button class="primary" type="submit" disabled={busy}>{t(connector ? 'resolve.launch' : 'resolve.prepare')}</button>
		<p class="muted">{#if connector}{t('resolve.on', { x: connector.name })}{:else if linked.list}{t('agents.noConnector')} <a href="/llm">{t('agents.openIt')}</a>{/if}</p>
	</form>
{/snippet}

{#snippet pivots(list: NonNullable<typeof read>['pivots'])}
	<div class="stage">
		<h3>{t('resolve.pivots')}</h3>
		{#each list as s (s.side)}
			<div>
				<h4>{who(s)}</h4>
				{#if s.pivots.length}
					<ul>
						{#each s.pivots as p, i (i)}
							<li>
								<p class="muted">{spaced(p.point)}</p>
								<p><strong>{t(`resolve.${p.kind}`)}{' : '}</strong>{spaced(p.change)}</p>
								{#if p.finding}<p><strong class={p.finding.verdict}>{t(`resolve.${p.finding.verdict}`)}.</strong> {spaced(p.finding.finding)}{#if p.finding.url}{' '}<a href={p.finding.url} target="_blank" rel="noopener noreferrer nofollow">{p.finding.source || site(p.finding.url)}</a>{/if}</p>{/if}
							</li>
						{/each}
					</ul>
				{:else}<p class="muted">{t('resolve.said')}</p>{/if}
			</div>
		{/each}
	</div>
{/snippet}

{#snippet page(s: SourcedFact)}{spaced(s.text)}{' '}<a href={s.url} target="_blank" rel="noopener noreferrer nofollow">{s.source || site(s.url)}</a>{/snippet}

{#snippet stands(list: SourcedFact[])}
	{#if list.length}<div class="stage"><h3>{t('resolve.situation')}</h3><ul>{#each list as s, i (i)}<li>{@render page(s)}</li>{/each}</ul></div>{/if}
{/snippet}

{#if mine && waiting && sofar}
	{#key `${waiting.id} ${waiting.next!.number}`}<ResolutionTurn {debateId} resolution={waiting} proposals={sofar.proposals} onchange={load} />{/key}
{/if}

{#if found && read?.conclusion}
	{@const c = read.conclusion}
	{@const sources = c.sources ?? []}
	<section class="card found" aria-labelledby="way-h">
		<div>
			<h2 id="way-h">{t('resolve.title')}</h2>
			<p class="muted">{t('resolve.what', { x: found.model })}{#if open}{' '}<a href="/debates/{debateId}/synthesis">{t('resolve.conclude')}</a>{/if}</p>
		</div>
		{#if found.outdated}<p class="notice">{t('resolve.outdated')}</p>{/if}
		<div class="lead"><Prose text={c.text} {sources} /></div>
		<p><strong>{t(`resolve.confidence.${c.confidence}`)}</strong> <Cited text={c.because} {sources} /></p>
		{#if c.plan}<ResolutionPlan plan={c.plan} {sources} />{/if}
		{#if c.choices}
			<div class="stage">
				<h3>{t('resolve.depends')}</h3>
				{#each c.choices as o (o.proposal)}
					{@const p = read.recommended.find((x) => x.number === o.proposal)}
					<div class="choice">
						<h4>{t('resolve.ifValue', { x: o.value })}</h4>
						<p>{#if p?.proposal}<strong>{t('resolve.choose', { x: p.proposal.title })}</strong>{' '}{/if}<Cited text={o.why} {sources} /></p>
						{#if p}<ProposedWayOut of={p} leftOut={c.left_out} {sources} />{/if}
					</div>
				{/each}
			</div>
		{:else}
			<div class="stage">
				<h3>{t('resolve.recommended')}</h3>
				{#each read.recommended as p (p.number)}<ProposedWayOut of={p} leftOut={c.left_out} {sources} />{/each}
			</div>
		{/if}
		{#if read.weighed.length}
			<div>
				<h3>{t('resolve.weighed')}</h3>
				<ul>{#each read.weighed as w, i (i)}<li><p>{spaced(w.finding.finding)}{#if w.finding.url}{' '}<a href={w.finding.url} target="_blank" rel="noopener noreferrer nofollow">{w.finding.source || site(w.finding.url)}</a>{/if}</p><p><strong>{t('resolve.effect')}</strong> <Cited text={w.text} {sources} /></p></li>{/each}</ul>
			</div>
		{/if}
		<div><h3>{t('resolve.changes')}</h3><ul>{#each c.changes as x, i (i)}<li><Cited text={x} {sources} /></li>{/each}</ul></div>
		{#if sources.length}<div><h3>{t('resolve.sources')}</h3><ol>{#each sources as s, i (i)}<li>{@render page(s)}</li>{/each}</ol></div>{/if}
		<details>
			<summary>{t('resolve.how')}</summary>
			<div class="inside">
				{@render pivots(read.pivots)}
				{@render stands(read.situation)}
				{#if read.others.length}<div class="stage"><h3>{t('resolve.others')}</h3>{#each read.others as p (p.number)}<ProposedWayOut of={p} />{/each}</div>{/if}
			</div>
		</details>
		<p class="muted">{t('resolve.by', { x: found.model, date: day(found.created_at) })}</p>
		{#if canStart}<details><summary>{t('resolve.again')}</summary><div class="inside">{@render form()}</div></details>{/if}
		{#if error && !waiting}<p class="error" role="alert">{error}</p>{/if}
	</section>
{/if}

{#if waiting && sofar}
	{@const n = waiting.next!}
	<section class="card" aria-labelledby="way-going-h">
		<h2 id="way-going-h">{t('resolve.going')}</h2>
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		{#if waiting.outdated}<p>{t('resolve.stale')}</p>
		{:else}
			<p role="status"><strong>{t('resolve.turn', { n: n.number, max: waiting.max_turns, x: t(`resolve.next.${n.kind}`, { x: n.side ? name(n.side) : '' }) })}</strong></p>
			{#if waiting.run}
				{@const r = waiting.run}
				<p class="muted">{t(r.state === 'HALTED' ? 'resolve.run.HALTED' : r.open ? `resolve.run.${r.state}` : 'resolve.run.closed', { x: r.connector })}{#if r.reason}{' '}{t('agents.run.reason', { x: r.reason })}{/if}</p>
			{:else}
				{#if n.person && !mine}<p class="muted">{t('resolve.waitsPerson')}</p>{/if}
				{#if command}<AgentCommand {command} />{:else if waiting.can_run && !connector}<p class="muted">{t('resolve.lost')}</p>{/if}
			{/if}
			{#if waiting.can_run && !connector && linked.list && !command}<p class="muted">{t('agents.reopen')} <a href="/llm">{t('agents.openIt')}</a></p>{/if}
		{/if}
		{#if waiting.can_stop}
			<div class="row">
				{#if waiting.can_run && connector && !waiting.outdated}<button class="primary" disabled={busy} onclick={() => run(waiting)}>{t(waiting.steps.length || waiting.run ? 'agents.resume' : 'agents.run', { x: connector.name })}</button>{/if}
				<button disabled={busy} onclick={() => stop(waiting)}>{t('resolve.stop')}</button>
			</div>
		{/if}
		{#if sofar.pivots.length}
			<details><summary>{t('resolve.sofar')}</summary>
				<div class="inside">
					{@render pivots(sofar.pivots)}
					{@render stands(sofar.situation)}
					<!-- What the others say of the proposals is not told to a person who is about to judge them. -->
					{#if sofar.proposals.length}<div class="stage"><h3>{t('resolve.proposals')}</h3>{#each sofar.proposals as p (p.number)}<ProposedWayOut of={p} trial={false} />{/each}</div>{/if}
				</div>
			</details>
		{/if}
	</section>
{:else if canStart && !found}
	<section class="card" aria-labelledby="way-start-h">
		<div>
			<h2 id="way-start-h">{t('resolve.start.title')}</h2>
			<p>{t('resolve.start.hint')}</p>
		</div>
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		{@render form()}
	</section>
{/if}

<style>
	section { display: grid; gap: 18px; margin: 0 0 20px; }
	h2, h3, h4, p, ul { margin: 0; }
	h2 { font-size: 1.3rem; }
	h2 + p { margin-top: 6px; }
	h3 { font-size: 1.05rem; }
	h4 { font-size: 1rem; overflow-wrap: anywhere; }
	p, li { max-width: 46rem; line-height: 1.5; overflow-wrap: anywhere; }
	.lead { font-size: 1.15rem; }
	.stage { display: grid; gap: 16px; }
	.choice { display: grid; gap: 10px; padding-left: 16px; border-left: 3px solid var(--rule); }
	.choice > :global(.proposal) { margin-top: 6px; }
	ul, ol { display: grid; gap: 12px; margin: 0; padding-left: 1.4rem; }
	h3 + ul, h3 + ol, h4 + ul, h4 + p { margin-top: 6px; }
	.SHOWN { color: var(--ok); }
	.REFUTED { color: var(--attack); }
	form { display: flex; flex-wrap: wrap; gap: 14px 20px; align-items: end; }
	form p { flex: 1 0 100%; max-width: 100%; }
	label { display: grid; gap: 4px; min-width: 0; max-width: 100%; }
	select { min-height: 44px; max-width: 100%; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	summary { cursor: pointer; font-weight: 600; }
	.inside { display: grid; gap: 28px; margin-top: 16px; }
	.row { display: flex; flex-wrap: wrap; gap: 10px; }
</style>
