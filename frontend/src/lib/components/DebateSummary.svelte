<script lang="ts">
	// Where the debate stands. The theses with what is said for and against them come from the
	// graph; what is agreed, disputed or missing is picked and worded by the server.
	import { api, errorMessage } from '$lib/api';
	import { inOrder, isObjection, typeOf, type Point, type Reading } from '$lib/argumentTree';
	import type { DebateSummary, Standing, SummaryItem, SummarySegment } from '$lib/types';
	import { i18n, t } from '$lib/i18n.svelte';
	import ArgumentFigure from './ArgumentFigure.svelte';
	import PointDot from './PointDot.svelte';
	import Skeleton from './Skeleton.svelte';

	let { debateId, version = 0, reading, standing, onquestions, onpoint }: {
		debateId: string;
		/** Bump to refetch after changes. */
		version?: number;
		reading: Reading;
		standing: Standing | null;
		onquestions: () => void;
		/** Opens the step-by-step reading at a point. */
		onpoint: (statement: string) => void;
	} = $props();

	let summary = $state<DebateSummary | null>(null);
	let error = $state('');
	$effect(() => {
		void version;
		void i18n.locale; // the server writes the summary in the requested language
		api.summary(debateId).then((s) => (summary = s)).catch((e) => (error = errorMessage(e)));
	});

	const all = $derived(inOrder([...reading.theses, ...reading.loose]));
	const points = $derived(new Map(all.filter((p) => !p.elsewhere).map((p) => [p.id, p])));
	const href = (id: string) => (points.has(id) ? `/debates/${debateId}?tab=arguments&point=${id}` : `/statements/${id}`);
	/** Follows a link inside the page; anything else (a new tab, a statement out of the tree) stays with the browser. */
	function follow(e: MouseEvent, id: string) {
		if (e.ctrlKey || e.metaKey || e.shiftKey || !points.has(id)) return;
		e.preventDefault();
		onpoint(id);
	}

	// ---- The theses: those argued for, or, in a new debate, the proposals.
	const MANY = 4;
	const theses = $derived.by(() => {
		const argued = reading.theses.filter((p) => standing?.answers || p.children.some((c) => c.link === 'supports'));
		return argued.length ? argued : reading.loose.filter((p) => p.kind === 'NORM');
	});
	const sides = (p: Point) => [
		{ title: t('summary.for'), points: p.children.filter((c) => c.link === 'supports'), show: 3 },
		{ title: t('summary.against'), points: p.children.filter(isObjection), show: 2 }
	];
	const TONE: Record<string, 'summary.stands' | 'summary.fails' | 'summary.undecided'> = {
		ACCEPTED: 'summary.stands', REJECTED: 'summary.fails', UNDECIDED: 'summary.undecided'
	};
	function stand(p: Point) {
		const reasons = p.children.filter((c) => c.link === 'supports');
		if (!reasons.length) return { key: 'summary.noArgument' as const, tone: '' };
		if (reasons.every((c) => c.pending)) return { key: 'map.awaitingReview' as const, tone: '' };
		const status = standing?.statuses[p.id] ?? '';
		return TONE[status] ? { key: TONE[status], tone: status } : null;
	}

	// ---- The server's sentences, taken apart: the statements they quote, and what follows.
	const section = (key: string) => summary?.sections.find((s) => s.key === key);
	const quoted = (it: SummaryItem) => it.segments.filter((s) => s.ref?.type === 'STATEMENT');
	const text = (s: SummarySegment) => points.get(s.ref!.id)?.text ?? s.text.replace(/^[«“]\s*|\s*[»”]$/g, '');
	const after = (it: SummaryItem) =>
		it.segments.slice(it.segments.findLastIndex((s) => s.ref) + 1).map((s) => s.text).join('').replace(/^[\s.,;:—–-]+/, '');

	const links = $derived(new Map(all.filter((p) => p.parent).map((p) => [`${p.id}>${p.parent!.id}`, p.link!])));
	const disputes = $derived.by(() => {
		const seen = new Set<string>();
		return (section('disputed')?.items ?? []).flatMap((it) => {
			const [on, from] = quoted(it);
			if (!on || !from) return [];
			const pair = [on.ref!.id, from.ref!.id];
			// Two claims against each other come as two objections: shown once.
			if (seen.has([...pair].sort().join())) return [];
			seen.add([...pair].sort().join());
			const link = links.get(`${pair[1]}>${pair[0]}`) ?? links.get(`${pair[0]}>${pair[1]}`);
			return [{ on, from, word: t(`steps.${link === 'opposes' || link === 'undercuts' ? link : 'objects'}`), note: after(it) }];
		}).slice(0, 3);
	});
	const box = (s: SummarySegment) => {
		const p = points.get(s.ref!.id);
		return { text: text(s), type: p ? typeOf(p) || (p.link ? 'other' : '') : 'other', href: href(s.ref!.id), onclick: (e: MouseEvent) => follow(e, s.ref!.id) };
	};
