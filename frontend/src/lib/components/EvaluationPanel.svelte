<script lang="ts">
	import { untrack } from 'svelte';
	import { api, errorMessage, waitForJob } from '$lib/api';
	import { track } from '$lib/pending';
	import Skeleton from './Skeleton.svelte';
	import ProfileComparison from './ProfileComparison.svelte';
	import WhatIfPanel from './WhatIfPanel.svelte';
	import type { Evaluation, Graph, Semantics, Value, ValueProfile } from '$lib/types';
	import { t, tOr, kindLabel, statusLabel, nameOfValue, definitionOfValue } from '$lib/i18n.svelte';

	let { debateId, graph, whatif = '' }: { debateId: string; graph: Graph; whatif?: string } = $props();
	let semantics = $state<Semantics>('GROUNDED');
	let profileId = $state('');
	let profiles = $state<ValueProfile[]>([]);
	let values = $state<Value[]>([]);
	let ev = $state<Evaluation | null>(null);
	let busy = $state(false);
	let error = $state('');
	let newProfile = $state<string[]>([]);
	let profileName = $state('');
	// Opened on the what-if view when a claim was passed in (from the graph).
	let mode = $state<'single' | 'compare' | 'whatif'>(untrack(() => whatif) ? 'whatif' : 'single');

	const labels = $derived(Object.fromEntries(graph.nodes.map((n) => [n.id, n.label])));
	const valueName = $derived(Object.fromEntries(values.map((v) => [v.id, nameOfValue(v)])));

	$effect(() => {
		api.valueProfiles().then((p) => (profiles = p));
		api.values().then((v) => (values = v));
	});

	async function run() {
		busy = true;
		error = '';
		try {
			const acc = await api.evaluate(debateId, semantics, profileId || undefined);
			await waitForJob(acc.job_id);
			ev = await api.evaluation(acc.evaluation_id);
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}

	async function saveProfile(e: SubmitEvent) {
		e.preventDefault();
		try {
			const p = await api.createValueProfile({ name: profileName, priorities: newProfile });
			profiles = [...profiles, p];
			profileId = p.id;
			profileName = '';
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<section class="stack">
	<div class="modes" role="tablist" aria-label={t('compare.modes')}>
		<button role="tab" aria-selected={mode === 'single'} class:on={mode === 'single'} onclick={() => (mode = 'single')}>{t('compare.single')}</button>
		<button role="tab" aria-selected={mode === 'compare'} class:on={mode === 'compare'} onclick={() => (mode = 'compare')}>{t('compare.title')}</button>
		<button role="tab" aria-selected={mode === 'whatif'} class:on={mode === 'whatif'} onclick={() => (mode = 'whatif')}>{t('whatif.title')}</button>
	</div>
	{#if mode === 'whatif'}
		<WhatIfPanel {debateId} {graph} {profiles} {values} initial={whatif} />
	{:else if mode === 'compare'}
		<ProfileComparison {debateId} {graph} {profiles} {values} />
	{:else}
	<div class="card stack">
		<div class="row">
			<label for="sem" class="small">{t('eval.semantics')}</label>
			<select id="sem" bind:value={semantics} style="width:auto">
				<option value="GROUNDED">{t('eval.grounded')}</option>
				<option value="PREFERRED">{t('eval.preferred')}</option>
				<option value="STABLE">{t('eval.stable')}</option>
			</select>
			<label for="prof" class="small">{t('eval.profile')}</label>
			<select id="prof" bind:value={profileId} style="width:auto">
				<option value="">{t('compare.noProfile')}</option>
				{#each profiles as p}<option value={p.id}>{p.name}: {p.priorities.map((id) => valueName[id] ?? '?').join(' > ')}</option>{/each}
			</select>
			<button class="primary" onclick={() => track(run())} disabled={busy}>{busy ? t('eval.computing') : t('eval.compute')}</button>
		</div>
		<details>
			<summary class="small">{t('eval.define')}</summary>
			<form class="stack" onsubmit={saveProfile}>
				<label for="prio">{t('eval.priorities')}</label>
				<select id="prio" multiple size="6" bind:value={newProfile}>{#each values as v}<option value={v.id}>{nameOfValue(v)} — {definitionOfValue(v)}</option>{/each}</select>
				<input aria-label={t('eval.profileName')} placeholder={t('eval.profileName')} bind:value={profileName} required />
				<button type="submit" disabled={!newProfile.length}>{t('eval.save')}</button>
			</form>
		</details>
	</div>

	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#if busy}
		<Skeleton variant="cards" count={3} />
	{:else if ev?.result}
		{@const r = ev.result}
		<p class="notice small">
			{t('eval.notice1')} <span class="mono">{r.snapshot_hash.slice(0, 12)}</span>{t('eval.notice2')}
			<strong>{tOr(`semantics.${r.semantics}`, r.semantics)}</strong>{r.value_profile_id ? t('eval.withProfile') : ''}
			{t('eval.notice3', { e: r.engine_version })}{r.complete ? '' : t('eval.partial')}.
		</p>
		<table>
			<caption class="small muted" style="text-align:left">{t('eval.perStatement')}</caption>
			<thead><tr><th scope="col">{t('common.statement')}</th><th scope="col">{t('common.type')}</th><th scope="col">{t('eval.dialectical')}</th><th scope="col">{t('eval.editorial')}</th></tr></thead>
			<tbody>
				{#each r.statements as s}
					<tr>
						<td><a href={`/statements/${s.statement_id}`}>{labels[s.statement_id] ?? s.statement_id}</a></td>
						<td><span class={`badge k-${s.kind}`}>{kindLabel(s.kind)}</span></td>
						<td><strong>{statusLabel(s.dialectical_status)}</strong></td>
						<td>{statusLabel(s.editorial_status)}</td>
					</tr>
				{/each}
			</tbody>
		</table>

		<div class="grid2">
			<div class="card small">
				<h3>{t('eval.dimensions')}</h3>
				<ul>{#each Object.entries(r.dimensions) as [k, v]}<li>{tOr(`dim.${k}`, k.replaceAll('_', ' '))}: <strong>{v}</strong></li>{/each}</ul>
			</div>
			<div class="card small">
				<h3>{t('eval.disagreements')}</h3>
				{#each r.disagreements as d}<p><span class="badge">{tOr(`disagreement.${d.type}`, d.type)}</span> {d.rationale}</p>{:else}<p class="muted">{t('eval.noAttack')}</p>{/each}
				<h3>{t('eval.pivots')}</h3>
				{#each r.pivots as p}<p>{p.description} {t('eval.affected', { n: p.affected_statements.length })}</p>{:else}<p class="muted">{t('eval.noPivot')}</p>{/each}
			</div>
		</div>
		{#if r.dependencies.length}
			<div class="card small"><h3>{t('eval.dependencies')}</h3>{#each r.dependencies as d}<p><span class="badge">{tOr(`dependency.${d.kind}`, d.kind)}</span> {d.note}</p>{/each}</div>
		{/if}
		{#if t('eval.engineNote')}<p class="small muted">{t('eval.engineNote')}</p>{/if}
		<details class="small"><summary>{t('eval.trace')}</summary><ul>{#each r.explanation as line}<li>{line}</li>{/each}</ul></details>
	{/if}
	{/if}
</section>

<style>
	.modes { display: inline-flex; flex-wrap: wrap; max-width: 100%; padding: 3px; gap: 2px; border-radius: 16px; background: color-mix(in srgb, var(--ink) 6%, transparent); align-self: flex-start; }
	.modes button { border: none; border-radius: 999px; background: transparent; padding: .3rem .9rem; font-size: .85rem; font-weight: 600; color: var(--ink-3); }
	.modes button.on { background: var(--ink); color: var(--paper); }
</style>
