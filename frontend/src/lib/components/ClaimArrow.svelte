<script lang="ts">
	// The arrow from a claim to the one it bears on, drawn upwards. In a wide container
	// (ArgumentFigure) it turns to the right.
	import type { Snippet } from 'svelte';

	let { dashed = false, children }: { dashed?: boolean; children: Snippet } = $props();
</script>

<p class="arrow" class:dashed>
	<span class="line" aria-hidden="true"><svg viewBox="0 0 16 14"><path d="M0 14 8 0l8 14z" /></svg></span>
	<span class="word">{@render children()}</span>
</p>

<style>
	.arrow { display: flex; align-items: stretch; gap: 14px; margin: 0; padding-left: 20px; min-height: 50px; }
	.line { flex: none; position: relative; width: 16px; margin: 4px 0; }
	.line::before { content: ''; position: absolute; left: 6.5px; top: 8px; bottom: 0; border-left: 3px solid var(--ink); }
	.dashed .line::before { border-left-style: dashed; }
	svg { position: absolute; top: 0; left: 0; width: 16px; height: 14px; fill: var(--ink); }
	.word { align-self: center; padding: 8px 0; line-height: 1.35; }
	.word::first-letter { text-transform: uppercase; }
	@container (min-width: 620px) {
		.arrow { flex-direction: column; justify-content: center; gap: 4px; padding: 0; min-height: 0; text-align: center; }
		.word { order: -1; padding: 0; }
		.line { width: auto; height: 16px; margin: 0; }
		.line::before { left: 0; right: 6px; top: 6.5px; bottom: auto; border-left: none; border-top: 3px solid var(--ink); }
		.dashed .line::before { border-top-style: dashed; }
		svg { left: auto; right: -1px; top: 1px; transform: rotate(90deg); }
	}
</style>
