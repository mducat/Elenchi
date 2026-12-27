<script lang="ts">
	// What a prediction counts, where and when one will read it. The sides give their figures afterwards.
	import { errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { today } from '$lib/predictions';
	import type { NewPrediction, Prediction } from '$lib/types';

	let { from, onsend, oncancel }: { from?: Prediction; onsend: (p: NewPrediction) => Promise<void>; oncancel: () => void } = $props();

	// svelte-ignore state_referenced_locally
	const first = from; // what others change meanwhile is not mixed with what is being written
	let past = $state(first?.past ?? false);
	let measure = $state(first?.measure ?? '');
	let unit = $state(first?.unit ?? '');
	let start = $state(first?.start ?? '');
	let due = $state(first?.due ?? '');
	let url = $state(first?.url ?? '');
	let backup = $state(first?.backup_url ?? '');
	let voidIf = $state(first?.void_if ?? '');
	let margin = $state<number | null>(first?.margin ?? 0);
	let error = $state('');

	async function send(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await onsend({ past, measure, unit, margin: margin ?? 0, start: start || undefined, due, url: url || undefined, backup_url: backup || undefined, void_if: voidIf });
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<form onsubmit={send}>
	{#if first?.forecasts.length}<p class="soft">{t('pred.changeHint')}</p>{/if}
	<label>{t('pred.measure')}<textarea required minlength="3" maxlength="500" rows="2" bind:value={measure} aria-describedby="pred-measure"></textarea><small id="pred-measure">{t('pred.measureHint')}</small></label>
	<div class="pair">
		<label>{t('pred.unit')}<input maxlength="40" bind:value={unit} aria-describedby="pred-unit" /><small id="pred-unit">{t('pred.unitHint')}</small></label>
		<label>{t('pred.start')}<input maxlength="300" bind:value={start} /></label>
	</div>
	{#if !first}<label class="inline"><input type="checkbox" bind:checked={past} /> {t('pred.past')}</label>{/if}
	{#if past && !first}<p class="soft">{t('pred.pastHint')}</p>{/if}
	<div class="pair">
		<label>{t(past ? 'pred.duePast' : 'pred.due')}<input type="date" required min={past ? undefined : today()} max={past ? today() : undefined} bind:value={due} /></label>
		<label>{t('pred.url')}<input type="url" maxlength="2000" placeholder="https://" bind:value={url} /></label>
	</div>
	<label>{t('pred.void')}<input required minlength="3" maxlength="500" bind:value={voidIf} aria-describedby="pred-void" /><small id="pred-void">{t('pred.voidHint')}</small></label>
	<details>
		<summary>{t('pred.more')}</summary>
		<div class="pair">
			<label>{t('pred.margin')}<input type="number" step="any" min="0" bind:value={margin} aria-describedby="pred-margin" /><small id="pred-margin">{t('pred.marginHint')}</small></label>
			<label>{t('pred.backup')}<input type="url" maxlength="2000" placeholder="https://" bind:value={backup} /></label>
		</div>
	</details>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<div class="row"><button class="primary">{t(first ? 'pred.save' : 'pred.create')}</button><button type="button" onclick={oncancel}>{t('calc.cancel')}</button></div>
</form>

<style>
	form { display: grid; gap: 14px; max-width: 46rem; margin-top: 12px; }
	form > * { margin: 0; }
	.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr)); gap: 14px; }
	label { margin: 0; }
	label:not(.inline) { display: grid; gap: 4px; align-content: start; }
	label.inline { min-height: 44px; font-size: 1rem; }
	input:not([type='checkbox']), button { min-height: 44px; }
	textarea { min-height: 4rem; }
	small, .soft { font-size: .875rem; color: var(--ink-3); }
	summary { padding: 10px 0; cursor: pointer; font-weight: 600; }
</style>
