<script lang="ts">
	// The question of a debate, as the title of a page. A word with a hyphen stays in one piece.
	import { unbroken } from '$lib/i18n.svelte';

	let { question, language }: { question: string; language?: string } = $props();
</script>

<h1 lang={language} class:long={question.length > 80}>
	{#each unbroken(question).split(' ') as word}{#if word.includes('-') && word.length < 20}<span>{word}</span>{:else}{word}{/if}{' '}{/each}
</h1>

<style>
	h1 { margin: 0; font-size: clamp(2rem, 4vw, 3.2rem); line-height: 1.06; letter-spacing: -.035em; text-wrap: balance; overflow-wrap: anywhere; }
	.long { font-size: clamp(1.7rem, 2.9vw, 2.35rem); line-height: 1.14; letter-spacing: -.028em; }
	span { white-space: nowrap; }
</style>
