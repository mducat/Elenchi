<script lang="ts">
	// The figure that a side expects, and why.
	import { errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import type { Forecast, NewForecast, Prediction } from '$lib/types';

	let { prediction, from, sides, onsend, oncancel }: { prediction: Prediction; from?: Forecast; sides: string[]; onsend: (f: NewForecast) => Promise<void>; oncancel: () => void } = $props();

	// svelte-ignore state_referenced_locally
	const first = from;
	let side = $state(first?.side ?? '');
	let low = $state<number | null>(first?.low ?? null);
	let high = $state<number | null>(first?.high ?? null);
	let why = $state(first?.why ?? '');
	let saidOn = $state(first?.said_on ?? '');
	let saidUrl = $state(first?.said_url ?? '');
	let error = $state('');
	const free = $derived(sides.filter((s) => !prediction.forecasts.some((f) => f.side.toLowerCase() === s.toLowerCase())));

	async function send(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await onsend({ side, low: low ?? undefined, high: high ?? undefined, why, said_on: saidOn || undefined, said_url: saidUrl || undefined });
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<form onsubmit={send}>
	<label>{t(prediction.past ? 'pred.sidePast' : 'pred.side')}<input required maxlength="80" list="pred-sides" readonly={!!first} bind:value={side} /></label>
	<datalist id="pred-sides">{#each free as s (s)}<option value={s}></option>{/each}</datalist>
	<div class="pair">
		<label>{t('pred.low')}<input type="number" step="any" required={high === null} bind:value={low} aria-describedby="pred-either" /></label>
		<label>{t('pred.high')}<input type="number" step="any" required={low === null} bind:value={high} aria-describedby="pred-either" /></label>
	</div>
	<p id="pred-either" class="soft">{t('pred.either')}</p>
	<label>{t('pred.why')}<textarea required minlength="3" maxlength="1000" rows="2" bind:value={why}></textarea></label>
	{#if prediction.past}
		<div class="pair">
			<label>{t('pred.saidOn')}<input type="date" required max={prediction.due} bind:value={saidOn} /></label>
			<label>{t('pred.saidUrl')}<input type="url" required maxlength="2000" placeholder="https://" bind:value={saidUrl} /></label>
		</div>
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<div class="row"><button class="primary">{t('pred.save')}</button><button type="button" onclick={oncancel}>{t('calc.cancel')}</button></div>
</form>

<style>
	form { display: grid; gap: 12px; max-width: 36rem; margin: 12px 0; }
	form > * { margin: 0; }
	.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 11rem), 1fr)); gap: 12px; }
	label { display: grid; gap: 4px; margin: 0; }
	input, button { min-height: 44px; }
	textarea { min-height: 4rem; }
	.soft { font-size: .875rem; color: var(--ink-3); }
</style>
