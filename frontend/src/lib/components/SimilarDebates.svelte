<script lang="ts">
	// Tells who opens a debate that a close question was already asked, maybe concluded.
	import { api } from '$lib/api';
	import { day, i18n, t } from '$lib/i18n.svelte';
	import { guessLanguage } from '$lib/languages';
	import type { LinkedDebate } from '$lib/types';

	let { question }: { question: string } = $props();
	let found = $state<LinkedDebate[]>([]);
	$effect(() => {
		const q = question.trim();
		const language = guessLanguage(q) ?? i18n.locale;
		let current = true;
		const timer = setTimeout(async () => {
			const close = q.length < 10 ? [] : await api.similarDebates(q.slice(0, 1000), language).catch(() => []);
			if (current) found = close;
		}, q ? 600 : 0);
		return () => {
			current = false;
			clearTimeout(timer);
		};
	});
</script>

<div role="status">
	{#if found.length}
		<div class="notice">
			<strong>{t('links.similar')}</strong>
			<ul>
				{#each found as d (d.id)}
					<li><a href={`/debates/${d.id}${d.concluded_at ? '/synthesis' : ''}`} target="_blank">{d.question}</a>, {d.concluded_at ? t('links.concluded', { date: day(d.concluded_at) }) : t('links.open')}</li>
				{/each}
			</ul>
		</div>
	{/if}
</div>

<style>
	.notice { margin: 0; }
	ul { display: grid; gap: 4px; margin: 6px 0 0; padding-left: 1.1rem; }
	li { overflow-wrap: anywhere; }
</style>
