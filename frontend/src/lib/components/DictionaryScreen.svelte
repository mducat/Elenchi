<script lang="ts">
	// The frame of the dictionary pages: a side panel and a graph, under the main navigation.
	import type { Snippet } from 'svelte';
	let { side, canvas }: { side: Snippet; canvas: Snippet } = $props();
</script>

<div class="screen">
	<aside class="side">{@render side()}</aside>
	<div class="canvas">{@render canvas()}</div>
</div>

<style>
	.screen { position: fixed; inset: 61px 0 0; display: grid; grid-template-columns: 21rem minmax(0, 1fr); background: var(--paper); }
	.side { overflow-y: auto; padding: 1rem 1.1rem 2rem; background: var(--surface); border-right: 1px solid var(--rule); }
	.side > :global(* + *) { margin-top: .8rem; }
	.side > :global(h1) { font-size: 1.5rem; margin-bottom: 0; }
	.canvas { position: relative; min-height: 0; }

	/* The notion being read, on both pages. */
	.side :global(.term) { padding: .8rem; border: 1px solid var(--rule); border-radius: var(--radius); background: var(--paper); }
	.side :global(.term h2) { margin-bottom: .3rem; }
	.side :global(.term p) { margin-bottom: .5rem; }
	.side :global(.term ul) { margin: 0 0 .7rem; padding: 0; list-style: none; }
	.side :global(.term li) { padding: .25rem 0; border-bottom: 1px solid var(--rule); }
	.side :global(.term .eyebrow) { margin: 0; font-size: .75rem; color: var(--ink-3); }
	.side :global(.link) { padding: 0; border: none; background: none; color: var(--accent); font-size: inherit; text-decoration: underline; }

	@media (max-width: 760px) {
		.screen { grid-template-columns: 1fr; grid-template-rows: minmax(0, 1fr) minmax(0, 1fr); }
		.side { border-right: none; border-bottom: 1px solid var(--rule); }
	}
</style>
