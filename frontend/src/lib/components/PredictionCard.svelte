<script lang="ts">
	// A prediction: what each side expects on one line, what a figure would say of them, how it will be checked, and the
	// next step for whoever can take it.
	import { api, errorMessage } from '$lib/api';
	import { ago, day, t } from '$lib/i18n.svelte';
	import { dayOf, expects, figure, scaleOf, stateOf, today } from '$lib/predictions';
	import { verdictOf } from '$lib/verdicts';
	import { number } from '$lib/calcView';
	import { session } from '$lib/session.svelte';
	import type { DebatePredictions, Forecast, ForecastVerdict, Prediction, PredictionObjection } from '$lib/types';
	import ForecastForm from './ForecastForm.svelte';
	import PredictionForm from './PredictionForm.svelte';
	import PredictionResultForm from './PredictionResultForm.svelte';

	let { debateId, prediction: p, sides, onchange }: { debateId: string; prediction: Prediction; sides: string[]; onchange: (all: DebatePredictions) => void } = $props();

	let doing = $state(''); // the one form that is open, with what it is about
	let words = $state('');
	let error = $state('');
	let tried = $state<number | null>(null);

	const values = $derived(p.result?.readings.map((r) => r.value) ?? []);
	const scale = $derived(p.forecasts.length ? scaleOf(p) : null);
	const canTry = $derived(!p.result && !!scale);
	const tryAt = $derived(tried ?? (scale ? Math.round((scale.from + scale.to) / 2 / scale.step) * scale.step : 0));
	const shown = $derived(!canTry ? values : tried === null ? [] : [tried]);
	const verdict = (f: Forecast): ForecastVerdict | undefined => (shown.length ? verdictOf(f, p.margin, shown) : undefined);
	const place = (x: number) => `${Math.max(0, Math.min(100, ((x - scale!.from) / (scale!.to - scale!.from)) * 100))}%`;
	const width = (f: Forecast) => `${(((f.high ?? scale!.to) - (f.low ?? scale!.from)) / (scale!.to - scale!.from)) * 100}%`;
	const before = $derived(p.objections.filter((o) => !o.to_result));
	const contests = $derived(p.objections.filter((o) => o.to_result));
	const contested = $derived(contests.some((o) => o.created_at > p.result!.read_at));
	const verdictName = (v: ForecastVerdict) => (canTry && (v === 'HELD' || v === 'MISSED') ? t(`pred.if.${v}`) : t(`pred.verdict.${v}`));
	const by = (x: { author?: string; model?: string }) => x.model ?? x.author ?? t('calc.somebody');

	function open(what: string) {
		[doing, words, error] = [what, '', ''];
	}
	const close = () => open('');
	async function keep(what: Promise<DebatePredictions>) {
		onchange(await what);
		close();
	}
	async function act(what: () => Promise<DebatePredictions>) {
		error = '';
		try {
			await keep(what());
		} catch (e) {
			error = errorMessage(e);
		}
	}
	async function askPage(e: Event & { currentTarget: HTMLInputElement }) {
		const box = e.currentTarget;
		await act(() => api.openPredictionPage(debateId, p.id, box.checked));
		box.checked = p.opens_page; // as it is, if it was refused
	}
	const take = (what: () => Promise<void>) => act(async () => { await what(); return api.predictions(debateId); });
</script>

