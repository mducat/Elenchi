<script lang="ts">
	// What somebody read once the date came, or why there is no figure.
	import { errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { Prediction, PredictionOutcome, PredictionReading } from '$lib/types';

	interface Result { outcome: PredictionOutcome; readings?: PredictionReading[]; url?: string; note?: string }
	let { prediction, onsend, oncancel }: { prediction: Prediction; onsend: (r: Result) => Promise<void>; oncancel: () => void } = $props();

	// svelte-ignore state_referenced_locally
	const before = prediction.result;
	let outcome = $state<PredictionOutcome>(before?.outcome ?? 'READ');
	let readings = $state<{ label: string; value: number | null }[]>(before?.readings.length ? before.readings.map((r) => ({ label: r.label ?? '', value: r.value })) : [{ label: '', value: null }]);
	// svelte-ignore state_referenced_locally
	let url = $state(before?.url ?? prediction.url ?? '');
	let note = $state(before?.note ?? '');
	let error = $state('');

	async function send(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		const read = outcome === 'READ';
		try {
			await onsend({ outcome, readings: read ? readings.map((r) => ({ value: r.value!, label: r.label || undefined })) : undefined, url: read ? url : undefined, note: note || undefined });
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<form onsubmit={send}>
	<fieldset>
		<legend>{t('pred.whatHappened')}</legend>
		{#each ['READ', 'VOID', 'NOT_FOUND'] as const as o (o)}<label class="inline"><input type="radio" bind:group={outcome} value={o} /> {t(`pred.outcome.${o}`)}</label>{/each}
	</fieldset>
	{#if outcome === 'READ'}
		{#each readings as r, i (i)}
			<div class="pair">
				<label>{prediction.unit ? t('pred.figureIn', { x: prediction.unit }) : t('pred.figure')}<input type="number" step="any" required bind:value={r.value} /></label>
				{#if readings.length > 1}<label>{t('pred.counted')}<input required maxlength="120" bind:value={r.label} /></label>{/if}
			</div>
		{/each}
		<div class="row">
			{#if readings.length < 6}<button type="button" onclick={() => readings.push({ label: '', value: null })}>{t('pred.otherCount')}</button>{/if}
			{#if readings.length > 1}<button type="button" onclick={() => readings.pop()}>{t('pred.lessCount')}</button>{/if}
		</div>
		<label>{t('pred.readAt')}<input type="url" required maxlength="2000" placeholder="https://" bind:value={url} /></label>
	{/if}
	<label>{t(outcome === 'READ' ? 'pred.quote' : 'pred.explain')}<textarea rows="2" required={outcome !== 'READ'} minlength="3" maxlength="1500" bind:value={note}></textarea></label>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<div class="row"><button class="primary">{t('pred.save')}</button><button type="button" onclick={oncancel}>{t('calc.cancel')}</button></div>
</form>

<style>
	form { display: grid; gap: 12px; max-width: 36rem; margin: 12px 0; }
	form > * { margin: 0; }
	fieldset { display: grid; margin: 0; padding: 0; border: none; }
	fieldset label { min-height: 40px; font-size: 1rem; }
	.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 11rem), 1fr)); gap: 12px; }
	label:not(.inline) { display: grid; gap: 4px; margin: 0; }
	input:not([type='radio']), button { min-height: 44px; }
	textarea { min-height: 4rem; }
</style>
