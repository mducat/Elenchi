<script lang="ts">
	import { api, errorMessage, waitForJob } from '$lib/api';
	import Skeleton from './Skeleton.svelte';
	import type { Job, StatementKind, Suggestion } from '$lib/types';
	import { t, tOr, kindLabel, statusLabel } from '$lib/i18n.svelte';

	let { contributionId, jobId, onchange }: { contributionId: string; jobId?: string; onchange?: () => void } = $props();

	const KINDS: StatementKind[] = ['FACT', 'NORM', 'DEF', 'QUAL', 'MODAL'];
	let job = $state<Job | null>(null);
	let items = $state<Suggestion[]>([]);
	let edits = $state<Record<string, { text: string; kind: StatementKind }>>({});
	let error = $state('');
	let loaded = $state(false);

	const byRef = $derived(Object.fromEntries(items.filter((s) => s.kind === 'SPAN').map((s) => [s.ref, s])));

	async function load() {
		items = await api.suggestions(contributionId);
		loaded = true;
		for (const s of items) {
			if (s.kind === 'SPAN' && !edits[s.id]) edits[s.id] = { text: s.payload.canonical_text, kind: s.payload.kind };
		}
	}

	$effect(() => {
		const id = jobId;
		if (!id) {
			load();
			return;
		}
		waitForJob(id, (j) => (job = j)).then(load).catch((e) => (error = errorMessage(e)));
	});

	async function review(s: Suggestion, decision: 'ACCEPT' | 'EDIT' | 'REJECT' | 'DEFER') {
		error = '';
		try {
			let e: { canonical_text?: string; kind?: StatementKind } | undefined;
			if (decision === 'EDIT' && edits[s.id]) {
				const changed = edits[s.id].text !== s.payload.canonical_text || edits[s.id].kind !== s.payload.kind;
				if (changed) e = { canonical_text: edits[s.id].text, kind: edits[s.id].kind };
				else decision = 'ACCEPT';
			}
			await api.reviewSuggestion(s.id, decision, e);
			await load();
			onchange?.();
		} catch (err) {
			error = errorMessage(err);
		}
	}

	function ready(s: Suggestion): boolean {
		let refs: string[] = [];
		if (s.kind === 'INFERENCE') refs = [...s.payload.premise_refs, s.payload.conclusion_ref];
		else if (s.kind === 'RELATION') refs = [s.payload.from_ref, s.payload.to_ref].filter((r) => byRef[r]);
		return refs.every((r) => byRef[r]?.result_id);
	}

	function label(ref: string): string {
		const s = byRef[ref];
		return s ? (edits[s.id]?.text ?? s.payload.canonical_text) : ref;
	}

	const isObjection = (s: Suggestion) => s.kind === 'RELATION' && ['REBUT', 'UNDERMINE'].includes(s.payload.kind);
	const pending = (s: Suggestion) => s.status === 'PENDING' || s.status === 'DEFERRED';
	const notes = $derived(((job?.result?.warnings as string[] | undefined) ?? []).filter((w) => !w.startsWith('heuristic segmentation')));
</script>

