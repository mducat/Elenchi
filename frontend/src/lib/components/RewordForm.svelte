<script lang="ts">
	// Clearer words for the question of a debate or for one of its answers. Whoever may not change them
	// proposes them. The words that the debate takes in several senses are told: they are often why.
	import { onMount } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { Concept, DebateConcepts, DebateWordings, WordingProposal } from '$lib/types';

	let { debateId, answer, was, may, concepts, proposal, ondone, onclose }: {
		debateId: string;
		/** The answer to reword; the question without it. */
		answer?: string;
		/** Its current words. */
		was: string;
		/** The reader changes them; otherwise, they propose. */
		may: boolean;
		concepts: DebateConcepts | null;
		/** What the reader starts from. */
		proposal?: WordingProposal;
		ondone: (w: DebateWordings) => unknown; onclose: () => void;
	} = $props();
	const id = $props.id();
	// svelte-ignore state_referenced_locally
	let text = $state(proposal?.text ?? was);
	// svelte-ignore state_referenced_locally
	let reason = $state(proposal?.reason ?? '');
	let error = $state('');
	let field = $state<HTMLTextAreaElement | null>(null);
	onMount(() => field?.focus());

	const says = (words: string, name: string) => words.toLocaleLowerCase().includes(name.toLocaleLowerCase());
	const clashes = (c: Concept) => !!concepts && [...concepts.clashes, ...concepts.likely_clashes].some((k) => k.concept_id === c.id);
	const vague = $derived((concepts?.concepts ?? []).filter((c) => says(was, c.name) && (c.meanings.length > 1 || clashes(c))));

	async function save(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await ondone(await api.reword(debateId, { answer, was, text: text.trim(), reason: reason.trim() || undefined, proposal: proposal?.id }));
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<form class="card" onsubmit={save} aria-label={t(answer ? 'reword.answer' : 'reword.question')}>
	<label for={id}>{t(answer ? 'reword.answer' : 'reword.question')}</label>
	<textarea {id} rows="3" required minlength="3" maxlength={answer ? 500 : 1000} aria-describedby={`${id}-hint`} bind:value={text} bind:this={field}></textarea>
	{#if vague.length}
		<div class="vague">
			<p>{t('reword.vague')}</p>
			<ul>
				{#each vague as c (c.id)}
					<li><strong>{c.name}</strong><ul>{#each c.meanings as m (m.statement_id)}<li>{m.text}</li>{/each}</ul></li>
				{/each}
			</ul>
		</div>
	{/if}
	<input aria-label={t('reword.reason')} placeholder={t('reword.reason')} maxlength="500" bind:value={reason} />
	<p id={`${id}-hint`}>{t(may ? 'reword.hint' : 'reword.proposeHint')}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<div class="row">
		<button class="primary" type="submit" disabled={text.trim().length < 3 || text.trim() === was}>{t(may ? 'revise.save' : 'reword.propose')}</button>
		<button type="button" onclick={onclose}>{t('home.cancel')}</button>
	</div>
</form>

<style>
	form { display: grid; gap: 12px; width: 100%; max-width: 50rem; margin: 0; }
	label { margin: 0; font-size: 1.06rem; font-weight: 600; color: var(--ink); }
	textarea { min-height: 5rem; font-size: 1.06rem; }
	p { margin: 0; color: var(--ink-3); }
	p.error { color: var(--attack); }
	.vague ul { margin: 6px 0 0; padding-left: 1.2rem; }
	.vague > ul { padding: 0; list-style: none; }
	button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; }
	button:not(.primary) { border-color: var(--field); background: transparent; }
</style>
