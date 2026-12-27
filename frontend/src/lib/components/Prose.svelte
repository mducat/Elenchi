<script lang="ts">
	// A text that an agent wrote in one go, in short paragraphs and lists. `sources`: the pages that it cites by number.
	import { parts } from '$lib/prose';
	import type { SourcedFact } from '$lib/types';
	import Cited from './Cited.svelte';

	let { text, sources }: { text: string; sources?: SourcedFact[] } = $props();
</script>

{#snippet said(x: string)}{#if sources}<Cited text={x} {sources} />{:else}{x}{/if}{/snippet}

<div class="prose">
	{#each parts(text) as p, i (i)}
		{#if p.items}
			{#if p.title}<p class="title">{p.title}</p>{/if}
			<ul>{#each p.items as x, k (k)}<li>{@render said(x)}</li>{/each}</ul>
		{:else}<p>{@render said(p.text!)}</p>{/if}
	{/each}
</div>

<style>
	.prose { display: grid; gap: 10px; max-width: 46rem; line-height: 1.55; overflow-wrap: anywhere; }
	p { margin: 0; }
	.title { margin-top: 10px; font-weight: 650; }
	ul { display: grid; gap: 8px; margin: 0; padding-left: 1.2rem; }
</style>
