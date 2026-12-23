<script lang="ts">
	import { api, errorMessage } from '$lib/api';
	import { i18n, t, kindLabel, statusLabel } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { CriticalQuestion, CrucialQuestion, Graph, ResearchTask, StatementKind, Verdict } from '$lib/types';

	let { debateId, questions, tasks, graph, onchange }: {
		debateId: string; questions: CriticalQuestion[]; tasks: ResearchTask[]; graph: Graph; onchange: () => void;
	} = $props();

	let error = $state('');
	let answering = $state<string | null>(null);
	let answerText = $state('');
	let answerKind = $state<StatementKind>('FACT');
	let tasking = $state<string | null>(null);
	let taskTitle = $state('');
	let taskCriteria = $state('');

	const nodes = $derived(Object.fromEntries(graph.nodes.map((n) => [n.id, n])));
	const conclusionOf = $derived(
		Object.fromEntries(graph.edges.filter((e) => e.type === 'HAS_CONCLUSION').map((e) => [e.source, nodes[e.target]?.label]))
	);
	const taskById = $derived(Object.fromEntries(tasks.map((t) => [t.id, t])));
	// Open questions, most crucial first: those whose negative answer would change
	// conclusions — above all a main claim (computed by the API on the grounded semantics).
	let crucial = $state<Record<string, CrucialQuestion & { rank: number }>>({});
	$effect(() => {
		void questions; // refetch when questions or the graph change
		void graph;
		api.crucialQuestions(debateId)
			.then((list) => (crucial = Object.fromEntries(list.map((c, i) => [c.question_id, { ...c, rank: i }]))))
			.catch(() => (crucial = {}));
	});
	const open = $derived(
		questions.filter((q) => q.status === 'OPEN').sort((a, b) => (crucial[a.id]?.rank ?? 1e9) - (crucial[b.id]?.rank ?? 1e9))
	);
	const answered = $derived(questions.filter((q) => q.status === 'ANSWERED'));
	const conceded = $derived(questions.filter((q) => q.status === 'CONCEDED'));

	const VERDICTS: Verdict[] = ['SETTLES', 'PARTLY', 'DOES_NOT_SETTLE'];
	const TONE: Record<CriticalQuestion['answer_assessment'], string> = {
		UNASSESSED: 'warn', SETTLED: 'ok', PARTLY_SETTLED: 'warn', NOT_SETTLED: 'bad', DISPUTED: 'bad'
	};
	const KINDS: StatementKind[] = ['FACT', 'NORM', 'DEF', 'QUAL', 'MODAL'];

	async function act(fn: () => Promise<unknown>) {
		error = '';
		try {
			await fn();
			answering = null;
			tasking = null;
			answerText = '';
			taskTitle = '';
			taskCriteria = '';
			onchange();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	const about = (q: CriticalQuestion) => (q.inference_id ? conclusionOf[q.inference_id] : undefined);
	const answerOf = (q: CriticalQuestion) => (q.answer_statement_id ? nodes[q.answer_statement_id]?.label : undefined);
	const canAssess = (q: CriticalQuestion) =>
		!!session.user && session.user.id !== q.answered_by && (session.user.capabilities?.review ?? true);
</script>

<section class="stack">
	<p class="small muted">{t('cq.intro')}</p>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<h3>{t('cq.open', { n: open.length })}</h3>
	{#each open as q, i (q.id)}
		{@const c = crucial[q.id]}
		{@const firstOfArgument = i === 0 || open[i - 1].inference_id !== q.inference_id}
		<article class="card small stack" class:crucial={c?.affects_main_claim} class:grouped={!firstOfArgument}>
			{#if !firstOfArgument}
				<!-- same argument as the question above: same weight, said once -->
			{:else if c?.affects_main_claim}
				<p class="weight main" title={t('cq.crucialWhy')}>{t('cq.crucialMain', { n: c.would_change.length })}</p>
			{:else if c?.would_change.length}
				<p class="weight" title={t('cq.crucialWhy')}>{t('cq.crucialSome', { n: c.would_change.length })}</p>
			{/if}
			<p class="prompt">{q.prompt}</p>
			{#if about(q)}<p class="muted">{t('cq.about', { x: about(q) ?? '' })}</p>{/if}
			{#if answerOf(q) && q.answer_assessment === 'NOT_SETTLED'}
				<p class="previous">{t('cq.previous')} <a href={`/statements/${q.answer_statement_id}`}>“{answerOf(q)}”</a></p>
			{/if}
			{#if q.task_id}<p>{t('cq.task')} <strong>{taskById[q.task_id]?.title}</strong> ({statusLabel(taskById[q.task_id]?.status)})</p>{/if}
			{#if session.user}
				<div class="row">
					<button onclick={() => (answering = answering === q.id ? null : q.id)}>{t('cq.answer')}</button>
					<button onclick={() => (tasking = tasking === q.id ? null : q.id)} disabled={!!q.task_id}>{t('cq.makeTask')}</button>
					<button onclick={() => act(() => api.answerQuestion(q.id, { mode: 'CONCEDE' }))} title={t('cq.concedeTitle')}>{t('cq.concede')}</button>
				</div>
			{/if}
			{#if answering === q.id}
				<form class="row" onsubmit={(e) => { e.preventDefault(); act(() => api.answerQuestion(q.id, { mode: 'ANSWER', answer: { text: answerText, kind: answerKind, language: i18n.locale } })); }}>
					<input aria-label={t('cq.answerLabel')} bind:value={answerText} required style="flex:1" />
					<select aria-label={t('common.type')} bind:value={answerKind} style="width:auto">
						{#each KINDS as k}<option value={k}>{kindLabel(k)}</option>{/each}
					</select>
					<button class="primary" type="submit">{t('common.submit')}</button>
				</form>
			{/if}
			{#if tasking === q.id}
				<form class="stack" onsubmit={(e) => { e.preventDefault(); act(() => api.createTask({ debate_id: debateId, title: taskTitle, closure_criteria: taskCriteria, critical_question_id: q.id })); }}>
					<input aria-label={t('cq.taskTitle')} placeholder={t('cq.taskPh')} bind:value={taskTitle} required minlength="3" />
					<input aria-label={t('cq.criteria')} placeholder={t('cq.criteriaPh')} bind:value={taskCriteria} required minlength="3" />
					<button class="primary" type="submit">{t('cq.createTask')}</button>
				</form>
			{/if}
		</article>
	{:else}<p class="muted">{t('cq.noOpen')}</p>{/each}

	<h3>{t('cq.answered', { n: answered.length })}</h3>
	{#each answered as q (q.id)}
		{@const state = TONE[q.answer_assessment] ? q.answer_assessment : 'UNASSESSED'}
		<article class="card small stack">
			<div class="row head">
				<p class="prompt">{q.prompt}</p>
				<span class={`state ${TONE[state]}`}>{t(`assessment.${state}`)}</span>
			</div>
			{#if about(q)}<p class="muted">{t('cq.about', { x: about(q) ?? '' })}</p>{/if}
			<blockquote><a href={`/statements/${q.answer_statement_id}`}>{answerOf(q) ?? t('cq.answerFallback')}</a></blockquote>
			{#if q.verdicts && q.verdicts.settles + q.verdicts.partly + q.verdicts.does_not_settle > 0}
				<p class="muted counts">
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
			{:else if session.user}
				<p class="muted">{t('cq.youAnswered')}</p>
			{/if}
		</article>
	{:else}<p class="muted">{t('cq.noAnswer')}</p>{/each}

	{#if conceded.length}
		<h3>{t('cq.conceded', { n: conceded.length })}</h3>
		{#each conceded as q (q.id)}<p class="small muted">{q.prompt}</p>{/each}
	{/if}
</section>

<style>
	.prompt { font-weight: 600; margin: 0; }
	.crucial { border-left: 4px solid var(--attack); }
	.grouped { margin-top: -.35rem; }
	.weight { margin: 0; font-size: .72rem; font-weight: 700; letter-spacing: .05em; text-transform: uppercase; color: var(--warn); }
	.weight.main { color: var(--attack); }
	.head { justify-content: space-between; flex-wrap: nowrap; align-items: flex-start; }
	.state { font-size: .75rem; font-weight: 600; white-space: nowrap; padding: .05rem .55rem; border-radius: 999px; border: 1px solid currentColor; }
	.state.ok { color: var(--ok); }
	.state.warn { color: var(--warn); }
	.state.bad { color: var(--attack); }
	blockquote { margin: 0; padding-left: .7rem; border-left: 3px solid var(--rule); font-family: var(--serif); }
	blockquote a { color: var(--ink); text-decoration: none; }
	.previous { border-left: 3px solid var(--attack); padding-left: .6rem; }
	.counts { margin: 0; }
	.verdicts button.on { background: var(--accent); color: var(--accent-ink); border-color: var(--accent); }
</style>
