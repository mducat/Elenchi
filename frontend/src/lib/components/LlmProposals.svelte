<script lang="ts">
	// What language models propose for what is missing in a debate. Adding one publishes it in the
	// name of who adds it, in the words they choose; others then review its link like any other.
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { LlmProposal } from '$lib/types';
	import { writer } from '$lib/writing.svelte';

	let { debateId, items, onchange }: { debateId: string; items: LlmProposal[]; onchange: () => unknown } = $props();

	const FEW = 5;
	let all = $state(false);
	let wordings = $state<Record<string, string>>({}); // those being changed
	let error = $state('');
	let added = $state('');
	let busy = $state('');
	const wording = (p: LlmProposal) => wordings[p.id] ?? p.text;

	function reword(p: LlmProposal) {
		if (p.id in wordings) delete wordings[p.id];
		else wordings[p.id] = p.text;
	}

	async function review(p: LlmProposal, accept: boolean) {
		error = added = '';
		busy = p.id;
		try {
			const res = await api.reviewLlmProposal(debateId, p.id, accept && p.id in wordings ? { accept, text: wording(p).trim() } : { accept });
			added = res.statement_id ?? '';
		} catch (e) {
			error = errorMessage(e);
		}
		await onchange();
		busy = '';
	}
</script>

{#if items.length || added || error}
<section aria-labelledby="llm-h">
	<h2 id="llm-h">{t('llm.title')}</h2>
	<p class="intro">{t('llm.intro')}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if added}<p role="status">{t('llm.added')} <a href={`/statements/${added}`}>{t('llm.see')}</a></p>{/if}

	{#each all ? items : items.slice(0, FEW) as p (p.id)}
		{@const model = p.model || t('llm.someModel')}
		<article class="card" aria-label={p.text}>
			<p class="gap">{t(`llm.gap.${p.kind}`, { x: p.claim?.text ?? '', q: p.question ?? '', c: p.concept ?? '' })}</p>
			<p class="text">{p.text}</p>
			{#if p.in_debate}<p class="gap">{t('llm.inDebate')}</p>{/if}
			{#if p.note}<p class="gap">{t('llm.note', { x: p.note })}</p>{/if}
			<p class="gap small">{p.by ? t('llm.fromBy', { model, by: p.by }) : t('llm.from', { model })}</p>
			{#if writer.handle}
				{#if p.id in wordings}
					<label class="small">{t('llm.wording')}
						<textarea rows="2" maxlength="500" bind:value={wordings[p.id]}></textarea>
					</label>
				{/if}
				<div class="row">
					<button class="yes" disabled={!!busy || wording(p).trim().length < 3} onclick={() => review(p, true)}>{t('llm.accept')}</button>
					<button disabled={!!busy} onclick={() => reword(p)}>{t(p.id in wordings ? 'llm.keep' : 'llm.reword')}</button>
					<button disabled={!!busy} onclick={() => review(p, false)}>{t('llm.reject')}</button>
				</div>
			{/if}
		</article>
	{/each}
	{#if !all && items.length > FEW}
		<button class="more" onclick={() => (all = true)}>{t('llm.more', { n: items.length - FEW })}</button>
	{/if}
</section>
{/if}

<style>
	section { display: grid; gap: 16px; margin-bottom: 2.5rem; }
	h2, p { margin: 0; }
	.intro { max-width: 46rem; color: var(--ink-3); }
	.card { margin: 0; display: grid; gap: .7rem; }
	.gap { color: var(--ink-3); overflow-wrap: anywhere; }
	.text { font-size: 1.15rem; font-weight: 650; overflow-wrap: anywhere; }
	textarea { min-height: 0; }
	.row button { min-height: 44px; padding: 0 20px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
	.row .yes { border: 2px solid var(--ink); font-weight: 700; }
	.more { justify-self: start; }
</style>
