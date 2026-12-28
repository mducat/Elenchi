<script lang="ts">
	// On the page of a debate that has a calculation: what each of its versions comes to, and the way there.
	import { apply, footing, outdated, Run, span } from '$lib/calc';
	import { apartUnit, ends, listed } from '$lib/calcView';
	import { t } from '$lib/i18n.svelte';
	import type { CalcChange, CalcModel, DebateCalculation } from '$lib/types';

	let { debateId, calculation }: { debateId: string; calculation: DebateCalculation & { shared: CalcModel } } = $props();
	const outcome = $derived(calculation.shared.outcome);
	const result = (changes: CalcChange[]) => {
		try {
			const run = Run.of(apply(calculation.shared, changes));
			const between = span(run);
			return { is: listed(run.result, outcome.unit), within: between ? t('calc.between', ends(between, outcome.unit)) : '' };
		} catch {
			return { is: '?', within: '' };
		}
	};
	const waiting = $derived(calculation.critiques.filter((c) => !c.reply).length);
	const rests = $derived.by(() => {
		try {
			return footing(Run.of(calculation.shared), calculation.versions.filter((v) => !outdated(v).length).map((v) => ({ name: v.name, run: Run.of(apply(calculation.shared, v.changes)), changed: new Set(v.changes.map((c) => c.id)) })));
		} catch {
			return undefined;
		}
	});
	const rows = $derived([{ id: '', name: t('calc.sharedName'), changes: [] as CalcChange[] }, ...calculation.versions]);
</script>

<section class="card">
	<h2>{t('calc.title')}</h2>
	<p>{outcome.name}. {t('calc.resultIn', { y: outcome.year })}{apartUnit(outcome.unit) && ` (${outcome.unit})`}{t('support.colon')}</p>
	{#if calculation.critiques.some((c) => c.reply?.not_applied)}<p><b>{t('calc.lostHere')}</b></p>{/if}
	{#if waiting}<p><b>{t(waiting === 1 ? 'calc.unansweredOne' : 'calc.unanswered', { n: waiting })}</b> {t('calc.lostWhy')}</p>{/if}
	{#each calculation.versions.filter((v) => outdated(v).length) as v (v.id)}<p><b>{t('calc.outdated', { o: v.name })}</b></p>{/each}
	{#if rests?.heavy.length}<p>{t(rests.heavy.length === 1 ? 'calc.heavyOne' : 'calc.heavy', { n: rests.heavy.length })}</p>{/if}
	{#if rests?.turn}<p><b>{t('calc.unsettled')}</b></p>{/if}
	<ul>{#each rows as r (r.id)}{@const x = result(r.changes)}<li><a href={`/debates/${debateId}/calculation${r.id && `?version=${r.id}`}`}>{r.name}</a> <span><b>{x.is}</b>{#if x.within}<small>{x.within}</small>{/if}</span></li>{/each}</ul>
	<a class="btn" href={`/debates/${debateId}/calculation`}>{t('calc.open')}</a>
</section>

<style>
	p { max-width: 46rem; margin-bottom: 8px; }
	ul { list-style: none; max-width: 30rem; margin: 0 0 14px; padding: 0; }
	li { display: flex; justify-content: space-between; gap: 16px; padding: 8px 0; border-top: 1px solid var(--rule); }
	li a { min-width: 0; overflow-wrap: anywhere; }
	li span { flex: none; max-width: 60%; text-align: right; }
	li small { display: block; color: var(--ink-3); }
	li b { white-space: nowrap; font-variant-numeric: tabular-nums; }
</style>
