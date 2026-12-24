<script lang="ts">
	import { api, errorMessage, waitForJob } from '$lib/api';
	import ArgumentFigure from './ArgumentFigure.svelte';
	import LinkClaims from './LinkClaims.svelte';
	import Skeleton from './Skeleton.svelte';
	import type { DebateAnswers, Job, StatementKind, Suggestion } from '$lib/types';
	import { t, tOr, kindLabel, statusLabel } from '$lib/i18n.svelte';

	let { debateId, contributionId, jobId, answers, onchange }: {
		debateId: string; contributionId: string; jobId?: string;
		/** To the question of the debate: the claims accepted here are linked to them. */
		answers: DebateAnswers | null;
		onchange: () => unknown;
	} = $props();

	const KINDS: StatementKind[] = ['FACT', 'NORM', 'DEF', 'QUAL', 'MODAL'];
	let job = $state<Job | null>(null);
	let items = $state<Suggestion[]>([]);
	let edits = $state<Record<string, { text: string; kind: StatementKind }>>({});
	let error = $state('');
	let loaded = $state(false);
	let busy = $state(false);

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

	type Decision = 'ACCEPT' | 'EDIT' | 'REJECT' | 'DEFER';

	async function send(s: Suggestion, decision: Decision) {
		let e: { canonical_text?: string; kind?: StatementKind } | undefined;
		if (decision === 'EDIT' && edits[s.id]) {
			const changed = edits[s.id].text !== s.payload.canonical_text || edits[s.id].kind !== s.payload.kind;
			if (changed) e = { canonical_text: edits[s.id].text, kind: edits[s.id].kind };
			else decision = 'ACCEPT';
		}
		await api.reviewSuggestion(s.id, decision, e);
	}

	async function run(job: () => Promise<void>) {
		error = '';
		busy = true;
		try {
			await job();
		} catch (err) {
			error = errorMessage(err);
		} finally {
			await load().catch((err) => (error ||= errorMessage(err)));
			busy = false;
			onchange();
		}
	}

	const review = (s: Suggestion, decision: Decision) => run(() => send(s, decision));

	/** Accepts the claims a link needs, then the link. A claim already in the debate in other words is reused. */
	const acceptWithClaims = (s: Suggestion) => run(async () => {
		for (const ref of refsOf(s)) {
			const claim = byRef[ref];
			if (!claim || claim.result_id) continue;
			const known = duplicatesOf(ref).find((d) => pending(d) && d.payload.verdict === 'same');
			await send(known ?? claim, known ? 'ACCEPT' : 'EDIT');
		}
		await send(s, 'ACCEPT');
	});

	/** The claims of the post a proposal needs. */
	function refsOf(s: Suggestion): string[] {
		if (s.kind === 'INFERENCE') return [...s.payload.premise_refs, s.payload.conclusion_ref];
		if (s.kind === 'RELATION') return [s.payload.from_ref, s.payload.to_ref].filter((r) => byRef[r]);
		return [];
	}

	const ready = (s: Suggestion) => refsOf(s).every((r) => byRef[r]?.result_id);
	/** A rejected claim cannot be accepted along with its link. */
	const blocked = (s: Suggestion) => refsOf(s).some((r) => !byRef[r]?.result_id && !pending(byRef[r]));
	const duplicatesOf = (ref: string) => items.filter((d) => d.kind === 'DUPLICATE' && d.payload.span_ref === ref);

	function label(ref: string): string {
		const s = byRef[ref];
		return s ? (edits[s.id]?.text ?? s.payload.canonical_text) : ref;
	}

	const isObjection = (s: Suggestion) => s.kind === 'RELATION' && ['REBUT', 'UNDERMINE'].includes(s.payload.kind);
	const pending = (s: Suggestion) => s.status === 'PENDING' || s.status === 'DEFERRED';

	// The reasoning read in the post comes first, then its claims: a long post gives dozens.
	const FEW = 3;
	const claims = $derived(items.filter((s) => s.kind === 'SPAN'));
	const links = $derived(items.filter((s) => s.kind !== 'SPAN' && s.kind !== 'DUPLICATE'));
	const linkedRefs = $derived(new Set(links.flatMap(refsOf)));
	const linked = $derived(claims.filter((s) => linkedRefs.has(s.ref)));
	const isolated = $derived(claims.filter((s) => !linkedRefs.has(s.ref)));
	const notes = $derived(((job?.result?.warnings as string[] | undefined) ?? []).filter((w) => !w.startsWith('heuristic segmentation')));
	const accepted = $derived(new Set(claims.map((s) => s.result_id)));
	const toLink = $derived(answers?.answers.length ? answers.unlinked.filter((c) => accepted.has(c.statement_id)) : []);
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

	{#snippet card(s: Suggestion)}
		<article class="sugg" aria-label={t('sr.proposal', { k: tOr(`suggestion.${s.kind}`, s.kind), r: s.ref })}>
			<div class="row">
				<span class="badge">{isObjection(s) ? t('sr.objection') : tOr(`suggestion.${s.kind}`, s.kind)}</span>
				<span class="badge">{statusLabel(s.status)}</span>
				{#if s.kind === 'INFERENCE'}<span class="small">{tOr(`scheme.${s.payload.scheme}`, s.payload.scheme)}</span>{/if}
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
				<ArgumentFigure claim={{ text: label(s.payload.conclusion_ref) }} word={t('steps.supports')}
					from={s.payload.premise_refs.map((r: string) => ({ text: label(r), type: s.payload.scheme }))} />
				{#if pending(s) && blocked(s)}<p class="small muted">{t('sr.blocked')}</p>{/if}
			{:else if s.kind === 'DUPLICATE'}
				<p>{t('sr.duplicate')} “{s.payload.candidate_text}”{#if s.payload.score !== undefined}{' '}<span class="small muted">({s.payload.method}, {Number(s.payload.score).toFixed(2)})</span>{/if}</p>
				{#if s.payload.verdict}
					<p class="small muted">{t(s.payload.verdict === 'same' ? 'sr.verdict.same' : 'sr.verdict.refines')}</p>
					{#if s.payload.reasons?.length}<ul class="small muted reasons">{#each s.payload.reasons as r}<li>{r}</li>{/each}</ul>{/if}
				{:else}
					<p class="small muted">{s.payload.note}</p>
				{/if}
			{:else if isObjection(s)}
				<ArgumentFigure claim={{ text: s.payload.to_text ?? label(s.payload.to_ref) }} word={t('steps.objects')} dashed
					from={[{ text: label(s.payload.from_ref), type: 'objection' }]} />
				{#if s.payload.reasons?.length}
					<ul class="small muted reasons">{#each s.payload.reasons as r}<li>{r}</li>{/each}</ul>
				{:else}
					<p class="small muted">{s.payload.rationale ? t('sr.cue', { c: s.payload.rationale }) : t('sr.noCue')}</p>
				{/if}
				{#if pending(s) && blocked(s)}<p class="small muted">{t('sr.blocked')}</p>{/if}
			{:else}
				<pre class="small mono">{JSON.stringify(s.payload, null, 2)}</pre>
			{/if}

			{#if pending(s)}
				<div class="row">
					{#if s.kind === 'SPAN'}
						<button class="primary" disabled={busy} onclick={() => review(s, 'EDIT')}>{t('sr.accept')}</button>
					{:else if ready(s)}
						<button class="primary" disabled={busy} onclick={() => review(s, 'ACCEPT')}>{t('sr.accept')}</button>
					{:else}
						<button class="primary" disabled={busy || blocked(s)} onclick={() => acceptWithClaims(s)}>{t('sr.acceptWithClaims')}</button>
					{/if}
					<button disabled={busy} onclick={() => review(s, 'DEFER')}>{t('sr.later')}</button>
					<button class="danger" disabled={busy} onclick={() => review(s, 'REJECT')}>{t('sr.reject')}</button>
				</div>
			{/if}
		</article>
	{/snippet}
	{#snippet claim(s: Suggestion)}
		{@render card(s)}
		{#each duplicatesOf(s.ref) as d (d.id)}{@render card(d)}{/each}
	{/snippet}

	{#if links.length}
		<h4>{t('sr.reasoning', { n: links.length })}</h4>
		{#each links as s (s.id)}{@render card(s)}{/each}
		<details>
			<summary>{t('sr.linkedClaims', { n: linked.length })}</summary>
			{#each linked as s (s.id)}{@render claim(s)}{/each}
		</details>
		{#if isolated.length}
			<details open={isolated.length <= FEW}>
				<summary>{t('sr.isolatedClaims', { n: isolated.length })}</summary>
				{#each isolated as s (s.id)}{@render claim(s)}{/each}
			</details>
		{/if}
	{:else if items.length}
		{#each claims as s (s.id)}{@render claim(s)}{/each}
	{:else}
		{#if !loaded && !error}<Skeleton variant="cards" count={2} />{/if}
		{#if job?.status === 'SUCCEEDED'}<p class="muted">{t('sr.abstained')}</p>{/if}
	{/if}
</section>

{#if toLink.length}
	<section class="card" aria-labelledby="to-link-h">
		<h3 id="to-link-h">{t('answers.yours')}</h3>
		<LinkClaims {debateId} claims={toLink} answers={answers!.answers} {onchange} />
	</section>
{/if}

<style>
	.sugg { display: grid; gap: 12px; border-top: 1px solid var(--rule); padding: 20px 0 8px; }
	.sugg > :global(p) { margin: 0; }
	blockquote { margin: .4rem 0; padding-left: .7rem; border-left: 3px solid var(--rule); }
	h4 { margin: .6rem 0 0; }
	summary { cursor: pointer; padding: .5rem 0; }
	.reasons { margin: .2rem 0; padding-left: 1.2rem; }
	pre { white-space: pre-wrap; }
	.notes { color: var(--ink-2); }
	.notes ul { margin: .3rem 0; padding-left: 1.2rem; }
</style>
