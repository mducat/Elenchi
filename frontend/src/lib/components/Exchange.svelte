<script lang="ts">
	// Agents that debate in turn, in a debate of language models: getting them ready, following
	// them, stopping them. They run on the machine of who asked: on the connector that they left open, or
	// else with the command shown here once.
	import { commands, launch, linked, MODELS, openConnector, watchConnectors } from '$lib/agents.svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import { untrack } from 'svelte';
	import type { DebateAnswers, Exchange } from '$lib/types';
	import AgentCommand from './AgentCommand.svelte';

	let { debateId, version, open, answers }: { debateId: string; version: number; open: boolean; answers: DebateAnswers['answers'] } = $props();

	let all = $state<Exchange[] | null>(null);
	let error = $state('');
	let busy = $state(false);
	let answer = $state('');
	let model = $state('sonnet');
	let turns = $state(24);
	let camps = $state(false);
	const last = $derived(all?.[0]);
	const command = $derived(last ? commands[last.id] : undefined);
	const notes = $derived(last?.turns.filter((x) => x.note || x.directions.length) ?? []);
	const granted = $derived(last?.turns.flatMap((x) => x.granted.map((c) => ({ ...c, role: x.role, camp: x.camp }))) ?? []);
	const canStart = $derived(!!session.handle && open && !last?.next && session.stale !== 'api');

	async function act(work: () => Promise<unknown>) {
		error = '';
		busy = true;
		try {
			await work();
			all = await api.exchanges(debateId);
		} catch (e) {
			error = errorMessage(e);
		}
		busy = false;
	}
	$effect(() => {
		void version;
		void session.handle; // who may stop it
		act(async () => {});
	});
	const connector = $derived(openConnector());
	const runs = $derived(!!canStart || !!last?.can_run || !!last?.run); // here, by the reader
	$effect(() => (runs ? watchConnectors() : undefined));
	const connected = $derived(connector?.id);
	$effect(() => {
		if (connected === undefined && !linked.list) return; // not known yet
		if (untrack(() => last?.run)) act(async () => {}); // whether it still runs
	});
	const start = () => act(async () => {
		const name = MODELS.find(([, id]) => id === model)![0];
		const made = await api.startExchange(debateId, { model: name, answer: camps ? undefined : answer || undefined, max_turns: turns, camps });
		await launch(made.exchange, made.secret);
	});
	const run = (x: Exchange) => act(async () => {
		await api.runExchange(debateId, x.id);
		delete commands[x.id];
	});
	const stop = (x: Exchange) => act(async () => {
		await api.stopExchange(debateId, x.id);
		delete commands[x.id];
	});
</script>

