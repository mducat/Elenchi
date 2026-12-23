<script lang="ts">
	// What would change a claim's status (§7.5): the smallest sets of moves — an objection
	// refuted or upheld, an argument accepted or rejected, a question conceded, two values
	// swapped — that would change it. A map of what the conclusion hangs on, not advice.
	import { api, errorMessage } from '$lib/api';
	import { track } from '$lib/pending';
	import { t, tOr, statusLabel, i18n } from '$lib/i18n.svelte';
	import type { Graph, Semantics, Value, ValueProfile, WhatIf, WhatIfChange } from '$lib/types';
	import Skeleton from './Skeleton.svelte';

	let { debateId, graph, profiles, values, initial = '' }:
		{ debateId: string; graph: Graph; profiles: ValueProfile[]; values: Value[]; initial?: string } = $props();

	const label = $derived(Object.fromEntries(graph.nodes.map((n) => [n.id, n.label])));
	const valueName = $derived(Object.fromEntries(values.map((v) => [v.id, v.name])));

	// Main claims first: concluded by an argument and not used as a premise.
	const claims = $derived.by(() => {
		const concluded = new Set(graph.edges.filter((e) => e.type === 'HAS_CONCLUSION').map((e) => e.target));
		const premise = new Set(graph.edges.filter((e) => e.type === 'HAS_PREMISE').map((e) => e.source));
		const st = graph.nodes.filter((n) => n.type === 'STATEMENT' && (concluded.has(n.id) || premise.has(n.id)));
		const main = (id: string) => concluded.has(id) && !premise.has(id);
		return st.sort((a, b) => Number(main(b.id)) - Number(main(a.id)) || Number(concluded.has(b.id)) - Number(concluded.has(a.id)))
			.map((n) => ({ ...n, main: main(n.id) }));
	});

	let statement = $state('');
	let profile = $state('');
	let semantics = $state<Semantics>('GROUNDED');
	let max = $state(2);
	let busy = $state(false);
	let error = $state('');
	let result = $state<WhatIf | null>(null);

	let started = false;
	$effect(() => {
		if (started || !claims.length) return;
		started = true;
		statement = claims.some((c) => c.id === initial) ? initial : claims[0].id;
		if (initial) void track(run());
	});

	async function run() {
		if (!statement) return;
		busy = true;
		error = '';
		result = null;
		showAll = false;
		try {
			result = await api.whatIf(debateId, statement, { semantics, profile: profile || undefined, max });
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}

	const quote = (x: string) => (i18n.locale === 'fr' ? `«\u00a0${x}\u00a0»` : `“${x}”`);
	const short = (x: string) => (x.length > 90 ? x.slice(0, 88).trimEnd() + '…' : x);
	const q = (id?: string) => (id && label[id] ? quote(short(label[id])) : t('whatif.unknown'));
	let showAll = $state(false);
	function sentence(c: WhatIfChange): string {
		switch (c.type) {
			case 'SWAP_VALUES':
				return t('whatif.c.SWAP_VALUES', { a: valueName[c.values?.[0] ?? ''] ?? '?', b: valueName[c.values?.[1] ?? ''] ?? '?' });
			case 'CONCEDE_QUESTION':
				return t('whatif.c.CONCEDE_QUESTION', { q: quote(c.prompt ?? '?'), c: q(c.object_statement_id) });
			default:
				return tOr(`whatif.c.${c.type}`, c.type, { s: q(c.subject_statement_id), o: q(c.object_statement_id) });
		}
	}
</script>

<div class="card stack">
	<p class="small muted">{t('whatif.intro')}</p>
	<div class="row">
		<label class="small" for="wi-s">{t('whatif.claim')}</label>
		<select id="wi-s" bind:value={statement} class="grow">
			{#each claims as c (c.id)}<option value={c.id}>{c.main ? '★ ' : ''}{c.label}</option>{/each}
		</select>
	</div>
	<div class="row">
		<select aria-label={t('compare.a')} bind:value={profile} style="width:auto">
			<option value="">{t('compare.noProfile')}</option>
			{#each profiles as p}<option value={p.id}>{p.name}</option>{/each}
		</select>
		<select aria-label={t('eval.semantics')} bind:value={semantics} style="width:auto">
			<option value="GROUNDED">{t('eval.grounded')}</option>
			<option value="PREFERRED">{t('eval.preferred')}</option>
		</select>
		<select aria-label={t('whatif.depth')} bind:value={max} style="width:auto">
			{#each [1, 2, 3] as n}<option value={n}>{t('whatif.upTo', { n })}</option>{/each}
		</select>
		<button class="primary" onclick={() => track(run())} disabled={busy || !statement}>{t('whatif.run')}</button>
	</div>
	{#if !claims.length}<p class="small muted">{t('whatif.noClaims')}</p>{/if}
</div>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if busy}<Skeleton variant="lines" count={4} />{/if}

{#if result}
	<section class="stack result" aria-live="polite">
		<p class="now">
			{t('whatif.now')} <strong class={`st st-${result.current_status}`}>{statusLabel(result.current_status)}</strong>
		</p>
		{#if result.sets.length}
			<ol class="sets">
				{#each showAll ? result.sets : result.sets.slice(0, 5) as set, i (i)}
					<li class="set">
						<p class="head">
							<span class="size">{t('whatif.size', { n: set.changes.length })}</span>
							→ <strong class={`st st-${set.new_status}`}>{statusLabel(set.new_status)}</strong>
						</p>
						<ul class="changes">
							{#each set.changes as c}
								<li>
									{sentence(c)}
									{#if c.subject_statement_id && c.type !== 'SWAP_VALUES'}
										<a class="small" href={`/statements/${c.subject_statement_id}`}>{t('whatif.open')}</a>
									{/if}
								</li>
							{/each}
						</ul>
						{#if set.also_changes.length}
							<p class="small muted">{t('whatif.also', { n: set.also_changes.length })}</p>
						{/if}
					</li>
				{/each}
			</ol>
			{#if result.sets.length > 5 && !showAll}
				<button class="linkish" onclick={() => (showAll = true)}>{t('whatif.more', { n: result.sets.length - 5 })}</button>
			{/if}
		{:else}
			<p class="notice">{t('whatif.none', { n: result.max_changes })}</p>
		{/if}
		<p class="small muted">
			{t('whatif.searched', { c: result.candidates, k: result.checked })}
			{#if !result.complete}<strong>{t('whatif.partial')}</strong>{/if}
			{t('whatif.caveat')}
		</p>
	</section>
{/if}

<style>
	.grow { flex: 1; min-width: 0; }
	.now { margin: 0; }
	.sets { margin: 0; padding-left: 1.3rem; display: grid; gap: .6rem; }
	.set { padding: .6rem .8rem; border: 1px solid var(--rule); border-radius: 10px; background: var(--surface); }
	.head { margin: 0 0 .3rem; }
	.size { font-size: .75rem; font-weight: 700; letter-spacing: .05em; text-transform: uppercase; color: var(--ink-3); }
	.changes { margin: 0; padding-left: 1.1rem; display: grid; gap: .25rem; }
	.changes a { margin-left: .3rem; }
	.st-ACCEPTED, .st-SKEPTICALLY_ACCEPTED { color: var(--ok); }
	.st-REJECTED { color: var(--attack); }
	.st-UNDECIDED, .st-CREDULOUSLY_ACCEPTED { color: var(--warn); }
</style>
