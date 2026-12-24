<script lang="ts">
	// "I accept this", for a claim or for an argument with its claims. Only the reader sees it, unless they show a group it is in.
	import { acceptances, loadAcceptances } from '$lib/acceptances.svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';

	/** `first`: for a claim, the id it keeps when it is reworded. */
	let { kind, id, first = id }: { kind: 'statements' | 'inferences'; id: string; first?: string } = $props();

	const on = $derived(kind === 'statements' ? acceptances.claim(first) : acceptances.argument(id));
	let told = $state<{ text: string; undo?: () => Promise<unknown> } | null>(null);
	let error = $state('');
	$effect(() => {
		void first; // another claim in the same place
		told = null;
		error = '';
	});

	async function act(work: () => Promise<unknown>, then: typeof told) {
		error = '';
		try {
			await work();
			await loadAcceptances();
			told = then;
		} catch (e) {
			error = errorMessage(e);
		}
	}
	function toggle() {
		if (!on) return act(() => api.accept(kind, id), { text: t(kind === 'statements' ? 'accept.claimDone' : 'accept.argumentDone') });
		const lost = kind === 'statements' ? acceptances.using(first) : [];
		return act(() => api.unaccept(kind, id), !lost.length ? null : {
			text: t('accept.lost', { n: lost.length }),
			undo: () => act(async () => {
				await api.accept(kind, id);
				for (const a of lost) await api.accept('inferences', a);
			}, null)
		});
	}
</script>

<div class="accept">
	<button class:on aria-pressed={on} onclick={toggle} title={t(kind === 'statements' ? 'accept.claimHint' : 'accept.argumentHint')}>
		<svg viewBox="0 0 24 24" aria-hidden="true">{#if on}<path d="m5 12.5 4.5 4.5L19 7.5" />{:else}<circle cx="12" cy="12" r="8" />{/if}</svg>{t(kind === 'statements' ? 'accept.claim' : 'accept.argument')}
	</button>
	{#if told}
		<p role="status">{told.text}
			{#if told.undo}<button class="link" onclick={told.undo}>{t('accept.undo')}</button>{:else}<a href="/accepted">{t('accept.see')}</a>{/if}
		</p>
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
</div>

<style>
	.accept { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 14px; }
	.accept > button {
		display: inline-flex; align-items: center; gap: .45rem; min-height: 40px; padding: 0 16px 0 12px; border-color: var(--field); border-radius: 999px;
		background: transparent; font-size: 1rem; font-weight: 600;
	}
	.accept > .on { border-color: var(--ok); background: color-mix(in srgb, var(--ok) 14%, transparent); }
	svg { width: 20px; height: 20px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
	.on svg { stroke: var(--ok); stroke-width: 3; }
	p { margin: 0; color: var(--ink-3); }
	.link { padding: 0; border: none; background: none; color: var(--accent); font-size: 1rem; text-decoration: underline; text-underline-offset: 3px; }
</style>
