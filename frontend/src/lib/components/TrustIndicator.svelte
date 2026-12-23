<script lang="ts">
	// What the attached sources say about a statement: belief / uncertainty / disbelief as
	// one bar (subjective logic, §9). A model of the evidence on file — never a verdict.
	import { t, i18n } from '$lib/i18n.svelte';
	import type { TrustIndicator } from '$lib/types';

	let { trust, compact = false }: { trust: TrustIndicator; compact?: boolean } = $props();
	const pct = (x: number) => new Intl.NumberFormat(i18n.locale, { style: 'percent' }).format(x);
	const w = (x: number) => `${(x * 100).toFixed(1)}%`; // CSS needs no space
</script>

<div class={`trust t-${trust.label}`} class:compact>
	<p class="head">
		<span class="dot" aria-hidden="true"></span>
		<strong>{t(`trust.label.${trust.label}`)}</strong>
		{#if !compact}<span class="muted small">— {t(`trust.explain.${trust.label}`)}</span>{/if}
	</p>
	{#if trust.label !== 'UNSOURCED'}
		<div class="bar" role="img" aria-label={t('trust.barLabel', { b: pct(trust.belief), u: pct(trust.uncertainty), d: pct(trust.disbelief) })}>
			<span class="b" style:width={w(trust.belief)}></span>
			<span class="u" style:width={w(trust.uncertainty)}></span>
			<span class="d" style:width={w(trust.disbelief)}></span>
		</div>
		<p class="legend small">
			<span><i class="b"></i>{t('trust.support')} {pct(trust.belief)}</span>
			<span><i class="u"></i>{t('trust.uncertain')} {pct(trust.uncertainty)}</span>
			<span><i class="d"></i>{t('trust.against')} {pct(trust.disbelief)}</span>
		</p>
		{#if !compact}
			<p class="small muted counts">
				{t('trust.counts', { s: trust.supporting, c: trust.contesting, g: trust.independent_groups })}
				{#if trust.dependent_merged}{' '}{t('trust.merged', { n: trust.dependent_merged })}{/if}
				{#if trust.context}{' '}{t('trust.context', { n: trust.context })}{/if}
				{#if trust.retracted}{' '}{t('trust.retracted', { n: trust.retracted })}{/if}
			</p>
			<details class="small">
				<summary>{t('trust.how')}</summary>
				<p>{t('trust.howText')}</p>
				<ul>{#each trust.assumptions as a}<li class="mono">{a}</li>{/each}</ul>
			</details>
		{/if}
	{/if}
</div>

<style>
	.trust { --c: var(--ink-3); border: 1px solid var(--rule); border-radius: 10px; padding: .7rem .9rem; background: var(--surface); }
	.trust.compact { border: none; padding: 0; background: none; }
	.t-SUPPORTED { --c: var(--ok); }
	.t-CONTESTED { --c: var(--attack); }
	.t-MIXED { --c: var(--warn); }
	.head { display: flex; flex-wrap: wrap; align-items: baseline; gap: .4rem; margin: 0 0 .5rem; }
	.compact .head { margin-bottom: .35rem; font-size: .85rem; }
	.dot { width: 9px; height: 9px; border-radius: 50%; background: var(--c); align-self: center; }
	.bar { display: flex; height: 10px; border-radius: 999px; overflow: hidden; background: var(--rule); }
	.bar span { height: 100%; }
	.b { background: var(--ok); }
	.u { background: color-mix(in srgb, var(--ink-3) 35%, transparent); }
	.d { background: var(--attack); }
	.legend { display: flex; flex-wrap: wrap; gap: .3rem 1rem; margin: .4rem 0 0; color: var(--ink-3); }
	.legend i { display: inline-block; width: 9px; height: 9px; border-radius: 2px; margin-right: .3rem; vertical-align: -1px; }
	.counts { margin: .5rem 0 .2rem; }
	details ul { margin: .3rem 0 0; padding-left: 1.1rem; }
	.mono { font-size: .75rem; }
</style>
