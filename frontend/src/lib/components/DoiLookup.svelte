<script lang="ts">
	// Goes under the address of a source: when it is a DOI, says which publication it is and fills
	// in its title. The person still says what it is worth for the claim.
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { isDoi, reference } from '$lib/sources';
	import type { SourceFound } from '$lib/types';

	let { uri, title = $bindable(), found = $bindable(null), onfound }: {
		uri: string; title: string;
		/** What the address leads to, as long as it is this one. */
		found?: SourceFound | null;
		onfound?: (s: SourceFound) => void;
	} = $props();
	let phase = $state<'idle' | 'looking' | 'failed'>('idle');
	let problem = $state('');
	let given = ''; // the title filled in here, not by the person

	$effect(() => {
		const asked = uri.trim();
		let current = true;
		found = null;
		phase = isDoi(asked) ? 'looking' : 'idle';
		if (!isDoi(asked)) return;
		const timer = setTimeout(async () => {
			try {
				const s = await api.findSource(asked);
				if (!current) return;
				if (!title.trim() || title === given) title = given = s.source.title;
				found = s;
				phase = 'idle';
				onfound?.(s);
			} catch (e) {
				if (!current) return;
				phase = 'failed';
				problem = errorMessage(e);
			}
		}, 500);
		return () => {
			current = false;
			clearTimeout(timer);
		};
	});
</script>

<div role="status">
	{#if phase === 'looking'}
		<p>{t('source.looking')}</p>
	{:else if phase === 'failed'}
		<p>{problem}</p>
	{:else if found}
		<p><strong>{found.source.title}</strong> {reference(found.source)}</p>
		{#if found.retracted}<p class="retracted">{t('source.retractedLong')}</p>{/if}
	{/if}
</div>

<style>
	p { margin: 0; color: var(--ink-2); line-height: 1.4; overflow-wrap: anywhere; }
	strong { display: block; color: var(--ink); }
	.retracted { margin-top: 4px; font-weight: 600; color: var(--attack); }
</style>
