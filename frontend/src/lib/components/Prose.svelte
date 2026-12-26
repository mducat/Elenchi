<script lang="ts">
	// A text that an agent wrote in one go, in short paragraphs and lists.
	import { parts } from '$lib/prose';

	let { text }: { text: string } = $props();
</script>

<div class="prose">
	{#each parts(text) as p, i (i)}
		{#if p.items}
			{#if p.title}<p class="title">{p.title}</p>{/if}
			<ul>{#each p.items as x, k (k)}<li>{x}</li>{/each}</ul>
		{:else}<p>{p.text}</p>{/if}
	{/each}
</div>

<style>
	.prose { display: grid; gap: 10px; max-width: 46rem; line-height: 1.55; overflow-wrap: anywhere; }
	p { margin: 0; }
	.title { margin-top: 10px; font-weight: 650; }
	ul { display: grid; gap: 8px; margin: 0; padding-left: 1.2rem; }
</style>
