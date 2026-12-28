<script lang="ts">
	// The gaps left in each argument: the argument in boxes, then the questions still open on it.
	import { api, errorMessage } from '$lib/api';
	import { i18n, t, kindLabel } from '$lib/i18n.svelte';
	import type { CriticalQuestion, CrucialQuestion, Graph, GraphEdge, ResearchTask, StatementKind, Verdict } from '$lib/types';
	import { onScreen, writer, writingIn } from '$lib/writing.svelte';
	import ArgumentFigure from './ArgumentFigure.svelte';
	import Research from './Research.svelte';
	import Skeleton from './Skeleton.svelte';

	let { debateId, questions, tasks, graph, onchange }: {
		debateId: string; questions: CriticalQuestion[]; tasks: ResearchTask[]; graph: Graph; onchange: () => void;
	} = $props();

	let error = $state('');
	/** The question being worked on. */
	let opened = $state<string | null>(null);
	let answerText = $state('');
	let answerKind = $state<StatementKind>('FACT');
	let searching = $state(false);
	let toFind = $state('');
	let until = $state('');

	const nodes = $derived(new Map(graph.nodes.map((n) => [n.id, n])));
	const taskById = $derived(new Map(tasks.map((x) => [x.id, x])));
	// Most crucial first: the questions whose negative answer would change conclusions,
	// above all a main claim (computed by the API on the grounded semantics).
	let crucial = $state<Map<string, CrucialQuestion & { rank: number }> | null>(null);
	$effect(() => {
		void questions; // refetch when questions or the graph change
		void graph;
		api.crucialQuestions(debateId)
			.then((list) => (crucial = new Map(list.map((c, i) => [c.question_id, { ...c, rank: i }]))))
			.catch(() => (crucial ??= new Map()));
	});
	const rank = (q: CriticalQuestion) => crucial?.get(q.id)?.rank ?? 1e9;

	// ---- One card per argument, the one with the most crucial question first.
	const FIRST = 4;
	let everything = $state(false);
	interface Group { id: string; scheme: string; premises: GraphEdge[]; claim?: string; questions: CriticalQuestion[] }
	const groups = $derived.by(() => {
		const out = new Map<string, Group>();
		for (const q of questions.filter((q) => q.status === 'OPEN').sort((a, b) => rank(a) - rank(b))) {
			const id = q.inference_id ?? '';
			if (!out.has(id)) {
				out.set(id, {
					id, scheme: q.scheme, questions: [],
					premises: graph.edges.filter((e) => e.type === 'HAS_PREMISE' && e.target === id),
					claim: graph.edges.find((e) => e.type === 'HAS_CONCLUSION' && e.source === id)?.target
				});
			}
			out.get(id)!.questions.push(q);
		}
		return [...out.values()];
	});
	const answered = $derived(questions.filter((q) => q.status === 'ANSWERED'));
	const conceded = $derived(questions.filter((q) => q.status === 'CONCEDED'));

	const VERDICTS: Verdict[] = ['SETTLES', 'PARTLY', 'DOES_NOT_SETTLE'];
	const TONE: Record<CriticalQuestion['answer_assessment'], string> = {
		UNASSESSED: 'warn', SETTLED: 'ok', PARTLY_SETTLED: 'warn', NOT_SETTLED: 'bad', DISPUTED: 'bad'
	};
	const KINDS: StatementKind[] = ['FACT', 'NORM', 'DEF', 'QUAL', 'MODAL'];

	function toggle(id: string) {
		opened = opened === id ? null : id;
		searching = false;
		answerText = toFind = until = '';
	}
	async function act(fn: () => Promise<unknown>) {
		error = '';
		try {
			await fn();
			if (opened) toggle(opened);
			onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const label = (id?: string) => nodes.get(id ?? '')?.label;
	const box = (id: string, type = '', own?: string) =>
		({ text: label(id) ?? '—', type: own ?? type, own: !!own, href: `/debates/${debateId}?tab=arguments&point=${id}` });
	const about = (q: CriticalQuestion) => label(graph.edges.find((e) => e.type === 'HAS_CONCLUSION' && e.source === q.inference_id)?.target);
	const canAssess = (q: CriticalQuestion) =>
		!!writer.user && writer.user.id !== q.answered_by && (writer.user.capabilities?.review ?? true);
</script>

<section class="questions">
	{#if !onScreen.closed}<p class="intro">{t('cq.intro')}</p>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#if !crucial}
		<Skeleton variant="cards" count={2} />
	{:else}
		{#each everything ? groups : groups.slice(0, FIRST) as g (g.id)}
			{@const c = crucial.get(g.questions[0].id)}
			<article class="card">
				{#if g.claim}<ArgumentFigure claim={box(g.claim)} from={g.premises.map((e) => box(e.source, g.scheme, e.scheme))} word={t('steps.supports')} />{/if}
				{#if c?.would_change.length}
					<p class="weight" class:main={c.affects_main_claim} title={t('cq.crucialWhy')}>
						{t(c.affects_main_claim ? 'cq.crucialMain' : 'cq.crucialSome', { n: c.would_change.length })}
					</p>
				{/if}
				<ul>
					{#each g.questions as q (q.id)}
						{@const task = taskById.get(q.task_id ?? '')}
						<li>
							<div class="line">
								<p class="prompt" id={`q-${q.id}`}>{q.prompt}</p>
								{#if writer.user}
									<button aria-expanded={opened === q.id} aria-describedby={`q-${q.id}`} onclick={() => toggle(q.id)}>{opened === q.id ? t('common.close') : t('cq.answer')}</button>
								{/if}
							</div>
							{#if q.answer_assessment === 'NOT_SETTLED' && label(q.answer_statement_id)}
								<p class="muted">{t('cq.previous')} <a href={`/statements/${q.answer_statement_id}`}>{label(q.answer_statement_id)}</a></p>
							{/if}
							{#if task}<Research {task} {onchange} />{/if}
							{#if opened === q.id}
								{#if searching}
									<form class="stack" onsubmit={(e) => { e.preventDefault(); act(() => api.createTask({ debate_id: debateId, title: toFind, closure_criteria: until, critical_question_id: q.id })); }}>
										<!-- svelte-ignore a11y_autofocus -->
										<label>{t('research.what')} <input placeholder={t('research.whatPh')} bind:value={toFind} required minlength="3" maxlength="300" autofocus /></label>
										<label>{t('research.when')} <input placeholder={t('research.whenPh')} bind:value={until} required minlength="3" maxlength="2000" /></label>
										<div class="row"><button class="primary" type="submit">{t('research.create')}</button><button type="button" onclick={() => (searching = false)}>{t('home.cancel')}</button></div>
									</form>
								{:else}
									<form class="stack" onsubmit={(e) => { e.preventDefault(); act(() => api.answerQuestion(q.id, { mode: 'ANSWER', answer: { text: answerText, kind: answerKind, language: writingIn() } })); }}>
										<!-- svelte-ignore a11y_autofocus -->
										<textarea aria-label={t('cq.answerLabel')} bind:value={answerText} required rows="2" autofocus></textarea>
										<div class="row">
											<button class="primary" type="submit">{t('common.submit')}</button>
											<select aria-label={t('common.type')} bind:value={answerKind}>
												{#each KINDS as k}<option value={k}>{kindLabel(k)}</option>{/each}
											</select>
											<span class="other">
												{#if !q.task_id}<button class="linkish" type="button" onclick={() => (searching = true)}>{t('research.start')}</button>{/if}
												<button class="linkish" type="button" onclick={() => act(() => api.answerQuestion(q.id, { mode: 'CONCEDE' }))} title={t('cq.concedeTitle')}>{t('cq.concede')}</button>
											</span>
										</div>
									</form>
								{/if}
							{/if}
						</li>
					{/each}
				</ul>
			</article>
		{:else}<p class="card none">{t('cq.noOpen')}</p>{/each}
		{#if groups.length > FIRST && !everything}
			<button class="all" onclick={() => (everything = true)}>{t('cq.showAll', { n: groups.length - FIRST })}</button>
		{/if}
	{/if}

	{#if answered.length}
		<h2>{t('cq.answered', { n: answered.length })}</h2>
		{#each answered as q (q.id)}
			{@const state = TONE[q.answer_assessment] ? q.answer_assessment : 'UNASSESSED'}
			<article class="card">
				<div class="line">
					<p class="prompt big">{q.prompt}</p>
					<span class={`state ${TONE[state]}`}>{t(`assessment.${state}`)}</span>
				</div>
				{#if about(q)}<p class="muted">{t('cq.about', { x: about(q) ?? '' })}</p>{/if}
				<a class="claim-box given" href={`/statements/${q.answer_statement_id}`}>{label(q.answer_statement_id) ?? t('cq.answerFallback')}</a>
				{#if q.verdicts && q.verdicts.settles + q.verdicts.partly + q.verdicts.does_not_settle > 0}
					<p class="muted">
						{t('cq.counts', { s: q.verdicts.settles, p: q.verdicts.partly, d: q.verdicts.does_not_settle })}
						<span title={t('cq.agreementTitle')}>{t('cq.agreement')}</span>
					</p>
				{/if}
				{#if canAssess(q)}
					<div class="row verdicts" role="group" aria-label={t('cq.verdictGroup')}>
						{#each VERDICTS as v}
							<button class:on={q.my_verdict === v} aria-pressed={q.my_verdict === v}
								onclick={() => act(() => api.assessAnswer(q.id, v))}>{t(`verdict.${v}`)}</button>
						{/each}
					</div>
				{:else if writer.user}
					<p class="muted">{t('cq.youAnswered')}</p>
				{/if}
			</article>
		{/each}
	{/if}

	{#if conceded.length}
		<h2>{t('cq.conceded', { n: conceded.length })}</h2>
		<ul class="card">{#each conceded as q (q.id)}<li class="muted">{q.prompt}</li>{/each}</ul>
	{/if}
</section>

<style>
	.questions { display: grid; gap: 16px; }
	.intro { margin: 0; max-width: 46rem; color: var(--ink-3); }
	h2 { margin: 20px 0 0; }
	.card { margin: 0; }
	.none, ul.card { color: var(--ink-3); }
	ul { list-style: none; margin: 0; padding: 0; }
	.weight { margin: 20px 0 0; font-weight: 600; color: var(--warn); }
	.weight.main { color: var(--attack); }
	article ul { margin-top: 14px; }
	.weight + ul { margin-top: 6px; }
	article li { padding: 12px 0; border-top: 1px solid var(--rule); }
	article li:first-child { border-top: none; }
	article li:last-child { padding-bottom: 0; }
	.line { display: flex; gap: 8px 20px; align-items: center; justify-content: space-between; }
	.prompt { margin: 0; font-size: 1.06rem; font-weight: 600; line-height: 1.35; }
	.prompt.big { font-size: 1.2rem; }
	.line button, .verdicts button, .all { flex: none; min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
	.all { justify-self: start; border: 2px solid var(--ink); font-weight: 700; }
	li .muted { margin: 4px 0 0; }
	form { margin-top: 12px; }
	textarea { min-height: 4.5rem; }
	form label { font-size: 1rem; }
	form label input { margin-top: 6px; }
	form .row > button { min-height: 44px; padding: 0 20px; font-size: 1rem; }
	select { width: auto; min-height: 44px; }
	.other { display: flex; flex-wrap: wrap; gap: 4px 20px; margin-left: auto; }
	.linkish { border: none; background: none; padding: 0; min-height: 32px; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
	.state { flex: none; font-weight: 600; }
	.state::first-letter { text-transform: uppercase; }
	.state { display: inline-block; }
	.state.ok { color: var(--ok); }
	.state.warn { color: var(--warn); }
	.state.bad { color: var(--attack); }
	.given { margin: 14px 0; background: var(--paper); color: var(--ink); }
	article > .muted { margin: 6px 0 0; }
	.verdicts { margin-top: 14px; }
	.verdicts button.on { background: var(--ink); color: var(--paper); border-color: var(--ink); }
	@media (max-width: 560px) { .line { flex-wrap: wrap; } .other { margin-left: 0; } }
</style>
