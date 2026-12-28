<script lang="ts">
	// What a debate between camps goes into: what would change the mind of each, the few points on which that turns, with what came
	// of them, and those that it leaves out.
	import { joined, stand } from '$lib/camps';
	import { t } from '$lib/i18n.svelte';
	import { spaced } from '$lib/prose';
	import type { Exchange } from '$lib/types';

	let { exchange: x, colour }: { exchange: Exchange; colour: (camp: string) => string } = $props();

	const dug = $derived(x.issues.filter((i) => i.kind));
	const left = $derived(x.issues.filter((i) => i.left_out));
	const camps = $derived(joined(x));
	const site = (url: string) => new URL(url).hostname.replace(/^www\./, '');
	/** Whether a camp moved, or what its reason tells on a matter of values, which nobody has to give up. */
	function moved(i: Exchange['issues'][number], camp: string) {
		const now = stand(i, camp, x.turns.length);
		if (!now) return { says: 'camps.silent' as const };
		return { says: now.changed ? 'dig.changed' as const : i.kind === 'VALUE' ? 'dig.first' as const : now.precised ? 'dig.precised' as const : 'dig.same' as const, holds: now.holds, reason: now.reason, proposes: now.proposes };
	}
</script>

{#if x.cruxes.length}
	<section aria-labelledby="crux-h">
		<h2 id="crux-h">{t('dig.minds')}</h2>
		<p class="dim">{t('dig.mindsHint')}</p>
		<ul class="cruxes">
			{#each x.cruxes as c (c.camp)}
				<li style={colour(c.camp)}>
					<strong>{c.camp}</strong>
					<p><small>{t('dig.shown')}</small>{spaced(c.shown)}</p>
					<p><small>{t('dig.then')}</small>{spaced(c.then)}</p>
				</li>
			{/each}
		</ul>
	</section>
{/if}

{#if dug.length}
	<section aria-labelledby="dug-h">
		<h2 id="dug-h">{t('dig.title', { n: dug.length })}</h2>
		<p class="dim">{t('dig.hint')}</p>
		{#each dug as i, n (i.id)}
			{@const moves = x.cruxes.filter((c) => c.issue === i.id)}
			<details open={!n}>
				<summary>
					<span class="row"><span class="kind">{t(`dig.kind.${i.kind!}`)}</span>
						{#if moves.length}<span class="dim">{t('dig.moves')}</span>{#each moves as c (c.camp)}<span class="tag" style={colour(c.camp)}>{c.camp}</span>{/each}{/if}</span>
					<strong class="question">{spaced(i.question ?? i.text)}</strong>
					{#if i.outcome}<span class="dim">{t(`dig.outcome.${i.outcome}`)}</span>{/if}
				</summary>
				<div class="in">
					<dl>
						<dt>{t('dig.how')}</dt><dd>{t(`dig.how.${i.kind!}`, { x: i.word ?? '' })}</dd>
						{#if i.verdict}
							<dt>{t('dig.found')}</dt>
							<dd><strong>{t(`facts.${i.verdict}`)}.</strong> {spaced(i.finding ?? '')}{#if i.url}{' '}<a href={i.url} target="_blank" rel="noopener noreferrer nofollow">{i.source || site(i.url)}</a>{/if}</dd>
						{/if}
						{#if i.outcome}<dt>{t('dig.result')}</dt><dd>{spaced(i.outcome_text ?? '')}</dd>
						{:else if x.next}<dt>{t('dig.result')}</dt><dd class="dim">{t('dig.going')}</dd>{/if}
						{#if i.missing}<dt>{t('dig.missing')}</dt><dd>{spaced(i.missing)}</dd>{/if}
					</dl>
					<p class="claim"><span class="dim">{t('dig.claim')}</span> {spaced(i.text)}</p>
					<ul class="said">
						{#each camps as c (c.number)}
							{@const m = moved(i, c.name)}
							<li><span><span class="tag" style={colour(c.name)}>{c.name}</span></span>
								{#if m.proposes}<p><small class="dim">{t('dig.proposes')}</small><strong>{spaced(m.proposes)}</strong></p>{/if}
								<span class="dim">{#if m.reason === undefined && m.holds === undefined}{t('camps.silent')}{:else}{t(m.holds ? 'camps.holds' : 'camps.contests')}. {t(m.says)}{/if}</span>
								{#if m.reason}<p>{spaced(m.reason)}</p>{/if}</li>
						{/each}
					</ul>
				</div>
			</details>
		{/each}
	</section>
{/if}

{#if left.length}
	<section aria-labelledby="left-h">
		<h2 id="left-h">{t('dig.left')}</h2>
		<ul class="left">{#each left as i (i.id)}<li><span>{spaced(i.text)}</span><span class="dim">{spaced(i.left_out ?? '')}</span></li>{/each}</ul>
	</section>
{/if}

<style>
	section { display: grid; gap: 12px; }
	h2, p, ul, dl, dd { margin: 0; }
	h2 { font-size: 1.3rem; }
	ul { padding: 0; list-style: none; }
	.dim { color: var(--ink-3); }
	section > .dim { max-width: 46rem; }
	.cruxes, .said { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr)); gap: 14px; }
	.cruxes li { display: grid; gap: 12px; align-content: start; padding: 18px; border-radius: 12px; background: var(--camp); color: var(--claim-ink); overflow-wrap: anywhere; }
	.cruxes strong { font-size: 1.1rem; }
	small { display: block; font-size: .9rem; }
	details { border: 1px solid var(--rule); border-radius: 12px; background: var(--surface); }
	summary { display: grid; gap: 10px; padding: 18px; border-radius: 12px; list-style: none; cursor: pointer; }
	summary::-webkit-details-marker { display: none; }
	.question { font-size: 1.15rem; line-height: 1.35; }
	.question::before { content: '▸ '; color: var(--ink-3); }
	details[open] .question::before { content: '▾ '; }
	summary:hover .question { text-decoration: underline; text-underline-offset: 3px; }
	.row { display: flex; flex-wrap: wrap; gap: 8px 12px; align-items: center; }
	.kind { padding: 2px 12px; border: 1.5px solid var(--ink); border-radius: 99px; font-weight: 600; }
	.tag { display: inline-block; max-width: 100%; padding: 2px 10px; border-radius: 12px; line-height: 1.35; background: var(--camp); color: var(--claim-ink); font-weight: 600; }
	.in { display: grid; gap: 20px; padding: 2px 18px 22px; overflow-wrap: anywhere; }
	dl { display: grid; grid-template-columns: 10rem 1fr; gap: 12px 20px; max-width: 52rem; }
	dt { font-weight: 600; }
	.claim { max-width: 52rem; }
	.said li { display: grid; gap: 6px; align-content: start; }
	.left { border-top: 1px solid var(--rule); }
	.left li { display: grid; grid-template-columns: 3fr 2fr; gap: 4px 24px; padding: 14px 0; border-bottom: 1px solid var(--rule); overflow-wrap: anywhere; }
	@media (max-width: 760px) {
		dl, .left li { grid-template-columns: 1fr; gap: 2px; }
		dd { margin-bottom: 10px; }
	}
</style>
