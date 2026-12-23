<script lang="ts">
	// Administrators' view of the figures Prometheus scrapes at /metrics: extraction
	// quality, queue health, model usage and cost, live connections (§12.9).
	import { api, errorMessage } from '$lib/api';
	import { t, tOr, i18n } from '$lib/i18n.svelte';
	import type { PlatformMetrics } from '$lib/types';
	import Skeleton from './Skeleton.svelte';

	let m = $state<PlatformMetrics | null>(null);
	let error = $state('');

	async function load() {
		try {
			m = await api.platformMetrics();
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		load();
		const timer = setInterval(load, 15000);
		return () => clearInterval(timer);
	});

	const pct = (x: number) => `${Math.round(x * 100)} %`;
	const num = (x: number) => new Intl.NumberFormat(i18n.locale).format(x);
	const secs = (s: number) => (s < 1 ? `${Math.round(s * 1000)} ms` : s < 120 ? `${s.toFixed(1)} s` : `${Math.round(s / 60)} min`);
	const cost = (x: number) => new Intl.NumberFormat(i18n.locale, { maximumFractionDigits: 4 }).format(x);
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if !m}
	{#if !error}<Skeleton variant="cards" count={3} />{/if}
{:else}
	<p class="muted small">{t('metrics.intro')}</p>
	<div class="tiles">
		<div class="tile"><span class="v">{pct(m.extraction.acceptance_rate)}</span><span class="k">{t('metrics.acceptance')}</span></div>
		<div class="tile"><span class="v">{pct(m.extraction.correction_rate)}</span><span class="k">{t('metrics.correction')}</span></div>
		<div class="tile"><span class="v">{num(m.extraction.pending)}</span><span class="k">{t('metrics.pending')}</span></div>
		<div class="tile"><span class="v">{num(m.live.subscribers)}</span><span class="k">{t('metrics.live', { n: m.live.debates_followed })}</span></div>
	</div>

	<h3>{t('metrics.extraction')}</h3>
	<table>
		<thead><tr><th scope="col">{t('metrics.kind')}</th><th scope="col">{t('metrics.accepted')}</th><th scope="col">{t('metrics.edited')}</th><th scope="col">{t('metrics.rejected')}</th><th scope="col">{t('metrics.pendingCol')}</th></tr></thead>
		<tbody>
			{#each m.extraction.by_kind as k (k.kind)}
				<tr><td>{tOr(`metrics.skind.${k.kind}`, k.kind)}</td><td>{num(k.accepted)}</td><td>{num(k.edited)}</td><td>{num(k.rejected)}</td><td>{num(k.pending)}</td></tr>
			{:else}
				<tr><td colspan="5" class="muted">{t('metrics.noExtraction')}</td></tr>
			{/each}
		</tbody>
	</table>

	<h3>{t('metrics.queue')}</h3>
	<table>
		<thead><tr><th scope="col">{t('metrics.jobKind')}</th><th scope="col">{t('metrics.queued')}</th><th scope="col">{t('metrics.running')}</th><th scope="col">{t('metrics.failed')}</th><th scope="col">{t('metrics.dead')}</th><th scope="col">{t('metrics.done24h')}</th><th scope="col">{t('metrics.p50')}</th><th scope="col">{t('metrics.p95')}</th><th scope="col">{t('metrics.oldest')}</th></tr></thead>
		<tbody>
			{#each m.queue as q (q.kind)}
				<tr class:warn={q.dead > 0 || q.oldest_queued_seconds > 300}>
					<td>{tOr(`metrics.job.${q.kind}`, q.kind)}</td><td>{q.queued}</td><td>{q.running}</td><td>{q.failed}</td><td>{q.dead}</td>
					<td>{q.succeeded_24h}</td><td>{q.succeeded_24h ? secs(q.p50_seconds) : '—'}</td><td>{q.succeeded_24h ? secs(q.p95_seconds) : '—'}</td>
					<td>{q.queued ? secs(q.oldest_queued_seconds) : '—'}</td>
				</tr>
			{:else}
				<tr><td colspan="9" class="muted">{t('metrics.noJobs')}</td></tr>
			{/each}
		</tbody>
	</table>

	<h3>{t('metrics.models')}</h3>
	<table>
		<thead><tr><th scope="col">{t('metrics.model')}</th><th scope="col">{t('metrics.extractions')}</th><th scope="col">{t('metrics.tokensIn')}</th><th scope="col">{t('metrics.tokensOut')}</th><th scope="col">{t('metrics.cost')}</th></tr></thead>
		<tbody>
			{#each m.models as md (md.model_id)}
				<tr><td class="mono">{md.model_id}</td><td>{num(md.jobs)}</td><td>{num(md.input_tokens)}</td><td>{num(md.output_tokens)}</td><td>{md.estimated_cost ? cost(md.estimated_cost) : '—'}</td></tr>
			{:else}
				<tr><td colspan="5" class="muted">{t('metrics.noModels')}</td></tr>
			{/each}
		</tbody>
	</table>
	<p class="small muted foot">{t('metrics.prometheus')}</p>
{/if}

<style>
	.tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr)); gap: .8rem; margin: 1rem 0 1.5rem; max-width: 64rem; }
	.tile { display: grid; gap: .2rem; padding: .9rem 1rem; border: 1px solid var(--rule); border-radius: 10px; background: var(--surface); }
	.tile .v { font-size: 1.6rem; font-weight: 600; font-variant-numeric: tabular-nums; }
	.tile .k { font-size: .8rem; color: var(--ink-3); }
	h3 { margin: 1.4rem 0 .5rem; font-size: 1rem; }
	table { max-width: 64rem; }
	td { font-variant-numeric: tabular-nums; }
	tr.warn td { color: var(--attack); }
	.foot { margin-top: .8rem; }
	.mono { font-family: var(--mono); font-size: .85rem; }
</style>