</script>

{#snippet sentence(segs: SummarySegment[])}
	{#each segs as s}
		{#if s.ref?.type === 'STATEMENT'}<a class="quote" href={href(s.ref.id)} onclick={(e) => follow(e, s.ref!.id)}>{s.text}</a>
		{:else if s.ref?.type === 'CRITICAL_QUESTION'}<button class="quote" onclick={onquestions}>{s.text}</button>
		{:else}{s.text}{/if}
	{/each}
{/snippet}
{#snippet row(p: Point | undefined, id: string, words: string, unsourced = false)}
	<li>
		<a class="point" href={href(id)} onclick={(e) => follow(e, id)}>
			<PointDot type={p ? typeOf(p) : ''} square={!!p && isObjection(p)} read />
			<span>{words}{#if unsourced}<small>{t('summary.unsourced')}</small>{/if}</span>
		</a>
	</li>
{/snippet}

{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if summary}
	<section class="overview" aria-labelledby="sum-h">
		<h2 id="sum-h" class="visually-hidden">{t('summary.title')}</h2>
		{#if !theses.length}
			<div class="card">
				<p class="lead">{@render sentence(summary.headline)}</p>
				<p class="muted">{t('map.noArgsHint')}</p>
			</div>
		{:else}
			<ul class="theses">
				{#each theses.slice(0, MANY) as p (p.key)}
					{@const s = stand(p)}
					<li class="card">
						<h3><a href={href(p.id)} onclick={(e) => follow(e, p.id)}>{p.text}</a></h3>
						{#if s}<p class="stand {s.tone}">{t(s.key)}</p>{/if}
						{#each sides(p) as side}
							{#if side.points.length}
								<h4>{side.title}</h4>
								<ul class="points">
									{#each side.points.slice(0, side.show) as c (c.key)}{@render row(c, c.id, c.text)}{/each}
								</ul>
								{#if side.points.length > side.show}<p class="rest">{t('summary.more', { n: side.points.length - side.show })}</p>{/if}
							{/if}
						{/each}
						{#if p.children.length}<a class="btn open" href={href(p.id)} onclick={(e) => follow(e, p.id)}>{t('summary.readOn')}</a>{/if}
					</li>
				{/each}
			</ul>
			{#if theses.length > MANY}<button class="open all" onclick={() => onpoint(theses[MANY].id)}>{t('summary.moreTheses', { n: theses.length - MANY })}</button>{/if}
		{/if}

		{#if disputes.length}
			<div class="card">
				<h3>{section('disputed')!.title}</h3>
				<ul class="disputes">
					{#each disputes as d}
						<li>
							<ArgumentFigure claim={box(d.on)} from={[box(d.from)]} word={d.word} dashed />
							<p class="muted">{d.note}</p>
						</li>
					{/each}
				</ul>
			</div>
		{/if}

		{#if section('agreed') || section('missing')}
			<div class="pair">
				{#if section('agreed')}
					<div class="card">
						<h3>{section('agreed')!.title}</h3>
						<p class="muted">{t('summary.nobodyDisputes')}</p>
						<ul class="points">
							{#each section('agreed')!.items.slice(0, 5) as it}
								{@const s = quoted(it)[0]}
								{@const p = points.get(s?.ref?.id ?? '')}
								{#if s}{@render row(p, s.ref!.id, text(s), !!p && p.kind === 'FACT' && !p.sources)}{/if}
							{/each}
						</ul>
					</div>
				{/if}
				{#if section('missing')}
					<div class="card">
						<h3>{section('missing')!.title}</h3>
						<ul class="missing">
							{#each section('missing')!.items.slice(0, 4) as it}
								{@const question = it.segments.find((s) => s.ref?.type === 'CRITICAL_QUESTION')}
								{@const about = quoted(it)[0]}
								<li>
									{#if question && about}
										<button class="quote" onclick={onquestions}>{question.text}</button>
										<span class="muted">{t('summary.about', { x: text(about) })}</span>
									{:else}{@render sentence(it.segments)}{/if}
								</li>
							{/each}
						</ul>
						{#if section('missing')!.items.length > 4}<button class="open" onclick={onquestions}>{t('summary.allQuestions', { n: summary.counts.open_questions ?? 0 })}</button>{/if}
					</div>
				{/if}
			</div>
		{/if}

		<p class="caveat" title={`${t('summary.snapshot')} ${summary.snapshot_hash.slice(0, 12)} · ${summary.semantics} · ${summary.engine_version}`}>{summary.caveat}</p>
	</section>
{:else if !error}
	<Skeleton variant="lines" count={2} />
	<Skeleton variant="cards" count={2} />
{/if}

<style>
	.overview { display: grid; gap: 20px; }
	.lead { margin: 0 0 8px; font-size: 1.35rem; line-height: 1.4; font-weight: 700; }
	.lead + p { margin: 0; }
	.card { margin: 0; }
	ul { list-style: none; margin: 0; padding: 0; }
	h3 { font-size: 1.35rem; margin: 0 0 14px; }
	h4 { font-size: 1rem; margin: 18px 0 4px; }
	h3 + .muted { margin: -10px 0 12px; }

	.theses { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr)); gap: 20px; }
	.theses:has(> :nth-child(3):last-child) { grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr)); }
	.theses .card { display: flex; flex-direction: column; }
	.theses h3 { font-size: clamp(1.25rem, 1.8vw, 1.5rem); line-height: 1.25; margin-bottom: 8px; text-wrap: pretty; }
	h3 a { color: inherit; text-decoration: none; }
	h3 a:hover { text-decoration: underline; text-underline-offset: 4px; }
	.stand { margin: 0; color: var(--ink-3); }
	.stand::first-letter { text-transform: uppercase; }
	.stand.ACCEPTED { color: var(--ok); }
	.stand.REJECTED { color: var(--attack); }

	.points { display: grid; }
	.point { display: flex; gap: 12px; align-items: flex-start; margin: 0 -10px; padding: 8px 10px; border-radius: 10px; color: var(--ink); line-height: 1.4; text-decoration: none; overflow-wrap: anywhere; }
	.point:hover { background: var(--paper); }
	.point > :global(.dot) { width: 16px; height: 16px; margin-top: 3px; }
	small { margin-left: .5rem; font-size: .88rem; color: var(--warn); white-space: nowrap; }
	.rest { margin: 4px 0 0 28px; color: var(--ink-3); }
	.open { display: inline-flex; align-items: center; min-height: 44px; margin-top: auto; padding: 0 18px; border: 2px solid var(--ink); background: transparent; font-size: 1rem; font-weight: 700; }
	.theses .open, .all { align-self: flex-start; justify-self: start; }
	.theses .points + .open, .theses .rest + .open { margin-top: 22px; }

	.disputes { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr)); gap: 28px 24px; }
	.disputes p { margin: 10px 0 0; }

	.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr)); gap: 20px; align-items: start; }
	.missing { display: grid; gap: 14px; margin-bottom: 20px; }
	.missing .muted { display: block; font-size: .95rem; line-height: 1.4; }
	.quote { color: var(--ink); text-decoration: underline; text-decoration-color: var(--field); text-underline-offset: 3px; }
	.quote:hover { text-decoration-color: currentColor; }
	button.quote { background: none; border: none; padding: 0; font-size: 1rem; font-weight: 600; text-align: left; text-decoration: none; }
	button.quote:hover { text-decoration: underline; }
	.caveat { margin: 0; max-width: 58rem; font-size: .9rem; color: var(--ink-3); }
</style>
