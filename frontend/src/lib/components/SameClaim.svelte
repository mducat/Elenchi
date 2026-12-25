<script lang="ts">
	// Looks for the claim of this debate that says the same as the current one. Those that share
	// the most words come first; the person can search with others.
	import { onMount } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import type { Point } from '$lib/argumentTree';
	import { t } from '$lib/i18n.svelte';
	import type { Repeat } from '$lib/types';
	import { likeness, wordsOf } from '$lib/words';

	let { debateId, point, points, onsaid, onclose }: {
		debateId: string; point: Point;
		/** Every point of the debate, once. */
		points: Point[];
		onsaid: (r: Repeat) => unknown; onclose: () => void;
	} = $props();

	const field = $props.id();
	const SHOWN = 8;
	let query = $state('');
	let error = $state('');
	let busy = $state(false);
	let input = $state<HTMLInputElement | null>(null);
	onMount(() => input?.focus());

	// A reason for or against a claim does not say the same as it.
	const linked = $derived(new Set([point, point.parent, ...point.children].map((p) => p?.id)));
	const others = $derived(points.filter((p) => !linked.has(p.id)).map((p) => ({ p, words: [p, ...p.wordings].map((w) => wordsOf(w.text)) })));
	const choices = $derived.by(() => {
		const asked = wordsOf(query);
		const words = asked.length ? asked : wordsOf(point.text);
		return others
			.map(({ p, words: said }) => ({ p, score: Math.max(...said.map((s) => (asked.length && !asked.every((w) => s.some((x) => x.startsWith(w))) ? 0 : likeness(words, s) || Number(!!asked.length)))) }))
			.filter((x) => x.score > 0)
			.sort((a, b) => b.score - a.score)
			.slice(0, SHOWN)
			.map((x) => x.p);
	});

	async function say(other: string) {
		error = '';
		busy = true;
		try {
			await onsaid(await api.compareClaims(debateId, point.id, other, true));
		} catch (e) {
			error = errorMessage(e);
			busy = false;
		}
	}
</script>

<div class="card">
	<label for={field}>{t('same.search')}</label>
	<input id={field} type="search" maxlength="200" bind:value={query} bind:this={input} aria-describedby={`${field}-hint`} />
	<p id={`${field}-hint`}>{t('same.hint')}</p>
	{#if choices.length}
		<ul>
			{#each choices as c (c.first)}
				<li>
					<span id={`${field}-${c.id}`}>{c.text}</span>
					<button disabled={busy} aria-describedby={`${field}-${c.id}`} onclick={() => say(c.id)}>{t('same.say')}</button>
				</li>
			{/each}
		</ul>
	{:else}
		<p role="status">{t(query.trim() ? 'same.none' : 'same.noneClose')}</p>
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<button class="cancel" onclick={onclose}>{t('home.cancel')}</button>
</div>

<style>
	.card { display: grid; gap: 8px; }
	label { margin: 0; font-size: 1.06rem; font-weight: 600; color: var(--ink); }
	input { min-height: 44px; }
	p { margin: 0; color: var(--ink-3); }
	p.error { color: var(--attack); }
	ul { display: grid; gap: 8px; max-height: 22rem; margin: 6px 0; padding: 0; overflow-y: auto; list-style: none; }
	li { display: flex; gap: 8px 16px; align-items: center; justify-content: space-between; padding: 10px 10px 10px 14px; border-radius: 10px; background: var(--surface); line-height: 1.35; overflow-wrap: anywhere; }
	button { flex: none; min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
	.cancel { justify-self: start; margin-top: 4px; }
	@media (max-width: 560px) { li { flex-direction: column; align-items: flex-start; } }
</style>
