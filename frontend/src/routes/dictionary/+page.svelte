<script lang="ts">
	// The dictionary of meanings of the text analysis, to explore: the notions and their links,
	// or what surrounds one of them. Everything drawn can also be read in the side panel.
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { SvelteSet, SvelteURLSearchParams } from 'svelte/reactivity';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { linkLabel, linkStyles, plain, termName } from '$lib/vocabulary';
	import type { VocabularyGraph as Data, VocabularyNode } from '$lib/types';
	import VocabularyGraph, { type DrawnEdge, type DrawnNode, type VocabularyShape } from '$lib/components/VocabularyGraph.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	const debateId = $derived(page.url.searchParams.get('debate') ?? undefined);
	let data = $state.raw<Data | null>(null);
	let debateTitle = $state('');
	let error = $state('');

	$effect(() => {
		const id = debateId;
		let live = true;
		data = null;
		error = '';
		Promise.all([api.vocabularyGraph(id), id ? api.getDebate(id) : null])
			.then(([g, d]) => {
				if (!live) return;
				data = g;
				debateTitle = d?.title ?? '';
			})
			.catch((e) => live && (error = errorMessage(e)));
		return () => (live = false);
	});

	const byKey = $derived(new Map((data?.nodes ?? []).map((n) => [n.key, n])));
	const types = $derived([...new Set((data?.edges ?? []).map((e) => e.type))]);
	const styles = $derived(linkStyles([...types, 'SAME_AS']));
	const hidden = new SvelteSet<string>(); // link types unticked
	const edges = $derived((data?.edges ?? []).filter((e) => !hidden.has(e.type)));
	const linked = $derived(new Set(edges.flatMap((e) => [e.source, e.target])));
	const isolated = $derived((data?.nodes.length ?? 0) - linked.size);
	let showIsolated = $state(false);
	let distance = $state(1);

	const focusKey = $derived(page.url.searchParams.get('focus'));
	const focus = $derived(focusKey && byKey.has(focusKey) ? focusKey : null);
	let picked = $state<string | null>(null);
	const selected = $derived(picked && byKey.has(picked) ? picked : focus);
	const term = $derived(selected ? byKey.get(selected) : undefined);
	const termEdges = $derived(selected ? edges.filter((e) => e.source === selected || e.target === selected) : []);

	const isAdded = (n: VocabularyNode) => n.labels.length > 0 && n.labels.every((l) => !l.shared);
	const shapeOf = (n: VocabularyNode): VocabularyShape => (n.kind === 'ACTION' ? 'action' : n.place ? 'place' : 'concept');

	const around = $derived.by(() => {
		if (!focus) return null;
		const seen = new Set([focus]);
		for (let i = 0; i < distance; i++) {
			const reached = edges.filter((e) => seen.has(e.source) || seen.has(e.target));
			for (const e of reached) seen.add(e.source).add(e.target);
		}
		return seen;
	});
	const synonyms = $derived(focus ? byKey.get(focus)!.labels.slice(1) : []);
	const kept = $derived((data?.nodes ?? []).filter((n) => (around ? around.has(n.key) : showIsolated || linked.has(n.key))));
	const drawnNodes = $derived<DrawnNode[]>([
		...kept.map((n) => ({ id: n.key, label: termName(n), shape: shapeOf(n), added: isAdded(n) })),
		...synonyms.map((l) => ({ id: `synonym:${l.id}`, label: l.text, shape: 'synonym' as const, added: !l.shared }))
	]);
	const drawnEdges = $derived<DrawnEdge[]>([
		...edges.filter((e) => !around || (around.has(e.source) && around.has(e.target))),
		...synonyms.map((l) => ({ source: `synonym:${l.id}`, target: focus!, type: 'SAME_AS', directed: false }))
	]);

	function centreOn(key: string | null) {
		if (key && !byKey.has(key)) return; // a synonym
		const p = new SvelteURLSearchParams(page.url.searchParams);
		if (key) p.set('focus', key);
		else p.delete('focus');
		picked = null;
		query = '';
		goto(`/dictionary${p.size ? `?${p}` : ''}`, { keepFocus: true, noScroll: true });
	}

	// ---- Search: any word of a notion, without regard to accents ----
	let query = $state('');
	let active = $state(0);
	const index = $derived((data?.nodes ?? []).map((n) => ({ n, words: n.labels.map((l) => ({ text: l.text, plain: plain(l.text) })) })));
	const results = $derived.by(() => {
		const q = plain(query.trim());
		if (!q) return [];
		return index
			.flatMap(({ n, words }) => {
				const rank = (w: string) => (w === q ? 0 : w.startsWith(q) ? 1 : w.includes(q) ? 2 : 3);
				const best = words.reduce((a, b) => (rank(b.plain) < rank(a.plain) ? b : a), words[0]);
				return best && rank(best.plain) < 3 ? [{ n, word: best.text, rank: rank(best.plain) }] : [];
			})
			.sort((a, b) => a.rank - b.rank || a.word.localeCompare(b.word))
			.slice(0, 8);
	});
	$effect(() => {
		void query;
		active = 0;
	});
	function onSearchKey(e: KeyboardEvent) {
		if (e.key === 'Escape') query = '';
		if (!results.length) return;
		if (e.key === 'ArrowDown') active = (active + 1) % results.length;
		else if (e.key === 'ArrowUp') active = (active + results.length - 1) % results.length;
		else if (e.key === 'Enter') centreOn(results[active].n.key);
		else return;
		e.preventDefault();
	}

	let view = $state<ReturnType<typeof VocabularyGraph> | null>(null);
	const SHAPES: [VocabularyShape, 'dict.concept' | 'dict.place' | 'dict.action' | 'dict.synonym'][] = [
		['concept', 'dict.concept'], ['place', 'dict.place'], ['action', 'dict.action'], ['synonym', 'dict.synonym']
	];
	const kindOf = (n: VocabularyNode) => t(SHAPES.find(([s]) => s === shapeOf(n))![1]);
