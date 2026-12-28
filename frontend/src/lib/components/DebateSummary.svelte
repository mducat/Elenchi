<script lang="ts">
	// Where the debate stands. The possible answers, or the theses when it lists none, with what
	// is said for and against them come from the graph; what is agreed, disputed or missing is
	// picked and worded by the server.
	import { api, errorMessage } from '$lib/api';
	import { inOrder, isObjection, lookOf, type Point, type Reading } from '$lib/argumentTree';
	import type { AnswerMove, DebateAnswers as Answers, DebateConcepts, DebateSummary, Standing, SummaryItem, SummarySegment } from '$lib/types';
	import { i18n, t } from '$lib/i18n.svelte';
	import { lookName } from '$lib/typeColours.svelte';
	import { writer } from '$lib/writing.svelte';
	import AddLine from './AddLine.svelte';
	import ArgumentFigure from './ArgumentFigure.svelte';
	import DebateAnswers from './DebateAnswers.svelte';
	import ObjectionTag from './ObjectionTag.svelte';
	import PointDot from './PointDot.svelte';
	import RewordForm from './RewordForm.svelte';
	import Skeleton from './Skeleton.svelte';

	let { debateId, version = 0, reading, standing, answers, concepts, rewordable, onchange, onquestions, onpoint }: {
		debateId: string;
		/** Bump to refetch after changes. */
		version?: number;
		reading: Reading;
		standing: Standing | null;
		answers: Answers | null;
		concepts: DebateConcepts | null;
		/** The answers that the reader may reword, and whether they can propose other words for the others. */
		rewordable?: { may: string[]; propose: boolean };
		/** Reloads the debate. */
		onchange: () => unknown;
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

	// ---- The possible answers. Without them, the theses argued for or, in a new debate, the proposals.
	const listed = $derived(new Map(answers?.answers.map((a) => [a.statement_id, a])));
	const MANY = $derived(listed.size || 4);
	const theses = $derived.by(() => {
		if (listed.size) return reading.theses.filter((p) => listed.has(p.id));
		const argued = reading.theses.filter((p) => p.children.some((c) => c.link === 'supports'));
		return argued.length ? argued : reading.loose.filter((p) => p.kind === 'NORM');
	});
	const TONE: Record<string, 'summary.stands' | 'summary.fails' | 'summary.undecided'> = {
		ACCEPTED: 'summary.stands', REJECTED: 'summary.fails', UNDECIDED: 'summary.undecided'
	};
	function stand(p: Point) {
		const answer = listed.get(p.id);
		const reasons = p.children.filter((c) => c.link === 'supports');
		if (answer ? answer.standing === 'UNARGUED' : !reasons.length || reasons.every((c) => c.pending))
			return { key: reasons.length ? ('map.awaitingReview' as const) : ('summary.noArgument' as const), tone: '' };
		const status = answer?.standing ?? standing?.statuses[p.id] ?? '';
		if (!TONE[status]) return null;
		const holding = answer ? answer.objections.filter((m) => m.state === 'HOLDS').length
			: p.children.filter((c) => isObjection(c) && c.objection?.type !== 'LIMIT' && standing?.statuses[c.id] === 'ACCEPTED').length;
		if (status === 'REJECTED' && answer?.objections.some((m) => m.admitted && m.state === 'HOLDS')) return { key: 'summary.admitted' as const, tone: status, n: holding };
		return { key: status === 'REJECTED' && !holding ? ('summary.unsupported' as const) : TONE[status], tone: status, n: holding };
	}
	// Each side shows first what holds, then what waits for a review, then what was answered.
	const STATES: AnswerMove['state'][] = ['HOLDS', 'LIMITS', 'UNDECIDED', 'PENDING', 'DEFEATED'];
	const NOTE = { HOLDS: '', LIMITS: 'mark.limits', UNDECIDED: 'mark.undecided', PENDING: 'map.awaitingReview', DEFEATED: 'mark.fails' } as const;
	function sides(p: Point) {
		const answer = listed.get(p.id);
		const state = (c: Point) =>
			(c.link === 'supports' ? answer?.reasons.find((m) => m.id === c.argument!.id) : answer?.objections.find((m) => m.claims[0].id === c.id))?.state ??
			(c.pending ? 'PENDING' : 'HOLDS');
		const admitted = (c: Point) => !!answer?.objections.find((m) => m.claims[0].id === c.id)?.admitted;
		const side = (title: string, points: Point[], show: number, add?: { label: string; field: string; side: 'FOR' | 'AGAINST' }) => ({
			title, show, add: answer && writer.arguing ? add : undefined,
			points: points.map((c) => ({ c, state: state(c), admitted: isObjection(c) && admitted(c) })).sort((a, b) => STATES.indexOf(a.state) - STATES.indexOf(b.state))
		});
		return [
			side(t('summary.for'), p.children.filter((c) => c.link === 'supports'), 3, { label: t('answers.addReason'), field: t('answers.reasonText'), side: 'FOR' }),
			side(t('summary.against'), p.children.filter(isObjection), 2, { label: t('answers.addObjection'), field: t('answers.objectionText'), side: 'AGAINST' })
		];
	}
	/** What the colours and shapes on the page mean: only those it shows. */
	const legend = $derived.by(() => {
		const shown = theses.slice(0, MANY).flatMap((p) => sides(p).flatMap((s) => s.points.slice(0, s.show).map(({ c }) => c)));
		const agreed = (section('agreed')?.items ?? []).slice(0, 5).flatMap((it) => points.get(quoted(it)[0]?.ref?.id ?? '') ?? []);
		return {
			types: [...new Set([...shown, ...agreed].filter((c) => !isObjection(c)).map(lookOf))].filter((type) => type),
			objections: shown.some(isObjection)
		};
	});
	let rewording = $state('');
	let told = $state('');
	const mayReword = (id: string) => !!rewordable?.may.includes(id);
	async function propose(text: string) {
		await api.addAnswer(debateId, { text });
		onchange();
	}
	async function add(answer: string, side: 'FOR' | 'AGAINST', text: string) {
		await api.linkToAnswer(debateId, answer, side, { text });
		onchange();
	}
	async function remove(answer: string) {
		error = '';
		try {
			await api.removeAnswer(debateId, answer);
			onchange();
		} catch (e) {
			error = errorMessage(e);
		}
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
		return { text: text(s), type: (p && lookOf(p)) || 'other', href: href(s.ref!.id), onclick: (e: MouseEvent) => follow(e, s.ref!.id) };
	};
</script>

{#snippet sentence(segs: SummarySegment[])}
	{#each segs as s}
		{#if s.ref?.type === 'STATEMENT'}<a class="quote" href={href(s.ref.id)} onclick={(e) => follow(e, s.ref!.id)}>{s.text}</a>
		{:else if s.ref?.type === 'CRITICAL_QUESTION'}<button class="quote" onclick={onquestions}>{s.text}</button>
		{:else}{s.text}{/if}
	{/each}
{/snippet}
{#snippet row(p: Point | undefined, id: string, words: string, note = '', context = '')}
	<li>
		<a class="point" href={href(id)} onclick={(e) => follow(e, id)}>
			<PointDot type={p ? lookOf(p) : ''} square={!!p && isObjection(p)} read />
			<span>{words}{#if note}{' '}<small>{note}</small>{/if}{#if p?.objection?.type}{' '}<ObjectionTag type={p.objection.type} />{/if}{#if context}<span class="context">{context}</span>{/if}</span>
		</a>
	</li>
{/snippet}

{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if summary}
	<section class="overview" aria-labelledby="sum-h">
		<h2 id="sum-h" class="visually-hidden">{t('summary.title')}</h2>
		{#if answers && !listed.size}<DebateAnswers {debateId} {answers} {onchange} />{/if}
		{#if !theses.length}
			<div class="card">
				<p class="lead">{@render sentence(summary.headline)}</p>
				<p class="muted">{t('map.noArgsHint')}</p>
			</div>
		{:else}
			{#if listed.size}
				<div class="title">
					<h2>{t('answers.title')}</h2>
					{#if answers?.answers.some((x) => x.standing !== 'UNARGUED')}<a class="quiet mine" href={`/debates/${debateId}/own-view`}>{t('own.title')}</a>{/if}
					{#if writer.handle}<AddLine label={t('answers.propose')} field={t('answers.text')} maxlength={500} onadd={propose} />{/if}
				</div>
			{/if}
			<ul class="theses">
				{#each theses.slice(0, MANY) as p (p.key)}
					{@const s = stand(p)}
					<li class="card">
						<h3><PointDot type={lookOf(p)} read /><a href={href(p.id)} onclick={(e) => follow(e, p.id)}>{p.text}</a></h3>
						{#if s}<p class="stand {s.tone}">{t(s.key, { n: s.n ?? 0 })}</p>{/if}
						{#each sides(p) as side}
							{@const { add: more } = side}
							{#if side.points.length || more}
								<div class="side">
									<h4>{side.title}</h4>
									{#if more}<AddLine label={more.label} field={more.field} maxlength={1000} onadd={(text) => add(p.id, more.side, text)} />{/if}
								</div>
								<ul class="points">
									{#each side.points.slice(0, side.show) as { c, state, admitted } (c.key)}{@render row(c, c.id, c.text, admitted ? t(state === 'DEFEATED' ? 'mark.metAgain' : 'mark.admitted') : NOTE[state] && !(state === 'LIMITS' && c.objection?.type === 'LIMIT') ? t(NOTE[state] as 'mark.limits') : '')}{/each}
								</ul>
								{#if side.points.length > side.show}<a class="rest" href={href(p.id)} onclick={(e) => follow(e, p.id)}>{t('summary.more', { n: side.points.length - side.show })}</a>{/if}
							{/if}
						{/each}
						{#if rewording === p.id}
							<div class="reword"><RewordForm {debateId} answer={p.id} was={p.text} may={mayReword(p.id)} {concepts} onclose={() => (rewording = '')}
								ondone={() => { told = mayReword(p.id) ? '' : p.id; rewording = ''; return onchange(); }} /></div>
						{:else if told === p.id}<p role="status" class="muted">{t('reword.proposed')}</p>{/if}
						<div class="foot">
							{#if p.children.length}<a class="btn open" href={href(p.id)} onclick={(e) => follow(e, p.id)}>{t('summary.readOn')}</a>{/if}
							{#if (listed.get(p.id)?.standing ?? 'UNARGUED') !== 'UNARGUED'}<a class="quiet" href={`/debates/${debateId}/support?answer=${p.id}`}>{t('support.open')}</a>{/if}
							{#if listed.has(p.id) && rewording !== p.id && (mayReword(p.id) || rewordable?.propose)}<button class="quiet" onclick={() => { rewording = p.id; told = ''; }}>{t(mayReword(p.id) ? 'reword.doAnswer' : 'reword.suggestAnswer')}</button>{/if}
							{#if writer.handle && listed.get(p.id)?.removable}<button class="quiet" title={t('answers.removeHint')} onclick={() => remove(p.id)}>{t('answers.remove')}</button>{/if}
						</div>
					</li>
				{/each}
			</ul>
			{#if legend.types.length || legend.objections}
				<ul class="legend" aria-label={t('summary.legend')}>
					{#if legend.types.length}<li aria-hidden="true">{t('summary.legend')}</li>{/if}
					{#each legend.types as type}<li><PointDot {type} read />{lookName(type)}</li>{/each}
					{#if legend.objections}<li><PointDot type="objection" square read />{t('summary.legendObjection')}</li>{/if}
				</ul>
			{/if}
			{#if theses.length > MANY}<button class="open all" onclick={() => onpoint(theses[MANY].id)}>{t('summary.moreTheses', { n: theses.length - MANY })}</button>{/if}
		{/if}
		{#if answers && listed.size}<DebateAnswers {debateId} {answers} {onchange} />{/if}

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

		{#if section('limits')}
			<div class="card">
				<h3>{section('limits')!.title}</h3>
				<p class="muted">{t('summary.limitsHint')}</p>
				<ul class="points">
					{#each section('limits')!.items.slice(0, 5) as it}
						{@const [on, from] = quoted(it)}
						{#if on && from}{@render row(points.get(from.ref!.id), from.ref!.id, text(from), '', t('summary.limitOf', { x: text(on) }))}{/if}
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
								{#if s}{@render row(p, s.ref!.id, text(s), p?.kind === 'FACT' && !p.sources ? t('summary.unsourced') : '', p?.parent ? t('summary.backs', { x: p.parent.text }) : '')}{/if}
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
	h4 { font-size: 1rem; margin: 0; }
	h3 + .muted { margin: -10px 0 12px; }

	.title { display: flex; flex-wrap: wrap; gap: 8px 20px; align-items: center; justify-content: space-between; }
	.title h2 { margin: 0; }
	.mine { margin-right: auto; }
	.title :global(form) { margin: 0; padding: clamp(18px, 2.4vw, 28px); border-radius: 14px; background: var(--surface); }

	.theses { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr)); gap: 20px; }
	.theses:has(> :nth-child(3):last-child) { grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr)); }
	.theses .card { display: flex; flex-direction: column; }
	.theses h3 { display: flex; gap: 11px; font-size: clamp(1.25rem, 1.8vw, 1.5rem); line-height: 1.25; margin-bottom: 8px; text-wrap: pretty; }
	.theses h3 :global(.dot) { margin-top: 5px; }
	h3 a { color: inherit; text-decoration: none; }
	h3 a:hover { text-decoration: underline; text-underline-offset: 4px; }
	.stand { margin: 0; color: var(--ink-3); }
	.stand::first-letter { text-transform: uppercase; }
	.stand.ACCEPTED { color: var(--ok); }
	.stand.REJECTED { color: var(--attack); }

	/* For, against: the button at the end of the line, its field under it. */
	.side { display: flex; flex-wrap: wrap; gap: 0 16px; align-items: center; justify-content: space-between; margin: 18px 0 4px; }
	.side :global(.add) { min-height: 32px; padding: 0; border: none; font-weight: 400; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	.reword { margin-top: 18px; }
	.reword :global(form) { padding: 0; border: none; box-shadow: none; }
	.foot { display: flex; flex-wrap: wrap; gap: 8px 20px; align-items: center; justify-content: space-between; margin-top: auto; }
	.foot:not(:empty) { padding-top: 22px; }
	.quiet { display: inline-flex; align-items: center; min-height: 44px; padding: 0; border: none; background: none; font-size: 1rem; color: var(--ink-3); text-decoration: underline; text-underline-offset: 3px; }
	.quiet:hover { color: var(--ink); }

	.points { display: grid; }
	.point { display: flex; gap: 12px; align-items: flex-start; margin: 0 -10px; padding: 8px 10px; border-radius: 10px; color: var(--ink); line-height: 1.4; text-decoration: none; overflow-wrap: anywhere; }
	.point:hover { background: var(--paper); }
	.point > :global(.dot) { width: 16px; height: 16px; margin-top: 3px; }
	small { margin-left: .25rem; font-size: .88rem; color: var(--warn); white-space: nowrap; }
	.context { display: block; font-size: .95rem; color: var(--ink-3); }
	.legend { display: flex; flex-wrap: wrap; gap: 6px 18px; font-size: .95rem; color: var(--ink-3); }
	.legend li { display: flex; align-items: center; gap: 8px; }
	.legend :global(.dot) { width: 14px; height: 14px; }
	.rest { align-self: flex-start; margin: 0 0 0 18px; padding: 10px; color: var(--accent); }
	.open { display: inline-flex; align-items: center; min-height: 44px; margin-top: auto; padding: 0 18px; border: 2px solid var(--ink); background: transparent; font-size: 1rem; font-weight: 700; }
	.all { justify-self: start; }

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
