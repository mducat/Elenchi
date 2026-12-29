<script lang="ts">
	// Agents that debate in turn, in a debate of language models: getting them ready, following
	// them, stopping them. They run on the machine of who asked: on the connector that they left open, or
	// else with the command shown here once.
	import { commands, launch, linked, modelNote, offers, openConnector, watchConnectors } from '$lib/agents.svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import { untrack } from 'svelte';
	import type { DebateAnswers, DebateDocument, DebateRef, Exchange } from '$lib/types';
	import AgentCommand from './AgentCommand.svelte';
	import ModelPicker from './ModelPicker.svelte';
	import Prose from './Prose.svelte';
	import SentDocuments from './SentDocuments.svelte';
	import YourTurn from './YourTurn.svelte';

	/** `parent`: the debate that this one is a sub-question of. `documents`: those of a private debate, for its members. `known`: what the page read, so that nothing moves once it is read again. */
	let { debateId, version, open, answers, known, checks, starts, calculates, parent, documents, isPrivate = false }: { debateId: string; version: number; open: boolean; answers: DebateAnswers['answers']; known: Exchange[]; starts: boolean; calculates: boolean; checks: number; parent?: DebateRef; documents?: DebateDocument[]; isPrivate?: boolean } = $props();
	const sub = $derived(!!parent);

	let all = $state<Exchange[] | null>(untrack(() => (known.length ? known : null)));
	let error = $state('');
	let busy = $state(false);
	let answer = $state('');
	let model = $state('Claude Sonnet');
	let turns = $state(untrack(() => (sub ? 16 : 24)));
	let camps = $state(untrack(() => sub));
	let defend = $state<'' | 'FOR' | 'AGAINST' | 'CAMP'>(''); // the side that the reader takes from the start
	let opens = $state(true);
	const last = $derived(all?.[0]);
	/** The side that the reader holds, and those that agents do. */
	const seat = $derived(last?.next ? last.seats.find((s) => s.by === session.handle) : undefined);
	const others = $derived(last?.next ? last.seats.filter((s) => s !== seat && s.side) : []);
	const free = $derived((last?.between_camps ? last.camps.filter((c) => c.joined).map((c) => c.name) : ['FOR', 'AGAINST']).filter((x) => !last?.seats.some((s) => s.side === x)));
	const speaks = $derived(last?.next?.person ? last.seats.find((s) => !s.side || s.side === (last.next!.camp ?? last.next!.role)) : undefined);
	const sideName = (x: string) => (x === 'FOR' || x === 'AGAINST' ? t(`seat.${x}`) : x);
	const command = $derived(last ? commands[last.id] : undefined);
	const moderated = $derived(last?.turns.filter((x) => x.role === 'MODERATOR' && (x.note || x.directions.length)) ?? []);
	/** The turn of the last summary: another one may be on its way, with the sub-questions. */
	const summary = $derived(last?.ended_at && last.end_reason !== 'STOPPED' && last.turns.at(-1)?.role === 'MODERATOR' ? last.turns.length : last?.updates_after);
	const updated = $derived(!!last?.updates_after && last.updates_after !== summary);
	const latest = $derived(moderated.find((x) => x.number === summary) ?? moderated.at(-1));
	const earlier = $derived(moderated.filter((x) => x !== latest));
	const words = $derived(last?.turns.filter((x) => x.role !== 'MODERATOR' && x.note && x.number > (last.updates_after ?? 0)) ?? []); // what the sub-questions change for each side
	const granted = $derived(last?.turns.flatMap((x) => x.granted.map((c) => ({ ...c, role: x.role, camp: x.camp, person: x.person }))) ?? []);
	const canStart = $derived(!!session.handle && open && !last?.next && session.stale !== 'api' && (!isPrivate || !!documents));
	/** What agents may be given: a sub-question has the documents of the larger debate too. */
	let larger = $state<{ of: string; list: DebateDocument[] } | null>(null);
	$effect(() => {
		const of = isPrivate && canStart && parent?.id;
		if (of) api.documents(of).then((list) => (larger = { of, list }), (e) => (error = errorMessage(e)));
	});
	const files = $derived([...(documents ?? []).map((d) => ({ ...d, debate: debateId })), ...(larger?.list ?? []).map((d) => ({ ...d, debate: larger!.of }))]);
	const given = $derived(files.filter((d) => d.for_agents).length);

	let reads = 0;
	async function load() {
		const n = ++reads;
		const found = await api.exchanges(debateId);
		if (n === reads) all = found; // not what was read before an action, if it comes after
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
		void session.handle; // who may stop it
		load().then(() => (error = ''), (e) => (error = errorMessage(e))); // the buttons stay usable meanwhile: a click would be lost
	});
	const connector = $derived(openConnector());
	const searches = $derived(offers().find((o) => o.name === model)?.searches);
	const runs = $derived(!!canStart || !!last?.can_run || !!last?.run); // here, by the reader
	$effect(() => (runs ? watchConnectors() : undefined));
	const connected = $derived(connector?.id);
	$effect(() => {
		if (connected === undefined && !linked.list) return; // not known yet
		if (untrack(() => last?.run)) act(async () => {}); // whether it still runs
	});
	const start = () => act(async () => {
		const made = await api.startExchange(debateId, { model, answer: camps ? undefined : answer || undefined, max_turns: turns, camps, opens_questions: opens && !sub, defend: defend || undefined });
		await launch(made.exchange, made.secret);
	});
	const take = (x: Exchange, side: string) => act(() => api.takeSeat(debateId, x.id, side));
	const leave = (x: Exchange, side?: string) => act(() => api.leaveSeat(debateId, x.id, side));
	const run = (x: Exchange) => act(async () => {
		await api.runExchange(debateId, x.id);
		delete commands[x.id];
	});
	const stop = (x: Exchange) => act(async () => {
		await api.stopExchange(debateId, x.id);
		delete commands[x.id];
	});