<section class="card stack" aria-labelledby="sugg-h">
	<h3 id="sugg-h">{t('sr.title')}</h3>
	{#if job && job.status !== 'SUCCEEDED'}
		<p class="muted small" aria-live="polite">{t('sr.extraction', { s: statusLabel(job.status) })}{job.last_error ? ` — ${job.last_error}` : ''}…</p>
	{/if}
	{#if items.length}
		<p class="small muted" title={t('sr.proposedBy', { m: items[0].provenance.extractor ?? items[0].provenance.model_id })}>
			{t('sr.intro')}
		</p>
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if notes.length}
		<details class="small notes">
			<summary>{t('sr.notes', { n: notes.length })}</summary>
			<ul>{#each notes as n}<li>{n}</li>{/each}</ul>
			<p class="muted">{t('sr.dropped')}</p>
		</details>
	{/if}

	{#each items as s (s.id)}
		<article class="sugg" aria-label={t('sr.proposal', { k: tOr(`suggestion.${s.kind}`, s.kind), r: s.ref })}>
			<div class="row">
				<span class="badge">{isObjection(s) ? t('sr.objection') : tOr(`suggestion.${s.kind}`, s.kind)}</span>
				<span class="badge">{statusLabel(s.status)}</span>
				{#if s.confidence !== undefined}<span class="small muted">{t('sr.confidence', { c: s.confidence.toFixed(2) })}</span>{/if}
			</div>

			{#if s.kind === 'SPAN'}
				{#if s.payload.quote}<blockquote>“{s.payload.quote}”</blockquote>{:else}<p class="small muted">{t('sr.reconstructed')}</p>{/if}
				{#if pending(s) && edits[s.id]}
					<div class="row">
						<input aria-label={t('sr.wording')} bind:value={edits[s.id].text} style="flex:1" />
						<select aria-label={t('sr.stype')} bind:value={edits[s.id].kind} style="width:auto">
							{#each KINDS as k}<option value={k}>{kindLabel(k)}</option>{/each}
						</select>
					</div>
				{:else}
					<p><span class={`badge k-${s.payload.kind}`}>{kindLabel(s.payload.kind)}</span> {s.payload.canonical_text}</p>
				{/if}
				{#if s.payload.reported}<p class="small muted">{t('sr.reported')}</p>{/if}
				{#if s.payload.missing_information?.length}
					<p class="small muted">{t('sr.missing', { x: s.payload.missing_information.join(', ') })}</p>
				{/if}
			{:else if s.kind === 'INFERENCE'}
				<p><strong>{tOr(`scheme.${s.payload.scheme}`, s.payload.scheme)}</strong> {t('sr.reconstructedTag')}: {s.payload.premise_refs.map(label).join(' + ')} ⟹ {label(s.payload.conclusion_ref)}</p>
				{#if pending(s) && !ready(s)}<p class="small muted">{t('sr.acceptFirst')}</p>{/if}
			{:else if s.kind === 'DUPLICATE'}
				<p>{t('sr.duplicate')} “{s.payload.candidate_text}”{#if s.payload.score !== undefined}{' '}<span class="small muted">({s.payload.method}, {Number(s.payload.score).toFixed(2)})</span>{/if}</p>
				{#if s.payload.verdict}
					<p class="small muted">{t(s.payload.verdict === 'same' ? 'sr.verdict.same' : 'sr.verdict.refines')}</p>
					{#if s.payload.reasons?.length}<ul class="small muted reasons">{#each s.payload.reasons as r}<li>{r}</li>{/each}</ul>{/if}
				{:else}
					<p class="small muted">{s.payload.note}</p>
				{/if}
			{:else if isObjection(s)}
				<p>“{label(s.payload.from_ref)}” <strong>{t('sr.objectsTo')}</strong> “{s.payload.to_text ?? label(s.payload.to_ref)}”</p>
				{#if s.payload.reasons?.length}
					<ul class="small muted reasons">{#each s.payload.reasons as r}<li>{r}</li>{/each}</ul>
				{:else}
					<p class="small muted">{s.payload.rationale ? t('sr.cue', { c: s.payload.rationale }) : t('sr.noCue')}</p>
				{/if}
				{#if pending(s) && !ready(s)}<p class="small muted">{t('sr.acceptFirst')}</p>{/if}
			{:else}
				<pre class="small mono">{JSON.stringify(s.payload, null, 2)}</pre>
			{/if}

			{#if pending(s)}
				<div class="row">
					{#if s.kind === 'SPAN'}
						<button class="primary" onclick={() => review(s, 'EDIT')}>{t('sr.accept')}</button>
					{:else}
						<button class="primary" disabled={!ready(s)} onclick={() => review(s, 'ACCEPT')}>{t('sr.accept')}</button>
					{/if}
					<button onclick={() => review(s, 'DEFER')}>{t('sr.later')}</button>
					<button class="danger" onclick={() => review(s, 'REJECT')}>{t('sr.reject')}</button>
				</div>
			{/if}
		</article>
	{:else}
		{#if !loaded && !error}<Skeleton variant="cards" count={2} />{/if}
		{#if job?.status === 'SUCCEEDED'}<p class="muted">{t('sr.abstained')}</p>{/if}
	{/each}
</section>

<style>
	.sugg { border-top: 1px solid var(--rule); padding-top: .6rem; }
	blockquote { margin: .4rem 0; padding-left: .7rem; border-left: 3px solid var(--rule); font-family: var(--serif); }
	.reasons { margin: .2rem 0; padding-left: 1.2rem; }
	pre { white-space: pre-wrap; }
	.notes { color: var(--ink-2); }
	.notes ul { margin: .3rem 0; padding-left: 1.2rem; }
</style>
