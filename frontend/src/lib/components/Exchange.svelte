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
	let turns = $state(12);
	const last = $derived(all?.[0]);
	const notes = $derived(last?.turns.filter((x) => x.note) ?? []);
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
			<dl>
				{#each notes as n (n.number)}
					<dt>{!last.next && last.end_reason !== 'STOPPED' && n === last.turns.at(-1) ? t('agents.summary') : t('agents.note', { n: n.number })}</dt>
					<dd>{n.note}</dd>
				{/each}
			</dl>
		{/if}
	{:else}
		<p class="muted">{t('agents.intro')}</p>
	{/if}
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
				<select bind:value={turns}>{#each [6, 12, 24] as n (n)}<option value={n}>{t('agents.turnsOf', { n })}</option>{/each}</select>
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
	h2, p, dl, dd { margin: 0; }
	h2 { font-size: 1.3rem; }
	.muted { max-width: 46rem; }
	form { display: flex; flex-wrap: wrap; gap: 14px 20px; align-items: end; }
	details form { margin-top: 14px; }
	summary { cursor: pointer; font-weight: 600; }
	form .wide { flex: 1 0 100%; max-width: 100%; }
	label { display: grid; gap: 4px; }
	select { min-height: 44px; max-width: 100%; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	textarea { font-family: ui-monospace, monospace; font-size: .9rem; overflow-wrap: anywhere; min-height: 0; }
	dl { display: grid; gap: 4px; max-width: 46rem; }
	dt { font-weight: 650; }
	dd { margin-bottom: 10px; overflow-wrap: anywhere; }
</style>
