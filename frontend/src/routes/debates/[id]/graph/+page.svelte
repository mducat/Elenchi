<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { api, errorMessage } from '$lib/api';
	import { readOnlyWhen, writer } from '$lib/writing.svelte';
	import type { Debate, Graph, GraphNode } from '$lib/types';
	import GraphView, { LAYOUT_NAMES, type LayoutName } from '$lib/components/GraphView.svelte';
	import GraphQuickAdd from '$lib/components/GraphQuickAdd.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	import { tick } from 'svelte';
	import { i18n, t, tOr, kindLabel, statusLabel } from '$lib/i18n.svelte';
	import { iconSvg, type IconName } from '$lib/graphIcons';
	import { followDebate } from '$lib/live.svelte';
	import TrustIndicator from '$lib/components/TrustIndicator.svelte';
	import type { TrustIndicator as Trust } from '$lib/types';

	const id = $derived(page.params.id as string);
	const PREFS_KEY = 'elenchi.graphPrefs';
	const HINT_KEY = 'elenchi.graphHintSeen';

	type Prefs = { fontSize: number; zoomSpeed: number; layout: LayoutName; edgeLabels: boolean; hideOpenQuestions: boolean };
	function loadPrefs(): Prefs {
		const d: Prefs = { fontSize: 18, zoomSpeed: 1.5, layout: 'elk', edgeLabels: true, hideOpenQuestions: false };
		try {
			const p = { ...d, ...JSON.parse(localStorage.getItem(PREFS_KEY) ?? '{}') };
			// 'cose' was replaced by the compact force layout; unknown names fall back to the default.
			if ((p.layout as string) === 'cose') p.layout = 'fcose';
			if (!LAYOUT_NAMES.includes(p.layout)) p.layout = d.layout;
			return p;
		} catch {
			return d;
		}
	}
	const prefs = $state<Prefs>(loadPrefs());
	$effect(() => {
		const snapshot = JSON.stringify(prefs);
		try {
			localStorage.setItem(PREFS_KEY, snapshot);
		} catch {
			/* storage unavailable: keep in memory */
		}
	});

	let debate = $state<Debate | null>(null);
	readOnlyWhen(() => !!debate?.concluded_at);
	let graph = $state<Graph | null>(null);
	let error = $state('');
	let selected = $state<GraphNode | null>(null);
	let query = $state('');
	let matches = $state(0);
	let popover = $state<'view' | 'help' | null>(null);
	let view = $state<ReturnType<typeof GraphView> | null>(null);
	// ?select=<node id>: open on that node (links from focus mode and elsewhere).
	let pendingSelect = page.url.searchParams.get('select');
	function placed() {
		if (!pendingSelect || !view) return;
		const n = pendingSelect;
		pendingSelect = null;
		setTimeout(() => view?.selectNode(n), 50);
	}
	let searchInput = $state<HTMLInputElement | null>(null);
	let showHint = $state(false);
	// Right-click menu: what was clicked and where; toast after a change.
	let quick = $state<{ node: GraphNode | null; at: { x: number; y: number } } | null>(null);
	let toast = $state('');
	let toastTimer: ReturnType<typeof setTimeout> | undefined;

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

	async function afterAdd(selectId: string | null, message: string) {
		quick = null;
		toast = message;
		clearTimeout(toastTimer);
		toastTimer = setTimeout(() => (toast = ''), 6000);
		try {
			graph = await api.drawnGraph(id);
		} catch (e) {
			error = errorMessage(e);
			return;
		}
		await tick(); // let the graph rebuild, then bring the new node into view
		if (selectId) view?.selectNode(selectId);
	}

	try {
		showHint = !localStorage.getItem(HINT_KEY);
	} catch {
		showHint = true;
	}
	function dismissHint() {
		if (!showHint) return;
		showHint = false;
		try {
			localStorage.setItem(HINT_KEY, '1');
		} catch {
			/* ignore */
		}
	}
	$effect(() => {
		if (!showHint) return;
		const t = setTimeout(dismissHint, 7000);
		return () => clearTimeout(t);
	});

	async function load() {
		try {
			[debate, graph] = await Promise.all([api.getDebate(id), api.drawnGraph(id)]);
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void id;
		void i18n.locale; // critical-question labels come from the server, localized
		load();
	});

	// Live updates. Re-laying out the graph under the reader's eyes would lose their place,
	// so changes by others are offered, not applied: "The graph changed — Update".
	let incoming = $state<Graph | null>(null);
	const signature = (g: Graph | null) =>
		g ? [...g.nodes.map((n) => n.id + n.status), ...g.edges.map((e) => e.id + e.status)].sort().join('|') : '';
	$effect(() => {
		let timer: ReturnType<typeof setTimeout> | undefined;
		const stop = followDebate(id, () => {
			clearTimeout(timer);
			timer = setTimeout(async () => {
				try {
					const [d, g] = await Promise.all([api.getDebate(id), api.drawnGraph(id)]);
					debate = d;
					incoming = signature(g) === signature(graph) ? null : g;
				} catch {
					/* keep the current graph */
				}
			}, 400);
		});
		return () => {
			clearTimeout(timer);
			stop();
		};
	});
	function applyIncoming() {
		if (incoming) graph = incoming;
		incoming = null;
	}

	// Live search: highlight while typing, frame the matches on Enter.
	$effect(() => {
		const q = query;
		const t = setTimeout(() => (matches = view?.highlight(q) ?? 0), 150);
		return () => clearTimeout(t);
	});

	// Critical questions nobody has answered yet can be hidden, leaving only what
	// participants actually argued. The hidden questions' links go with them.
	const unanswered = $derived.by(() => {
		if (!graph) return new Set<string>();
		const answered = new Set(graph.edges.filter((e) => e.type === 'ANSWERS').map((e) => e.target));
		return new Set(graph.nodes.filter((n) => n.type === 'CRITICAL_QUESTION' && !answered.has(n.id)).map((n) => n.id));
	});
	const shown = $derived.by((): Graph | null => {
		if (!graph || !prefs.hideOpenQuestions || !unanswered.size) return graph;
		const keep = unanswered;
		return {
			...graph,
			nodes: graph.nodes.filter((n) => !keep.has(n.id)),
			edges: graph.edges.filter((e) => !keep.has(e.source) && !keep.has(e.target))
		};
	});
	$effect(() => {
		if (selected && prefs.hideOpenQuestions && unanswered.has(selected.id)) selected = null;
	});
	// A debate too large to be drawn: the reader is told what is missing.
	const drawn = $derived(graph?.nodes.filter((n) => n.type === 'INFERENCE').length ?? 0);
	const nodes = $derived(Object.fromEntries((graph?.nodes ?? []).map((n) => [n.id, n])));
	const links = $derived(
		selected && graph
			? graph.edges
					.filter((e) => e.source === selected!.id || e.target === selected!.id)
					.map((e) => {
						const out = e.source === selected!.id;
						return { id: e.id, type: e.type, status: e.status, out, other: nodes[out ? e.target : e.source] };
					})
			: []
	);

	// What the sources say about a selected claim (fetched on selection).
	let selectedTrust = $state<Trust | null>(null);
	$effect(() => {
		const n = selected;
		selectedTrust = null;
		if (n?.type !== 'STATEMENT') return;
		let live = true;
		api.statement(n.id).then((d) => live && (selectedTrust = d.trust ?? null)).catch(() => {});
		return () => (live = false);
	});

	// A reasoning node read in the active voice: "« A » and « B » support « C »."
	const argument = $derived.by(() => {
		if (!selected || selected.type !== 'INFERENCE' || !graph) return null;
		const id = selected.id;
		const quote = (n?: GraphNode) => (!n ? '…' : i18n.locale === 'fr' ? `«\u00a0${n.label}\u00a0»` : `“${n.label}”`);
		const premises = graph.edges.filter((e) => e.type === 'HAS_PREMISE' && e.target === id).map((e) => quote(nodes[e.source]));
		const concl = graph.edges.find((e) => e.type === 'HAS_CONCLUSION' && e.source === id);
		return {
			scheme: tOr(`scheme.${selected.label}`, selected.label),
			// The verb follows the review: supports (checked), would support (claimed, not yet
			// checked), does not support (the reasoning was rejected).
			sentence: t(
				selected.status === 'REJECTED' || selected.status === 'RETRACTED'
					? premises.length > 1 ? 'graph.argRejectedN' : 'graph.argRejected1'
					: selected.status === 'PROPOSED'
						? premises.length > 1 ? 'graph.argProposedN' : 'graph.argProposed1'
						: premises.length > 1 ? 'graph.argSentenceN' : 'graph.argSentence1', {
				premises: premises.length ? new Intl.ListFormat(i18n.locale, { type: 'conjunction' }).format(premises) : '…', conclusion: quote(concl ? nodes[concl.target] : undefined)
			})
		};
	});
	// Review state of a link, only when it is not simply accepted.
	const linkState = (status?: string) =>
		status === 'PROPOSED' ? ` · ${t('graph.linkPending')}` : status === 'REJECTED' || status === 'RETRACTED' ? ` · ${t('graph.linkRejected')}` : '';

	// Relation name seen from the selected node: as the source ("rebuts") or the target ("rebutted by").
	const relation = (type: string, out: boolean, inference?: GraphNode) =>
		type === 'HAS_CONCLUSION' && (inference?.status === 'REJECTED' || inference?.status === 'RETRACTED')
			? t(out ? 'edgeOut.notSupports' : 'edgeIn.notSupports')
			: tOr(`${out ? 'edgeOut' : 'edgeIn'}.${type}`, type);
	const LAYOUTS: [LayoutName, 'graph.hierarchy' | 'graph.compact' | 'graph.layered' | 'graph.rings', 'graph.hierarchyHint' | 'graph.compactHint' | 'graph.layeredHint' | 'graph.ringsHint'][] = [
		['elk', 'graph.hierarchy', 'graph.hierarchyHint'],
		['fcose', 'graph.compact', 'graph.compactHint'],
		['breadthfirst', 'graph.layered', 'graph.layeredHint'],
		['concentric', 'graph.rings', 'graph.ringsHint']
	];
	const KIND_ICONS: [IconName, string][] = [['fact', 'FACT'], ['norm', 'NORM'], ['def', 'DEF'], ['qual', 'QUAL'], ['modal', 'MODAL']];
	const STATUS_ICONS = ['ok', 'pending', 'contested', 'rejected', 'outdated', 'conceded'] as const;
	const isAttack = (t: string) => t === 'REBUT' || t === 'UNDERCUT' || t === 'UNDERMINE';

	function closeCard() {
		view?.clearSelection();
		selected = null;
	}

	function onKey(e: KeyboardEvent) {
		const inField = (e.target as HTMLElement).closest('input, select, textarea');
		if (e.key === 'Escape') {
			if (quick) quick = null;
			else if (popover) popover = null;
			else if (query) query = '';
			else closeCard();
			(e.target as HTMLElement).blur?.();
			return;
		}
		if (inField) return;
		if (e.key === '/' || (e.key === 'f' && (e.ctrlKey || e.metaKey))) {
			e.preventDefault();
			searchInput?.focus();
		} else if (e.key === '+' || e.key === '=') view?.zoomBy(1.4);
		else if (e.key === '-') view?.zoomBy(1 / 1.4);
		else if (e.key === '0') view?.fit();
	}

	function clickOutside(node: HTMLElement) {
		const handler = (e: MouseEvent) => {
			if (popover && !node.contains(e.target as Node)) popover = null;
		};
		document.addEventListener('pointerdown', handler, true);
		return { destroy: () => document.removeEventListener('pointerdown', handler, true) };
	}
