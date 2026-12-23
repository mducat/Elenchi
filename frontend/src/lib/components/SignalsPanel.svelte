<script lang="ts">
	// Anomaly signals for platform moderators (§10.5): patterns worth a look — never proof
	// of wrongdoing, never an automatic sanction. A moderator can dismiss a pattern with a
	// reason; it is then not shown again.
	import { api, errorMessage } from '$lib/api';
	import { track } from '$lib/pending';
	import { t, ago } from '$lib/i18n.svelte';
	import Skeleton from './Skeleton.svelte';
	import type { IntegritySignal } from '$lib/types';

	let days = $state(14);
	let signals = $state<IntegritySignal[] | null>(null);
	let error = $state('');
	let dismissing = $state<string | null>(null);
	let reason = $state('');

	async function load() {
		error = '';
		signals = null;
		try {
			signals = await api.integritySignals(days);
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void days;
		load();
	});

	async function dismiss(s: IntegritySignal) {
		try {
			await api.dismissSignal(s.key, reason);
			signals = signals?.filter((x) => x.key !== s.key) ?? null;
			dismissing = null;
			reason = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	function href(it: IntegritySignal['items'][number]): string | null {
		switch (it.type) {
			case 'statement': return `/statements/${it.id}`;
			case 'contribution': return it.debate_id ? `/debates/${it.debate_id}?tab=discussion` : null;
			case 'conflict': return it.debate_id ? `/debates/${it.debate_id}/graph` : null;
			default: return it.debate_id ? `/debates/${it.debate_id}` : null;
		}
	}
	const debatesOf = (s: IntegritySignal) => [...new Set(s.items.map((i) => i.debate_id).filter(Boolean))] as string[];
</script>

<div class="stack">
	<p class="notice small">{t('signals.intro')}</p>
	<label class="small">
		{t('signals.window')}
		<select bind:value={days} style="width:auto">
			{#each [1, 7, 14, 30, 90] as d}<option value={d}>{t('signals.days', { n: d })}</option>{/each}
		</select>
	</label>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if signals === null && !error}
		<Skeleton variant="lines" count={4} />
	{:else if signals && !signals.length}
		<p class="muted">{t('signals.none')}</p>
	{:else if signals}
		{#each signals as s (s.key)}
			{@const sample = s.items.find((i) => i.text)}
			<article class="item">
				<header>
					<span class={`kind k-${s.kind}`}>{t(`signals.kind.${s.kind}`)}</span>
					<span class="muted small">{t('signals.count', { n: s.count })} · {ago(s.last_at)}</span>
				</header>
				<p class="small">{t(`signals.explain.${s.kind}`)}</p>
				{#if sample?.text}<blockquote>{sample.text}</blockquote>{/if}
				<p class="small accounts">
					{t('signals.accounts')}
					{#each s.accounts.slice(0, 12) as a, i}{#if i}{', '}{/if}<a href={`/users/${a}`}>{a}</a>{/each}
					{#if s.accounts.length > 12}{' '}{t('signals.more', { n: s.accounts.length - 12 })}{/if}
				</p>
				<p class="small links">
					{#each debatesOf(s).slice(0, 3) as d, i}{#if i}{' · '}{/if}<a href={`/debates/${d}`}>{t('signals.openDebate')} {i + 1}</a>{/each}
					{#each s.items.filter((i) => i.type === 'statement').slice(0, 1) as it}
						{#if debatesOf(s).length}{' · '}{/if}<a href={href(it) ?? '#'}>{t('signals.openClaim')}</a>
					{/each}
				</p>
				{#if dismissing === s.key}
					<form class="row" onsubmit={(e) => { e.preventDefault(); track(dismiss(s)); }}>
						<input bind:value={reason} required minlength="3" placeholder={t('signals.reasonPh')} aria-label={t('mod.reason')} style="flex:1" />
						<button type="submit">{t('signals.dismiss')}</button>
						<button type="button" onclick={() => (dismissing = null)}>{t('common.close')}</button>
					</form>
				{:else}
					<button class="linkish small" onclick={() => { dismissing = s.key; reason = ''; }}>{t('signals.benign')}</button>
				{/if}
			</article>
		{/each}
	{/if}
</div>

<style>
	.item { padding: .8rem 1rem; border: 1px solid var(--rule); border-radius: 10px; background: var(--surface); display: grid; gap: .35rem; }
	header { display: flex; flex-wrap: wrap; align-items: baseline; gap: .6rem; }
	.kind { font-weight: 700; font-size: .8rem; letter-spacing: .04em; text-transform: uppercase; color: var(--warn); }
	.item p { margin: 0; }
	blockquote { margin: 0; padding: .4rem .7rem; border-left: 3px solid var(--rule); color: var(--ink-2); overflow-wrap: anywhere; }
	.accounts { overflow-wrap: anywhere; }
	.accounts a { font-weight: 600; }
	.linkish { justify-self: start; }
</style>
