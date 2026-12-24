<script lang="ts">
	// A few words that somebody else will read: why a proposal is refused, or what a refusal missed.
	import { onMount } from 'svelte';
	import { errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';

	let { label, hint, submit, onsay, onclose }: {
		label: string; hint: string; submit: string;
		onsay: (text: string) => Promise<unknown>; onclose: () => void;
	} = $props();
	const LEAST = 10; // characters, like the server
	const id = $props.id();
	let text = $state('');
	let error = $state('');
	let field = $state<HTMLTextAreaElement | null>(null);
	onMount(() => field?.focus());

	async function say(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await onsay(text.trim());
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<form onsubmit={say}>
	<label for={id}>{label}</label>
	<textarea {id} rows="2" required minlength={LEAST} maxlength="1000" aria-describedby={`${id}-hint`} bind:value={text} bind:this={field}></textarea>
	<p id={`${id}-hint`}>{hint}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<div class="row">
		<button class="primary" type="submit">{submit}</button>
		<button type="button" onclick={onclose}>{t('home.cancel')}</button>
	</div>
</form>

<style>
	form { display: grid; gap: 8px; }
	label { margin: 0; font-size: 1.06rem; font-weight: 600; color: var(--ink); }
	textarea { min-height: 4rem; }
	p { margin: 0; color: var(--ink-3); }
	p.error { color: var(--attack); }
	.row { margin-top: 4px; gap: 8px 12px; }
	button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; }
	button:not(.primary) { border-color: var(--field); background: transparent; }
</style>
