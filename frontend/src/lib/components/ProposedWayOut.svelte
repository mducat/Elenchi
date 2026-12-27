<script lang="ts">
	// A proposal to get out of a debate: what it does, what it costs to each side, and what the sides hold against it.
	import { t } from '$lib/i18n.svelte';
	import { spaced } from '$lib/prose';
	import type { Judged, Proposed } from '$lib/resolution';
	import type { SourcedFact } from '$lib/types';
	import Cited from './Cited.svelte';

	/** `trial`: whether what the sides say of it is shown. `leftOut`: the measures that the recommendation does not keep as they are. */
	let { of, trial = true, leftOut = [], sources = [] }: { of: Proposed; trial?: boolean; leftOut?: { proposal: number; measure: number; text: string }[]; sources?: SourcedFact[] } = $props();
	const without = (i: number) => leftOut.find((l) => l.proposal === of.number && l.measure === i + 1);
	const name = (x: string, person = false) => (x === 'FOR' || x === 'AGAINST' ? t(`seat.${x}`) : x) + (person ? ` (${t('resolve.person')})` : '');
	const against = $derived(of.judged.filter((j) => j.verdict !== 'ACCEPT'));
	const standing = $derived(against.filter((j) => !j.answer).sort((a, b) => Number(b.verdict === 'REFUSE') - Number(a.verdict === 'REFUSE')));
	const answered = $derived(against.filter((j) => j.answer));
	const agree = $derived(of.judged.filter((j) => j.verdict === 'ACCEPT'));
</script>

{#snippet objection(j: Judged)}
	<li><strong class={j.verdict}>{t(`resolve.${j.verdict}`, { x: name(j.side, j.person) })}.</strong> {spaced(j.text ?? '')}{#if j.unsourced?.length}<br /><span class="muted">{t('resolve.unsourced')} {spaced(j.unsourced.join(' ; '))}</span>{/if}{#if j.answer}<br /><span class="muted">{t('resolve.reply')}</span> <Cited text={j.answer} {sources} />{/if}</li>
{/snippet}

<div class="proposal">
	{#if of.proposal}
		{@const p = of.proposal}
		<div>
			<h4>{spaced(p.title)}</h4>
			<p class="muted">{t('resolve.numbered', { x: name(of.side, of.person) })}</p>
		</div>
		<p>{spaced(p.text)}</p>
		<ul>{#each p.measures as m, i (i)}{@const l = without(i)}<li>{spaced(m)}{#if l}<br /><strong>{t('resolve.leftOut')}</strong> <Cited text={l.text} {sources} />{/if}</li>{/each}</ul>
		{#if p.conditions.length}<div><h5>{t('resolve.conditions')}</h5><ul>{#each p.conditions as c, i (i)}<li>{spaced(c)}</li>{/each}</ul></div>{/if}
		<div><h5>{t('resolve.losses')}</h5><ul>{#each p.losses as l (l.side)}<li><strong>{name(l.side)}{' : '}</strong>{spaced(l.text)}</li>{/each}</ul></div>
	{:else}<p class="muted">{t('resolve.erased')}</p>{/if}
	{#if trial && of.judged.length}
		<div class="against">
			{#if standing.length}<h5>{t('resolve.standing')}</h5><ul>{#each standing as j (j.side)}{@render objection(j)}{/each}</ul>
			{:else if !answered.length}<p>{t('resolve.none')}</p>{/if}
			{#if agree.length}<p class="muted">{agree.map((j) => t('resolve.ACCEPT', { x: name(j.side, j.person) })).join(' · ')}</p>{/if}
			{#if answered.length}<details><summary>{t('resolve.answered', { n: answered.length })}</summary><ul>{#each answered as j (j.side)}{@render objection(j)}{/each}</ul></details>{/if}
		</div>
	{/if}
	{#if of.proposal}<div><h5>{t('resolve.failsIf')}</h5><p>{spaced(of.proposal.fails_if)}</p></div>{/if}
</div>

<style>
	.proposal { display: grid; gap: 14px; }
	h4, h5, p, ul { margin: 0; }
	h4 { font-size: 1.15rem; line-height: 1.35; }
	h5 { font-size: 1rem; }
	p, li, h4 { max-width: 46rem; line-height: 1.5; overflow-wrap: anywhere; }
	ul { display: grid; gap: 8px; padding-left: 1.2rem; }
	h5 + ul { margin-top: 6px; }
	.against { display: grid; gap: 8px; }
	.against h5 + ul { margin-top: -2px; }
	.REFUSE { color: var(--attack); }
	.CONDITION { color: var(--warn); }
	summary { cursor: pointer; font-weight: 600; }
	details ul { margin-top: 10px; }
</style>
