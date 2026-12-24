<script lang="ts">
	// Claims that bear on no answer of the debate. For each one, in turn: which answer does it
	// speak for or against?
	import { tick } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { t } from '$lib/i18n.svelte';
	import type { DebateAnswer, UnlinkedClaim } from '$lib/types';

	let { debateId, claims, answers, onchange }: {
		debateId: string; claims: UnlinkedClaim[]; answers: DebateAnswer[];
		/** Reloads the debate. */
		onchange: () => unknown;
	} = $props();

	const FEW = 5;
	let everything = $state(false);
	let error = $state('');
	/** The claim being linked: the first one until another is chosen, none once it is closed. */
	let chosen = $state<string | null>(null);
	const opened = $derived(chosen === '' || claims.some((c) => c.statement_id === chosen) ? chosen : claims[0]?.statement_id);

	let list = $state<HTMLElement | null>(null);
	async function act(work: () => Promise<unknown>) {
		error = '';
		try {
			await work();
			await onchange();
			await tick();
			list?.querySelector<HTMLElement>('.open a')?.focus(); // on to the next claim
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const link = (claim: string, answer: string, side: 'FOR' | 'AGAINST') => act(() => api.linkToAnswer(debateId, answer, side, { statement_id: claim }));
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
<ul bind:this={list}>
	{#each everything ? claims : claims.slice(0, FEW) as c (c.statement_id)}
		{@const open = !!session.handle && c.statement_id === opened}
		<li class:open>
			<div class="line">
				<p id={`claim-${c.statement_id}`}>
					<a href={`/debates/${debateId}?tab=arguments&point=${c.statement_id}`}>{c.text}</a>
					{#if c.with}<small>{t('answers.with', { n: c.with })}</small>{/if}
				</p>
				{#if session.handle}
					<button aria-expanded={open} aria-describedby={`claim-${c.statement_id}`} onclick={() => (chosen = open ? '' : c.statement_id)}>
						{open ? t('common.close') : t('answers.link')}
					</button>
				{/if}
			</div>
			{#if open}
				<ul class="answers">
					{#each answers as a (a.statement_id)}
						<li>
							<span id={`link-${a.statement_id}`}>{a.text}</span>
							<span class="sides" role="group" aria-labelledby={`link-${a.statement_id}`}>
								<button onclick={() => link(c.statement_id, a.statement_id, 'FOR')}>{t('summary.for')}</button>
								<button onclick={() => link(c.statement_id, a.statement_id, 'AGAINST')}>{t('summary.against')}</button>
							</span>
						</li>
					{/each}
				</ul>
				<button class="linkish" onclick={() => act(() => api.addAnswer(debateId, { statement_id: c.statement_id }))}>{t('answers.isAnswer')}</button>
			{/if}
		</li>
	{/each}
</ul>
{#if claims.length > FEW && !everything}
	<button class="rest" onclick={() => (everything = true)}>{t('answers.rest', { n: claims.length - FEW })}</button>
{/if}

<style>
	ul { list-style: none; margin: 0; padding: 0; }
	ul > li { padding: 12px 0; border-top: 1px solid var(--rule); }
	ul > li:first-child { border-top: none; }
	.line { display: flex; gap: 8px 20px; align-items: center; justify-content: space-between; }
	p { margin: 0; line-height: 1.4; overflow-wrap: anywhere; }
	p.error { margin-bottom: 8px; }
	a { color: var(--ink); text-decoration: none; }
	a:hover { text-decoration: underline; text-underline-offset: 3px; }
	.open a { font-size: 1.12rem; font-weight: 600; }
	small { margin-left: .4rem; font-size: .92rem; color: var(--ink-3); white-space: nowrap; }
	button { flex: none; min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }

	.answers { display: grid; gap: 8px; margin: 12px 0 6px; }
	.answers > li { display: flex; gap: 8px 20px; align-items: center; justify-content: space-between; padding: 10px 10px 10px 16px; border: none; border-radius: 10px; background: var(--paper); line-height: 1.35; overflow-wrap: anywhere; }
	.sides { flex: none; display: flex; gap: 8px; }
	.sides button { background: var(--surface); }
	.linkish { min-height: 32px; padding: 0; border: none; font-weight: 400; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	.rest { margin-top: 12px; }
	@media (max-width: 560px) { .answers > li { flex-direction: column; align-items: flex-start; } }
</style>