</script>

<svelte:head><title>{t('dict.title')} · Elenchi</title></svelte:head>

{#snippet notion(key: string)}
	{@const n = byKey.get(key)}
	{#if key === selected}<strong>{n ? termName(n) : key}</strong>
	{:else}<button class="link" onclick={() => centreOn(key)}>{n ? termName(n) : key}</button>{/if}
{/snippet}

<div class="screen">
	<aside class="side">
		<h1>{t('dict.title')}</h1>
		<p class="small muted">{debateTitle ? t('dict.introDebate', { d: debateTitle }) : t('dict.intro')}</p>
		{#if error}<p class="error" role="alert">{error}</p>{/if}

		<div class="find">
			<input type="text" role="combobox" autocomplete="off" aria-label={t('dict.search')} placeholder={t('dict.search')} aria-autocomplete="list"
				aria-expanded={results.length > 0} aria-controls="dict-results" aria-activedescendant={results.length ? `dict-r${active}` : undefined}
				bind:value={query} onkeydown={onSearchKey} />
			<ul id="dict-results" role="listbox" aria-label={t('dict.nodes')} class:open={results.length > 0}>
				{#each results as r, i (r.n.key)}
					<!-- The keyboard is handled by the field (aria-activedescendant). -->
					<!-- svelte-ignore a11y_click_events_have_key_events -->
					<li id={`dict-r${i}`} role="option" aria-selected={i === active} onclick={() => centreOn(r.n.key)}>
						{r.word}{#if r.word !== termName(r.n)}{' '}<span class="small muted">= {termName(r.n)}</span>{/if}
					</li>
				{/each}
			</ul>
			{#if query.trim() && data && !results.length}<p class="small muted" role="status">{t('dict.noMatch')}</p>{/if}
		</div>

		{#if focus}
			<div class="row">
				<button onclick={() => centreOn(null)}>← {t('dict.whole')}</button>
				<label class="inline small">{t('dict.distance')}
					<select bind:value={distance}>{#each [1, 2, 3] as n}<option value={n}>{t('dict.steps', { n })}</option>{/each}</select>
				</label>
			</div>
		{/if}

		{#if term}
			<section class="term" aria-live="polite">
				<p class="eyebrow">{kindOf(term)}{#if isAdded(term)}{' · '}{t('dict.added')}{/if}</p>
				<h2>{termName(term)}</h2>
				{#if term.definition}<p>{term.definition}</p>{/if}
				{#if term.labels.length > 1}<p class="small">{t('dict.synonyms')} : {term.labels.slice(1).map((l) => l.text).join(', ')}</p>{/if}
				{#if termEdges.length}
					<ul class="small">
						{#each termEdges as e (e.source + e.type + e.target)}
							<li>{@render notion(e.source)} {linkLabel(e.type)} {@render notion(e.target)}</li>
						{/each}
					</ul>
				{:else}<p class="small muted">{t('dict.noLinks')}</p>{/if}
				{#if selected !== focus}<button class="primary" onclick={() => centreOn(selected)}>{t('dict.centre')}</button>{/if}
			</section>
		{:else}
			<p class="small muted">{t('dict.hint')}</p>
		{/if}

		<fieldset>
			<legend>{t('dict.links')}</legend>
			{#each types as type (type)}
				{@const s = styles.get(type)!}
				<label class="inline small">
					<input type="checkbox" checked={!hidden.has(type)} onchange={() => (hidden.has(type) ? hidden.delete(type) : hidden.add(type))} />
					<span class="line" style:border-top={`3px ${s.line} var(${s.color})`}></span>{linkLabel(type)}
				</label>
			{/each}
			{#if !focus && data}
				<label class="inline small"><input type="checkbox" bind:checked={showIsolated} /> {t('dict.showIsolated', { n: isolated })}</label>
			{/if}
		</fieldset>

		<h2 class="legend-h">{t('dict.nodes')}</h2>
		<ul class="legend small">
			{#each SHAPES as [shape, label] (shape)}
				<li><svg viewBox="0 0 28 16" aria-hidden="true">
					{#if shape === 'place'}<path d="M7 1.5h14l6 6.5-6 6.5H7L1 8z" />
					{:else if shape === 'action'}<ellipse cx="14" cy="8" rx="13" ry="6.5" />
					{:else}<rect x="1" y="1.5" width="26" height="13" rx="3" class:dots={shape === 'synonym'} />{/if}
				</svg>{t(label)}</li>
			{/each}
			{#if debateId}<li><svg class="added" viewBox="0 0 28 16" aria-hidden="true"><rect x="1" y="1.5" width="26" height="13" rx="3" /><rect x="4" y="4.5" width="20" height="7" rx="1.5" /></svg>{t('dict.added')}</li>{/if}
		</ul>
		{#if data}<p class="small muted" role="status">{t('dict.shown', { n: kept.length })}</p>{/if}
	</aside>

	<div class="canvas">
		{#if data && drawnNodes.length}
			<VocabularyGraph bind:this={view} nodes={drawnNodes} edges={drawnEdges} {styles} centre={focus} {selected}
				onselect={(id) => (picked = id && byKey.has(id) ? id : null)} onopen={centreOn} />
			<div class="zoom" role="group" aria-label={t('graph.zoom')}>
				<button aria-label={t('graph.zoomIn')} title={t('graph.zoomIn')} onclick={() => view?.zoomBy(1.4)}>+</button>
				<button aria-label={t('graph.zoomOut')} title={t('graph.zoomOut')} onclick={() => view?.zoomBy(1 / 1.4)}>−</button>
				<button aria-label={t('graph.fit')} title={t('graph.fit')} onclick={() => view?.fit()}>⛶</button>
			</div>
		{:else if data}<p class="muted empty">{t('dict.empty')}</p>
		{:else if !error}<Skeleton variant="block" height="100%" />{/if}
	</div>
</div>

<style>
	.screen { position: fixed; inset: 61px 0 0; display: grid; grid-template-columns: 21rem minmax(0, 1fr); background: var(--paper); }
	.side { overflow-y: auto; padding: 1rem 1.1rem 2rem; background: var(--surface); border-right: 1px solid var(--rule); }
	.side > * + * { margin-top: .8rem; }
	.side h1 { font-size: 1.5rem; margin-bottom: 0; }
	.canvas { position: relative; min-height: 0; }
	.empty { display: grid; place-content: center; height: 100%; margin: 0; padding: 1rem; text-align: center; }

	.find { position: relative; }
	.find ul { display: none; position: absolute; z-index: 5; left: 0; right: 0; top: calc(100% + 4px); margin: 0; padding: .3rem; list-style: none;
		background: var(--surface); border: 1px solid var(--rule); border-radius: var(--radius); box-shadow: 0 8px 24px rgb(0 0 0 / .14); }
	.find ul.open { display: block; }
	.find li { padding: .35rem .5rem; border-radius: 4px; cursor: pointer; }
	.find li:hover, .find li[aria-selected='true'] { background: color-mix(in srgb, var(--accent) 12%, transparent); }
	.find p { margin: .4rem 0 0; }

	.row { justify-content: space-between; }
	.row label { margin: 0; white-space: nowrap; }
	.row select { width: auto; }

	.term { padding: .8rem; border: 1px solid var(--rule); border-radius: var(--radius); background: var(--paper); }
	.term h2 { margin-bottom: .3rem; }
	.term p { margin-bottom: .5rem; }
	.term ul { margin: 0 0 .7rem; padding: 0; list-style: none; }
	.term li { padding: .25rem 0; border-bottom: 1px solid var(--rule); }
	.eyebrow { margin: 0; font-size: .75rem; color: var(--ink-3); }
	.link { padding: 0; border: none; background: none; color: var(--accent); font-size: inherit; text-decoration: underline; }

	fieldset { margin: 0; padding: 0; border: none; }
	legend, .legend-h { padding: 0; margin-bottom: .35rem; font: 600 .875rem var(--sans); color: var(--ink-2); }
	fieldset label.inline { display: flex; margin: .25rem 0; }
	.line { width: 26px; flex: none; }
	.legend { display: grid; grid-template-columns: 1fr 1fr; gap: .35rem .8rem; margin-bottom: 0; padding: 0; list-style: none; }
	.legend li { display: flex; align-items: center; gap: .45rem; }
	.legend svg { width: 28px; height: 16px; flex: none; fill: none; stroke: var(--ink-3); stroke-width: 1.8; }
	.legend .dots { stroke-dasharray: 2 2; }
	.legend .added { stroke: var(--warn); }

	.zoom { position: absolute; right: 12px; bottom: 16px; z-index: 2; display: grid; gap: 4px; }
	.zoom button { width: 38px; height: 38px; padding: 0; font-size: 1.15rem; }

	@media (max-width: 760px) {
		.screen { grid-template-columns: 1fr; grid-template-rows: minmax(0, 1fr) minmax(0, 1fr); }
		.side { border-right: none; border-bottom: 1px solid var(--rule); }
	}
</style>
