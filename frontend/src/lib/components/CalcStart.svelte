<script lang="ts">
	// A debate without a calculation: what it would be, and where to write one for whoever can.
	import { api, errorMessage } from '$lib/api';
	import { Run } from '$lib/calc';
	import { amount, calcError } from '$lib/calcView';
	import { t } from '$lib/i18n.svelte';
	import type { CalcModel, DebateCalculation } from '$lib/types';

	let { debateId, can, onwritten }: { debateId: string; can: boolean; onwritten: (c: DebateCalculation) => void } = $props();

	const year = new Date().getFullYear();
	const example: CalcModel = {
		years: [year, year + 10],
		outcome: { id: 'waiting', name: t('calc.example.outcome'), unit: t('calc.example.people'), year: year + 10, goal: 500, goal_direction: 'at_most' },
		values: [
			{ id: 'waiting_now', name: t('calc.example.now'), unit: t('calc.example.people'), kind: 'assumed', value: 2000, low: 1800, high: 2400 },
			{ id: 'new_requests', name: t('calc.example.requests'), unit: t('calc.example.perYear'), kind: 'assumed', value: 300, low: 200, high: 400 },
			{ id: 'homes_built', name: t('calc.example.built'), unit: t('calc.example.perYear'), kind: 'decision', value: 350 }
		],
		lines: [], stocks: [{ id: 'waiting', name: t('calc.example.outcome'), unit: t('calc.example.people'), start: 'waiting_now', change: 'new_requests - homes_built' }], left_out: []
	};
	let text = $state(JSON.stringify(example, null, 2));
	let error = $state('');

	/** What it comes to, or why it cannot be worked out. */
	const check = $derived.by(() => {
		let model: CalcModel;
		try {
			model = JSON.parse(text);
		} catch {
			return { wrong: t('calc.badJson') };
		}
		try {
			const run = Run.of(model);
			void run.series;
			return { model, says: t('calc.comesTo', { x: amount(run.result, model.outcome.unit), y: model.outcome.year }) };
		} catch (e) {
			return { wrong: e instanceof TypeError ? t('calc.badShape') : calcError(e) };
		}
	});
	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (!('model' in check)) return;
		try {
			onwritten(await api.setCalculation(debateId, check.model!));
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<section class="card">
	<p>{t('calc.none')}</p>
	<p>{t('calc.noneHow')}</p>
	{#if can}
		<details>
			<summary>{t('calc.write')}</summary>
			<form onsubmit={submit}>
				<p>{t('calc.writeHint')}</p>
				<p>{t('calc.languageHelp')}</p>
				<label>{t('calc.asJson')}<textarea class="mono" rows="24" spellcheck="false" bind:value={text}></textarea></label>
				<p role="status" class:error={'wrong' in check}>{'wrong' in check ? check.wrong : check.says}</p>
				{#if error}<p class="error" role="alert">{error}</p>{/if}
				<button class="primary" disabled={'wrong' in check}>{t('calc.save')}</button>
			</form>
		</details>
	{/if}
</section>

<style>
	.card { border: none; border-radius: 14px; padding: clamp(16px, 2vw, 24px); }
	p { max-width: 46rem; }
	summary { padding: 10px 0; cursor: pointer; font-weight: 700; }
	button { min-height: 44px; }
	textarea { white-space: pre; overflow-x: auto; }
</style>
