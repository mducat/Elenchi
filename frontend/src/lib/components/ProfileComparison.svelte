<script lang="ts">
	// The same debate evaluated under two value profiles, side by side (F-14, §7.4): which
	// conclusions depend on what one prioritises, and which hold either way.
	import { api, errorMessage, waitForJob } from '$lib/api';
	import { track } from '$lib/pending';
	import { t, statusLabel, kindLabel, nameOfValue } from '$lib/i18n.svelte';
	import type { Evaluation, Graph, Semantics, Value, ValueProfile } from '$lib/types';
	import Skeleton from './Skeleton.svelte';

	let { debateId, graph, profiles, values }: { debateId: string; graph: Graph; profiles: ValueProfile[]; values: Value[] } = $props();
	let semantics = $state<Semantics>('GROUNDED');
	let a = $state('');
	let b = $state('');
	let busy = $state(false);
	let error = $state('');
	let result = $state<{ a: Evaluation; b: Evaluation } | null>(null);
	let onlyChanges = $state(true);

	// Default to the first two profiles once they are known — once only, so that
	// choosing "no value ordering" afterwards sticks.
	let defaulted = false;
	$effect(() => {
		if (defaulted || !profiles.length) return;
		defaulted = true;
		a = profiles[0].id;
		b = profiles[1]?.id ?? '';
	});

	const labels = $derived(Object.fromEntries(graph.nodes.map((n) => [n.id, n.label])));
	const valueName = $derived(Object.fromEntries(values.map((v) => [v.id, nameOfValue(v)])));
	const profileName = (id: string) => profiles.find((p) => p.id === id)?.name ?? t('compare.noProfile');
	const order = (id: string) => profiles.find((p) => p.id === id)?.priorities.map((v) => valueName[v] ?? '?').join(' > ') ?? '';

	async function evaluate(profile: string) {
		const acc = await api.evaluate(debateId, semantics, profile || undefined);
		await waitForJob(acc.job_id);
		return api.evaluation(acc.evaluation_id);
	}
	async function run() {
		busy = true;
		error = '';
		result = null;
		try {
			const [ea, eb] = await Promise.all([evaluate(a), evaluate(b)]);
			result = { a: ea, b: eb };
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}

	const rows = $derived.by(() => {
		if (!result?.a.result || !result.b.result) return [];
		const other = new Map(result.b.result.statements.map((s) => [s.statement_id, s]));
		return result.a.result.statements
			.map((s) => ({ id: s.statement_id, kind: s.kind, a: s.dialectical_status, b: other.get(s.statement_id)?.dialectical_status ?? '—' }))
			.map((r) => ({ ...r, changed: r.a !== r.b }))
			.sort((x, y) => Number(y.changed) - Number(x.changed));
	});
	const changed = $derived(rows.filter((r) => r.changed).length);
</script>

<div class="card stack">
	<p class="small muted">{t('compare.intro')}</p>
	<div class="row">
		<label class="small" for="pa">{t('compare.a')}</label>
		<select id="pa" bind:value={a} style="width:auto">
			<option value="">{t('compare.noProfile')}</option>
			{#each profiles as p}<option value={p.id}>{p.name}</option>{/each}
		</select>
		<label class="small" for="pb">{t('compare.b')}</label>
		<select id="pb" bind:value={b} style="width:auto">
			<option value="">{t('compare.noProfile')}</option>
			{#each profiles as p}<option value={p.id}>{p.name}</option>{/each}
		</select>
		<select aria-label={t('eval.semantics')} bind:value={semantics} style="width:auto">
			<option value="GROUNDED">{t('eval.grounded')}</option>
			<option value="PREFERRED">{t('eval.preferred')}</option>
		</select>
		<button class="primary" onclick={() => track(run())} disabled={busy || a === b}>{t('compare.run')}</button>
	</div>
	{#if a === b}<p class="small muted">{t('compare.same')}</p>{/if}
</div>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if busy}
	<Skeleton variant="lines" count={6} />
{:else if result}
	<p class={changed ? 'notice' : 'notice ok'}>
		{changed ? t('compare.changed', { n: changed }) : t('compare.noChange')}
	</p>
	<div class="row small">
		<label class="inline"><input type="checkbox" bind:checked={onlyChanges} /> {t('compare.onlyChanges')}</label>
	</div>
	<table>
		<thead>
			<tr>
				<th scope="col">{t('common.statement')}</th>
				<th scope="col">{profileName(a)}<span class="order">{order(a)}</span></th>
				<th scope="col">{profileName(b)}<span class="order">{order(b)}</span></th>
			</tr>
		</thead>
		<tbody>
			{#each rows.filter((r) => !onlyChanges || r.changed) as r (r.id)}
				<tr class:changed={r.changed}>
					<td><span class={`badge k-${r.kind}`}>{kindLabel(r.kind)}</span> <a href={`/statements/${r.id}`}>{labels[r.id] ?? r.id}</a></td>
					<td class={`st s-${r.a}`}>{statusLabel(r.a)}</td>
					<td class={`st s-${r.b}`}>{statusLabel(r.b)}</td>
				</tr>
			{:else}
				<tr><td colspan="3" class="muted">{t('compare.noRow')}</td></tr>
			{/each}
		</tbody>
	</table>
	<p class="small muted">{t('compare.note')}</p>
{/if}

<style>
	.order { display: block; font-weight: 400; font-size: .75rem; color: var(--ink-3); }
	tr.changed td { background: color-mix(in srgb, var(--warn) 8%, transparent); }
	.st { font-weight: 600; white-space: nowrap; }
	.s-ACCEPTED { color: var(--ok); }
	.s-REJECTED { color: var(--attack); }
	.s-UNDECIDED { color: var(--warn); }
	.notice.ok { border-left-color: var(--ok); }
</style>
