<script lang="ts">
	// A text that cites pages by number, as [1]: each number leads to the page.
	import { t } from '$lib/i18n.svelte';
	import { spaced } from '$lib/prose';
	import type { SourcedFact } from '$lib/types';

	let { text, sources = [] }: { text: string; sources?: SourcedFact[] } = $props();
	const parts = $derived(spaced(text).split(/(?:\s*\[(\d+)\])/)); // a text, a number, a text...
</script>

{#each parts as p, i (i)}{#if i % 2 === 0}{p}{:else}{@const s = sources[Number(p) - 1]}{#if s}<sup><a href={s.url} target="_blank" rel="noopener noreferrer nofollow" title={s.source || s.url} aria-label={t('resolve.page', { n: p, x: s.source || s.url })}>[{p}]</a></sup>{/if}{/if}{/each}

<style>
	sup { margin-left: 2px; font-size: 0.72em; line-height: 0; }
	a { padding: 4px 2px; }
</style>
