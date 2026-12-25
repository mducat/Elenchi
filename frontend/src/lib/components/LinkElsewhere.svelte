<script lang="ts">
	// Looks for the claim of another debate that is the same as this one. The rules miss many
	// rewordings, so the person can search with other words.
	import { onMount } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { ClaimElsewhere, SearchStatement } from '$lib/types';

	let { debateId, id, text, known, onlinked, onclose }: {
		debateId: string; id: string; text: string;
		/** Where the claim leads already. */
		known: ClaimElsewhere[];
		onlinked: () => unknown; onclose: () => void;
	} = $props();

	const field = $props.id();
	// svelte-ignore state_referenced_locally
	let query = $state(text.slice(0, 200)); // what the search takes
	let found = $state<SearchStatement[] | null>(null);
	let error = $state('');
	let input = $state<HTMLInputElement | null>(null);
	onMount(() => input?.select());

	$effect(() => {
		const q = query.trim();
		let current = true;
		const timer = setTimeout(async () => {
			try {
				const all = q.length < 2 ? null : (await api.search(q)).statements;
				if (current) found = all;
			} catch (e) {
				if (current) error = errorMessage(e);
			}
		}, 250);
		return () => {
			current = false;
			clearTimeout(timer);
		};
	});
	const choices = $derived(found
		?.map((s) => ({ ...s, debates: s.debates.filter((d) => d.id !== debateId) }))
		.filter((s) => s.id !== id && s.debates.length && !known.some((l) => l.statement_id === s.id)));

	async function link(other: string) {
		error = '';
		try {
			await api.linkClaims(id, other);
			await onlinked();
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<div class="card">
	<label for={field}>{t('links.search')}</label>
	<input id={field} type="search" maxlength="200" bind:value={query} bind:this={input} aria-describedby={`${field}-hint`} />
	<p id={`${field}-hint`}>{t('links.searchHint')}</p>
	{#if choices?.length}
		<ul>
			{#each choices as c (c.id)}
				<li>
					<div><span id={`${field}-${c.id}`}>{c.text}</span><small>{c.debates.map((d) => d.title).join(' · ')}</small></div>
					<button aria-describedby={`${field}-${c.id}`} onclick={() => link(c.id)}>{t('links.same')}</button>
				</li>
			{/each}
		</ul>
	{:else if choices}
		<p role="status">{t('links.none')}</p>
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
	small { display: block; margin-top: 2px; font-size: .92rem; color: var(--ink-3); }
	button { flex: none; min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
	.cancel { justify-self: start; margin-top: 4px; }
	@media (max-width: 560px) { li { flex-direction: column; align-items: flex-start; } }
</style>
