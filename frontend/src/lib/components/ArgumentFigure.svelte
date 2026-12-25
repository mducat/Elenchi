<script lang="ts">
	// One link of a debate in boxes: a claim, and what supports it or objects to it.
	import { tOr } from '$lib/i18n.svelte';
	import { tint } from '$lib/typeColours.svelte';
	import ClaimArrow from './ClaimArrow.svelte';

	/**
	 * `type`: what gives the box its colour (see typeColours); none for a thesis.
	 * `own`: it is not the type of the argument, so the box says it.
	 */
	interface Box { text: string; type?: string; own?: boolean; href?: string; onclick?: (e: MouseEvent) => void }
	let { claim, from, word, dashed = false }: { claim: Box; from: Box[]; word: string; dashed?: boolean } = $props();
</script>

{#snippet content(b: Box)}
	{#if b.own}<small>{tOr(`scheme.${b.type}`, b.type!)}</small>{/if}{b.text}
{/snippet}
{#snippet box(b: Box)}
	{#if b.href}<a class="claim-box" class:thesis={(b.type ?? 'thesis') === 'thesis'} style={tint(b.type ?? 'thesis')} href={b.href} onclick={b.onclick}>{@render content(b)}</a>
	{:else}<div class="claim-box" class:thesis={(b.type ?? 'thesis') === 'thesis'} style={tint(b.type ?? 'thesis')}>{@render content(b)}</div>{/if}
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
	small { display: block; margin-bottom: 2px; font-size: .85rem; line-height: 1.3; }
	small::first-letter { text-transform: uppercase; }
	@container (min-width: 620px) {
		.parts { display: grid; grid-template-columns: minmax(0, 1fr) 150px minmax(0, 1fr); gap: 12px; align-items: center; }
		.from { order: -1; }
		.to { order: 1; }
	}
</style>
