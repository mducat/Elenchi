<script lang="ts">
	// A point of the debate: round when it supports, square when it objects, hollow until read.
	import { tint } from '$lib/typeColours.svelte';

	let { type, square = false, read = false, current = false }: {
		/** What it is coloured for (see `lookOf`). */
		type: string; square?: boolean; read?: boolean; current?: boolean;
	} = $props();
</script>

<span class="dot" class:square class:read class:concept={type === 'concept'} class:thesis={type === 'thesis'} class:current style={tint(type)} aria-hidden="true"></span>

<style>
	.dot {
		--edge: color-mix(in srgb, var(--t) 45%, var(--ink));
		position: relative; flex: none; display: block; width: 20px; height: 20px; border-radius: 50%;
		background: var(--t); border: 1.5px solid var(--edge);
	}
	.dot::after { content: ''; position: absolute; inset: 4px; border-radius: inherit; background: var(--surface); }
	.square { border-radius: 5px; }
	.square::after { border-radius: 2px; }
	.read::after { display: none; }
	.thesis { border-color: var(--ink); }
	.concept { width: 28px; border-radius: 999px; }
	.current { outline: 2.5px solid var(--ink); outline-offset: 3px; }
</style>
