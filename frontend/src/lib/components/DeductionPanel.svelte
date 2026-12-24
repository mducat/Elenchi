<script lang="ts">
	// What follows from the statements of a debate and that nobody wrote, with the reasoning.
	// Accepting publishes it as a statement and an argument, which others then review.
	import { untrack } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { t } from '$lib/i18n.svelte';
	import type { Deduction, DeductionSource } from '$lib/types';
	import Skeleton from './Skeleton.svelte';

	let { debateId, onchange }: { debateId: string; onchange: () => void } = $props();

	let items = $state<(Deduction & { wording: string })[] | null>(null);
	const FEW = 3;
	let all = $state(false);
	let error = $state('');
	let published = $state('');
	let busy = $state('');

	async function load() {
		try {
			const kept = new Map(items?.map((d) => [d.key, d.wording]));
			items = (await api.deductions(debateId)).map((d) => ({ ...d, wording: kept.get(d.key) ?? d.text }));
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void debateId;
		items = null;
		all = false;
		untrack(load); // it reads the wordings being edited
	});

	async function review(d: Deduction & { wording: string }, accept: boolean) {
		error = '';
		published = '';
		busy = d.key;
		try {
			const res = await api.reviewDeduction(debateId, { key: d.key, accept, text: accept ? d.wording.trim() : undefined });
			if (res.statement_id) {
				published = res.statement_id;
				onchange();
			}
			await load(); // what was accepted may lead to more
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = '';
		}
	}
</script>

{#snippet statements(title: string, list: DeductionSource[])}
	{#if list.length}
		<p class="small label">{title}</p>
		<ul>
			{#each list as s (s.id)}
				<li>
					<a href={`/statements/${s.id}`}>{s.text}</a>
					{#if s.disputed}<span class="badge disputed">{t('ded.disputed')}</span>{/if}
				</li>
			{/each}
		</ul>
	{/if}
{/snippet}

<section class="card stack" aria-labelledby="ded-h">
	<h2 id="ded-h">{t('ded.title')}</h2>
	<p class="small muted">{t('ded.intro')}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if published}
		<p role="status">{t('ded.published')} <a href={`/statements/${published}`}>{t('ded.see')}</a></p>
	{/if}

	{#if items?.length}
		{#each all ? items : items.slice(0, FEW) as d (d.key)}
			<article class="stack" aria-label={d.text}>
				<p class="head">
					<strong>{d.text}</strong>
					<span class="badge" title={t(`ded.${d.strength}.hint`)}>{t(`ded.${d.strength}`)}</span>
				</p>
				{@render statements(t('ded.from'), d.from)}
				<details>
					<summary class="small">{t('ded.steps')}</summary>
					<ol class="small">{#each d.steps as step}<li>{step}</li>{/each}</ol>
				</details>
				{@render statements(t('ded.against'), d.against)}
				{@render statements(t('ded.proposals'), d.proposals)}
				{#if session.handle}
					<label class="small">{t('ded.wording')}
						<textarea rows="2" maxlength="2000" bind:value={d.wording}></textarea>
					</label>
					<div class="actions">
						<button class="primary" disabled={!!busy || !d.wording.trim()} onclick={() => review(d, true)}>{t('ded.accept')}</button>
						<button disabled={!!busy} onclick={() => review(d, false)}>{t('ded.reject')}</button>
					</div>
				{/if}
			</article>
		{/each}
		{#if !all && items.length > FEW}
			<button onclick={() => (all = true)}>{t('ded.more', { n: items.length - FEW })}</button>
		{/if}
	{:else if items}
		<p class="small muted">{t('ded.none')}</p>
	{:else if !error}
		<Skeleton variant="lines" count={4} />
	{/if}
</section>

<style>
	section { margin-top: 1.5rem; }
	article { border-top: 1px solid var(--rule); padding-top: .9rem; }
	p { margin: 0; }
	.head { display: flex; flex-wrap: wrap; gap: .5rem; align-items: baseline; }
	.label { font-weight: 600; }
	ul, ol { margin: 0; padding-left: 1.2rem; }
	.disputed { color: var(--attack); }
	textarea { min-height: 0; }
	.actions { display: flex; flex-wrap: wrap; gap: .5rem; }
</style>
