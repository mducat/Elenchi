<script lang="ts">
	// The whole debate on one map (DebateMap), with a card for the chosen point.
	import { tick, untrack } from 'svelte';
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { inOrder, isObjection, lookOf, looksOf, readDebate, saidIn, typeOf, type Point } from '$lib/argumentTree';
	import DebateMap from '$lib/components/DebateMap.svelte';
	import GraphQuickAdd from '$lib/components/GraphQuickAdd.svelte';
	import ObjectionTag from '$lib/components/ObjectionTag.svelte';
	import PointDot from '$lib/components/PointDot.svelte';
	import { joined } from '$lib/camps';
	import ThesisLanes from '$lib/components/ThesisLanes.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import TrustIndicator from '$lib/components/TrustIndicator.svelte';
	import { i18n, t } from '$lib/i18n.svelte';
	import { lookName, tint } from '$lib/typeColours.svelte';
	import { followDebate } from '$lib/live.svelte';
	import type { Concept, CriticalQuestion, Debate, Graph, GraphNode, Standing, Thesis, TrustIndicator as Trust } from '$lib/types';
	import { session } from '$lib/session.svelte';
	import { closedBy, readOnlyWhen, writer } from '$lib/writing.svelte';

	const id = $derived(page.params.id as string);

	let debate = $state<Debate | null>(null);
	readOnlyWhen(() => closedBy(debate), undefined, () => debate?.language);
	interface Loaded { graph: Graph; standing: Standing | null; concepts: Concept[]; theses: Thesis[]; camps: string[] }
	let shown = $state.raw<Loaded | null>(null);
	let error = $state('');
	let wanted = $state(page.url.searchParams.has('threads'));
	const threads = $derived(wanted && !!shown?.theses.length); // two theses at a time, instead of the map

	const fetchMap = async (): Promise<Loaded> => {
		const [graph, standing, words, theses, exchanges] = await Promise.all([api.graph(id), api.standing(id).catch(() => null), api.concepts(id).catch(() => null), api.theses(id).catch(() => []), api.exchanges(id).catch(() => [])]);
		return { graph, standing, concepts: words?.concepts ?? [], theses, camps: exchanges[0] ? joined(exchanges[0]).map((c) => c.name) : [] };
	};
	$effect(() => {
		void id;
		void i18n.locale; // the questions come from the server, in the language of the page
		Promise.all([api.getDebate(id), fetchMap()])
			.then(([d, m]) => ([debate, shown] = [d, m]))
			.catch((e) => (error = errorMessage(e)));
	});

	const reading = $derived(shown && readDebate(shown.graph, shown.standing?.answers ? shown.standing.main_claims : [], session.user?.settings?.list_order === 'WRITTEN', shown.concepts));
	const all = $derived(reading ? inOrder(reading.theses) : []);
	/** By the id a claim keeps when it is reworded. */
	const places = $derived(new Map([...(reading?.loose ?? []), ...all.filter((p) => !p.elsewhere)].map((p) => [p.first, p])));
	const statuses = $derived(shown?.standing?.statuses ?? {});

	/** Puts what was read again on the map, which shows for a moment what is not as it was. */
	let news = $state.raw(new Map<string, 'added' | 'changed'>());
	let newsTimer: ReturnType<typeof setTimeout> | undefined;
	function update(next: Loaded) {
		const was = { places, statuses };
		shown = next;
		const said = (p: Point, holds: typeof statuses) => [p.text, p.pending, p.link, p.parent?.first, holds[p.id] === 'REJECTED', holds[p.id] === 'UNDECIDED'].join('|');
		const told: typeof news = new Map();
		for (const [first, p] of places) {
			const old = was.places.get(first);
			if (!old) told.set(first, 'added');
			else if (said(old, was.statuses) !== said(p, statuses)) told.set(first, 'changed');
		}
		news = told;
		clearTimeout(newsTimer);
		newsTimer = setTimeout(() => (news = new Map()), 4000);
	}

	// ---- The point being looked at, kept in the address so that a link opens the map on it.
	let at = $state('');
	const current = $derived(places.get(at) ?? null);
	function note(key: string, value: string) {
		const url = new URL(location.href);
		if (value) url.searchParams.set(key, value);
		else url.searchParams.delete(key);
		history.replaceState(history.state, '', url);
	}
	function look(first: string) {
		at = first;
		note('select', first);
	}
	/** The whole debate in the frame, as dots. */
	let reduced = $state(page.url.searchParams.has('reduced'));
	function reduce() {
		reduced = !reduced;
		note('reduced', reduced ? '1' : '');
	}
	/** Choosing the current point again goes back up. */
	const pick = (p: Point) => look(p.first === at ? (p.parent?.first ?? '') : p.first);

	// A link can name a claim, or an argument or a question: then the first reason of the argument.
	async function find(node: string): Promise<string | undefined> {
		const graph = shown!.graph;
		const point = [...places.values()].find((p) => saidIn(p, node));
		if (point) return point.first;
		const question = graph.edges.find((e) => e.type === 'HAS_QC' && e.target === node)?.source ??
			(graph.nodes.some((n) => n.id === node) ? undefined : (await api.criticalQuestions(id).catch(() => [])).find((q) => q.id === node)?.inference_id);
		return [...places.values()].find((p) => p.argument && [p.argument, ...p.argument.again].some((x) => x.id === (question ?? node)))?.first;
	}
	let asked = page.url.searchParams.get('select');
	$effect(() => {
		if (!shown || !asked) return;
		const node = asked;
		asked = null;
		untrack(() => find(node).then((first) => first && look(first)));
	});

	// ---- Looking for some points only.
	const FILTERS = {
		all: null,
		objections: (p: Point) => isObjection(p) && !p.pending && statuses[p.id] === 'ACCEPTED',
		review: (p: Point) => p.pending || !!p.argument?.toCheck || !!p.objection?.toCheck,
		unsourced: (p: Point) => p.kind === 'FACT' && !p.sources
	};
	type Filter = keyof typeof FILTERS;
	let filter = $state<Filter>('all');
	let query = $state('');
	let sought = $state(''); // the query, once typing pauses
	$effect(() => {
		const q = query;
		const timer = setTimeout(() => (sought = q), 200);
		return () => clearTimeout(timer);
	});
	const plain = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
	const lit = $derived.by(() => {
		const only = FILTERS[filter];
		const words = plain(sought.trim());
		if (!only && !words) return null;
		return (p: Point) => (!only || only(p)) && (!words || plain(p.text).includes(words));
	});
	const matches = $derived(lit ? [...places.values()].filter(lit).length : 0);
	const loose = $derived((reading?.loose ?? []).filter((p) => !lit || lit(p)));
	let everyLoose = $state(false);
	const LOOSE = 8;
	let searchInput = $state<HTMLInputElement | null>(null);

	// ---- What the card says of the current point.
	const looks = $derived(looksOf([...all, ...(reading?.loose ?? [])]));
	const role = (p: Point) =>
		p.link === 'supports' ? `${t('steps.supports')} · ${lookName(typeOf(p))}`
		: p.link ? t(`steps.${p.link}`)
		: lookName(lookOf(p)) + (p.children.length || p.answer || p.kind === 'CONCEPT' ? '' : `, ${t('steps.loose')}`);
	const MARK: Record<string, 'mark.stands' | 'mark.fails' | 'mark.undecided'> = { ACCEPTED: 'mark.stands', REJECTED: 'mark.fails', UNDECIDED: 'mark.undecided' };
	/** The other reasons of the same argument: it needs them all. */
	const together = $derived(current?.link === 'supports' ? current.parent!.children.filter((p) => p !== current && p.link === 'supports' && p.argument!.id === current.argument!.id) : []);
	let trust = $state<Trust | null>(null);
	$effect(() => {
		const p = current;
		trust = null;
		if (p?.kind !== 'FACT') return;
		let live = true;
		api.statement(p.id).then((d) => live && (trust = d.trust ?? null)).catch(() => {});
		return () => (live = false);
	});

	// ---- Adding to the debate, from the card or with a right click.
	let quick = $state<{ node: GraphNode | null; at: { x: number; y: number } } | null>(null);
	let questions = $state.raw<CriticalQuestion[]>([]);
	/** With the open questions, that an objection to a reasoning can take up. */
	const quickGraph = $derived.by((): Graph | null => {
		if (!shown) return null;
		const have = new Set(shown.graph.nodes.map((n) => n.id));
		const more = questions.filter((q) => q.inference_id && q.status === 'OPEN' && !have.has(q.id));
		return {
			...shown.graph,
			nodes: [...shown.graph.nodes, ...more.map((q): GraphNode => ({ id: q.id, type: 'CRITICAL_QUESTION', label: q.prompt, status: q.status }))],
			edges: [...shown.graph.edges, ...more.map((q) => ({ id: `qc:${q.id}`, source: q.inference_id!, target: q.id, type: 'HAS_QC' }))]
		};
	});
	function add(node: string | undefined, where: { x: number; y: number }) {
		const found = shown?.graph.nodes.find((n) => n.id === node) ?? null;
		if (found?.type === 'INFERENCE') api.criticalQuestions(id).then((q) => (questions = q)).catch(() => {});
		quick = { node: found, at: where };
	}
	const under = (e: MouseEvent) => {
		const box = (e.currentTarget as HTMLElement).getBoundingClientRect();
		return { x: box.left, y: box.bottom };
	};
	// Close the menu on a press outside it. Not a full-screen overlay: on Windows the
	// browser's contextmenu event arrives *after* the right button is released (when the
	// menu has just opened), and an overlay would receive it and close the menu at once.
	// A right press elsewhere closes it, and the release reopens it on the new target.
	$effect(() => {
		if (!quick) return;
		const outside = (e: PointerEvent) => {
			if (!(e.target as Element)?.closest?.('.quick')) quick = null;
		};
		document.addEventListener('pointerdown', outside, true);
		return () => document.removeEventListener('pointerdown', outside, true);
	});
	let toast = $state('');
	let toastTimer: ReturnType<typeof setTimeout> | undefined;
	async function afterAdd(node: string | null, message: string) {
		quick = null;
		toast = message;
		clearTimeout(toastTimer);
		toastTimer = setTimeout(() => (toast = ''), 6000);
		try {
			update(await fetchMap());
		} catch (e) {
			error = errorMessage(e);
			return;
		}
		await tick();
		const first = node && (await find(node));
		if (first) look(first);
	}

	// Live updates. Redrawing the map under the reader's eyes would lose their place, so changes
	// by others are offered, not applied.
	let incoming = $state.raw<Loaded | null>(null);
	const signature = (m: Loaded | null) => (m ? [...m.graph.nodes.map((n) => n.id + n.status), ...m.graph.edges.map((e) => e.id + e.status), ...m.concepts.flatMap((c) => [c.id, ...c.meanings.map((x) => c.id + x.canonical_id)])].sort().join('|') : '');
	$effect(() => {
		let timer: ReturnType<typeof setTimeout> | undefined;
		const stop = followDebate(id, () => {
			clearTimeout(timer);
			timer = setTimeout(async () => {
				try {
					const [d, m] = await Promise.all([api.getDebate(id), fetchMap()]);
					debate = d;
					incoming = signature(m) === signature(shown) ? null : m;
				} catch {
					/* keep the current map */
				}
			}, 400);
		});
		return () => {
			clearTimeout(timer);
			stop();
		};
	});
	function applyIncoming() {
		if (incoming) update(incoming);
		incoming = null;
	}

	function onKey(e: KeyboardEvent) {
		const inField = (e.target as HTMLElement).closest('input, select, textarea');
		if (e.key === 'Escape') {
			if (quick) quick = null;
			else if (query) query = '';
			else if (inField) (e.target as HTMLElement).blur();
			else look('');
		} else if (!inField && (e.key === '/' || (e.key === 'f' && (e.ctrlKey || e.metaKey)))) {
			e.preventDefault();
			searchInput?.focus();
		}
	}
