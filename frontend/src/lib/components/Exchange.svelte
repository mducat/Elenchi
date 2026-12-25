<script lang="ts">
	// Three agents that debate in turn, in a debate of language models: getting them ready, following
	// them, stopping them. They run on the machine of who asked, with the command shown here once.
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { DebateAnswers, Exchange } from '$lib/types';

	let { debateId, version, open, answers }: { debateId: string; version: number; open: boolean; answers: DebateAnswers['answers'] } = $props();

	const MODELS = [['Claude Sonnet', 'sonnet'], ['Claude Opus', 'opus'], ['Claude Haiku', 'haiku']];
	let all = $state<Exchange[] | null>(null);
	let command = $state('');
	let error = $state('');
	let copied = $state(false);
	let busy = $state(false);
	let answer = $state('');
	let model = $state('sonnet');
	let turns = $state(24);
	const last = $derived(all?.[0]);
	const notes = $derived(last?.turns.filter((x) => x.note || x.directions.length) ?? []);
	const granted = $derived(last?.turns.flatMap((x) => x.granted.map((c) => ({ ...c, role: x.role }))) ?? []);
	const canStart = $derived(!!session.handle && open && !last?.next);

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
	const start = () => act(async () => {
		const name = MODELS.find(([, id]) => id === model)![0];
		const made = await api.startExchange(debateId, { model: name, answer: answer || undefined, max_turns: turns });
		command = `python scripts/agents.py --url ${location.origin} --model ${model} --key ${made.secret}`;
		copied = false;
	});
	const stop = (x: Exchange) => act(async () => {
		await api.stopExchange(debateId, x.id);
		command = '';
	});
	async function copy() {
		try {
			await navigator.clipboard.writeText(command);
			copied = true;
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

{#if last || canStart || error}
<section class="card" aria-labelledby="agents-h">
	<h2 id="agents-h">{t('agents.title')}</h2>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if last}
		{#if last.answer}<p class="muted">{t('agents.about', { x: last.answer.text, model: last.model })}</p>{/if}
		<p role="status"><strong>
			{#if last.next}{t('agents.waiting', { n: last.next.number, max: last.max_turns, role: t(`agents.role.${last.next.role}`) })}
			{:else if last.end_reason}{t(`agents.end.${last.end_reason}`, { n: last.turns.length })}{/if}
		</strong></p>
		{#if last.next?.phase === 'DEFINE'}<p class="muted">{t('agents.defining')}</p>{/if}
		{#if command && last.next}
			<label>{t('agents.command')}
				<textarea readonly rows="3" value={command}></textarea>
			</label>
			<p class="muted">{t('agents.commandHint')}</p>
		{/if}
		{#if last.next && last.can_stop}
			<div class="row">
				{#if command}<button class="primary" onclick={copy}>{t(copied ? 'llm.copied' : 'llm.copy')}</button>{/if}
				<button disabled={busy} onclick={() => stop(last)}>{t('agents.stop')}</button>
			</div>
		{/if}
		{#if notes.length}
			{@const latest = notes.at(-1)!}
			{@render said([latest])}
			{#if granted.length}
				<div>
					<h3 id="granted-h">{t('agents.granted')}</h3>
					<ul aria-labelledby="granted-h">{#each granted as g (g.id)}<li>{t(`agents.grants.${g.role}`)} <a href="/statements/{g.id}">{g.text}</a></li>{/each}</ul>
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
				</dd>
			{/each}
		</dl>
	{/snippet}
	{#snippet form()}
		<form onsubmit={(e) => { e.preventDefault(); start(); }}>
			{#if answers.length > 1}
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
			<button class="primary" type="submit" disabled={busy}>{t('agents.start')}</button>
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
	textarea { font-family: ui-monospace, monospace; font-size: .9rem; overflow-wrap: anywhere; min-height: 0; }
	dl { display: grid; gap: 4px; max-width: 46rem; }
	dt { font-weight: 650; }
	ul { margin: 4px 0 0; padding-left: 1.2rem; }
	dd { margin-bottom: 10px; white-space: pre-line; overflow-wrap: anywhere; }
</style>
