<script lang="ts">
	// On the page of a debate that has a calculation: what each of its versions comes to, and the way there.
	import { apply, footing, outdated, Run } from '$lib/calc';
	import { apartUnit, listed } from '$lib/calcView';
	import { t } from '$lib/i18n.svelte';
	import type { CalcChange, CalcModel, DebateCalculation } from '$lib/types';

	let { debateId, calculation }: { debateId: string; calculation: DebateCalculation & { shared: CalcModel } } = $props();
	const outcome = $derived(calculation.shared.outcome);
	const result = (changes: CalcChange[]) => {
		try {
			return listed(Run.of(apply(calculation.shared, changes)).result, outcome.unit);
		} catch {
			return '?';
		}
	};
	const waiting = $derived(calculation.critiques.filter((c) => !c.reply).length);
	const unsettled = $derived.by(() => {
		try {
			return footing(Run.of(calculation.shared), calculation.versions.filter((v) => !outdated(v).length).map((v) => ({ name: v.name, run: Run.of(apply(calculation.shared, v.changes)), changed: new Set(v.changes.map((c) => c.id)) }))).turn;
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
	{#if unsettled}<p><b>{t('calc.unsettled')}</b></p>{/if}
	<ul>{#each rows as r (r.id)}<li><a href={`/debates/${debateId}/calculation${r.id && `?version=${r.id}`}`}>{r.name}</a> <b>{result(r.changes)}</b></li>{/each}</ul>
	<a class="btn" href={`/debates/${debateId}/calculation`}>{t('calc.open')}</a>
</section>

<style>
	p { max-width: 46rem; margin-bottom: 8px; }
	ul { list-style: none; max-width: 30rem; margin: 0 0 14px; padding: 0; }
	li { display: flex; justify-content: space-between; gap: 16px; padding: 8px 0; border-top: 1px solid var(--rule); }
	li a { min-width: 0; overflow-wrap: anywhere; }
	li b { white-space: nowrap; font-variant-numeric: tabular-nums; }
</style>
