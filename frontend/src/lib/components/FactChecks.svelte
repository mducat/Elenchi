<script lang="ts">
	// The real cases that agents cited and that one more agent looked up online: what it found, the page that it rests
	// on, and what the sides make of it. A check can be wrong, so whoever runs the debate can contest it.
	import { onMount } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { FACT_VERDICTS, type Exchange, type FactCheck } from '$lib/types';

	let { debateId, exchanges, onchange }: { debateId: string; exchanges: Exchange[]; onchange: () => Promise<void> } = $props();

	const all = $derived(exchanges.flatMap((x) => x.checks.map((c) => ({ ...c, mine: x.can_contest }))));
	/** What was contradicted first. */
	const shown = $derived(FACT_VERDICTS.flatMap((v) => all.filter((c) => c.verdict === v)));
	const tally = $derived(FACT_VERDICTS.map((v) => ({ v, n: all.filter((c) => c.verdict === v).length })).filter((x) => x.n));

	let contesting = $state('');
	let text = $state('');
	let error = $state('');
	let busy = $state(false);
	async function contest(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		busy = true;
		try {
			await api.contestCheck(debateId, contesting, text);
			contesting = text = '';
			await onchange();
		} catch (err) {
			error = errorMessage(err);
		}
		busy = false;
	}
	const says = (a: FactCheck['answers'][number]) => {
		const who = a.side === 'FOR' || a.side === 'AGAINST' ? t(`agents.side.${a.side}`) : a.side ?? a.by ?? t('facts.somebody');
		return t(a.accepts ? 'facts.accepts' : 'facts.contests', { x: who });
	};
	const site = (url: string) => new URL(url).hostname.replace(/^www\./, '');
	// A mark on a thesis leads here.
	onMount(() => document.getElementById(location.hash.slice(1))?.scrollIntoView({ block: 'center' }));
</script>

{#if shown.length}
<section class="card" aria-labelledby="facts-h">
	<div>
		<h2 id="facts-h">{t('facts.title')}</h2>
		<p><strong>{tally.map(({ v, n }) => t(`facts.count.${v}`, { n })).join(', ')}</strong></p>
		<p class="muted">{t('facts.hint')}</p>
	</div>
	<ul class="facts">
		{#each shown as c (c.id)}
			<li id="fact-{c.id}">
				<h3><span class="verdict {c.verdict}">{t(`facts.${c.verdict}`)}</span> {c.fact}</h3>
				<p>{c.finding}</p>
				{#if c.url}<p><a href={c.url} target="_blank" rel="noopener noreferrer nofollow">{c.source || site(c.url)}</a>{#if c.source}{' '}<span class="muted">({site(c.url)})</span>{/if}</p>{/if}
				<p class="muted">{t('facts.cited')} <a href="/statements/{c.claim.id}">{c.said ?? c.claim.text}</a>{#if c.said}{' '}{t('facts.reworded')}{/if}</p>
				{#each c.answers as a (a)}<p><strong>{says(a)}</strong> {a.text}</p>{/each}
				{#if contesting === c.id}
					<form onsubmit={contest}>
						<label>{t('facts.why')}<textarea bind:value={text} rows="2" minlength="3" maxlength="500" required></textarea></label>
						{#if error}<p class="error" role="alert">{error}</p>{/if}
						<div class="row"><button class="primary" type="submit" disabled={busy}>{t('facts.send')}</button><button type="button" onclick={() => (contesting = '')}>{t('facts.cancel')}</button></div>
					</form>
				{:else if c.mine}<button onclick={() => { contesting = c.id; text = error = ''; }}>{t('facts.contest')}</button>{/if}
			</li>
		{/each}
	</ul>
</section>
{/if}

<style>
	section { display: grid; gap: 18px; margin: 0 0 20px; }
	h2, h3, p, ul { margin: 0; }
	h2 { font-size: 1.3rem; scroll-margin-top: 96px; }
	h3 { font-size: 1.05rem; line-height: 1.45; letter-spacing: 0; }
	p, h3 { max-width: 46rem; overflow-wrap: anywhere; }
	.facts { display: grid; gap: 24px; padding: 0; list-style: none; }
	li { display: grid; gap: 6px; justify-items: start; scroll-margin-top: 96px; }
	li:target { outline: 2px solid var(--ink); outline-offset: 10px; border-radius: 4px; }
	.verdict { color: var(--ink-3); }
	.verdict::after { content: ' ·'; }
	.verdict.CONFIRMED { color: var(--ok); }
	.verdict.CONTRADICTED { color: var(--attack); }
	form { display: grid; gap: 10px; width: 100%; max-width: 46rem; }
	label { display: grid; gap: 4px; }
	textarea { min-height: 0; }
	.row { display: flex; flex-wrap: wrap; gap: 10px; }
	button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
</style>