{#snippet say(label: string, hint: string, needed: boolean, what: (text: string) => Promise<DebatePredictions>, send = t('common.submit'))}
	<form onsubmit={(e) => { e.preventDefault(); act(() => what(words)); }}>
		<label>{label}<textarea rows="3" required={needed} minlength="3" maxlength="1500" bind:value={words}></textarea></label>
		{#if hint}<p class="soft">{hint}</p>{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<div class="row"><button class="primary">{send}</button><button type="button" onclick={close}>{t('calc.cancel')}</button></div>
	</form>
{/snippet}

{#snippet remark(o: PredictionObjection)}
	<li>
		<p><strong>{by(o)}</strong> <span class="soft">{ago(o.created_at)}</span><br /><span class="text">{o.text}</span></p>
		{#if o.replied}<p class="reply"><strong>{o.replier ?? t('calc.somebody')}</strong><br /><span class="text">{o.reply ?? t('pred.erased')}</span></p>
		{:else if doing === `reply ${o.id}`}{@render say(t('pred.reply'), '', true, (text) => api.replyToPredictionObjection(debateId, p.id, o.id, text))}
		{:else if o.can_reply}<button onclick={() => open(`reply ${o.id}`)}>{t('calc.reply')}</button>{/if}
	</li>
{/snippet}

<section class="card" id={`p-${p.id}`} aria-label={p.measure}>
	<p class="state" class:now={p.result ? !p.result.settled_at : p.sealed_at && p.due <= today()}>{stateOf(p)}</p>
	{#if doing === 'change'}
		<PredictionForm from={p} oncancel={close} onsend={(b) => keep(api.changePrediction(debateId, p.id, b))} />
	{:else}
		<h2>{p.measure}</h2>
		{#if p.start}<p class="soft">{t('pred.today', { x: p.start })}</p>{/if}

		{#if p.result}
			<div class="result">
				{#if p.result.outcome === 'READ'}
					{#each p.result.readings as r, i (i)}<p><b>{figure(r.value, p.unit)}</b>{#if r.label}{' '}<span>{r.label}</span>{/if}</p>{/each}
				{:else}<p><b>{t(`pred.outcome.${p.result.outcome}`)}</b></p>{/if}
				{#if p.result.note}<p class="text">{p.result.note}</p>{/if}
				<p class="soft">{t('pred.readBy', { x: p.result.model ?? p.result.reader ?? t('calc.somebody'), d: day(p.result.read_at) })}{#if p.result.url}{' '}<a href={p.result.url} target="_blank" rel="noopener noreferrer nofollow">{t('calc.openPage')}</a>{/if}</p>
			</div>
		{/if}

		{#if scale}
			{#if canTry}
				<label class="try"><span>{t('pred.try')} <output>{figure(tryAt, p.unit)}</output></span>
					<input type="range" min={scale.from} max={scale.to} step={scale.step} value={tryAt} aria-valuetext={figure(tryAt, p.unit)} oninput={(e) => (tried = +e.currentTarget.value)} /></label>
				{#if tried === null}<p class="soft">{t('pred.tryHint')}</p>{/if}
			{/if}
			<div class="ends" aria-hidden="true"><span>{number(scale.from)}</span><span>{number(scale.to)}</span></div>
			<ul class="sides" aria-label={t('pred.sides')}>
				{#each p.forecasts as f, i (f.id)}
					{@const v = verdict(f)}
					<li>
						<div class="line" aria-hidden="true">
							<i style:left={f.low === undefined ? '0' : place(f.low)} style:width={width(f)} style:background={`var(--claim-${i % 4})`}></i>
							{#each shown as x, k (k)}<u style:left={place(x)}></u>{/each}
						</div>
						<p class="says"><span><strong>{f.side}</strong>{t('support.colon')}{expects(f, p.unit)}</span>
							{#if v}<span class="verdict" class:held={v === 'HELD'} class:missed={v === 'MISSED'}>{verdictName(v)}</span>{/if}</p>
						{#if f.stale}<p class="soft">{t('pred.stale')}</p>{/if}
						<p class="text">{f.why ?? t('pred.erased')}</p>
						{#if f.said_on}<p class="soft"><a href={f.said_url} target="_blank" rel="noopener noreferrer nofollow">{t('pred.saidThen', { d: dayOf(f.said_on) })}</a></p>{/if}
						{#if f.afterwards}<p class="reply"><strong>{t('pred.afterwards')}</strong><br /><span class="text">{f.afterwards}</span></p>{/if}
						{#if doing === `forecast ${f.id}`}<ForecastForm prediction={p} from={f} {sides} oncancel={close} onsend={(b) => keep(api.setForecast(debateId, p.id, b))} />
						{:else if doing === `explain ${f.id}`}{@render say(t('pred.explainMiss'), t('pred.explainMissHint'), true, (text) => api.explainForecast(debateId, p.id, f.id, text))}
						{:else if f.can_change || f.can_explain}
							<div class="row small">
								{#if f.can_change && (f.model || f.author === session.handle)}<button class="link" onclick={() => open(`forecast ${f.id}`)}>{t('pred.changeForecast')}</button>{/if}
								{#if f.can_change}<button class="link" onclick={() => take(() => api.removeForecast(debateId, p.id, f.id))}>{t('pred.removeForecast')}</button>{/if}
								{#if f.can_explain}<button onclick={() => open(`explain ${f.id}`)}>{t(f.afterwards ? 'pred.reword' : 'pred.explainMiss')}</button>{/if}
							</div>
						{/if}
					</li>
				{/each}
			</ul>
			{#if shown.length && p.margin && p.forecasts.some((f) => verdict(f) === 'TOO_CLOSE')}<p class="soft">{t('pred.tooCloseWhy', { x: figure(p.margin, p.unit) })}</p>{/if}
			{#if p.forecasts.some((f) => verdict(f) === 'AMBIGUOUS')}<p class="soft">{t('pred.ambiguousWhy')}</p>{/if}
		{/if}
		{#if p.can_forecast}
			{#if doing === 'forecast'}<ForecastForm prediction={p} {sides} oncancel={close} onsend={(b) => keep(api.setForecast(debateId, p.id, b))} />
			{:else}<button onclick={() => open('forecast')}>{t('pred.addForecast')}</button>{/if}
		{/if}

		<details>
			<summary>{t(p.result ? 'pred.howDone' : 'pred.how')}</summary>
			<dl>
				<dt>{t('pred.when')}</dt><dd>{dayOf(p.due)}</dd>
				<dt>{t('pred.where')}</dt><dd>{#if p.url}<a href={p.url} target="_blank" rel="noopener noreferrer nofollow">{p.url}</a>{:else}{t('pred.noPage')}{/if}
					{#if p.backup_url}<br />{t('pred.orElse')} <a href={p.backup_url} target="_blank" rel="noopener noreferrer nofollow">{p.backup_url}</a>{/if}</dd>
				<dt>{t('pred.voidIf')}</dt><dd>{p.void_if}</dd>
				{#if p.margin}<dt>{t('pred.marginName')}</dt><dd>{t('pred.marginSays', { x: figure(p.margin, p.unit) })}</dd>{/if}
				<dt>{t('pred.author')}</dt><dd>{by(p)}</dd>
			</dl>
		</details>

		{#if p.page && !p.result}
			<h3>{t('pred.page')}</h3>
			<p>{t(p.page.trouble ? `pred.page.${p.page.trouble}` : p.page.passage ? 'pred.page.found' : 'pred.page.there', { d: day(p.page.read_at) })} <a href={p.page.url} target="_blank" rel="noopener noreferrer nofollow">{t('calc.openPage')}</a></p>
			{#if p.page.passage}<blockquote>{p.page.passage}</blockquote><p class="soft">{t('pred.page.check')}</p>{/if}
		{/if}
		{#if p.can_open_page && !p.page}
			<label class="check"><input type="checkbox" checked={p.opens_page} onchange={askPage} /><span>{t('pred.openPage')}<br /><span class="soft">{t('pred.openPageHint')}</span></span></label>
		{:else if p.can_open_page && p.opens_page}<p class="soft">{t('pred.opensSoon')}</p>
		{:else if p.can_open_page}<button class="link" onclick={() => act(() => api.openPredictionPage(debateId, p.id, true))}>{t('pred.openAgain')}</button>{/if}

		{#if before.length}
			<h3>{t('pred.remarks')}</h3>
			<ul class="remarks">{#each before as o (o.id)}{@render remark(o)}{/each}</ul>
		{/if}
		{#if contests.length}
			<h3>{t('pred.contests')}</h3>
			<ul class="remarks">{#each contests as o (o.id)}{@render remark(o)}{/each}</ul>
		{/if}
		{#if p.result?.settled_at}<p class="reply">{t('pred.settledBy', { x: p.result.settler ?? t('calc.somebody'), d: day(p.result.settled_at) })}{#if p.result.settled_why}<br /><span class="text">{p.result.settled_why}</span>{/if}</p>{/if}

		{#if !p.sealed_at && p.needs.length}
			<h3>{t('pred.missing')}</h3>
			<ul class="needs">{#each p.needs as n (n)}<li>{t(`pred.need.${n}`)}</li>{/each}</ul>
		{/if}

		{#if doing === 'object'}{@render say(t(p.result ? 'pred.contest' : 'pred.remark'), t(p.result ? 'pred.contestHint' : 'pred.remarkHint'), true, (text) => api.objectToPrediction(debateId, p.id, text))}
		{:else if doing === 'result'}<PredictionResultForm prediction={p} oncancel={close} onsend={(b) => keep(api.setPredictionResult(debateId, p.id, b))} />
		{:else if doing === 'settle'}{@render say(t(contested ? 'pred.settleWhy' : 'pred.settleNote'), t('pred.settleHint'), contested, (text) => api.settlePrediction(debateId, p.id, text), t('pred.settle'))}
		{:else}
			{#if p.can_seal && !p.needs.length}<p class="soft">{t('pred.sealHint')}</p>{/if}
			{#if error}<p class="error" role="alert">{error}</p>{/if}
			<div class="row">
				{#if p.can_seal && !p.needs.length}<button class="primary" onclick={() => act(() => api.sealPrediction(debateId, p.id))}>{t('pred.seal')}</button>{/if}
				{#if p.can_read}<button class:primary={!p.result} onclick={() => open('result')}>{t(p.result ? 'pred.fixResult' : 'pred.giveResult')}</button>{/if}
				{#if p.can_settle}<button class="primary" onclick={() => open('settle')}>{t('pred.settle')}</button>{/if}
				{#if p.can_object}<button onclick={() => open('object')}>{t(p.result ? 'pred.contest' : 'pred.remark')}</button>{/if}
				{#if p.can_change}
					<button onclick={() => open('change')}>{t('pred.change')}</button>
					<button class="link" onclick={() => take(() => api.removePrediction(debateId, p.id))}>{t('pred.remove')}</button>
				{/if}
			</div>
		{/if}
	{/if}
</section>

<style>
	.card { margin: 0 0 16px; padding: clamp(16px, 2.4vw, 26px); border: none; border-radius: 14px; min-width: 0; overflow-wrap: anywhere; scroll-margin-top: 16px; }
	.card > * { max-width: 52rem; }
	.state { margin: 0 0 6px; font-size: .92rem; font-weight: 600; color: var(--ink-3); }
	.state.now { color: var(--warn); }
	h2 { margin: 0 0 6px; }
	h3 { margin: 22px 0 4px; }
	.soft { font-size: .92rem; color: var(--ink-3); }
	.text { white-space: pre-line; }
	.result { margin: 14px 0; padding: 14px 16px; border-radius: 10px; background: var(--paper); }
	.result p { margin: 0 0 4px; }
	.result b { font-size: 1.35rem; font-variant-numeric: tabular-nums; }
	.try { display: block; margin: 18px 0 0; font-size: 1rem; color: var(--ink); }
	.try output { display: inline-block; font-size: 1.2rem; font-weight: 700; font-variant-numeric: tabular-nums; }
	.try input { display: block; height: 44px; margin: 0; padding: 0; border: none; accent-color: var(--ink); }
	.ends { display: flex; justify-content: space-between; margin-top: 6px; font-size: .875rem; color: var(--ink-3); font-variant-numeric: tabular-nums; }
	ul { list-style: none; margin: 0; padding: 0; }
	.sides { margin-bottom: 4px; }
	.sides li { padding: 10px 0 16px; }
	.sides p { margin: 0 0 4px; }
	.line { position: relative; height: 20px; margin-bottom: 10px; border-radius: 5px; background: var(--paper); }
	.line i { position: absolute; inset-block: 0; border-radius: 5px; }
	.line u { position: absolute; inset-block: -4px; width: 4px; margin-left: -2px; border-radius: 2px; background: var(--ink); box-shadow: 0 0 0 2px var(--surface); }
	.says { display: flex; flex-wrap: wrap; gap: 2px 10px; align-items: baseline; }
	.verdict { margin-left: auto; font-weight: 700; color: var(--ink-3); }
	.held { color: var(--ok); }
	.missed { color: var(--attack); }
	.remarks li { padding: 12px 0; border-top: 1px solid var(--rule); }
	.remarks p { margin: 0 0 6px; }
	.reply { margin: 10px 0; padding-left: 14px; border-left: 3px solid var(--field); }
	blockquote { margin: 8px 0; padding-left: 14px; border-left: 3px solid var(--field); }
	.check { display: flex; gap: 10px; align-items: flex-start; min-height: 44px; margin: 8px 0; }
	.needs { margin-bottom: 16px; list-style: disc; padding-left: 20px; }
	.needs li { padding: 3px 0; }
	summary { padding: 12px 0; cursor: pointer; font-weight: 600; }
	dl { display: grid; grid-template-columns: 11rem minmax(0, 1fr); gap: 8px 16px; margin: 0 0 14px; }
	dt { color: var(--ink-3); }
	dd { margin: 0; }
	form { display: grid; gap: 10px; max-width: 36rem; margin: 12px 0; }
	form p, form label { margin: 0; }
	form label { display: grid; gap: 4px; }
	button { min-height: 44px; }
	.link { padding: 0 4px; border: none; background: none; color: var(--ink-3); text-decoration: underline; text-underline-offset: 3px; }
	@media (max-width: 640px) { dl { grid-template-columns: minmax(0, 1fr); gap: 0; } dd { margin-bottom: 10px; } .verdict { margin-left: 0; flex-basis: 100%; } }
</style>
