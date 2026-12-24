<script lang="ts">
	// A point of the debate: round when it supports, square when it objects, hollow until read.
	import { tint } from '$lib/typeColours.svelte';

	let { type, square = false, read = false, thesis = false, current = false }: {
		type: string; square?: boolean; read?: boolean; thesis?: boolean; current?: boolean;
	} = $props();
</script>

<span class="dot" class:square class:read class:thesis class:current style={tint(type)} aria-hidden="true"></span>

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
	.thesis { background: var(--ink); border-color: var(--ink); }
	.current { outline: 2.5px solid var(--ink); outline-offset: 3px; }
</style>
