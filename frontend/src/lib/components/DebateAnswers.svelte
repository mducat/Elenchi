<script lang="ts">
	// What it takes to read a debate from its question: a first list of possible answers, then
	// what each claim does to them. The answers themselves are in DebateSummary.
	import { api, errorMessage, HttpError } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { DebateAnswers } from '$lib/types';
	import { onScreen, writer } from '$lib/writing.svelte';
	import AnswerFields from './AnswerFields.svelte';
	import LinkClaims from './LinkClaims.svelte';

	let { debateId, answers, onchange }: { debateId: string; answers: DebateAnswers; onchange: () => unknown } = $props();

	let first = $state<string[]>([]);
	let error = $state('');
	const written = $derived(first.map((a) => a.trim()).filter(Boolean));

	async function start(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		for (const text of written) {
			try {
				await api.addAnswer(debateId, { text });
			} catch (err) {
				if (err instanceof HttpError && err.body?.code === 'already_answer') continue; // written twice
				error = errorMessage(err);
				break;
			}
		}
		onchange();
	}
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if answers.answers.length}
	<!-- Before a debate has defined its concepts, no claim can be linked yet. -->
	{#if answers.unlinked.length && !onScreen.defining}
		<section class="card" aria-labelledby="unlinked-h">
			<h3 id="unlinked-h">{t('answers.unlinked')}</h3>
			{#if writer.handle}<p class="muted">{t('answers.unlinkedHint')}</p>{/if}
			<LinkClaims {debateId} claims={answers.unlinked} answers={answers.answers} {onchange} />
		</section>
	{/if}
{:else if writer.handle}
	<form class="card" onsubmit={start} aria-labelledby="which-h">
		<h3 id="which-h">{t('answers.which')}</h3>
		{#if answers.suggested.length}<p class="muted"><strong>{t('answers.whichSuggested')}</strong></p>{/if}
		<p class="muted">{t('answers.whichHint')}</p>
		<AnswerFields bind:answers={first} suggested={answers.suggested.map((s) => s.text)} />
		{#if written.length}<button class="start" type="submit">{t('answers.start', { n: written.length })}</button>{/if}
	</form>
{/if}

<style>
	.card { margin: 0; }
	h3 { font-size: 1.35rem; margin: 0 0 4px; }
	.muted { max-width: 46rem; margin: 0 0 14px; }
	.error { margin: 0; }
	.start { display: block; min-height: 44px; margin-top: 22px; padding: 0 20px; border: 2px solid var(--ink); background: transparent; font-size: 1rem; font-weight: 700; }
</style>