</script>

{#if last?.next?.person && seat && open}
	{#key `${last.id} ${last.next.number} ${seat.side ?? ''}`}<YourTurn exchange={last} side={seat.side} onchange={load} />{/key}
{/if}
{#if last || canStart || error}
<section class="card" aria-labelledby="agents-h">
	<h2 id="agents-h">{t('agents.title')}</h2>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if last}
		{#if last.answer}<p class="muted">{t('agents.about', { x: last.answer.text, model: last.model })}</p>
		{:else if last.camps?.length}<p class="muted">{t('agents.camps', { x: last.camps.filter((c) => c.joined).map((c) => c.name).join(', '), model: last.model })} <a href="/debates/{debateId}?tab=arguments&read=camps">{t('agents.seeCamps')}</a></p>{/if}
		<p role="status"><strong>
			{#if last.aside}{t('agents.aside', { n: last.aside.turns + 1, max: last.aside.max_turns })}
			{:else if last.next?.person}{t(speaks?.by === session.handle ? 'seat.waitsYou' : 'seat.waits', { n: last.next.number, max: last.max_turns, x: speaks?.by ?? t('seat.aPerson') })}
			{:else if last.next}{t('agents.waiting', { n: last.next.number, max: last.max_turns, role: t(`agents.role.${last.next.role}`, { x: last.next.camp ?? '' }) })}
			{:else if last.end_reason}{t(`agents.end.${last.end_reason}`, { n: last.turns.length })}{/if}
		</strong></p>
		{#if last.aside}<p><a href="/debates/{last.aside.debate_id}">{last.aside.question}</a></p><p class="muted">{t('agents.asideHint')}</p>
		{:else if last.led}<p class="muted">{t('agents.led')}</p>
		{:else if last.next?.phase === 'DEFINE'}<p class="muted">{t('agents.defining')}</p>
		{:else if last.next && last.updates_after}<p class="muted">{t(last.between_camps ? 'agents.updatingCamps' : 'agents.updating')}</p>
		{:else if last.next?.closing}<p class="muted">{t('agents.closing')}</p>{/if}
		{#if last.next && !last.next.person && last.calculation_step}{@const c = last.calculation_step}<p class="muted">{t(c.step === 'REPLY' && !c.camp ? 'agents.calculates.REPLY_SHARED' : `agents.calculates.${c.step}`, { x: c.camp ?? '' })}</p>{/if}
		{#if last.not_calculated}<p class="muted">{t('agents.notCalculated', { x: last.not_calculated })}</p>{/if}
		{#if last.next && last.run}
			{@const r = last.run}
			<p class="muted">{t(r.state === 'HALTED' ? 'agents.run.HALTED' : r.open ? `agents.run.${r.state}` : 'agents.run.closed', { x: r.connector })}{#if r.reason}{' '}{t('agents.run.reason', { x: r.reason })}{/if}</p>
		{:else if command && last.next}<AgentCommand {command} />{/if}
		{#if seat?.side || others.length}
			<ul class="seats">
				{#if seat?.side}<li>{t('seat.youHold', { x: sideName(seat.side) })} <button disabled={busy} onclick={() => leave(last)}>{t('seat.giveBack')}</button></li>{/if}
				{#each others as o (o.side)}<li>{t('seat.holds', { by: o.by ?? t('seat.aPerson'), x: sideName(o.side!) })}{#if last.can_stop}{' '}<button disabled={busy} onclick={() => leave(last, o.side)}>{t('seat.giveBack')}</button>{/if}</li>{/each}
			</ul>
		{/if}
		{#if last.can_defend && !seat && free.length}
			<details>
				<summary>{t('seat.take')}</summary>
				<p class="muted">{t('seat.takeHint')}</p>
				<div class="row">{#each free as x (x)}<button disabled={busy} onclick={() => take(last, x)}>{t('seat.takeSide', { x: sideName(x) })}</button>{/each}</div>
			</details>
		{/if}
		{#if last.next && last.can_stop}
			{#if !command && !last.run && !last.led && !(last.can_run && connector)}<p class="muted">{t('agents.lost')}</p>{/if}
			{#if last.can_run && !connector && linked.list}<p class="muted">{t('agents.reopen')} <a href="/llm">{t('agents.openIt')}</a></p>{/if}
			<div class="row">
				{#if last.can_run && connector}<button class="primary" disabled={busy} onclick={() => run(last)}>{t(last.turns.length || last.run ? 'agents.resume' : 'agents.run', { x: connector.name })}</button>{/if}
				<button disabled={busy} onclick={() => stop(last)}>{t('agents.stop')}</button>
			</div>
		{/if}
		{#if latest}
			{@render said([latest])}
			{#if words.length}
				<div>
					<h3 id="words-h">{t('agents.words')}</h3>
					<dl aria-labelledby="words-h">{#each words as w (w.number)}<dt>{w.person ? `${w.camp ?? t(`seat.${w.role as 'FOR' | 'AGAINST'}`)} (${t('seat.aPerson')})` : (w.camp ?? t(`agents.side.${w.role as 'FOR' | 'AGAINST'}`))}</dt><dd><Prose text={w.note ?? ''} /></dd>{/each}</dl>
				</div>
			{/if}
			{#if granted.length}
				<div>
					<h3 id="granted-h">{t('agents.granted')}</h3>
					<ul aria-labelledby="granted-h">{#each granted as g (g)}<li>{g.person ? t('seat.grants', { x: g.camp ?? t(`seat.${g.role as 'FOR' | 'AGAINST'}`) }) : t(`agents.grants.${g.role}`, { x: g.camp ?? '' })} <a href="/statements/{g.id}">{g.said ?? g.text}</a></li>{/each}</ul>
				</div>
			{/if}
			{#if earlier.length}
				<details><summary>{t('agents.earlier', { n: earlier.length })}</summary>{@render said(earlier)}</details>
			{/if}
		{/if}
	{:else}
		<p class="muted">{t('agents.intro')}</p>
	{/if}
	{#if isPrivate && documents}<SentDocuments {debateId} version={last?.turns.length} />{/if}
	{#snippet said(list: Exchange['turns'])}
		<dl>
			{#each list as n (n.number)}
				<dt>{n.number === summary ? t(updated ? 'agents.summaryUpdated' : 'agents.summary') : n.number === last?.updates_after ? t('agents.summaryBefore') : t('agents.note', { n: n.number })}</dt>
				<dd>
					{#if n.note}<Prose text={n.note} />{/if}
					{#if n.directions.length}<ul aria-label={t('agents.directions')}>{#each n.directions as d}<li>{d}</li>{/each}</ul>{/if}
					{#if n.asks?.length}<ul aria-label={t('agents.asks')}>{#each n.asks as a}<li>{t(last?.between_camps ? 'agents.asks.CAMP' : a.to === 'FOR' ? 'agents.asks.FOR' : 'agents.asks.AGAINST', { x: a.to })} {#if a.claim}<a href="/statements/{a.claim.id}">{a.text}</a>{:else}{a.text}{/if}</li>{/each}</ul>{/if}
				</dd>
			{/each}
		</dl>
	{/snippet}
	{#snippet form()}
		<form onsubmit={(e) => { e.preventDefault(); start(); }}>
			<label class="wide">{t('agents.format')}
				<select value={camps ? 'camps' : ''} onchange={(e) => { camps = !!e.currentTarget.value; defend = ''; turns = sub ? 16 : camps ? 40 : 24; }}>
					<option value="">{t('agents.twoSides')}</option><option value="camps">{t('agents.manyCamps')}</option>
				</select>
			</label>
			{#if camps}
				<p class="muted wide">{t(sub ? 'agents.campsSub' : answers.length ? 'agents.campsHint' : 'agents.campsNew')}</p>
			{:else if answers.length > 1}
				<label class="wide">{t('agents.answer')}
					<select bind:value={answer}>{#each answers as a, i (a.statement_id)}<option value={i ? a.statement_id : ''}>{a.text}</option>{/each}</select>
				</label>
			{:else if !answers.length}
				<p class="muted wide">{t('agents.noAnswer')}</p>
			{/if}
			<label class="wide">{t('seat.who')}
				<select bind:value={defend}>
					<option value="">{t('seat.agents')}</option>
					{#if camps}<option value="CAMP">{t('seat.meCamp')}</option>{:else}<option value="FOR">{t('seat.meFOR')}</option><option value="AGAINST">{t('seat.meAGAINST')}</option>{/if}
				</select>
			</label>
			<ModelPicker bind:value={model} />
			<label>{t('agents.turns')}
				<select bind:value={turns}>{#each sub ? [12, 16, 24] : [12, 24, 40] as n (n)}<option value={n}>{t('agents.turnsOf', { n })}</option>{/each}</select>
			</label>
			{#if !sub}
				<label class="wide check"><input type="checkbox" bind:checked={opens} /><span>{t('agents.opens')} <span class="muted">{t('agents.opensHint')}</span></span></label>
			{/if}
			{#if isPrivate}
				<div class="given">
					<h3>{given ? t('given.some', { n: given }) : t('given.none')}</h3>
					<p>{t('given.what')}</p>
					{#if files.length}
						<ul>{#each files as d (d.id)}<li><a href="/debates/{d.debate}/documents/{d.id}">{d.name}</a> <strong>{t(d.for_agents ? 'given.yes' : 'given.no')}</strong>{#if d.for_agents}<span class="muted">{t(d.sheets.length ? 'given.table' : 'given.text')}</span>{/if}</li>{/each}</ul>
						<p><a href="/debates/{parent && !documents?.length ? parent.id : debateId}?tab=documents">{t('given.change')}</a></p>
					{/if}
					<p>{t('given.offline')}</p>
				</div>
			{/if}
			<p class="muted wide">{t('agents.cost')}{' '}{modelNote(model, isPrivate ? undefined : 'agents.unsearched')}{#if camps && calculates && !parent}{' '}{t('agents.calculation')}{/if}{#if !isPrivate && searches}{' '}{#if starts && !parent && !known.some((x) => x.situation_missing)}{t('agents.starts')}{' '}{/if}{checks ? t('agents.checks', { n: checks }) : t('agents.noChecks')} <a href="/debates/{debateId}/settings">{t('agents.setChecks')}</a>{/if}</p>
			<button class="primary" type="submit" disabled={busy || !model || (isPrivate && !!parent && !larger)}>{t(isPrivate ? (connector ? 'given.launch' : 'given.start') : connector ? 'agents.launch' : 'agents.start')}</button>
			<p class="muted wide">{#if connector}{t('agents.on', { x: connector.name })}{:else if linked.list}{t('agents.noConnector')} <a href="/llm">{t('agents.openIt')}</a>{/if}</p>
		</form>
	{/snippet}
	{#if canStart}
		{#if last}<details><summary>{t('agents.again')}</summary>{@render form()}</details>{:else}{@render form()}{/if}
	{/if}
</section>
{/if}

<style>
	section { display: grid; gap: 14px; margin: 0 0 20px; }
	h2, h3, p, dl, dd { margin: 0; }
	h3 { font-size: 1rem; }
	h2 { font-size: 1.3rem; scroll-margin-top: 96px; }
	.muted { max-width: 46rem; }
	form { display: flex; flex-wrap: wrap; gap: 14px 20px; align-items: end; }
	details form, details dl { margin-top: 14px; }
	summary { cursor: pointer; font-weight: 600; }
	form .wide { flex: 1 0 100%; max-width: 100%; }
	.given { flex: 1 0 100%; display: grid; gap: 10px; min-width: 0; max-width: 46rem; padding: 16px 18px; border: 1px solid var(--field); border-radius: 10px; background: var(--paper); }
	.given ul { margin: 0; padding: 0; list-style: none; }
	.given li { display: flex; flex-wrap: wrap; gap: 2px 12px; overflow-wrap: anywhere; }
	.given li a { min-width: 0; }
	label { display: grid; gap: 4px; }
	.check { display: flex; align-items: start; gap: 10px; }
	.check input { flex: none; width: 20px; height: 20px; margin: 2px 0 0; }
	select { min-height: 44px; max-width: 100%; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	dl { display: grid; gap: 4px; max-width: 46rem; }
	dt { font-weight: 650; }
	h3 + dl { margin-top: 8px; }
	.seats { margin: 0; padding: 0; list-style: none; }
	.seats button { margin-left: 8px; }
	details .row { margin-top: 12px; }
	ul { display: grid; gap: 8px; margin: 10px 0 0; padding-left: 1.2rem; }
	dd { margin-bottom: 18px; overflow-wrap: anywhere; }
</style>
