<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { i18n, t, tOr, ago, type MessageKey } from '$lib/i18n.svelte';
	import type { CriticalQuestion, Debate, DebateAnswers, Feed, Graph, ResearchTask, Standing } from '$lib/types';
	import { readDebate } from '$lib/argumentTree';
	import ArgumentSteps from '$lib/components/ArgumentSteps.svelte';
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
	import { hue } from '$lib/avatar';

	const id = $derived(page.params.id as string);
	const TABS = ['overview', 'arguments', 'discussion', 'questions', 'review', 'analysis'] as const;
	type Tab = (typeof TABS)[number];

	const tabOf = (url?: URL) => TABS.find((x) => x === url?.searchParams.get('tab')) ?? 'overview';
	let tab = $state<Tab>(tabOf(page.url));
	// A link of this page to another of its tabs changes the address only, like going back from it.
	afterNavigate(({ to }) => (tab = tabOf(to?.url)));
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
	let standing = $state<Standing | null>(null); // what holds for now
	let answers = $state<DebateAnswers | null>(null); // to its question, and the claims linked to none
	let questions = $state<CriticalQuestion[]>([]);
	let tasks = $state<ResearchTask[]>([]);
	let reviewing = $state<{ contributionId: string; jobId?: string } | null>(null);
	let composing = $state(page.url.searchParams.has('write'));
	let building = $state(false);
	let error = $state('');

	async function refresh() {
		try {
			[debate, feed, graph, questions, tasks, standing, answers] = await Promise.all([
				api.getDebate(id), api.feed(id), api.graph(id), api.criticalQuestions(id), api.tasks(id),
				api.standing(id).catch(() => null), api.answers(id).catch(() => null)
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

	function go(t: Tab, point?: string) {
		const url = new URL(location.href);
		url.searchParams.set('tab', t);
		if (point) url.searchParams.set('point', point);
		history.replaceState(history.state, '', url);
		tab = t;
	}
	// On a phone the tabs do not all fit: the selected one is kept in view.
	let tabs = $state<HTMLElement | null>(null);
	$effect(() => {
		void tab;
		const on = tabs?.querySelector<HTMLElement>('[aria-selected="true"]');
		if (tabs && on) tabs.scrollLeft = on.offsetLeft - tabs.offsetLeft - (tabs.clientWidth - on.offsetWidth) / 2;
	});
	const reading = $derived(readDebate(graph, standing?.answers ? standing.main_claims : []));
	function contribute() {
		go('discussion');
		composing = true;
	}

	const isAttack = (t: string) => t === 'REBUT' || t === 'UNDERCUT' || t === 'UNDERMINE';
	const stats = $derived({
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
		<h1 class:long={debate.question.length > 80}>
			{#each debate.question.split(' ') as word}{#if word.includes('-') && word.length < 20}<span class="whole">{word}</span>{:else}{word}{/if}{' '}{/each}
		</h1>
		<div class="under">
			<p class="summary">
				{debate.title}
				{#if debate.group_id}
					<a class="group-badge" class:private={debate.visibility === 'PRIVATE'} href={`/groups/${debate.group_id}`}
						title={debate.visibility === 'PRIVATE' ? t('groups.privateHint') : t('groups.publicHint')}>
						{#if debate.visibility === 'PRIVATE'}<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="11" width="14" height="10" rx="2" /><path d="M8 11V8a4 4 0 0 1 8 0v3" /></svg>{/if}
						{debate.group_name ?? t('groups.group')}{#if debate.visibility === 'PRIVATE'}{' · '}{t('groups.private')}{/if}
					</a>
				{/if}
				· <span class="whole">{count('count.arguments', stats.args)}</span> · <span class="whole">{count('count.objections', stats.objections)}</span>
				{#if liveState.connected}<span class="live" title={t('live.hint')}><span class="dot" aria-hidden="true"></span>{t('live.on')}</span>{/if}
			</p>
			<div class="actions">
				<button class="primary" onclick={contribute} disabled={!session.handle} title={session.handle ? '' : t('debate.needIdentity')}>{t('debate.contribute')}</button>
				<a class="btn" href={`/debates/${id}/focus`}>
					<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M13 3 5 14h6l-1 7 8-11h-6z" /></svg>{t('focus.enter')}
				</a>
				<a class="btn" href={`/debates/${id}/graph`}>{t('debate.graphView')}</a>
				<DebateTools debateId={id} title={debate.title} onimported={refresh} />
			</div>
		</div>
	</header>

	<div class="tabs" role="tablist" aria-label={t('debate.sections')} bind:this={tabs}>
		{#each TABS as key}
			<button role="tab" aria-selected={tab === key} onclick={() => go(key)}>
				{t(`tab.${key}`)}{#if counts[key]}<span class="count" class:alert={key === 'review'}>{counts[key]}</span>{/if}
			</button>
		{/each}
	</div>

	<div role="tabpanel" class="panel">
		{#if tab === 'overview'}
			<DebateSummary debateId={id} {version} {reading} {standing} {answers} onchange={refresh}
				onquestions={() => go('questions')} onpoint={(point) => go('arguments', point)} />
		{:else if tab === 'arguments'}
			{#key id}<ArgumentSteps debateId={id} {reading} {standing} onquestions={() => go('questions')} onchange={refresh} />{/key}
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
					<SuggestionReview debateId={id} contributionId={reviewing.contributionId} jobId={reviewing.jobId}
						{answers} onchange={refresh} />
					<button class="done" onclick={() => (reviewing = null)}>{t('debate.doneReviewing')}</button>
				{:else if composing}
					<ContributionEditor debateId={id} onposted={(cid, jid) => { composing = false; reviewing = { contributionId: cid, jobId: jid }; refresh(); }} />
				{:else if session.handle}
					<button class="composer-prompt" onclick={() => (composing = true)}>{t('debate.sharePrompt')}</button>
				{/if}

				{#each feed?.items ?? [] as item (item.contribution.id)}
					{@const c = item.contribution}
					<article class="post" id={`c-${c.id}`} class:flash={flashed === c.id}>
						<div class="avatar" aria-hidden="true" style:--hue={hue(c.author_handle ?? '?')}>{(c.author_handle ?? '?').slice(0, 1).toUpperCase()}</div>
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
	.head { display: grid; gap: 18px; padding-top: 4px; }
	.crumb { justify-self: start; text-decoration: none; color: var(--ink-3); }
	.crumb:hover { color: var(--ink); }
	h1 { margin: 0; font-size: clamp(2rem, 4vw, 3.2rem); line-height: 1.06; letter-spacing: -.035em; text-wrap: balance; overflow-wrap: anywhere; }
	.whole { white-space: nowrap; }
	h1.long { font-size: clamp(1.7rem, 2.9vw, 2.35rem); line-height: 1.14; letter-spacing: -.028em; }
	.under { display: flex; flex-wrap: wrap; gap: 16px 32px; align-items: center; justify-content: space-between; }
	.summary { margin: 0; flex: 1 1 320px; color: var(--ink-3); }
	.group-badge { display: inline-flex; align-items: center; gap: .25rem; margin: 0 .2rem; padding: .1rem .6rem; border-radius: 999px;
		font-size: .85rem; text-decoration: none; color: var(--accent); background: color-mix(in srgb, var(--accent) 10%, transparent); }
	.group-badge.private { color: var(--warn); background: color-mix(in srgb, var(--warn) 12%, transparent); }
	.group-badge svg { width: 12px; height: 12px; fill: none; stroke: currentColor; stroke-width: 2; }
	.live { display: inline-flex; align-items: center; gap: .35rem; margin-left: .15rem; color: var(--ok); }
	.live .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--ok); animation: live-pulse 2s ease-in-out infinite; }
	@keyframes live-pulse { 50% { opacity: .35; } }
	@media (prefers-reduced-motion: reduce) { .live .dot { animation: none; } }

	.actions { display: flex; flex-wrap: wrap; gap: 8px; }
	.actions > .btn, .actions > button, .actions :global(.more) { display: inline-flex; align-items: center; gap: .4rem; min-height: 44px; padding: 0 16px; font-size: 1rem; font-weight: 600; }
	.actions > .btn, .actions :global(.more) { border-color: var(--field); background: transparent; }
	.actions > .btn svg { width: 1.1rem; height: 1.1rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linejoin: round; }

	.sk-tabs { display: flex; gap: 1.6rem; margin: 0 0 1.4rem; padding-bottom: .9rem; border-bottom: 1px solid var(--rule); }
	.sk-tabs .sk { height: .9rem; width: 5.5rem; }
	.tabs { margin: 22px 0 24px; }
	.tabs .count { margin-left: .45rem; font-weight: 500; color: var(--ink-3); }
	.tabs .count.alert { padding: .05rem .45rem; border-radius: 999px; font-size: .85rem; font-weight: 700; background: var(--warn); color: var(--surface); }

	.panel :global(.card) { padding: clamp(18px, 2.4vw, 28px); border: none; border-radius: 14px; }

	.more { margin-top: 16px; }
	.more > button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
	.panel-head { display: flex; justify-content: space-between; align-items: center; margin-bottom: .5rem; }

	.discussion { max-width: 48rem; display: grid; gap: 12px; }
	.composer-prompt { text-align: left; min-height: 64px; padding: 0 22px; border: 2px solid var(--ink); border-radius: 14px; font-size: 1.06rem; color: var(--ink-3); cursor: text; }
	.done { justify-self: start; }
	.post { display: flex; gap: 16px; padding: 20px 22px; border-radius: 14px; background: var(--surface); }
	.avatar {
		flex: none; width: 38px; height: 38px; border-radius: 50%; display: grid; place-items: center; font-weight: 700;
		background: hsl(var(--hue) 55% 88%); color: hsl(var(--hue) 50% 28%);
	}
	:global(:root[data-theme='dark']) .avatar { background: hsl(var(--hue) 35% 28%); color: hsl(var(--hue) 60% 85%); }
	.post-body { min-width: 0; }
	.replyto { display: flex; gap: .5rem; align-items: flex-start; margin: .5rem 0 0; padding: .5rem .8rem; border-radius: 10px;
		background: var(--paper); font-size: .95rem; line-height: 1.4; color: var(--ink-2); text-decoration: none; }
	.replyto:hover span { text-decoration: underline; text-underline-offset: 3px; }
	.replyto svg { width: 1rem; height: 1rem; flex: none; margin-top: .15rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
	.post.flash { animation: flash 2.4s ease; }
	@keyframes flash { 0%, 40% { background: color-mix(in srgb, var(--accent) 18%, var(--surface)); } }
	.meta { margin: 0; font-size: .92rem; display: flex; gap: .2rem .6rem; flex-wrap: wrap; align-items: center; }
	.author { color: inherit; text-decoration: none; }
	.author:hover { text-decoration: underline; }
	.text { font-size: 1.12rem; line-height: 1.55; white-space: pre-wrap; margin: .35rem 0 .5rem; overflow-wrap: anywhere; }
	.chip { padding: .05rem .6rem; border-radius: 999px; background: var(--paper); color: var(--ink-2); }
	.linkish { border: none; background: none; padding: 0; color: var(--accent); font: inherit; text-decoration: underline; text-underline-offset: 3px; }
	.empty { padding: 2rem 0; }
</style>
