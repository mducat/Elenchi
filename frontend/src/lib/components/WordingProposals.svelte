<script lang="ts">
	// The clearer words that somebody, or the moderator of an exchange, proposes for the question of a
	// debate or for one of its answers. Whoever may change them takes them up, as they are or not.
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { Debate, DebateConcepts, DebateWordings, WordingProposal } from '$lib/types';
	import RewordForm from './RewordForm.svelte';

	let { debate, wordings, concepts, onchange }: {
		debate: Debate; wordings: DebateWordings; concepts: DebateConcepts | null;
		/** Reloads the debate. */
		onchange: () => unknown;
	} = $props();

	let error = $state('');
	let editing = $state<WordingProposal | null>(null);
	const by = (p: WordingProposal) => p.model ?? p.author ?? t('notif.someone');
	async function act(work: () => Promise<unknown>) {
		error = '';
		try {
			await work();
			await onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const adopt = (p: WordingProposal) => act(() => api.reword(debate.id, {
		answer: p.answer?.id, was: p.answer?.text ?? debate.question, text: p.text, reason: p.reason, proposal: p.id
	}));
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if wordings.proposals.length}
	<section class="card" aria-labelledby="clearer-h">
		<h2 id="clearer-h">{t('reword.clearer')}</h2>
		<ul>
			{#each wordings.proposals as p (p.id)}
				<li>
					<p class="muted">{t(p.answer ? 'reword.forAnswer' : 'reword.forQuestion', { who: by(p) })}{#if p.answer}{' '}<span class="old">{t('notif.quote', { x: p.answer.text })}</span>{/if}</p>
					{#if editing?.id === p.id && p.can_adopt}
						<RewordForm debateId={debate.id} answer={p.answer?.id} was={p.answer?.text ?? debate.question} may proposal={p} {concepts} ondone={() => { editing = null; return onchange(); }} onclose={() => (editing = null)} />
					{:else}
						<p class="new">{p.text}</p>
						{#if p.reason}<p>{t('reword.reasonIs', { x: p.reason })}</p>{/if}
						{#if p.can_adopt || p.can_dismiss}
							<div class="row">
								{#if p.can_adopt}
									<button class="primary" onclick={() => adopt(p)}>{t('reword.adopt')}</button>
									<button onclick={() => (editing = p)}>{t('revise.button')}</button>
								{/if}
								<button onclick={() => act(() => api.dismissWording(debate.id, p.id))}>{t(p.can_adopt ? 'reword.dismiss' : 'withdraw.button')}</button>
							</div>
						{/if}
					{/if}
				</li>
			{/each}
		</ul>
	</section>
{/if}

<style>
	p { margin: 0; max-width: 50rem; overflow-wrap: anywhere; }
	section { margin: 0 0 20px; }
	h2 { margin: 0; font-size: 1.3rem; }
	ul { display: grid; gap: 24px; margin: 12px 0 0; padding: 0; list-style: none; }
	li { display: grid; gap: 8px; }
	li :global(form) { padding: 0; border: none; box-shadow: none; }
	.old { color: var(--ink-2); }
	.new { font-size: 1.15rem; font-weight: 600; color: var(--ink); }
	.row { margin-top: 4px; }
	.row button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	.row button:not(.primary) { border-color: var(--field); background: transparent; }
</style>