</script>

<svelte:window onkeydown={onKey} />
<svelte:head><title>{debate ? `${debate.title} — ${t('graph.titleSuffix')}` : t('graph.title')} · Elenchi</title></svelte:head>

<div class="screen" onpointerdown={dismissHint} role="presentation">
	{#if shown && shown.nodes.length}
		<GraphView bind:this={view} graph={shown} onplaced={placed} bare height="100%" fontSize={prefs.fontSize} zoomSpeed={prefs.zoomSpeed}
			layout={prefs.layout} edgeLabels={prefs.edgeLabels}
			onselect={(n) => (selected = n)}
			oncontext={(node, at) => { popover = null; dismissHint(); quick = { node, at }; }}
			onopen={(n) => n.type === 'STATEMENT' && goto(`/statements/${n.id}`)} />
	{:else if graph}
		<div class="empty">
			<p>{t('graph.empty')}</p>
			<button class="primary" onclick={(e) => (quick = { node: null, at: { x: e.clientX, y: e.clientY } })}>{t('quick.statement')}</button>
			<a href={`/debates/${id}`}>{t('graph.addFirst')}</a>
		</div>
	{:else if !error}
		<Skeleton variant="nodes" />
	{/if}
	{#if error}<p class="error float-error" role="alert">{error}</p>{/if}

	<!-- Top-left: way back + context -->
	<div class="float top-left">
		<a class="icon-btn" href={`/debates/${id}`} aria-label={t('graph.back')} title={t('graph.back')}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 18l-6-6 6-6" /></svg>
		</a>
		<span class="title" title={debate?.question}>{debate?.title ?? ''}</span>
	</div>

	<!-- Top-center: search -->
	<div class="float top-center search">
		<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="M20 20l-3.5-3.5" /></svg>
		<input bind:this={searchInput} bind:value={query} placeholder={t('graph.search')} aria-label={t('graph.search')}
			onkeydown={(e) => e.key === 'Enter' && (matches = view?.highlight(query, true) ?? 0)} />
		{#if query}
			<span class="count" aria-live="polite">{matches ? t('graph.matches', { n: matches }) : t('graph.noMatch')}</span>
			<button class="clear" aria-label={t('graph.clear')} onclick={() => (query = '')}>×</button>
		{:else}
			<kbd title={t('graph.pressSlash')}>/</kbd>
		{/if}
	</div>

	<!-- Top-right: view settings + help -->
	<div class="float top-right" use:clickOutside>
		<button class="icon-btn" class:active={popover === 'view'} aria-expanded={popover === 'view'} aria-label={t('graph.display')} title={t('graph.display')}
			onclick={() => (popover = popover === 'view' ? null : 'view')}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h10M18 7h2M4 17h4M12 17h8" /><circle cx="16" cy="7" r="2" /><circle cx="10" cy="17" r="2" /></svg>
		</button>
		<button class="icon-btn" class:active={popover === 'help'} aria-expanded={popover === 'help'} aria-label={t('graph.howToRead')} title={t('graph.howToRead')}
			onclick={() => (popover = popover === 'help' ? null : 'help')}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .8-1 1.5v.7" /><circle cx="12" cy="17" r=".6" /></svg>
		</button>

		{#if popover === 'view'}
			<div class="popover" role="dialog" aria-label={t('graph.display')}>
				<label>{t('graph.textSize')} <output>{prefs.fontSize}px</output>
					<input type="range" min="12" max="32" step="1" bind:value={prefs.fontSize} />
				</label>
				<label>{t('graph.zoomSpeed')} <output>{prefs.zoomSpeed}×</output>
					<input type="range" min="0.5" max="4" step="0.25" bind:value={prefs.zoomSpeed} />
				</label>
				<fieldset>
					<legend>{t('graph.layout')}</legend>
					<div class="segmented">
						{#each LAYOUTS as [value, label, hint]}
							<button class:on={prefs.layout === value} aria-pressed={prefs.layout === value} title={t(hint)}
								onclick={() => (prefs.layout = value)}>{t(label)}</button>
						{/each}
					</div>
					{#each LAYOUTS.filter(([v]) => v === prefs.layout) as [, , hint]}<p class="layout-hint">{t(hint)}</p>{/each}
				</fieldset>
				<label class="switch"><input type="checkbox" bind:checked={prefs.edgeLabels} /> {t('graph.edgeLabels')}</label>
				<label class="switch top"><input type="checkbox" bind:checked={prefs.hideOpenQuestions} />
					<span>{t('graph.hideOpenQuestions')}{#if unanswered.size}<span class="muted small n">({unanswered.size})</span>{/if}
						<span class="sub">{t('graph.hideOpenQuestionsHint')}</span></span></label>
			</div>
		{:else if popover === 'help'}
			<div class="popover help" role="dialog" aria-label={t('graph.howToRead')}>
				<ul class="legend">
					<li><span class="shape rect"></span> {t('graph.legendStatement')}</li>
					<li><span class="shape diamond"></span> {t('graph.legendInference')}</li>
					<li><span class="shape ellipse"></span> {t('type.CRITICAL_QUESTION')}</li>
					<li><span class="shape barrel"></span> {t('type.SOURCE')}</li>
					<li><span class="line attack"></span> {t('graph.legendAttack')}</li>
					<li><span class="line pending"></span> {t('graph.legendProposedLink')}</li>
				</ul>
				<p class="legend-h">{t('graph.legendKinds')}</p>
				<ul class="icons">
					{#each KIND_ICONS as [icon, kind]}<li>{@html iconSvg(icon)} {tOr(`kindWord.${kind}`, kind)}</li>{/each}
					<li>{@html iconSvg('question')} {t('type.CRITICAL_QUESTION')}</li>
					<li>{@html iconSvg('source')} {t('type.SOURCE')}</li>
				</ul>
				<p class="legend-h">{t('graph.legendStates')}</p>
				<ul class="icons">
					{#each STATUS_ICONS as icon}<li>{@html iconSvg(icon)} {t(`graph.icon.${icon}`)}</li>{/each}
				</ul>
				<p class="small muted">{t('graph.legendNoBadge')}</p>
				<p>{t('graph.helpClick')}</p>
				<p>{t('quick.help')}</p>
				<p class="keys"><kbd>/</kbd> {t('graph.keySearch')} <kbd>+</kbd><kbd>−</kbd> {t('graph.keyZoom')} <kbd>0</kbd> {t('graph.keyFit')} <kbd>Esc</kbd> {t('graph.keyClear')}</p>
				<p class="muted">{t('graph.statusNote')}</p>
			</div>
		{/if}
	</div>

	<!-- Bottom-right: zoom -->
	<div class="float bottom-right zoom" role="group" aria-label={t('graph.zoom')}>
		<button aria-label={t('graph.zoomIn')} title={`${t('graph.zoomIn')} (+)`} onclick={() => view?.zoomBy(1.4)}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
		</button>
		<button aria-label={t('graph.zoomOut')} title={`${t('graph.zoomOut')} (−)`} onclick={() => view?.zoomBy(1 / 1.4)}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12h14" /></svg>
		</button>
		<button aria-label={t('graph.fit')} title={`${t('graph.fit')} (0)`} onclick={() => view?.fit()}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" /></svg>
		</button>
	</div>

	<!-- Selected node -->
	{#if selected}
		<aside class="float card" aria-live="polite" aria-label={t('graph.selected')}>
			<header>
				<span class="eyebrow">{tOr(`type.${selected.type}`, selected.type)}</span>
				{#if selected.kind}<span class={`badge k-${selected.kind}`}>{kindLabel(selected.kind)}</span>{/if}
				{#if selected.status && selected.type !== 'INFERENCE'}<span class={`badge s-${selected.status}`}>{statusLabel(selected.status)}</span>{/if}
				<button class="close" aria-label={t('common.close')} onclick={closeCard}>×</button>
			</header>
			{#if argument}
				<p class="scheme">{t('graph.reasoningType', { scheme: argument.scheme })}</p>
				<p class="full">{argument.sentence}</p>
				{#if selected.status}<p class={`review r-${selected.status}`}>{tOr(`graph.review.${selected.status}`, statusLabel(selected.status))}</p>{/if}
			{:else}
				<p class="full">{selected.label}</p>
				{#if selectedTrust && selected.kind === 'FACT'}<div class="card-trust"><TrustIndicator trust={selectedTrust} compact /></div>{/if}
			{/if}
			{#if selected.type === 'STATEMENT'}
				<a class="primary-link" href={`/statements/${selected.id}`}>{t('graph.openStatement')}</a>
				{#if writer.handle}<a class="primary-link" href={`/debates/${id}?tab=arguments&point=${selected.id}&reply=1`}>{t('reply.button')}</a>{/if}
				{#if graph?.edges.some((e) => e.type === 'HAS_CONCLUSION' && e.target === selected?.id)}
					<a class="primary-link whatif-link" href={`/debates/${id}?tab=analysis&whatif=${selected.id}`}>{t('whatif.fromGraph')}</a>
				{/if}
			{/if}
			{#if links.length}
				<h2>{t('graph.connected')}</h2>
				<ul class="links">
					{#each links as l (l.id)}
						<li>
							<button class:attack={isAttack(l.type)} onclick={() => l.other && view?.selectNode(l.other.id)}>
								<span class="rel">{relation(l.type, l.out, l.out ? selected : l.other)}{linkState(l.status)}</span>
								<span class="other">{l.other?.type === 'INFERENCE' ? tOr(`scheme.${l.other.label}`, l.other.label) : (l.other?.label ?? '—')}</span>
							</button>
						</li>
					{/each}
				</ul>
			{/if}
		</aside>
	{/if}

	{#if quick && graph}
		<GraphQuickAdd {graph} debateId={id} node={quick.node} at={quick.at} onclose={() => (quick = null)} ondone={afterAdd} />
	{/if}
	{#if toast}<div class="float toast" role="status">{toast}</div>{/if}
	{#if incoming && !toast}
		<div class="float toast updates" role="status">
			<span class="dot" aria-hidden="true"></span>{t('live.graphChanged')}
			<button class="primary" onclick={applyIncoming}>{t('live.apply')}</button>
			<button class="linkish" onclick={() => (incoming = null)}>{t('live.later')}</button>
		</div>
	{/if}

	{#if graph?.truncated && !toast && !incoming}
		<p class="float partial" role="status">
			{#if drawn < graph.total_arguments}{t('graph.partial', { n: drawn, total: graph.total_arguments })}{' '}<a href={`/debates/${id}?tab=arguments`}>{t('graph.partialAll')}</a>
			{:else}{t('graph.partialQuestions')}{/if}
		</p>
	{:else if showHint && graph?.nodes.length}
		<div class="float hint" role="status">{t('graph.hint')}</div>
	{/if}
</div>

<style>
	.switch .n { margin-left: .3em; }
	.switch .sub { display: block; margin-top: .15rem; font-size: .78rem; color: var(--ink-3); font-weight: 400; }
	.screen {
		position: fixed; inset: 0; z-index: 20; background: var(--paper);
		--float-bg: color-mix(in srgb, var(--surface) 92%, transparent);
		--shadow: 0 1px 2px rgb(0 0 0 / .08), 0 4px 16px rgb(0 0 0 / .10);
	}
	.empty { display: grid; place-content: center; height: 100%; text-align: center; gap: .5rem; }
	.float-error { position: absolute; top: 4.5rem; left: 50%; transform: translateX(-50%); }

	.float {
		position: absolute; z-index: 2; background: var(--float-bg); backdrop-filter: blur(8px);
		border: 1px solid var(--rule); border-radius: 12px; box-shadow: var(--shadow);
	}
	svg { width: 18px; height: 18px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }

	.icon-btn {
		display: inline-grid; place-items: center; width: 36px; height: 36px; padding: 0; border: none;
		border-radius: 9px; background: transparent; color: var(--ink); cursor: pointer;
	}
	.icon-btn:hover, .icon-btn.active { background: color-mix(in srgb, var(--accent) 12%, transparent); color: var(--accent); }

	.top-left { top: 12px; left: 12px; display: flex; align-items: center; gap: .25rem; padding: 3px 12px 3px 3px;
		max-width: min(28rem, calc(50vw - min(14rem, 20vw) - 24px)); } /* up to the search box in the middle */
	.title { font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

	.top-center { top: 12px; left: 50%; transform: translateX(-50%); }
	.search { display: flex; align-items: center; gap: .4rem; padding: 0 10px; height: 42px; width: min(28rem, 40vw); color: var(--ink-3); }
	.search input { border: none; background: transparent; padding: 0; height: 100%; flex: 1; min-width: 0; color: var(--ink); }
	.search input:focus { outline: none; }
	.search:focus-within { border-color: var(--accent); }
	.count { font-size: .8rem; white-space: nowrap; }
	.clear { border: none; background: none; padding: 0 .2rem; font-size: 1.2rem; line-height: 1; color: var(--ink-3); cursor: pointer; }

	.top-right { top: 12px; right: 12px; display: flex; gap: 2px; padding: 3px; }
	.popover {
		position: absolute; top: calc(100% + 8px); right: 0; width: 18rem; padding: 1rem;
		background: var(--surface); border: 1px solid var(--rule); border-radius: 12px; box-shadow: var(--shadow);
		display: grid; grid-template-columns: minmax(0, 1fr); gap: .9rem; font-size: .9rem; white-space: normal;
	}
	.popover label { display: grid; gap: .3rem; margin: 0; color: var(--ink-2); }
	.popover output { float: right; color: var(--ink-3); font-variant-numeric: tabular-nums; }
	.popover input[type='range'] { padding: 0; accent-color: var(--accent); }
	.popover fieldset { border: none; padding: 0; margin: 0; }
	.popover legend { font-size: .875rem; color: var(--ink-2); margin-bottom: .3rem; }
	.segmented { display: grid; grid-template-columns: 1fr 1fr; gap: 1px; background: var(--rule); border: 1px solid var(--rule); border-radius: 8px; overflow: hidden; }
	.segmented button { border: none; border-radius: 0; padding: .4rem 0; background: var(--surface); font-size: .85rem; }
	.layout-hint { margin: .4rem 0 0; font-size: .78rem; color: var(--ink-3); }
	.segmented button.on { background: var(--accent); color: var(--accent-ink); }
	.switch { display: flex !important; align-items: center; gap: .5rem; }
	.switch input { width: auto; accent-color: var(--accent); }
	.switch.top { align-items: flex-start; }
	.switch.top > span { min-width: 0; }
	.switch.top input { margin-top: .25rem; }
	.help { width: 22rem; gap: .6rem; max-height: calc(100vh - 90px); overflow-y: auto; }
	.help p { margin: 0; }
	.keys kbd { margin-left: .5em; }
	.keys kbd:first-child { margin-left: 0; }

	.bottom-right { right: 12px; bottom: 16px; }
	.zoom { display: grid; padding: 3px; gap: 2px; }
	.zoom button { width: 36px; height: 36px; padding: 0; border: none; border-radius: 9px; background: transparent; display: grid; place-items: center; color: var(--ink); }
	.zoom button:hover { background: color-mix(in srgb, var(--accent) 12%, transparent); color: var(--accent); }

	.card {
		top: 66px; right: 12px; width: min(24rem, calc(100vw - 24px)); max-height: calc(100% - 140px); overflow-y: auto;
		padding: .9rem 1rem 1rem; background: var(--surface);
	}
	.card header { display: flex; align-items: center; gap: .4rem; flex-wrap: wrap; }
	.eyebrow { font-size: .75rem; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); margin-right: auto; }
	.close { order: 99; border: none; background: none; font-size: 1.4rem; line-height: 1; padding: 0 .2rem; color: var(--ink-3); cursor: pointer; }
	.full { font-size: 1.15rem; line-height: 1.45; margin: .6rem 0; }
	.primary-link { font-size: .9rem; font-weight: 600; text-decoration: none; }
	.whatif-link { display: block; margin-top: .35rem; }
	.card h2 { font-family: var(--sans); font-size: .75rem; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); margin: 1.1rem 0 .4rem; }
	.links { list-style: none; padding: 0; margin: 0; display: grid; gap: .35rem; }
	.links button {
		display: grid; gap: .15rem; width: 100%; text-align: left; padding: .5rem .6rem; border-radius: 8px;
		border: 1px solid var(--rule); background: var(--paper); cursor: pointer;
	}
	.links button:hover { border-color: var(--accent); }
	.links button.attack { border-left: 3px solid var(--attack); }
	.rel { font-size: .75rem; color: var(--ink-3); }
	.links button.attack .rel { color: var(--attack); }
	.other { font-size: .9rem; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }

	.updates { display: flex; align-items: center; gap: .7rem; }
	.updates .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--ok); }
	.updates button { padding: .25rem .7rem; font-size: .82rem; }
	.updates .linkish { border: none; background: none; color: var(--ink-3); }
	.card-trust { margin: .2rem 0 .6rem; }
	.scheme { margin: 0 0 .3rem; font-size: .8rem; font-weight: 600; color: var(--accent); }
	.review { margin: .5rem 0 0; padding: .45rem .6rem; border-radius: 8px; font-size: .8rem; color: var(--ink-2);
		background: color-mix(in srgb, var(--ok) 9%, transparent); }
	.review.r-PROPOSED { background: color-mix(in srgb, var(--warn) 10%, transparent); }
	.review.r-REJECTED { background: color-mix(in srgb, var(--attack) 9%, transparent); }
	.toast { bottom: 20px; left: 50%; transform: translateX(-50%); padding: .55rem 1rem; font-size: .875rem; max-width: min(36rem, calc(100vw - 32px)); z-index: 3; }
	.partial { bottom: 20px; left: 12px; margin: 0; padding: .55rem 1rem; max-width: min(34rem, calc(100vw - 84px)); font-size: .9rem; }
	.hint { bottom: 20px; left: 50%; transform: translateX(-50%); padding: .5rem 1rem; font-size: .875rem; color: var(--ink-2); white-space: nowrap; }

	.legend { list-style: none; padding: 0; margin: 0; display: grid; gap: .35rem; }
	.legend li { display: flex; align-items: center; gap: .6rem; }
	.shape { display: inline-block; width: 22px; height: 14px; border: 2px solid var(--ink-3); flex: none; }
	.shape.rect { border-radius: 4px; }
	.shape.diamond { width: 13px; height: 13px; transform: rotate(45deg); border-color: var(--accent); margin: 0 4px; }
	.shape.ellipse { border-radius: 50%; border-style: dashed; }
	.shape.barrel { border-radius: 40% / 20%; }
	.line { display: inline-block; width: 22px; flex: none; border-top: 3px dashed var(--attack); }
	.line.pending { border-top: 2px solid var(--ink-3); opacity: .5; }
	.legend-h { margin: .4rem 0 0; font-size: .72rem; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); }
	.icons { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: 1fr 1fr; gap: .3rem .8rem; }
	.icons li { display: flex; align-items: center; gap: .45rem; }
	.icons :global(svg) { flex: none; }
	kbd { font-family: var(--mono); font-size: .75em; border: 1px solid var(--rule); border-bottom-width: 2px; border-radius: 4px; padding: 0 .35em; color: var(--ink-3); background: var(--paper); }

	@media (max-width: 760px) {
		.top-left { max-width: calc(100vw - 110px); }
		.top-center { top: 60px; width: calc(100vw - 24px); }
		.card { top: auto; bottom: 12px; right: 12px; left: 12px; width: auto; max-height: 45%; }
		.bottom-right { bottom: auto; top: 112px; }
		.hint { white-space: normal; width: calc(100vw - 48px); text-align: center; }
	}
</style>
