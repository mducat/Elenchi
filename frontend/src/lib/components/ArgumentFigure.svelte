<script lang="ts">
	// One link of a debate in boxes: a claim, and what supports it or objects to it.
	import { tint } from '$lib/typeColours.svelte';
	import ClaimArrow from './ClaimArrow.svelte';

	/** `type`: what gives the box its colour (see typeColours); none for the claim itself. */
	interface Box { text: string; type?: string; href?: string; onclick?: (e: MouseEvent) => void }
	let { claim, from, word, dashed = false }: { claim: Box; from: Box[]; word: string; dashed?: boolean } = $props();
</script>

{#snippet box(b: Box)}
	{#if b.href}<a class="claim-box" class:thesis={!b.type} style={tint(b.type ?? '')} href={b.href} onclick={b.onclick}>{b.text}</a>
	{:else}<div class="claim-box" class:thesis={!b.type} style={tint(b.type ?? '')}>{b.text}</div>{/if}
{/snippet}

<div class="figure">
	<div class="parts">
		<div class="to">{@render box(claim)}</div>
		<ClaimArrow {dashed}>{word}</ClaimArrow>
		<div class="from">{#each from as b}{@render box(b)}{/each}</div>
	</div>
</div>

<style>
	.figure { container-type: inline-size; }
	.from { display: grid; gap: 6px; }
	@container (min-width: 620px) {
		.parts { display: grid; grid-template-columns: minmax(0, 1fr) 150px minmax(0, 1fr); gap: 12px; align-items: center; }
		.from { order: -1; }
		.to { order: 1; }
	}
</style>
