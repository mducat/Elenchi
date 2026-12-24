<script lang="ts">
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { i18n, t, tOr, ago, type MessageKey } from '$lib/i18n.svelte';
	import type { CriticalQuestion, Debate, Feed, Graph, ResearchTask } from '$lib/types';
	import ArgumentMap from '$lib/components/ArgumentMap.svelte';
	import DebateSummary from '$lib/components/DebateSummary.svelte';
	import ContributionEditor from '$lib/components/ContributionEditor.svelte';
	import SuggestionReview from '$lib/components/SuggestionReview.svelte';
	import ArgumentBuilder from '$lib/components/ArgumentBuilder.svelte';
	import ReviewQueue from '$lib/components/ReviewQueue.svelte';
	import CriticalQuestions from '$lib/components/CriticalQuestions.svelte';
	import EvaluationPanel from '$lib/components/EvaluationPanel.svelte';
	import ReportButton from '$lib/components/ReportButton.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import DeductionPanel from '$lib/components/DeductionPanel.svelte';
	import VocabularyPanel from '$lib/components/VocabularyPanel.svelte';
	import DebateTools from '$lib/components/DebateTools.svelte';
	import { followDebate, liveState } from '$lib/live.svelte';

	const id = $derived(page.params.id as string);
	const TABS = ['overview', 'arguments', 'discussion', 'questions', 'review', 'analysis'] as const;
	type Tab = (typeof TABS)[number];

	const initial = page.url.searchParams.get('tab');
	let tab = $state<Tab>(TABS.includes(initial as Tab) ? (initial as Tab) : 'overview');
	let version = $state(0); // bumps on refresh so the summary refetches
	let debate = $state<Debate | null>(null);
	let feed = $state<Feed | null>(null);
	// #c-<id>: bring one post into view once the discussion has loaded (links from focus mode).
	let flashed = $state('');
	$effect(() => {
		if (!feed || tab !== 'discussion' || flashed) return;
		const m = location.hash.match(/^#c-([0-9a-f-]{36})$/);
		if (!m || !feed.items.some((i) => i.contribution.id === m[1])) return;
		flashed = m[1];
		requestAnimationFrame(() => document.getElementById(`c-${m[1]}`)?.scrollIntoView({ block: 'center', behavior: 'smooth' }));
	});
	let graph = $state<Graph>({ nodes: [], edges: [], truncated: false });
	let questions = $state<CriticalQuestion[]>([]);
	let tasks = $state<ResearchTask[]>([]);
	let reviewing = $state<{ contributionId: string; jobId?: string } | null>(null);
	let composing = $state(page.url.searchParams.has('write'));
	let building = $state(false);
	let error = $state('');

	async function refresh() {
		try {
			[debate, feed, graph, questions, tasks] = await Promise.all([
				api.getDebate(id), api.feed(id), api.graph(id), api.criticalQuestions(id), api.tasks(id)
			]);
			version++;
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void id;
		void i18n.locale; // server-written text (questions, overview) follows the language
		refresh();
	});
	// Live updates: someone else's post, argument, objection or review shows up without
	// reloading. Bursts are coalesced by the server; a short delay merges the rest.
	$effect(() => {
		let timer: ReturnType<typeof setTimeout> | undefined;
		const stop = followDebate(id, () => {
			clearTimeout(timer);
			timer = setTimeout(refresh, 250);
		});
		return () => {
			clearTimeout(timer);
			stop();
		};
	});

	function go(t: Tab) {
		tab = t;
		const url = new URL(location.href);
		url.searchParams.set('tab', t);
		history.replaceState(history.state, '', url);
	}
	function contribute() {
		go('discussion');
		composing = true;
	}

	const isAttack = (t: string) => t === 'REBUT' || t === 'UNDERCUT' || t === 'UNDERMINE';
	const stats = $derived({
		claims: new Set(graph.edges.filter((e) => e.type === 'HAS_CONCLUSION').map((e) => e.target)).size,
		args: graph.nodes.filter((n) => n.type === 'INFERENCE' && n.status !== 'REJECTED').length,
		objections: graph.edges.filter((e) => isAttack(e.type) && e.status !== 'REJECTED').length,
		open: questions.filter((q) => q.status === 'OPEN').length,
		review:
			graph.nodes.filter((n) => n.type === 'INFERENCE' && n.status === 'PROPOSED').length +
			graph.edges.filter((e) => isAttack(e.type) && e.status === 'PROPOSED').length,
		posts: feed?.items.length ?? 0
	});
	const counts: Record<Tab, number> = $derived({
		overview: 0, arguments: stats.args, discussion: stats.posts, questions: stats.open, review: stats.review, analysis: 0
	});
	const count = (key: MessageKey, n: number) => t(key, { n });
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if debate}
	<header class="head">
		<a class="crumb" href="/">{t('debate.all')}</a>
		<p class="eyebrow">
			{debate.kind === 'INQUIRY' ? t('debate.eyebrowInquiry') : t('debate.eyebrowDeliberation')} · {debate.title}
			{#if debate.group_id}
				<a class="group-badge" class:private={debate.visibility === 'PRIVATE'} href={`/groups/${debate.group_id}`}
					title={debate.visibility === 'PRIVATE' ? t('groups.privateHint') : t('groups.publicHint')}>
					{#if debate.visibility === 'PRIVATE'}<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="11" width="14" height="10" rx="2" /><path d="M8 11V8a4 4 0 0 1 8 0v3" /></svg>{/if}
					{debate.group_name ?? t('groups.group')}{#if debate.visibility === 'PRIVATE'}{' · '}{t('groups.private')}{/if}
				</a>
			{/if}
			{#if liveState.connected}<span class="live" title={t('live.hint')}><span class="dot" aria-hidden="true"></span>{t('live.on')}</span>{/if}
		</p>
		<div class="title-row">
			<h1>{debate.question}</h1>
			<div class="actions">
				<a class="btn focus-btn" href={`/debates/${id}/focus`}>
					<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M13 3 5 14h6l-1 7 8-11h-6z" /></svg>{t('focus.enter')}
				</a>
				<a class="btn" href={`/debates/${id}/graph`}>{t('debate.graphView')}</a>
				<DebateTools debateId={id} title={debate.title} onimported={refresh} />
				<button class="primary" onclick={contribute} disabled={!session.handle} title={session.handle ? '' : t('debate.needIdentity')}>{t('debate.contribute')}</button>
			</div>
		</div>
		<p class="summary">
			{count('count.claims', stats.claims)} · {count('count.arguments', stats.args)} ·
			<span class:hot={stats.objections}>{count('count.objections', stats.objections)}</span> ·
			<button class="linkish" onclick={() => go('questions')}>{count('count.openQuestions', stats.open)}</button>
		</p>
	</header>

	<div class="tabs" role="tablist" aria-label={t('debate.sections')}>
		{#each TABS as key}
			<button role="tab" aria-selected={tab === key} onclick={() => go(key)}>
				{t(`tab.${key}`)}{#if counts[key]}<span class="count" class:alert={key === 'review'}>{counts[key]}</span>{/if}
			</button>
		{/each}
	</div>

	<div role="tabpanel">
		{#if tab === 'overview'}
			<DebateSummary debateId={id} {version} onquestions={() => go('questions')} onarguments={() => go('arguments')} />
		{:else if tab === 'arguments'}
			<ArgumentMap {graph} onquestions={() => go('questions')} />
			<div class="more">
				{#if building}
					<div class="panel-head"><h2>{t('debate.buildByHand')}</h2><button onclick={() => (building = false)}>{t('common.close')}</button></div>
					<ArgumentBuilder debateId={id} {graph} {questions} onchange={refresh} />
				{:else if session.handle}
					<button onclick={() => (building = true)}>{t('debate.buildButton')}</button>
				{/if}
			</div>

		{:else if tab === 'discussion'}
			<div class="discussion">
				{#if reviewing}
					<SuggestionReview contributionId={reviewing.contributionId} jobId={reviewing.jobId}
						onchange={refresh} />
					<button class="done" onclick={() => (reviewing = null)}>{t('debate.doneReviewing')}</button>
				{:else if composing}
					<ContributionEditor debateId={id} onposted={(cid, jid) => { composing = false; reviewing = { contributionId: cid, jobId: jid }; refresh(); }} />
				{:else if session.handle}
					<button class="composer-prompt" onclick={() => (composing = true)}>{t('debate.sharePrompt')}</button>
				{/if}

				{#each feed?.items ?? [] as item (item.contribution.id)}
					{@const c = item.contribution}
					<article class="post" id={`c-${c.id}`} class:flash={flashed === c.id}>
						<div class="avatar" aria-hidden="true">{(c.author_handle ?? '?').slice(0, 1).toUpperCase()}</div>
						<div class="post-body">
							<p class="meta">{#if c.author_handle}<a class="author" href={`/users/${c.author_handle}`}><strong>{c.author_handle}</strong></a>{:else}<strong>{t('debate.participant')}</strong>{/if} <span class="muted">· {ago(c.created_at)}</span></p>
							{#each item.answers ?? [] as a (a.question_id)}
								<a class="replyto" href={`/debates/${id}/graph?select=${a.question_id}`}>
									<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 14 4 9l5-5M4 9h10a6 6 0 0 1 6 6v5" /></svg>
									<span>{t('debate.answersQ', { q: a.prompt, c: a.conclusion.length > 90 ? a.conclusion.slice(0, 89).trimEnd() + '…' : a.conclusion })}</span>
								</a>
							{/each}
							<p class="text">{c.text}</p>
							<p class="meta">
								{#each item.signals as s}<span class="chip">{tOr(`signal.${s}`, s.toLowerCase())}</span>{/each}
								{#if item.occurrence_count}<span class="muted">{count('debate.claimsMapped', item.occurrence_count)}</span>{/if}
								{#if c.extraction_job_id && c.author_handle === session.handle}
									<button class="linkish" onclick={() => (reviewing = { contributionId: c.id })}>{t('debate.reviewBreakdown')}</button>
								{/if}
								{#if c.author_handle !== session.handle}<ReportButton targetType="contribution" targetId={c.id} />{/if}
							</p>
						</div>
					</article>
				{:else}
					<p class="muted empty">{t('debate.noContribution')}</p>
				{/each}
			</div>

		{:else if tab === 'questions'}
			<CriticalQuestions debateId={id} {questions} {tasks} {graph} onchange={refresh} />
		{:else if tab === 'review'}
			<ReviewQueue {graph} onchange={refresh} />
		{:else if tab === 'analysis'}
			<EvaluationPanel debateId={id} {graph} whatif={page.url.searchParams.get('whatif') ?? ''} />
			{#if debate.language.startsWith('fr')}
				<DeductionPanel debateId={id} onchange={refresh} />
				<VocabularyPanel debateId={id} />
			{/if}
		{/if}
	</div>
{:else if !error}
	<Skeleton variant="header" />
	<div class="sk-tabs" aria-hidden="true">{#each TABS as _}<span class="sk"></span>{/each}</div>
	<Skeleton variant="lines" count={5} />
{/if}

<style>
	.group-badge { display: inline-flex; align-items: center; gap: .25rem; margin-left: .5rem; padding: .05rem .5rem; border-radius: 999px;
		font-size: .72rem; letter-spacing: .02em; text-transform: none; text-decoration: none; color: var(--accent);
		background: color-mix(in srgb, var(--accent) 10%, transparent); }
	.group-badge.private { color: var(--warn); background: color-mix(in srgb, var(--warn) 12%, transparent); }
	.group-badge svg { width: 12px; height: 12px; fill: none; stroke: currentColor; stroke-width: 2; }
	.live { display: inline-flex; align-items: center; gap: .3rem; margin-left: .6rem; font-size: .72rem; text-transform: none; letter-spacing: 0; color: var(--ok); }
	.live .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--ok); animation: live-pulse 2s ease-in-out infinite; }
	@keyframes live-pulse { 50% { opacity: .35; } }
	@media (prefers-reduced-motion: reduce) { .live .dot { animation: none; } }
	.sk-tabs { display: flex; gap: 1.2rem; margin: 0 0 1.4rem; padding-bottom: .7rem; border-bottom: 1px solid var(--rule); }
	.sk-tabs .sk { height: .9rem; width: 5.5rem; }
	.head { margin-bottom: .5rem; }
	.crumb { font-size: .85rem; text-decoration: none; color: var(--ink-3); }
	.eyebrow { margin: .9rem 0 .25rem; font-size: .78rem; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); }
	.title-row { display: flex; gap: 1rem; align-items: flex-start; justify-content: space-between; flex-wrap: wrap; }
	.title-row h1 { font-size: clamp(1.5rem, 3.2vw, 2.1rem); max-width: 46rem; margin: 0; }
	.actions { display: flex; gap: .5rem; padding-top: .3rem; }
	.summary { color: var(--ink-2); margin: .6rem 0 0; }
	.summary .hot { color: var(--attack); }
	.linkish { border: none; background: none; padding: 0; color: var(--accent); font: inherit; cursor: pointer; text-decoration: underline; text-underline-offset: 2px; }

	.tabs .count {
		display: inline-block; min-width: 1.4em; margin-left: .4rem; padding: 0 .35em; border-radius: 999px;
		font-size: .75rem; font-weight: 600; background: var(--rule); color: var(--ink-2); text-align: center;
	}
	.tabs .count.alert { background: var(--warn); color: var(--surface); }

	.more { margin-top: 1.25rem; }
	.panel-head { display: flex; justify-content: space-between; align-items: center; margin-bottom: .5rem; }

	.discussion { max-width: 46rem; display: grid; gap: .75rem; }
	.composer-prompt {
		text-align: left; padding: .9rem 1rem; border-radius: 10px; color: var(--ink-3);
		border: 1px solid var(--rule); background: var(--surface); cursor: text;
	}
	.done { justify-self: start; }
	.post { display: flex; gap: .8rem; padding: .9rem 0; border-bottom: 1px solid var(--rule); }
	.avatar {
		flex: none; width: 34px; height: 34px; border-radius: 50%; display: grid; place-items: center;
		background: color-mix(in srgb, var(--accent) 15%, transparent); color: var(--accent); font-weight: 700;
	}
	.post-body { min-width: 0; }
	.replyto { display: flex; gap: .4rem; align-items: flex-start; margin: .35rem 0 0; padding: .35rem .6rem; border-left: 3px solid var(--warn);
		background: color-mix(in srgb, var(--warn) 7%, transparent); border-radius: 0 8px 8px 0; font-size: .82rem; color: var(--ink-2); text-decoration: none; }
	.replyto:hover span { text-decoration: underline; }
	.replyto svg { width: .95rem; height: .95rem; flex: none; margin-top: .1rem; fill: none; stroke: var(--warn); stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
	.post.flash { animation: flash 2.4s ease; border-radius: 12px; }
	@keyframes flash { 0%, 40% { background: color-mix(in srgb, var(--accent) 12%, transparent); } }
	.meta { margin: 0; font-size: .85rem; display: flex; gap: .5rem; flex-wrap: wrap; align-items: center; }
	.focus-btn { display: inline-flex; align-items: center; gap: .35rem; border-color: color-mix(in srgb, var(--accent) 45%, transparent); color: var(--accent); font-weight: 600; }
	.focus-btn svg { width: 1rem; height: 1rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linejoin: round; }
	.author { color: inherit; text-decoration: none; }
	.author:hover { text-decoration: underline; }
	.text { font-size: 1.05rem; line-height: 1.55; white-space: pre-wrap; margin: .3rem 0 .4rem; }
	.chip { font-size: .72rem; padding: .05rem .5rem; border-radius: 999px; background: var(--rule); color: var(--ink-2); }
	.empty { padding: 2rem 0; }
</style>
