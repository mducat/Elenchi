<script lang="ts">
	// Rewording a claim. Its former words stay in its history, and what it is linked to stays linked.
	import { onMount } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';

	let { id, text, onrevised, onclose }: {
		id: string; text: string;
		/** Given the id of the new version. */
		onrevised: (id: string) => unknown;
		onclose: () => void;
	} = $props();
	const field = $props.id();
	// svelte-ignore state_referenced_locally
	let words = $state(text);
	let reason = $state('');
	let error = $state('');
	let box = $state<HTMLTextAreaElement | null>(null);
	onMount(() => box?.focus());

	async function save(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			const s = await api.reviseStatement(id, { text: words.trim(), reason: reason.trim() || t('revise.noReason') });
			await onrevised(s.id);
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<form class="card" onsubmit={save} aria-label={t('revise.title')}>
	<label for={field}>{t('revise.title')}</label>
	<textarea id={field} rows="3" required maxlength="1000" aria-describedby={`${field}-hint`} bind:value={words} bind:this={box}></textarea>
	<input aria-label={t('revise.reason')} placeholder={t('revise.reason')} minlength="3" maxlength="300" bind:value={reason} />
	<p id={`${field}-hint`}>{t('revise.hint')}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<div class="row">
		<button class="primary" type="submit" disabled={!words.trim() || words.trim() === text}>{t('revise.save')}</button>
		<button type="button" onclick={onclose}>{t('home.cancel')}</button>
	</div>
</form>

<style>
	form { display: grid; gap: 10px; }
	label { margin: 0; font-size: 1.06rem; font-weight: 600; color: var(--ink); }
	textarea { min-height: 5rem; font-size: 1.06rem; }
	p { margin: 0; color: var(--ink-3); }
	p.error { color: var(--attack); }
	button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; }
	button:not(.primary) { border-color: var(--field); background: transparent; }
</style>