{#if last || canStart || error}
<section class="card" aria-labelledby="agents-h">
	<h2 id="agents-h">{t('agents.title')}</h2>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if last}
		{#if last.answer}<p class="muted">{t('agents.about', { x: last.answer.text, model: last.model })}</p>
		{:else if last.camps?.length}<p class="muted">{t('agents.camps', { x: last.camps.filter((c) => c.joined).map((c) => c.name).join(', '), model: last.model })} <a href="/debates/{debateId}?tab=arguments&read=camps">{t('agents.seeCamps')}</a></p>{/if}
		<p role="status"><strong>
			{#if last.next}{t('agents.waiting', { n: last.next.number, max: last.max_turns, role: t(`agents.role.${last.next.role}`, { x: last.next.camp ?? '' }) })}
			{:else if last.end_reason}{t(`agents.end.${last.end_reason}`, { n: last.turns.length })}{/if}
		</strong></p>
		{#if last.next?.phase === 'DEFINE'}<p class="muted">{t('agents.defining')}</p>
		{:else if last.next?.closing}<p class="muted">{t('agents.closing')}</p>{/if}
		{#if last.next && last.run}
			{@const r = last.run}
			<p class="muted">{t(r.state === 'HALTED' ? 'agents.run.HALTED' : r.open ? `agents.run.${r.state}` : 'agents.run.closed', { x: r.connector })}{#if r.reason}{' '}{t('agents.run.reason', { x: r.reason })}{/if}</p>
		{:else if command && last.next}<AgentCommand {command} />{/if}
		{#if last.next && last.can_stop}
			{#if !command && !last.run && !(last.can_run && connector)}<p class="muted">{t('agents.lost')}</p>{/if}
			{#if last.can_run && !connector && linked.list}<p class="muted">{t('agents.reopen')} <a href="/llm">{t('agents.openIt')}</a></p>{/if}
			<div class="row">
				{#if last.can_run && connector}<button class="primary" disabled={busy} onclick={() => run(last)}>{t(last.turns.length || last.run ? 'agents.resume' : 'agents.run', { x: connector.name })}</button>{/if}
				<button disabled={busy} onclick={() => stop(last)}>{t('agents.stop')}</button>
			</div>
		{/if}
		{#if notes.length}
			{@const latest = notes.at(-1)!}
			{@render said([latest])}
			{#if granted.length}
				<div>
					<h3 id="granted-h">{t('agents.granted')}</h3>
					<ul aria-labelledby="granted-h">{#each granted as g (g)}<li>{t(`agents.grants.${g.role}`, { x: g.camp ?? '' })} <a href="/statements/{g.id}">{g.said ?? g.text}</a></li>{/each}</ul>
				</div>
			{/if}
			{#if notes.length > 1}
				<details><summary>{t('agents.earlier', { n: notes.length - 1 })}</summary>{@render said(notes.slice(0, -1))}</details>
			{/if}
		{/if}
	{:else}
		<p class="muted">{t('agents.intro')}</p>
	{/if}
	{#snippet said(list: Exchange['turns'])}
		<dl>
			{#each list as n (n.number)}
				<dt>{!last?.next && last?.end_reason !== 'STOPPED' && n === last?.turns.at(-1) ? t('agents.summary') : t('agents.note', { n: n.number })}</dt>
				<dd>
					{n.note}
					{#if n.directions.length}<ul aria-label={t('agents.directions')}>{#each n.directions as d}<li>{d}</li>{/each}</ul>{/if}
					{#if n.asks?.length}<ul aria-label={t('agents.asks')}>{#each n.asks as a}<li>{t(last?.between_camps ? 'agents.asks.CAMP' : a.to === 'FOR' ? 'agents.asks.FOR' : 'agents.asks.AGAINST', { x: a.to })} {#if a.claim}<a href="/statements/{a.claim.id}">{a.text}</a>{:else}{a.text}{/if}</li>{/each}</ul>{/if}
				</dd>
			{/each}
		</dl>
	{/snippet}
	{#snippet form()}
		<form onsubmit={(e) => { e.preventDefault(); start(); }}>
			<label class="wide">{t('agents.format')}
				<select value={camps ? 'camps' : ''} onchange={(e) => { camps = !!e.currentTarget.value; turns = camps ? 40 : 24; }}>
					<option value="">{t('agents.twoSides')}</option><option value="camps">{t('agents.manyCamps')}</option>
				</select>
			</label>
			{#if camps}
				<p class="muted wide">{t(answers.length ? 'agents.campsHint' : 'agents.campsNew')}</p>
			{:else if answers.length > 1}
				<label class="wide">{t('agents.answer')}
					<select bind:value={answer}>{#each answers as a, i (a.statement_id)}<option value={i ? a.statement_id : ''}>{a.text}</option>{/each}</select>
				</label>
			{:else if !answers.length}
				<p class="muted wide">{t('agents.noAnswer')}</p>
			{/if}
			<label>{t('agents.model')}
				<select bind:value={model}>{#each MODELS as [name, id] (id)}<option value={id}>{name}</option>{/each}</select>
			</label>
			<label>{t('agents.turns')}
				<select bind:value={turns}>{#each [12, 24, 40] as n (n)}<option value={n}>{t('agents.turnsOf', { n })}</option>{/each}</select>
			</label>
			<p class="muted wide">{t('agents.cost')}</p>
			<button class="primary" type="submit" disabled={busy}>{t(connector ? 'agents.launch' : 'agents.start')}</button>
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
	h2 { font-size: 1.3rem; }
	.muted { max-width: 46rem; }
	form { display: flex; flex-wrap: wrap; gap: 14px 20px; align-items: end; }
	details form, details dl { margin-top: 14px; }
	summary { cursor: pointer; font-weight: 600; }
	form .wide { flex: 1 0 100%; max-width: 100%; }
	label { display: grid; gap: 4px; }
	select { min-height: 44px; max-width: 100%; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	dl { display: grid; gap: 4px; max-width: 46rem; }
	dt { font-weight: 650; }
	ul { margin: 4px 0 0; padding-left: 1.2rem; }
	dd { margin-bottom: 10px; white-space: pre-line; overflow-wrap: anywhere; }
</style>
