<script lang="ts">
	// What somebody asked to look for to answer a question, and what it came to. Anybody who takes
	// part can end it or take it up again.
	import { api, errorMessage } from '$lib/api';
	import { ago, t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { ResearchTask } from '$lib/types';
	import SayWhy from './SayWhy.svelte';

	let { task, onchange }: { task: ResearchTask; onchange: () => void } = $props();

	/** What is being said, which stays when somebody else ends the research meanwhile. */
	let ending = $state<'DONE' | 'ABANDONED' | ''>('');
	let error = $state('');
	const over = $derived(task.status === 'DONE' || task.status === 'ABANDONED');
	const where = $derived(task.status === 'DONE' ? 'research.done' : task.status === 'ABANDONED' ? 'research.givenUp' : task.outcome ? 'research.resumed' : 'research.open');

	async function end(note: string) {
		if (ending) await api.endTask(task.id, ending, note);
		ending = '';
		onchange();
	}
	async function resume() {
		error = '';
		try {
			await api.resumeTask(task.id);
			onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<div class="research">
	<p>{t(where)} <strong>{task.title}</strong></p>
	{#if !over}<p class="muted">{t('research.until', { x: task.closure_criteria })}</p>{/if}
	{#if task.outcome}
		<p class="muted">{task.outcome.author} · {ago(task.outcome.created_at)}</p>
		<p>{task.outcome.note}</p>
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if ending}
		{@const found = ending === 'DONE'}
		{#key ending}
			<SayWhy label={t(found ? 'research.found' : 'research.why')} hint={t(found ? 'research.foundHint' : 'research.whyHint')}
				submit={t(found ? 'research.end' : 'research.giveUp')} onsay={end} onclose={() => (ending = '')} />
		{/key}
	{:else if session.user}
		<div class="actions">
			{#if over}
				<button onclick={resume}>{t('research.resume')}</button>
			{:else}
				<button onclick={() => (ending = 'DONE')}>{t('research.end')}</button>
				<button onclick={() => (ending = 'ABANDONED')}>{t('research.giveUp')}</button>
			{/if}
		</div>
	{/if}
</div>

<style>
	.research { display: grid; gap: 2px; margin-top: 6px; padding-left: 14px; border-left: 3px solid var(--rule); }
	p { margin: 0; line-height: 1.45; overflow-wrap: anywhere; }
	.muted { color: var(--ink-3); }
	.error { color: var(--attack); }
	.research > :global(form) { margin-top: 10px; }
	.actions { display: flex; flex-wrap: wrap; gap: 4px 20px; }
	.actions button { min-height: 32px; padding: 0; border: none; background: none; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
</style>
