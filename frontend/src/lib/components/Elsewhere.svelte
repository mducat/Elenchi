<script lang="ts">
	// The other debates that discuss a claim, and what is made of it there.
	import { api, errorMessage } from '$lib/api';
	import { madeOfIt, placeOf } from '$lib/elsewhere';
	import { day, t } from '$lib/i18n.svelte';
	import type { ClaimElsewhere } from '$lib/types';
	import { writer } from '$lib/writing.svelte';

	let { links, onchange }: {
		/** Of one claim. */
		links: ClaimElsewhere[];
		/** Reads them again. */
		onchange: () => unknown;
	} = $props();
	let error = $state('');

	async function undo(l: ClaimElsewhere) {
		error = '';
		try {
			await api.unlinkClaims(l.claim_id, l.statement_id);
			await onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<div role="group" aria-label={t('links.also')}>
	<strong>{t('links.also')}</strong>
	<ul>
		{#each links as l (l.debate.id + l.statement_id)}
			<li>
				<a href={placeOf(l)}>{l.debate.question}</a>
				<span>{l.debate.concluded_at ? t('links.concluded', { date: day(l.debate.concluded_at) }) : t('links.open')}</span>
				<p>
					{madeOfIt(l)}
					{#if l.statement_id !== l.claim_id}{t('links.inOtherWords', { x: l.text })}{/if}
					{#if l.removable && writer.handle}<button onclick={() => undo(l)}>{t('links.undo')}</button>{/if}
				</p>
			</li>
		{/each}
	</ul>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
</div>

<style>
	ul { display: grid; gap: 10px; margin: 6px 0 0; padding: 0; list-style: none; }
	li { padding-left: 12px; border-left: 3px solid var(--accent); line-height: 1.4; overflow-wrap: anywhere; }
	a { font-weight: 600; }
	span { color: var(--ink-3); }
	span::before { content: '· '; }
	p { margin: 2px 0 0; color: var(--ink-2); }
	p.error { color: var(--attack); }
	button { padding: 0; border: none; background: none; color: var(--accent); font-size: inherit; text-decoration: underline; text-underline-offset: 3px; }
</style>
