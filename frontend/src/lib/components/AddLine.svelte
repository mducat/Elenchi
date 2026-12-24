<script lang="ts">
	// A button that turns into a field, to add one sentence where it belongs.
	import { tick } from 'svelte';
	import { errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';

	let { label, field, maxlength, onadd }: {
		/** What the button says, then the field. */
		label: string;
		field: string;
		maxlength: number;
		onadd: (text: string) => Promise<unknown>;
	} = $props();

	let open = $state(false);
	let text = $state('');
	let error = $state('');
	let input = $state<HTMLTextAreaElement | null>(null);
	let button = $state<HTMLButtonElement | null>(null);

	async function show() {
		open = true;
		await tick();
		input?.focus();
	}
	async function close() {
		open = false;
		text = error = '';
		await tick();
		button?.focus();
	}
	async function add(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await onadd(text.trim());
			await close();
		} catch (err) {
			error = errorMessage(err);
		}
	}
	function key(e: KeyboardEvent & { currentTarget: HTMLTextAreaElement }) {
		if (e.key === 'Escape') close();
		if (e.key !== 'Enter' || e.isComposing) return;
		e.preventDefault(); // one sentence: no line break
		if (text.trim().length >= 3) e.currentTarget.form?.requestSubmit();
	}
</script>

{#if open}
	<form onsubmit={add}>
		<textarea rows="2" aria-label={field} placeholder={field} bind:this={input} bind:value={text} {maxlength} onkeydown={key}></textarea>
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<div class="row">
			<button class="primary" type="submit" disabled={text.trim().length < 3}>{t('common.add')}</button>
			<button type="button" onclick={close}>{t('home.cancel')}</button>
		</div>
	</form>
{:else}
	<button class="add" bind:this={button} onclick={show}>{label}</button>
{/if}

<style>
	form { flex: 1 0 100%; display: grid; gap: 10px; margin: 6px 0 10px; }
	textarea { min-height: 4.2rem; }
	.error { margin: 0; }
	form button { min-height: 44px; padding: 0 18px; font-size: 1rem; }
	form button[type='button'] { border-color: var(--field); background: transparent; }
	.add { min-height: 44px; padding: 0 16px; border-color: var(--field); background: transparent; font-size: 1rem; font-weight: 600; }
</style>
