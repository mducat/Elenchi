<script lang="ts">
	import { tick } from 'svelte';
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { api, errorMessage, isGone } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { day, i18n, t, type MessageKey } from '$lib/i18n.svelte';
	import { opensOnPoints } from '$lib/points';
	import type { ArgumentHint, DebatePoints, DebateCalculation, DebatePredictions, CriticalQuestion, Debate, DebateAnswers, DebateConcepts, DebateDocument, DebateWordings, Feed, Graph, ResearchTask, Standing, LlmProposal, ClaimElsewhere, Exchange as Agents, SubQuestions as SubQuestionList, ResolutionView, Thesis } from '$lib/types';
	import { readDebate } from '$lib/argumentTree';
	import Camps from '$lib/components/Camps.svelte';
	import ThesisThreads from '$lib/components/ThesisThreads.svelte';
	import ArgumentSteps from '$lib/components/ArgumentSteps.svelte';
	import Concepts from '$lib/components/Concepts.svelte';
	import Documents from '$lib/components/Documents.svelte';
	import CalcCard from '$lib/components/CalcCard.svelte';
	import PredictionsCard from '$lib/components/PredictionsCard.svelte';
	import DebateSummary from '$lib/components/DebateSummary.svelte';
	import Discussion from '$lib/components/Discussion.svelte';
	import ArgumentBuilder from '$lib/components/ArgumentBuilder.svelte';
	import QuestionWordings from '$lib/components/QuestionWordings.svelte';
	import WordingProposals from '$lib/components/WordingProposals.svelte';
	import Points from '$lib/components/Points.svelte';
	import QuestionTitle from '$lib/components/QuestionTitle.svelte';
	import ReviewQueue from '$lib/components/ReviewQueue.svelte';
	import CriticalQuestions from '$lib/components/CriticalQuestions.svelte';
	import EvaluationPanel from '$lib/components/EvaluationPanel.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import Exchange from '$lib/components/Exchange.svelte';
	import Resolution from '$lib/components/Resolution.svelte';
	import CompareWith from '$lib/components/CompareWith.svelte';
	import FactNews from '$lib/components/FactNews.svelte';
	import FactChecks from '$lib/components/FactChecks.svelte';
	import Situation from '$lib/components/Situation.svelte';
	import LargerDebate from '$lib/components/LargerDebate.svelte';
	import SubQuestions from '$lib/components/SubQuestions.svelte';
	import LlmProposals from '$lib/components/LlmProposals.svelte';
	import LikelyRepeats from '$lib/components/LikelyRepeats.svelte';
	import DeductionPanel from '$lib/components/DeductionPanel.svelte';
	import VocabularyPanel from '$lib/components/VocabularyPanel.svelte';
	import LinkedDebates from '$lib/components/LinkedDebates.svelte';
	import DebateThemes from '$lib/components/DebateThemes.svelte';
	import DebateTools from '$lib/components/DebateTools.svelte';
	import { followDebate, liveState } from '$lib/live.svelte';
	import { closedBy, readOnlyWhen, writer } from '$lib/writing.svelte';

	const id = $derived(page.params.id as string);
	const TABS = ['points', 'overview', 'concepts', 'arguments', 'documents', 'discussion', 'questions', 'review', 'analysis'] as const;
	type Tab = (typeof TABS)[number];

	let points = $state.raw<DebatePoints | null>(null);
	// A debate opens on what one can choose between. Before there is any, while agents speak, and once it is concluded, on its overview.
	let first = $state<Tab>('overview');
	const tabOf = (url?: URL) => TABS.find((x) => x === url?.searchParams.get('tab')) ?? first;
	let tab = $state<Tab>(tabOf(page.url));
	// A link of this page to another of its tabs changes the address only, like going back from it.
	afterNavigate(({ to }) => {
		tab = tabOf(to?.url);
		thesis = to?.url.searchParams.get('thesis') ?? '';
		if (thesis) wanted = 'threads';
		else if (to?.url.searchParams.get('read') === 'camps') wanted = 'camps';
		else if (to?.url.searchParams.get('read') === 'threads') wanted = 'threads';
	});
	let version = $state(0); // bumps on refresh so the summary refetches
	let debate = $state<Debate | null>(null);
	const closed = $derived(closedBy(debate));
	const over = $derived(!!debate?.concluded_at || !!debate?.archived_at); // nothing changes in it
	const defining = $derived(!!debate?.settings.defining && !over);
	readOnlyWhen(() => closed, () => defining, () => debate?.language);
	let feed = $state<Feed | null>(null);
	let graph = $state<Graph>({ nodes: [], edges: [], withdrawn: [], truncated: false, total_arguments: 0 });
	let standing = $state<Standing | null>(null); // what holds for now
	let answers = $state<DebateAnswers | null>(null); // to its question, and the claims linked to none
	let concepts = $state<DebateConcepts | null>(null);
	let wordings = $state<DebateWordings | null>(null); // of its question, and those proposed
	let rewording = $state(false);
	let questions = $state<CriticalQuestion[]>([]);
	let tasks = $state<ResearchTask[]>([]);
	let proposed = $state<LlmProposal[]>([]); // by language models
	let exchanges = $state<Agents[]>([]); // between agents, the latest first
	let subs = $state<SubQuestionList | null>(null);
	let calculation = $state.raw<DebateCalculation | null>(null);
	let predictions = $state.raw<DebatePredictions | null>(null);
	let wayOut = $state<ResolutionView | null>(null); // that agents look for, or found
	const camps = $derived(exchanges.find((x) => x.camps.some((c) => c.joined)));
	/** What the theses are for or against: the answers, the ones that camps defend first. */
	const roots = $derived.by(() => {
		const held = camps?.camps.flatMap((c) => (c.joined && c.answer ? [{ id: c.answer.id, text: c.text, name: c.name }] : [])) ?? [];
		return [...held, ...(answers?.answers ?? []).filter((a) => !held.some((h) => h.id === a.statement_id)).map((a) => ({ id: a.statement_id, text: a.text }))];
	});
	let theses = $state<Thesis[]>([]); // those that go on by steps, and what faces them
	let thesis = $state(page.url.searchParams.get('thesis') ?? '');
	type Mode = 'camps' | 'threads' | 'steps'; // how the arguments are read
	let wanted = $state<Mode | ''>(page.url.searchParams.has('point') ? 'steps' : '');
	const modes = $derived<Mode[]>([...(camps ? ['camps' as const] : []), ...(theses.length ? ['threads' as const] : []), 'steps']);
	const mode = $derived(wanted && modes.includes(wanted) ? wanted : modes[0]);
	let hints = $state<ArgumentHint[]>([]); // what rules notice in its arguments
	let links = $state<ClaimElsewhere[]>([]); // its claims that other debates have too
	let documents = $state<DebateDocument[] | null>(null); // those of a private debate, for the members of its group
	const shownTabs = $derived(TABS.filter((x) => x !== 'documents' || documents));
	let composing = $state(page.url.searchParams.has('write'));
	let building = $state(false);
	let error = $state('');

	let arrived = ''; // the debate whose first tab is chosen
	/** Tells that the reader came, which gives them what is new. */
	const arrive = (debate: string) => (session.handle ? api.visit(debate).catch(() => {}) : Promise.resolve());
	/** What a choice or a message on a point changes there. The rest follows, as for everybody. */
	async function rereadPoints() {
		points = await api.points(id);
	}
	async function refresh() {
		try {
			let latest: Feed;
			let seen: DebatePoints | null;
			const of = id;
			[seen, debate, latest, graph, questions, tasks, standing, answers, proposed, concepts, wordings, theses, exchanges, subs, wayOut, calculation, predictions] = await Promise.all([
				(arrived === of ? Promise.resolve() : arrive(of)).then(() => api.points(of)).catch(() => null), api.getDebate(id), api.feed(id), api.graph(id), api.criticalQuestions(id), api.tasks(id),
				api.standing(id).catch(() => null), api.answers(id).catch(() => null), api.llmProposals(id).catch(() => []), api.concepts(id).catch(() => null), api.wordings(id).catch(() => null), api.theses(id).catch(() => []), api.exchanges(id).catch(() => []), api.subQuestions(id).catch(() => null), api.resolution(id).catch(() => null), api.calculation(id).catch(() => null), api.predictions(id).catch(() => null)
			]);
			points = seen;
			if (arrived !== of) {
				arrived = of;
				first = !over && !debate.settings.defining && !exchanges.some((x) => !x.ended_at) && opensOnPoints(seen?.points) ? 'points' : 'overview';
				tab = tabOf(page.url);
			}
			// The older posts that were asked for stay.
			const from = latest.items.at(-1)?.contribution;
			const older = feed?.items.filter((i) => from && i.contribution.debate_id === id && i.contribution.created_at < from.created_at) ?? [];
			feed = older.length ? { ...latest, items: [...latest.items, ...older], next_cursor: feed!.next_cursor } : latest;
			version++;
			documents = debate.visibility === 'PRIVATE' && debate.my_group_role ? await api.documents(id).catch(() => null) : null;
			// It reads other debates: the page does not wait for it.
			api.links(of).then((l) => of === id && (links = l), () => {});
			api.hints(of).then((l) => of === id && (hints = l), () => {});
		} catch (e) {
			if (isGone(e)) debate = null; // deleted meanwhile
			error = errorMessage(e);
		}
	}
	async function older() {
		try {
			const next = await api.feed(id, feed!.next_cursor);
			feed = { ...next, items: [...feed!.items, ...next.items] };
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void id;
		links = [];
		hints = [];
		rewording = false;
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

	async function toSubs() {
		go('overview');
		await tick();
		document.getElementById('subs-h')?.scrollIntoView({ block: 'start' });
	}
	function go(t: Tab, point?: string) {
		const url = new URL(location.href);
		url.searchParams.set('tab', t);
		if (point) url.searchParams.set('point', point);
		if (point) wanted = 'steps';
		history.replaceState(history.state, '', url);
		tab = t;
	}
	function follow(x: string) {
		const url = new URL(location.href);
		if (x) url.searchParams.set('thesis', x);
		else url.searchParams.delete('thesis');
		url.hash = '';
		history.replaceState(history.state, '', url);
		thesis = x;
	}
	// On a phone the tabs do not all fit: the selected one is kept in view.
	let tabs = $state<HTMLElement | null>(null);
	$effect(() => {
		void tab;
		void shownTabs;
		const on = tabs?.querySelector<HTMLElement>('[aria-selected="true"]');
		if (tabs && on) tabs.scrollLeft = on.offsetLeft - tabs.offsetLeft - (tabs.clientWidth - on.offsetWidth) / 2;
	});
	const reading = $derived(readDebate(graph, standing?.answers ? standing.main_claims : [], session.user?.settings?.list_order === 'WRITTEN'));
	async function startArguing() {
		error = '';
		try {
			debate = await api.startArguing(id);
			await refresh();
			go('overview');
		} catch (e) {
			error = errorMessage(e);
		}
	}
	async function unarchive() {
		error = '';
		try {
			await api.moderateDebate(id, 'UNARCHIVE', t('aside.mistake'));
			await refresh();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	function reword() {
		rewording = true;
		scrollTo({ top: 0 });
	}
	function contribute() {
		go('discussion');
		composing = true;
	}

	const isAttack = (t: string) => t === 'REBUT' || t === 'UNDERCUT' || t === 'UNDERMINE';
	const live = (status?: string) => status !== 'REJECTED' && status !== 'RETRACTED';
	const stats = $derived({
		args: graph.nodes.filter((n) => n.type === 'INFERENCE' && live(n.status)).length,
		objections: graph.edges.filter((e) => isAttack(e.type) && live(e.status)).length,
		open: questions.filter((q) => q.status === 'OPEN').length,
		review:
			graph.nodes.filter((n) => n.type === 'INFERENCE' && n.status === 'PROPOSED').length +
			graph.edges.filter((e) => (isAttack(e.type) || e.type === 'DUPLICATE_OF') && e.status === 'PROPOSED').length + proposed.length,
		posts: feed?.items.length ?? 0
	});
	const counts: Record<Tab, number> = $derived({
		points: 0, overview: 0, concepts: concepts?.concepts.length ?? 0, arguments: stats.args, documents: documents?.length ?? 0, discussion: stats.posts, questions: stats.open, review: stats.review, analysis: 0
	});
	const count = (key: MessageKey, n: number) => t(key, { n });
</script>

{#snippet words({ concepts, suggested, clashes, likely_clashes }: DebateConcepts)}
	<section class="card words" aria-labelledby="words-h">
		<div>
			<h2 id="words-h">{t('concepts.title')}</h2>
			{#if concepts.length}
				<ul>{#each concepts as c (c.id)}<li><strong>{c.name}</strong> <span class="muted">{c.meanings.length ? t('concepts.count', { n: c.meanings.length }) : t('concepts.notYet')}</span></li>{/each}</ul>
				{#if clashes.length}<p>{t('concepts.clashes', { n: clashes.length })}</p>{/if}
				{#each concepts.filter((c) => likely_clashes.some((k) => k.concept_id === c.id)) as c (c.id)}<p>{t('concepts.likely', { x: c.name, n: likely_clashes.filter((k) => k.concept_id === c.id).length })}</p>{/each}
			{:else}
				<p>{t('concepts.invite', { x: suggested.slice(0, 3).map((s) => s.name).join(', ') })}</p>
			{/if}
		</div>
		<button onclick={() => go('concepts')}>{t(concepts.length ? 'concepts.open' : 'concepts.go')}</button>
	</section>
{/snippet}

{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if debate}
	<header class="head" class:brief={tab === 'points'}>
		{#if debate.parent}<a class="crumb" href="/debates/{debate.parent.id}">{t('subs.back', { x: debate.parent.title })}</a>
		{:else}<a class="crumb" href="/">{t('debate.all')}</a>{/if}
		<QuestionTitle question={debate.question} language={debate.language} />
		{#if wordings}<QuestionWordings {debate} {wordings} {concepts} bind:writing={rewording} onchange={refresh} />{/if}
		{#if tab !== 'points'}
		<div class="under">
			<p class="summary">
				{#if debate.concluded_at}<strong class="whole">{t('conclude.since', { date: day(debate.concluded_at) })}</strong>{' · '}{/if}{#if debate.title !== debate.question}{debate.title}{' · '}{/if}
				{#if debate.settings.participants === 'MODELS'}<span class="whole">{t('participants.among')}</span>{' · '}{/if}
				{#if debate.group_id}
					<a class="group-badge" class:private={debate.visibility === 'PRIVATE'} href={`/groups/${debate.group_id}`}
						title={debate.visibility === 'PRIVATE' ? t('groups.privateHint') : t('groups.publicHint')}>
						{#if debate.visibility === 'PRIVATE'}<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="11" width="14" height="10" rx="2" /><path d="M8 11V8a4 4 0 0 1 8 0v3" /></svg>{/if}
						{debate.group_name ?? t('groups.group')}{#if debate.visibility === 'PRIVATE'}{' · '}{t('groups.private')}{/if}
					</a>{' · '}
				{/if}
				<span class="whole">{count('count.arguments', stats.args)}</span> · <span class="whole">{count('count.objections', stats.objections)}</span>
				{#if liveState.connected}<span class="live" title={t('live.hint')}><span class="dot" aria-hidden="true"></span>{t('live.on')}</span>{/if}
			</p>
			<div class="actions">
				{#if debate.concluded_at}
					<a class="btn primary" href={`/debates/${id}/synthesis`}>{t('synthesis.open')}</a>
				{:else if closed}
					{#if debate.can_set}<a class="btn primary" href={`/debates/${id}/settings`}>{t('participants.open')}</a>{/if}
				{:else if defining}
					{#if tab !== 'concepts'}<button class="primary" onclick={() => go('concepts')}>{t('concepts.go')}</button>{/if}
				{:else}
					<button class="primary" onclick={contribute} disabled={!session.handle} title={session.handle ? '' : t('debate.needIdentity')}>{t('debate.contribute')}</button>
					<a class="btn" href={`/debates/${id}/focus`}>
						<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M13 3 5 14h6l-1 7 8-11h-6z" /></svg>{t('focus.enter')}
					</a>
				{/if}
				<a class="btn" href={`/debates/${id}/graph`}>{t('debate.graphView')}</a>
				<DebateTools {debate} onchange={refresh} />
			</div>
		</div>
		<DebateThemes {debate} onchange={(d) => (debate = d)} />
		{/if}
	</header>

	<div class="tabs" role="tablist" aria-label={t('debate.sections')} bind:this={tabs}>
		{#each shownTabs as key (key)}
			<button role="tab" aria-selected={tab === key} onclick={() => go(key)}>
				{t(`tab.${key}`)}{#if counts[key]}<span class="count" class:alert={key === 'review' && !closed}>{counts[key]}</span>{/if}
			</button>
		{/each}
	</div>

	{#if tab !== 'overview' && !over && exchanges[0]?.next?.person && exchanges[0].seats.some((s) => s.by === session.handle && (!s.side || s.side === (exchanges[0].next!.camp ?? exchanges[0].next!.role)))}
		<div class="card asks">
			<p><strong>{t('seat.yourTurn')}</strong> {t('seat.agentsWait')}</p>
			<button class="primary" onclick={() => { go('overview'); scrollTo({ top: 0 }); }}>{t('seat.answer')}</button>
		</div>
	{/if}
	{#if tab !== 'overview' && !over && wayOut?.waiting?.mine && wayOut.waiting.next?.person && !wayOut.waiting.outdated}
		<div class="card asks">
			<p><strong>{t('seat.yourTurn')}</strong> {t('seat.agentsWait')}</p>
			<button class="primary" onclick={() => { go('overview'); scrollTo({ top: 0 }); }}>{t('seat.answer')}</button>
		</div>
	{/if}
	{#if debate.archived_at}
		<div class="card asks">
			<p><strong>{t('aside.since', { date: day(debate.archived_at) })}</strong> {t('aside.closed')}</p>
			{#if debate.can_set_aside}<button onclick={unarchive}>{t('aside.UNARCHIVE')}</button>{/if}
		</div>
	{:else if exchanges[0]?.aside}
		<div class="card asks" role="status">
			<p><strong>{t('subs.aside')}</strong> {exchanges[0].aside.question}</p>
			<a class="btn" href="/debates/{exchanges[0].aside.debate_id}">{t('subs.follow')}</a>
		</div>
	{:else if subs?.can_update}
		<div class="card asks">
			<p><strong>{t('subs.ended')}</strong> {t('subs.endedHint')}</p>
			<button class="primary" onclick={toSubs}>{t('subs.seeUpdate')}</button>
		</div>
	{:else if subs?.proposed.length && subs.can_open}
		<div class="card asks">
			<p><strong>{t('subs.waiting', { n: subs.proposed.length })}</strong> {subs.proposed[0].question}</p>
			<button class="primary" onclick={toSubs}>{t('subs.see')}</button>
		</div>
	{/if}

	<div role="tabpanel" class="panel">
		{#if graph.truncated}<p class="notice closed">{t('debate.partial', { n: graph.nodes.filter((n) => n.type === 'INFERENCE').length, total: graph.total_arguments })}</p>{/if}
		{#if !debate.archived_at && debate.concluded_at && (tab === 'discussion' || tab === 'questions' || tab === 'review')}
			<p class="notice closed">{t('conclude.closed')}{#if debate.can_reopen}{' '}<a href={`/debates/${id}/synthesis?reopen`}>{t('conclude.reopen')}</a>{/if}</p>
		{/if}
		{#if defining}
			<div class="step card">
				<div>
					<h2>{t('concepts.step')}</h2>
					<p>{t('concepts.stepHint')}</p>
				</div>
				{#if concepts?.can_start_arguing}<button class:primary={concepts.concepts.some((c) => c.meanings.length)} onclick={startArguing}>{t('concepts.next')}</button>{/if}
			</div>
		{/if}
		{#if closed === 'models' && tab !== 'points'}<p class="notice closed">{t(exchanges.some((x) => x.seats.length || x.turns.some((n) => n.person)) ? 'participants.closedBut' : 'participants.closed')}</p>{/if}
		{#if tab === 'points'}
			{#if points}{#key id}<Points {debate} {points} {closed} {defining} camps={camps?.camps.filter((c) => c.joined).map((c) => c.name) ?? []} onchange={rereadPoints} />{/key}{/if}
		{:else if tab === 'overview'}
			{#if exchanges.some((x) => x.situation.length || x.checks.length)}<FactNews debateId={id} {version} />{/if}
			{#if wordings}<WordingProposals {debate} {wordings} {concepts} onchange={refresh} />{/if}
			{#if debate.settings.participants === 'MODELS'}
				{#key id}<Resolution debateId={id} {version} open={!over} known={wayOut} exchange={exchanges[0]} />
					<Exchange debateId={id} {version} open={!over} answers={answers?.answers ?? []} known={exchanges} checks={debate.settings.fact_checks} starts={debate.settings.starting_facts} calculates={debate.settings.calculation} parent={debate.parent} documents={documents ?? undefined} isPrivate={debate.visibility === 'PRIVATE'} />
					<Situation debateId={id} exchange={exchanges[0]} contestable={exchanges.some((x) => x.can_contest)} larger={!!debate.parent} onchange={refresh} />
					<FactChecks debateId={id} {exchanges} onchange={refresh} />
					{#if debate.parent}<LargerDebate parent={debate.parent} />
					{:else if subs}<SubQuestions debateId={id} {subs} latest={exchanges[0]} onchange={refresh} />{/if}
					{#if exchanges[0]?.ended_at && exchanges[0].end_reason !== 'STOPPED' && debate.visibility === 'PUBLIC'}<CompareWith debateId={id} />{/if}{/key}
			{/if}
			{#if concepts?.concepts.length}{@render words(concepts)}{/if}
			<DebateSummary debateId={id} {version} {reading} {standing} {answers} {concepts} rewordable={!session.handle || over ? undefined : { may: wordings?.answers ?? [], propose: !closed }} onchange={refresh}
				onquestions={() => go('questions')} onpoint={(point) => go('arguments', point)} />
			{#if calculation?.shared}<CalcCard debateId={id} calculation={{ ...calculation, shared: calculation.shared }} />{/if}
			{#if predictions?.predictions.length}<PredictionsCard debateId={id} predictions={predictions.predictions} />{/if}
			{#if concepts && !concepts.concepts.length && concepts.suggested.length && !closed}{@render words(concepts)}{/if}
			{#if !over && stats.args + stats.objections}
				<div class="card synthesis">
					<p>{t('synthesis.what')}{#if debate.can_conclude}{' '}{t('conclude.fromThere')}{/if}</p>
					<a class="btn" href={`/debates/${id}/synthesis`}>{t('synthesis.openDraft')}</a>
				</div>
			{/if}
			{#if links.length}
				<section class="card linked"><h2>{t('links.title')}</h2><p class="muted">{t('links.hint')}</p><LinkedDebates {links} /></section>
			{/if}
		{:else if tab === 'concepts'}
			{#if concepts}{#key id}<Concepts debateId={id} {concepts} onchange={refresh} onreword={session.handle && !closed ? reword : undefined} />{/key}{/if}
		{:else if tab === 'arguments'}
			{#if modes.length > 1}
				<div class="modes" role="group" aria-label={t('threads.reading')}>
					{#each modes as m (m)}<button aria-pressed={mode === m} onclick={() => (wanted = m)}>{t(m === 'camps' ? 'camps.mode' : m === 'threads' ? 'threads.mode' : 'threads.steps')}</button>{/each}
				</div>
			{/if}
			{#if mode === 'camps' && camps}
				{#key id}<Camps exchange={camps} {theses} onchange={refresh} />{/key}
			{:else if mode === 'threads'}
				<ThesisThreads checks={exchanges.flatMap((x) => x.checks)} {theses} {standing} {hints} named={camps?.camps.map((c) => c.name)} {roots} exchange={exchanges[0]} chosen={thesis} onchoose={follow} />
			{:else}
			{#key id}<ArgumentSteps debateId={id} {reading} {standing} {links} {hints} questions={wordings?.question} onquestions={() => go('questions')} onchange={refresh} />{/key}
			{/if}
			<div class="more">
				{#if building}
					<div class="panel-head"><h2>{t('debate.buildByHand')}</h2><button onclick={() => (building = false)}>{t('common.close')}</button></div>
					<ArgumentBuilder debateId={id} {graph} {questions} onchange={refresh} />
				{:else if writer.handle}
					<button onclick={() => (building = true)}>{t('debate.buildButton')}</button>
				{/if}
			</div>

		{:else if tab === 'documents'}
			{#if documents}{#key id}<Documents debateId={id} {documents} open={!!session.handle && !over} claim={page.url.searchParams.get('claim') ?? ''} onchange={refresh} />{/key}{/if}
		{:else if tab === 'discussion'}
			{#if feed}
				{#key id}
					<Discussion debateId={id} {feed} answers={answers?.answers.map((a) => ({ id: a.statement_id, text: a.text })) ?? []}
						group={debate.visibility === 'PRIVATE' ? (debate.group_name ?? t('groups.group')) : undefined} bind:writing={composing} onchange={refresh} onolder={older} />
				{/key}
			{/if}

		{:else if tab === 'questions'}
			<CriticalQuestions debateId={id} {questions} {tasks} {graph} onchange={refresh} />
		{:else if tab === 'review'}
			{#key id}<LlmProposals debateId={id} items={proposed} onchange={refresh} />{/key}
			<ReviewQueue debateId={id} {graph} onchange={refresh} />
			{#if /^(fr|en)\b/.test(debate.language)}{#key id}<LikelyRepeats debateId={id} onchange={refresh} />{/key}{/if}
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
	.brief { gap: 6px; }
	.brief :global(h1) { font-size: clamp(1.15rem, 2.4vw, 1.5rem); line-height: 1.3; letter-spacing: -.01em; }
	.brief + .tabs { margin: 10px 0 18px; }
	.asks { display: flex; flex-wrap: wrap; gap: 10px 20px; align-items: center; justify-content: space-between; }
	.asks p { flex: 1 1 20rem; margin: 0; overflow-wrap: anywhere; }
	.asks strong { display: block; }
	.crumb { justify-self: start; text-decoration: none; color: var(--ink-3); }
	.crumb:hover { color: var(--ink); }
	.whole { white-space: nowrap; }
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
	.actions > .btn:not(.primary), .actions :global(.more) { border-color: var(--field); background: transparent; }
	.actions > .btn svg { width: 1.1rem; height: 1.1rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linejoin: round; }

	.sk-tabs { display: flex; gap: 1.6rem; margin: 0 0 1.4rem; padding-bottom: .9rem; border-bottom: 1px solid var(--rule); }
	.sk-tabs .sk { height: .9rem; width: 5.5rem; }
	.tabs { margin: 22px 0 24px; }
	.tabs .count { margin-left: .45rem; font-weight: 500; color: var(--ink-3); }
	.tabs .count.alert { padding: .05rem .45rem; border-radius: 999px; font-size: .85rem; font-weight: 700; background: var(--warn); color: var(--surface); }

	.panel :global(.card) { padding: clamp(18px, 2.4vw, 28px); border: none; border-radius: 14px; }

	.panel > .synthesis { display: flex; flex-wrap: wrap; gap: 14px 28px; align-items: center; margin: 20px 0 0; }
	.synthesis p { flex: 1 1 320px; margin: 0; }
	.synthesis .btn { display: inline-flex; align-items: center; min-height: 44px; padding: 0 18px; border: 2px solid var(--ink); background: transparent; font-size: 1rem; font-weight: 700; }

	.linked { margin: 20px 0 0; }
	.linked h2 { margin: 0; font-size: 1.3rem; }
	.linked .muted { margin: 2px 0 14px; }
	.step, .words { display: flex; flex-wrap: wrap; gap: 14px 28px; align-items: center; justify-content: space-between; margin: 0 0 20px; }
	.step > div, .words > div { flex: 1 1 320px; }
	.step h2, .words h2 { margin: 0 0 4px; font-size: 1.3rem; }
	.step p, .words p { margin: 0; color: var(--ink-3); }
	.step { box-shadow: inset 0 0 0 2px var(--ink); }
	.words ul { display: flex; flex-wrap: wrap; gap: 4px 24px; margin: 0; padding: 0; list-style: none; }
	.words strong { display: inline-block; }
	.words strong::first-letter { text-transform: uppercase; }
	.step button, .words button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; }
	.step button:not(.primary), .words button { border-color: var(--field); background: transparent; }
	.panel :global(.overview + .words) { margin: 20px 0 0; }
	.closed { margin: 0 0 16px; }

	.modes { display: flex; flex-wrap: wrap; gap: 8px; margin: 0 0 16px; }
	.modes button { min-height: 44px; padding: 0 18px; border-radius: 999px; font-size: 1rem; }
	.modes button[aria-pressed='true'] { background: var(--ink); border-color: var(--ink); color: var(--paper); font-weight: 600; }

	.more { margin-top: 16px; }
	.more > button { min-height: 44px; padding: 0 18px; font-size: 1rem; font-weight: 600; border-color: var(--field); background: transparent; }
	.panel-head { display: flex; justify-content: space-between; align-items: center; margin-bottom: .5rem; }
</style>
