<script lang="ts">
	// What one does with a sentence that somebody else wrote: agree, object to it, or limit it.
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { PointSaying } from '$lib/types';

	let { claim, writes, signedIn, replying, onreply, onchange }: {
		claim: PointSaying; writes: boolean; signedIn: boolean;
		/** What the reader is answering, if it is this. */
		replying?: 'against' | 'limit';
		onreply: (limits: boolean) => void; onchange: () => void;
	} = $props();
	let error = $state('');

	async function agree() {
		error = '';
		try {
			await (claim.accepted ? api.unaccept : api.accept)('statements', claim.id);
			onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

{#if signedIn}
	<div class="gestures">
		<button aria-pressed={claim.accepted} onclick={agree}>{t('own.agree')}</button>
		{#if writes}
			<button aria-pressed={replying === 'against'} onclick={() => onreply(false)}>{t('own.disagree')}</button>
			<button aria-pressed={replying === 'limit'} onclick={() => onreply(true)}>{t('points.yesBut')}</button>
		{/if}
	</div>
	{#if claim.accepted}<small role="status">{t('points.noted')}</small>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
{/if}

<style>
	.gestures { display: flex; flex-wrap: wrap; gap: 6px; }
	button { flex: 1 0 auto; min-height: 44px; padding: 6px 10px; border-color: var(--field); border-radius: 10px; background: transparent; font-size: 1rem; font-weight: 600; }
	button[aria-pressed='true'] { background: var(--ink); border-color: var(--ink); color: var(--paper); }
	small { font-size: .92rem; color: var(--ink-3); }
	p { margin: 0; }
</style>