</script>

<svelte:window onkeydown={onKey} />
<svelte:head><title>{debate ? `${debate.title} — ${t('graph.titleSuffix')}` : t('graph.title')} · Elenchi</title></svelte:head>

<div class="screen">
	<header>
		<a class="back" href={`/debates/${id}`} aria-label={t('graph.back')} title={t('graph.back')}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 18l-6-6 6-6" /></svg>
		</a>
		<h1 title={debate?.question}>{debate?.question ?? ''}</h1>
		{#if !threads}<div class="search">
			<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="M20 20l-3.5-3.5" /></svg>
			<input bind:this={searchInput} bind:value={query} placeholder={t('graph.search')} aria-label={t('graph.search')} />
			{#if query}<button class="clear" aria-label={t('graph.clear')} onclick={() => { query = ''; searchInput?.focus(); }}>×</button>
			{:else}<kbd title={t('graph.pressSlash')}>/</kbd>{/if}
		</div>{/if}
		<div class="filters" role="group" aria-label={t('graph.filters')}>
			{#if shown?.theses.length}
				{#each [false, true] as as (as)}<button class:on={threads === as} aria-pressed={threads === as} onclick={() => { wanted = as; look(''); }}>{t(as ? 'threads.mode' : 'threads.map')}</button>{/each}
				{#if !threads}<span class="rule" aria-hidden="true"></span>{/if}
			{/if}
			{#if !threads}{#each Object.keys(FILTERS) as Filter[] as f}
				<button class:on={filter === f} aria-pressed={filter === f} onclick={() => (filter = f)}>{t(`graph.filter.${f}`)}</button>
			{/each}{/if}
			<span class="found" role="status">{lit ? (matches ? t('graph.matches', { n: matches }) : t('graph.noMatch')) : ''}</span>
		</div>
		{#if reading?.theses.length && !threads}
			<button class="reduce" title={t(reduced ? 'graph.enlargeHint' : 'graph.reduceHint')} onclick={reduce}>
				<svg viewBox="0 0 24 24" aria-hidden="true"><path d={reduced ? 'M14 4h6v6M20 4l-7 7M10 20H4v-6M4 20l7-7' : 'M20 10h-6V4M14 10l7-7M4 14h6v6M10 14l-7 7'} /></svg>
				{t(reduced ? 'graph.enlarge' : 'graph.reduce')}
			</button>
		{/if}
	</header>

	<main class:with-card={current}>
		<section class="area">
			{#if error}<p class="error" role="alert">{error}</p>{/if}
			{#if !reading}
				{#if !error}<Skeleton variant="nodes" />{/if}
			{:else if threads}
				<ThesisLanes theses={shown!.theses} debateId={id} named={shown!.camps} between={page.url.searchParams.get('camps') ?? ''} />
			{:else if !reading.theses.length && !reading.loose.length}
				<div class="empty">
					<p>{t('graph.empty')}</p>
					<button class="primary" onclick={(e) => add(undefined, under(e))}>{t('quick.statement')}</button>
					<a href={`/debates/${id}`}>{t('graph.addFirst')}</a>
				</div>
			{:else}
				{#if reading.theses.length}
					<div class="drawn"><DebateMap theses={reading.theses} loose={reading.loose} {reduced} {statuses} current={current && !reduced && reading.loose.includes(current) ? null : current} {lit} {news} onpick={pick} onmenu={(p, where) => add(p?.kind === 'CONCEPT' ? undefined : p?.id, where)} /></div>
				{/if}
				{#if loose.length && !(reduced && reading.theses.length)}
					<section class="loose" data-no-busy class:alone={!reading.theses.length} aria-labelledby="loose-h">
						<h2 id="loose-h">{t('map.other')} <span>{t('map.otherNote')}</span></h2>
						<ul>
							{#each everyLoose || !reading.theses.length ? loose : loose.slice(0, LOOSE) as p (p.key)}
								<li><button style={tint(lookOf(p))} class:current={p === current} class:added={news.has(p.first)} aria-pressed={p === current} onclick={() => pick(p)} oncontextmenu={(e) => { e.preventDefault(); add(p.id, { x: e.clientX, y: e.clientY }); }}>{p.text}</button></li>
							{/each}
							{#if reading.theses.length && loose.length > LOOSE}<li><button class="more" onclick={() => (everyLoose = !everyLoose)}>{everyLoose ? t('graph.fewer') : t('graph.others', { n: loose.length - LOOSE })}</button></li>{/if}
						</ul>
					</section>
				{/if}
				{#if looks.length}
					<ul class="legend" aria-label={t('graph.howToRead')}>
						{#each looks as type}<li><PointDot {type} square={type === 'objection'} read />{lookName(type)}</li>{/each}
						<li>{t('graph.legend')}{#if !reduced}{' '}{t('graph.legendFolded')}{/if}</li>
					</ul>
				{/if}
			{/if}
		</section>

		{#if current}
			{@const p = current}
			<aside aria-live="polite" aria-label={t('graph.selected')}>
				<header>
					<p class="role"><PointDot type={lookOf(p)} square={isObjection(p)} read /><span>{role(p)}</span></p>
					<button class="close" aria-label={t('graph.seeAll')} title={t('graph.seeAll')} onclick={() => look('')}>×</button>
				</header>
				<p class="full">{p.text}</p>
				<p class="state">
					{#if p.pending}{t('map.awaitingReview')}{:else if p.argument?.toCheck || p.objection?.toCheck}{t('map.toCheck')}{:else if MARK[statuses[p.id]]}<span class={statuses[p.id]}>{t(MARK[statuses[p.id]])}</span>{/if}
				</p>
				{#if p.objection?.type}<p><ObjectionTag type={p.objection.type} effect reply={!!p.parent && isObjection(p.parent)} /></p>{/if}
				{#if p.objection?.reason}<p>{t('steps.why', { x: p.objection.reason })}</p>{/if}
				{#if p.question}<p>{t('steps.answers')} : {p.question}</p>{/if}
				{#if together.length}
					<h2>{t('graph.together')}</h2>
					<ul class="others" data-no-busy>{#each together as other (other.key)}<li><button onclick={() => look(other.first)}>{other.text}</button></li>{/each}</ul>
				{/if}
				{#if p.kind === 'FACT' && trust}<TrustIndicator {trust} compact />{/if}
				{#if p.kind === 'CONCEPT'}
					<p>{p.children.length ? t('concepts.count', { n: p.children.length }) : t('concepts.notYet')}</p>
					<div class="actions"><a class="btn" href={`/debates/${id}?tab=concepts`}>{t('graph.openConcept')}</a></div>
				{:else}
					<div class="actions">
						{#if writer.handle}
							<button class="primary" onclick={(e) => add(p.id, under(e))}>{t('quick.menu')}</button>
							{#if p.link === 'supports'}<button onclick={(e) => add(p.argument!.id, under(e))}>{t('quick.undercut')}</button>{/if}
							<a class="btn" href={`/debates/${id}?tab=arguments&point=${p.id}&reply=1`}>{t('reply.button')}</a>
						{/if}
						<a class="btn" href={`/debates/${id}?tab=arguments&point=${p.id}`}>{t('summary.readOn')}</a>
					</div>
					<ul class="links">
						{#if p.link === 'supports' && p.argument!.openQuestions}<li><a href={`/debates/${id}?tab=questions`}>{t('graph.openQuestions', { n: p.argument!.openQuestions })}</a></li>{/if}
						<li><a href={`/statements/${p.id}`}>{t('graph.openStatement')}</a></li>
						{#if p.children.some((c) => c.link === 'supports')}<li><a href={`/debates/${id}?tab=analysis&whatif=${p.id}`}>{t('whatif.fromGraph')}</a></li>{/if}
					</ul>
				{/if}
			</aside>
		{/if}
	</main>

	{#if quick && quickGraph}
		<GraphQuickAdd graph={quickGraph} debateId={id} node={quick.node} at={quick.at} onclose={() => (quick = null)} ondone={afterAdd} />
	{/if}
	{#if toast}<div class="toast" role="status">{toast}</div>
	{:else if incoming}
		<div class="toast" role="status">
			{t('live.graphChanged')}
			<button class="primary" onclick={applyIncoming}>{t('live.apply')}</button>
			<button class="later" onclick={() => (incoming = null)}>{t('live.later')}</button>
		</div>
	{/if}
</div>

<style>
	.screen { position: fixed; inset: 0; z-index: 20; display: grid; grid-template-rows: auto minmax(0, 1fr); background: var(--paper); }
	svg { flex: none; width: 20px; height: 20px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }

	.screen > header { display: grid; grid-template-columns: auto minmax(0, 1fr) minmax(0, 22rem); gap: 10px 12px; align-items: center; padding: 12px 20px; }
	.back { display: grid; place-items: center; width: 44px; height: 44px; margin-left: -10px; border-radius: 50%; color: var(--ink); }
	.back:hover { background: color-mix(in srgb, var(--ink) 8%, transparent); }
	h1 { margin: 0; font-size: 1.35rem; line-height: 1.2; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.search { display: flex; align-items: center; gap: 8px; height: 44px; padding: 0 14px; border: 1px solid var(--field); border-radius: 999px; background: var(--surface); color: var(--ink-3); }
	.search:focus-within { outline: 3px solid var(--accent); outline-offset: 1px; }
	.search input { flex: 1; min-width: 0; padding: 0; border: none; background: none; }
	.search input:focus { outline: none; }
	.clear { padding: 0 6px; border: none; background: none; font-size: 1.4rem; line-height: 1; }
	kbd { padding: 0 .4em; border: 1px solid var(--rule); border-radius: 4px; font: .8rem var(--mono); }
	.filters { grid-column: 1 / 3; display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
	.filters button { min-height: 40px; padding: 0 16px; border-radius: 999px; font-size: .95rem; }
	.filters button.on { border-color: var(--ink); background: var(--ink); color: var(--paper); }
	.rule { width: 1px; height: 26px; background: var(--field); }
	.found { color: var(--ink-3); }
	.reduce { display: flex; align-items: center; gap: 8px; justify-self: end; min-height: 40px; padding: 0 16px; border-color: var(--ink); border-radius: 999px; font-size: .95rem; white-space: nowrap; }
	.reduce svg { width: 17px; height: 17px; }

	main { display: grid; grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); gap: 16px; padding: 0 20px 16px; }
	main.with-card { grid-template-columns: minmax(0, 1fr) 21rem; }
	.area { position: relative; display: flex; flex-direction: column; min-height: 0; border-radius: 14px; background: var(--surface); overflow: hidden; }
	.drawn { flex: 1; min-height: 0; }
	.empty { display: grid; place-content: center; height: 100%; gap: .5rem; text-align: center; }

	.loose { flex: none; max-height: 30%; overflow-y: auto; padding: 14px 20px; border-top: 1px solid var(--rule); }
	.loose.alone { flex: 1; max-height: none; border: none; }
	.loose h2 { margin: 0 0 8px; font-size: 1rem; }
	.loose h2 span { font-weight: 400; color: var(--ink-3); }
	.loose ul { display: flex; flex-wrap: wrap; gap: 8px; margin: 0; padding: 0; list-style: none; }
	.loose li { max-width: 100%; }
	.loose button { max-width: 22rem; min-height: 40px; text-align: left; border-color: transparent; background: var(--t); color: var(--t-ink); }
	.loose button.current { outline: 3px solid var(--ink); outline-offset: 2px; }
	.loose .added { animation: arrive .4s ease-out, call 1s ease-out .4s 3; }
	@keyframes arrive { from { opacity: 0; transform: scale(.8); } }
	@keyframes call { from { outline: 3px solid var(--accent); outline-offset: 0; } to { outline: 3px solid transparent; outline-offset: 8px; } }
	.loose .more { border-color: transparent; background: none; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }

	.legend { flex: none; display: flex; flex-wrap: wrap; gap: 4px 18px; margin: 0; padding: 10px 20px; border-top: 1px solid var(--rule); list-style: none; font-size: .9rem; color: var(--ink-3); }
	.legend li { display: flex; align-items: center; gap: 7px; }
	.legend :global(.dot), .role :global(.dot) { width: 14px; height: 14px; }
	.legend :global(.dot.concept), .role :global(.dot.concept) { width: 21px; }

	aside { min-height: 0; overflow-y: auto; padding: 18px 20px; border-radius: 14px; background: var(--surface); overflow-wrap: anywhere; }
	aside { animation: open .3s ease-out; }
	@keyframes open { from { opacity: 0; transform: translateY(8px); } }
	aside header { display: flex; align-items: flex-start; gap: 8px; }
	.role { flex: 1; display: flex; align-items: center; gap: 8px; margin: 0; color: var(--ink-3); }
	.role span::first-letter, .state::first-letter { text-transform: uppercase; }
	.close { width: 44px; height: 44px; margin: -10px -12px 0 0; padding: 0; border: none; background: none; font-size: 1.6rem; line-height: 1; color: var(--ink-3); }
	.full { margin: 4px 0 8px; font-size: 1.25rem; font-weight: 700; line-height: 1.35; }
	.state { color: var(--ink-2); }
	.state:empty { display: none; }
	.state span { display: inline-block; }
	.state span::first-letter { text-transform: uppercase; }
	.state .ACCEPTED { color: var(--ok); }
	.state .REJECTED { color: var(--attack); }
	aside h2 { margin: 16px 0 6px; font-size: 1rem; }
	.others { display: grid; gap: 6px; margin: 0 0 14px; padding: 0; list-style: none; }
	.others button { width: 100%; text-align: left; }
	.actions { display: flex; flex-wrap: wrap; gap: 8px; margin: 16px 0; }
	.actions > * { min-height: 44px; display: inline-flex; align-items: center; }
	.links { display: grid; gap: 10px; margin: 0; padding: 0; list-style: none; }

	.toast { position: absolute; z-index: 3; bottom: 28px; left: 50%; transform: translateX(-50%); display: flex; align-items: center; gap: 12px; width: max-content; max-width: min(36rem, calc(100vw - 32px)); padding: 10px 18px; border-radius: 12px; background: var(--ink); color: var(--paper); }
	.toast button { flex: none; min-height: 36px; }
	.toast .primary { background: var(--paper); color: var(--ink); }
	.toast .later { border: none; background: none; color: inherit; }

	@media (max-width: 760px) {
		.screen > header { grid-template-columns: auto minmax(0, 1fr) auto; padding: 8px 12px; }
		h1 { grid-column: 2 / 4; }
		h1 { font-size: 1.05rem; white-space: normal; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; }
		.search { grid-column: 1 / 3; }
		.reduce { grid-area: 2 / 3; min-height: 44px; }
		.filters { grid-column: 1 / -1; }
		kbd { display: none; }
		.filters { flex-wrap: nowrap; margin: 0 -12px; padding: 2px 12px; overflow-x: auto; }
		.filters > * { flex: none; }
		main { padding: 0 12px 12px; gap: 10px; }
		main.with-card { grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(0, 1fr) minmax(0, 44%); }
		main.with-card .legend, main.with-card .loose:not(.alone) { display: none; }
		.legend { flex-wrap: nowrap; padding: 8px 12px; overflow-x: auto; }
		.legend li { flex: none; }
		.loose { padding: 12px; }
		aside { padding: 14px 16px; }
	}
	@media (prefers-reduced-motion: reduce) {
		aside, .loose .added { animation: none; }
		.loose .added { outline: 3px solid var(--accent); }
	}
</style>
