<script lang="ts">
	// The debate as a conversation reads: what people and agents wrote, oldest first.
	import { tick } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { i18n, t } from '$lib/i18n.svelte';
	import { spaced } from '$lib/prose';
	import type { InOrder } from '$lib/types';

	let { debateId, version, colour }: { debateId: string; version: unknown; colour: (camp?: string) => string } = $props();
	const STEP = 60;
	let all = $state.raw<InOrder[] | null>(null);
	let shown = $state(STEP);
	let error = $state('');
	let end = $state<HTMLElement | null>(null);

	$effect(() => {
		void version;
		void i18n.locale;
		const first = !all;
		api.inOrder(debateId).then(async (x) => {
			const more = !first && x.length > (all?.length ?? 0);
			all = x;
			await tick();
			if (first || more) end?.scrollIntoView({ block: 'end' });
		}, (e) => (error = errorMessage(e)));
	});
	const items = $derived(all?.slice(-shown) ?? []);
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if all}
	{#if all.length > shown}<button onclick={() => (shown += STEP)}>{t('points.older')}</button>{/if}
	{#if !all.length}<p class="dim">{t('points.nothingYet')}</p>{/if}
	<ol>
		{#each items as m (m.id)}
			<li class:mine={m.mine}>
				{#if !m.mine}<small><i style={colour(m.camp)}></i>{m.camp ?? m.author ?? m.llm}</small>{/if}
				{#if m.answers}<q>{spaced(m.answers)}</q>{/if}
				<p>{spaced(m.text)}</p>
			</li>
		{/each}
	</ol>
	<div bind:this={end}></div>
{:else if !error}<p class="dim" role="status">{t('common.loading')}</p>{/if}

<style>
	ol { display: flex; flex-direction: column; gap: 10px; margin: 0; padding: 0; list-style: none; }
	li { align-self: flex-start; max-width: min(88%, 36rem); padding: 10px 14px; border-radius: 16px 16px 16px 4px; background: var(--surface); overflow-wrap: anywhere; }
	.mine { align-self: flex-end; border-radius: 16px 16px 4px 16px; background: var(--ink); color: var(--paper); }
	p { margin: 0; white-space: pre-line; }
	small { display: block; font-size: .92rem; font-weight: 600; }
	i { display: inline-block; width: 10px; height: 10px; margin-right: 6px; border-radius: 50%; background: var(--camp, var(--field)); }
	q { display: block; margin: 4px 0 8px; padding: 6px 10px; border-radius: 8px; quotes: none; background: var(--paper); color: var(--ink-3); font-size: .92rem; }
	.dim { color: var(--ink-3); }
	button { min-height: 44px; margin-bottom: 12px; font-size: 1rem; }
	div { scroll-margin-bottom: 120px; }
</style>
