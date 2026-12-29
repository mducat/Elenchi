<script lang="ts">
	// A critique of a calculation: what it says, what it would change, and what came of it. Whoever answers for what it
	// aims at replies here, with the changes that they make.
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { CalcChange, CalcCritique, CalcModel, CalcVerdict, DebateCalculation } from '$lib/types';
	import CalcEffect from './CalcEffect.svelte';

	let { debateId, critique, outcome, listed = false, target, onopen, onchange }: {
		debateId: string; critique: CalcCritique; outcome: CalcModel['outcome']; /** Among all those of a version, and not at the point that it aims at. */ listed?: boolean; /** The name of what it aims at. */ target?: string;
		/** Shows what it aims at, when this is not there already. */ onopen?: () => void; onchange: (c: DebateCalculation) => void;
	} = $props();

	let replying = $state(false);
	let verdict = $state<CalcVerdict>('ACCEPT');
	let text = $state('');
	let made = $state<CalcChange[]>([]);
	let error = $state('');
	/** All of it is read where it aims, unless it waits for the reader. */
	const short = $derived(!!onopen && !critique.can_reply);
	const who = $derived(critique.speaker ?? critique.author ?? critique.model ?? t('calc.somebody'));

	function start() {
		made = structuredClone($state.snapshot(critique.changes)) as CalcChange[];
		[verdict, text, error, replying] = ['ACCEPT', '', '', true];
	}
	async function run(what: () => Promise<DebateCalculation>) {
		error = '';
		try {
			onchange(await what());
			replying = false;
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const reply = (e: SubmitEvent) => {
		e.preventDefault();
		const changes = verdict === 'REFUSE' ? [] : verdict === 'ACCEPT' ? critique.changes : ($state.snapshot(made) as CalcChange[]);
		return run(() => api.replyToCalcCritique(debateId, critique.id, { verdict, text, changes }));
	};
	const remove = () => run(async () => { await api.removeCalcCritique(debateId, critique.id); return api.calculation(debateId); });
</script>

<article>
	<h3>{#if onopen}<button class="link" onclick={onopen}>{target}</button>{:else if listed}{target ?? t(`calc.critique.${critique.kind}`)}{:else}{t('calc.contests', { x: who })}{/if}</h3>
	<p class="by">{listed ? t('calc.critiqueBy', { x: who }) : critique.version_id ? '' : t('calc.onShared')}</p>
	{#if !short}<p class="text">{critique.text}</p>{/if}
	{#if critique.was !== undefined && critique.would !== undefined}<p class="effect"><CalcEffect was={critique.was} would={critique.would} {outcome} /></p>
	{:else}<p class="by">{t('calc.noFigure')}</p>{/if}
	{#if critique.url && !short}<p class="by"><a href={critique.url} target="_blank" rel="noopener noreferrer nofollow">{t('calc.openPage')}</a>{#if critique.quote}{' '}<q>{critique.quote}</q>{/if}</p>{/if}
	{#if critique.reply}
		<div class:reply={!short}>
			<p><strong>{t(`calc.verdict.${critique.reply.verdict}`)}</strong>{#if critique.reply.text && !short}<br />{critique.reply.text}{/if}</p>
			{#if critique.reply.not_applied}<p class="lost">{t('calc.notApplied')}</p>{/if}
		</div>
	{/if}
	{#if replying}
		<form onsubmit={reply}>
			<fieldset>
				<legend>{t('calc.yourReply')}</legend>
				{#each ['ACCEPT', 'PARTLY', 'REFUSE'] as const as v (v)}<label class="inline"><input type="radio" bind:group={verdict} value={v} /> {t(`calc.answer.${v}`)}</label>{/each}
			</fieldset>
			{#if verdict === 'ACCEPT' && critique.changes.length}<p class="by">{t('calc.acceptHint')}</p>{/if}
			{#if verdict === 'PARTLY'}
				{#each made as c, i (i)}
					{#if c.value !== undefined}<label>{t('calc.yourValue', { x: c.id })}<input type="number" step="any" required bind:value={c.value} /></label>{/if}
					{#each ['formula', 'start', 'change'] as const as key (key)}
						{#if c[key] !== undefined}<label>{t('calc.yourFormula', { x: c.id })}<textarea class="mono" rows="3" required spellcheck="false" bind:value={c[key]}></textarea></label>{/if}
					{/each}
				{/each}
			{/if}
			<label>{t(verdict === 'ACCEPT' ? 'calc.replyWhyOptional' : 'calc.replyWhy')}<textarea rows="3" maxlength="3000" required={verdict !== 'ACCEPT'} bind:value={text}></textarea></label>
			<div class="row"><button class="primary">{t('calc.sendReply')}</button><button type="button" onclick={() => (replying = false)}>{t('calc.cancel')}</button></div>
		</form>
	{:else if !critique.reply}<p class="by">{t('calc.waiting')}</p>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if !replying && (critique.can_reply || critique.can_delete)}
		<div class="row">
			{#if critique.can_reply}<button onclick={start}>{t(critique.reply ? 'calc.replyAgain' : 'calc.reply')}</button>{/if}
			{#if critique.can_delete}<button class="link quiet" onclick={remove}>{t('calc.remove')}</button>{/if}
		</div>
	{/if}
</article>

<style>
	article { padding: 14px 0; border-top: 1px solid var(--rule); overflow-wrap: anywhere; }
	h3 { margin: 0; font-size: 1rem; }
	p { margin: 6px 0; max-width: 46rem; }
	.text { white-space: pre-line; }
	.by { font-size: .92rem; color: var(--ink-3); }
	.effect { font-weight: 600; }
	.reply { margin: 10px 0; padding-left: 14px; border-left: 3px solid var(--field); font-size: .95rem; }
	.lost { font-weight: 600; }
	.link { min-height: 32px; padding: 0; border: none; background: none; font-size: 1rem; font-weight: 700; text-align: left; text-decoration: underline; text-underline-offset: 3px; }
	.quiet { font-weight: 400; color: var(--ink-3); }
	form { display: grid; gap: 10px; margin: 10px 0; }
	fieldset { display: flex; flex-wrap: wrap; gap: 4px 18px; margin: 0; padding: 0; border: none; }
	fieldset label { min-height: 32px; }
	button:not(.link) { min-height: 44px; }
</style>
