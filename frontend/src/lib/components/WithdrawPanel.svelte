<script lang="ts" module>
	/** Something its author can take out of the debate, and what that changes. */
	export interface Withdrawal { label: string; effect: string; act: () => Promise<unknown> }
</script>

<script lang="ts">
	import { onMount } from 'svelte';
	import { errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';

	let { choices, back = t('withdraw.back'), onclose }: {
		choices: Withdrawal[];
		/** How to go back on it. */
		back?: string;
		onclose: () => void;
	} = $props();
	let error = $state('');
	let panel = $state<HTMLElement | null>(null);
	onMount(() => panel?.querySelector('button')?.focus());

	async function run(act: Withdrawal['act']) {
		error = '';
		try {
			await act();
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<div class="card" role="group" aria-label={t('withdraw.button')} bind:this={panel}>
	{#each choices as c (c.label)}
		<div class="choice">
			<button onclick={() => run(c.act)}>{c.label}</button>
			<p>{c.effect}</p>
		</div>
	{/each}
	<p>{back}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<button class="cancel" onclick={onclose}>{t('home.cancel')}</button>
</div>

<style>
	.card { display: grid; gap: 14px; }
	.choice { display: grid; gap: 6px; justify-items: start; }
	p { margin: 0; line-height: 1.45; color: var(--ink-3); }
	p.error { color: var(--attack); }
	button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; border: 2px solid var(--ink); background: transparent; }
	.cancel { justify-self: start; border: 1px solid var(--field); }
</style>
