<script lang="ts">
	// The sub-questions of a debate between agents: short debates of their own, that a person opens from this one,
	// and that its summary takes up when asked. The moderator proposes some. Exchange.svelte, on the same page, follows
	// the connectors that run their agents.
	import { commands, launch, MODELS } from '$lib/agents.svelte';
	import { api, errorMessage } from '$lib/api';
	import { i18n, t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import { colours } from '$lib/theses';
	import type { Exchange, SubQuestions } from '$lib/types';
	import AgentCommand from './AgentCommand.svelte';
	import Prose from './Prose.svelte';

	let { debateId, subs, latest, onchange }: { debateId: string; subs: SubQuestions; latest?: Exchange; onchange: () => Promise<void> } = $props();

	let error = $state('');
	let busy = $state(false);
	/** The one whose form is open: a proposed one, or '' for one's own. */
	let preparing = $state<string | null>(null);
	let question = $state('');
	let left = $state<string[]>([]); // camps that do not come
	let turns = $state(16);
	let model = $state('sonnet');

	// About what a turn cost in the first long debates, with what the models read.
	const PER_TURN = [16_000, 22_000];
	const tokens = (n: number, to: number) => (Math.round(n / to) * to).toLocaleString(i18n.locale);

	const camps = $derived(subs.camps);
	const come = $derived(camps.filter((c) => !left.includes(c)));
	const paint = $derived(colours([], camps));
	/** The colour that a camp has in the first debate, also when it speaks here with another one. */
	const colour = (name: string) => {
		const same = camps.find((c) => c === name) ?? camps.find((c) => name.startsWith(c));
		return same ? paint({ model: `(${same})` }) : '--camp: var(--rule)';
	};
	const some = $derived(subs.opened.length + subs.proposed.length > 0);
	/** The moderator could open one during the debate, and did not. */
	const none = $derived(!!latest?.ended_at && !!latest.opens_questions && !subs.opened.some((s) => s.by_moderator));
	const reason = $derived(latest?.turns.findLast((x) => x.not_opened)?.not_opened);
	const mayOpen = $derived(subs.can_open && session.stale !== 'api');

	async function act(work: () => Promise<unknown>) {
		error = '';
		busy = true;
		try {
			await work();
		} catch (e) {
			error = errorMessage(e);
		}
		await onchange();
		busy = false;
	}

	function prepare(id: string, text = '') {
		preparing = id;
		question = text;
		left = [];
	}
	const open = () => act(async () => {
		const made = await api.openSubQuestion(debateId, { question, proposed: preparing || undefined, camps: come.length ? come : undefined });
		preparing = null;
		const name = MODELS.find(([, id]) => id === model)![0];
		const started = await api.startExchange(made.id, { model: name, max_turns: turns, camps: true });
		await launch(started.exchange, started.secret);
		if (commands[started.exchange.id]) commands[made.id] = commands[started.exchange.id]; // no connector is open
	});
	const update = (x: Exchange) => act(async () => {
		const made = await api.updateSummary(debateId, x.id);
		await launch(made.exchange, made.secret);
		document.getElementById('agents-h')?.scrollIntoView({ block: 'start' }); // where the command is
	});
	const dismiss = (id: string) => act(() => api.dismissSubQuestion(debateId, id));
</script>

{#if some || none || (subs.can_open && latest)}
<section aria-labelledby="subs-h">
	<div>
		<h2 id="subs-h">{t('subs.title')}</h2>
		<p class="muted">{t('subs.hint')}</p>
	</div>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if none}<p>{t('subs.notOpened')}{#if reason}{' '}{t('subs.notOpenedWhy', { x: reason })}{/if}</p>{/if}
	{#if !some && latest}<p>{t(latest.next ? 'subs.soon' : 'subs.none')}</p>{/if}
	{#each subs.opened as s (s.id)}
		{@const command = commands[s.id]}
		<article class="card" aria-labelledby="sub-{s.id}">
			{#if s.by_moderator}<p class="muted">{t('subs.opened')}</p>{/if}
			<h3 id="sub-{s.id}"><a href="/debates/{s.id}">{s.question}</a></h3>
			<p class="muted">{t(`subs.state.${s.state}`, { n: s.state === 'RUNNING' ? s.turns + 1 : s.turns, max: s.max_turns ?? 0 })}{#if s.counted}{' · '}{t('subs.counted')}{/if}</p>
			{#if s.by_moderator && s.why}<p>{s.why}</p>{/if}
			{#if s.camps.length}
				<ul class="camps">{#each s.camps as c (c.name)}<li style={colour(c.name)}><strong>{c.name}</strong> {c.text}</li>{/each}</ul>
			{/if}
			{#if s.summary}
				<div class="summary"><strong>{t('subs.summary')}</strong><Prose text={s.summary} /></div>
			{/if}
			{#if s.state === 'WAITING'}<p><a class="btn" href="/debates/{s.id}">{t('agents.start')}</a></p>
			{:else if s.state === 'RUNNING' && command}<AgentCommand {command} />{/if}
		</article>
	{/each}
	{#if subs.can_update && latest && subs.update_turns && session.stale !== 'api'}
		<div class="card update">
			<button class="primary" disabled={busy} onclick={() => update(latest)}>{t('subs.update')}</button>
			<p class="muted">{t(latest.between_camps ? 'subs.updateCamps' : 'subs.updateSides', { n: subs.update_turns, x: tokens(subs.update_turns * PER_TURN[0], 5000) })}</p>
		</div>
	{/if}
	{#each subs.proposed as p (p.id)}
		<article class="card proposed" aria-labelledby="sub-{p.id}">
			<p class="muted">{t('subs.proposed')}</p>
			<h3 id="sub-{p.id}">{p.question}</h3>
			{#if p.why}<p>{p.why}</p>{/if}
			{#if preparing === p.id}{@render form()}
			{:else if mayOpen}
				<div class="row">
					<button disabled={busy} onclick={() => prepare(p.id, p.question)}>{t('subs.prepare')}</button>
					<button disabled={busy} onclick={() => dismiss(p.id)}>{t('subs.dismiss')}</button>
				</div>
			{/if}
		</article>
	{/each}
	{#if preparing === ''}<div class="card">{@render form()}</div>
	{:else if mayOpen && latest?.ended_at}<button class="own" onclick={() => prepare('')}>{t(some ? 'subs.own' : 'subs.first')}</button>{/if}
	{#snippet form()}
		<form onsubmit={(e) => { e.preventDefault(); open(); }}>
			<label class="wide">{t('subs.question')}
				<textarea bind:value={question} rows="2" minlength="3" maxlength="1000" required></textarea>
			</label>
			{#if camps.length}
				<fieldset class="wide">
					<legend>{t('subs.camps')}</legend>
					{#each camps as c (c)}
						<label style={colour(c)}><input type="checkbox" checked={!left.includes(c)} onchange={(e) => (left = e.currentTarget.checked ? left.filter((x) => x !== c) : [...left, c])} />{c}</label>
					{/each}
				</fieldset>
				<p class="muted wide">{t(come.length < 2 ? 'subs.tooFew' : 'subs.campsHint')}</p>
			{:else}
				<p class="muted wide">{t('subs.noCamps')}</p>
			{/if}
			<label>{t('agents.turns')}
				<select bind:value={turns}>{#each [12, 16, 24] as n (n)}<option value={n}>{t('agents.turnsOf', { n })}</option>{/each}</select>
			</label>
			<label>{t('agents.model')}
				<select bind:value={model}>{#each MODELS as [name, id] (id)}<option value={id}>{name}</option>{/each}</select>
			</label>
			<p class="muted wide">{t('subs.cost', { x: tokens(turns * PER_TURN[0], 50_000), y: tokens(turns * PER_TURN[1], 50_000) })}</p>
			<button class="primary" type="submit" disabled={busy || (camps.length > 0 && come.length < 2)}>{t('subs.open')}</button>
			<button type="button" onclick={() => (preparing = null)}>{t('subs.cancel')}</button>
		</form>
	{/snippet}
</section>
{/if}

<style>
	section { display: grid; gap: 14px; margin: 0 0 28px; }
	h2, h3, p, ul { margin: 0; }
	h2 { font-size: 1.3rem; scroll-margin-top: 96px; }
	h3 { font-size: 1.1rem; overflow-wrap: anywhere; }
	p { max-width: 46rem; overflow-wrap: anywhere; }
	article { display: grid; gap: 10px; }
	.card { margin: 0; }
	.proposed { border-style: dashed; }
	.camps { display: grid; grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr)); gap: 8px; padding: 0; list-style: none; }
	.camps li { padding: 8px 12px; border-radius: 10px; background: var(--camp); color: var(--claim-ink); line-height: 1.4; overflow-wrap: anywhere; }
	.camps strong { display: block; }
	.summary { display: grid; gap: 6px; }
	.update { display: grid; gap: 8px; justify-items: start; }
	.row { display: flex; flex-wrap: wrap; gap: 10px; }
	button, .btn { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	.btn { line-height: 42px; }
	.own { justify-self: start; }
	form { display: flex; flex-wrap: wrap; gap: 14px 20px; align-items: end; }
	form .wide { flex: 1 0 100%; max-width: 100%; }
	label { display: grid; gap: 4px; }
	textarea { min-height: 0; }
	select { min-height: 44px; max-width: 100%; }
	fieldset { display: flex; flex-wrap: wrap; gap: 8px; margin: 0; padding: 0; border: 0; }
	legend { margin-bottom: 4px; padding: 0; }
	fieldset label { display: flex; align-items: center; gap: 8px; min-height: 44px; padding: 0 14px; border-radius: 10px; background: var(--camp); color: var(--claim-ink); }
	input[type='checkbox'] { width: auto; min-height: 0; }
</style>
