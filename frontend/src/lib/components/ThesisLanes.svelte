<script lang="ts">
	// Two theses face to face on the map: each goes on from left to right, a step aims at what it answers,
	// and what a thesis says now is at its end. The other pairs are reduced to their steps.
	import { t } from '$lib/i18n.svelte';
	import { before, campOf, changes, colours, movesOf, pairs, type Move, type Pair } from '$lib/theses';
	import type { Thesis } from '$lib/types';

	let { theses, debateId, named = [], between = '' }: { theses: Thesis[]; debateId: string; named?: string[]; between?: string } = $props();

	const STEP = 118, WIDE = 200, END = 280, LEFT = 20; // between two steps, of a step, of the end
	const TOP = 214, LOW = 326; // where the lines of the two theses run
	const every = $derived(pairs(theses));
	const camps = (p: Pair) => p.map(campOf).sort((a, b) => named.indexOf(a) - named.indexOf(b) || a.localeCompare(b)).join(' / ');
	const met = $derived([...new Set(every.map(camps))].sort());
	let two = $derived(between); // only the theses of these two camps
	const all = $derived(met.includes(two) ? every.filter((p) => camps(p) === two) : every);
	const colour = $derived(colours(theses, named));
	const key = (p: Pair) => p[0].id + p[1].id;
	let chosen = $state('');
	const shown = $derived(all.find((p) => key(p) === chosen) ?? all[0]);
	const moves = $derived(shown ? movesOf(shown) : []);
	// The steps of one line do not overlap: the next one leaves room for the last.
	const places = $derived.by(() => {
		const free = [0, 0];
		let last = 0;
		return moves.map((m, i) => {
			const x = Math.max(i ? last + STEP : LEFT, free[m.lane]);
			last = x;
			free[m.lane] = x + WIDE + 16;
			return x;
		});
	});
	const end = $derived((places.at(-1) ?? 0) + WIDE + 40);

	function says(x: Thesis, m: Move) {
		if (!m.n) return { title: t('threads.start'), text: x.first };
		const step = x.steps[m.n - 1], was = before(x, m.n - 1), n = m.n;
		if (step.text === was) return { title: t('threads.unchanged', { n }), text: step.words.text };
		const added = changes(was, step.text).filter((p) => p.added); // words here and there would say nothing on their own
		return { title: t('threads.adds', { n }), text: added.length === 1 ? added[0].text.replace(/[,;:]$/, '') : step.text };
	}
	const link = (x: Thesis, n = 0) => `/debates/${debateId}?tab=arguments&thesis=${x.id}${n ? `#step-${n}` : ''}`;
	const answered = (m: Move, i: number) => moves.some((o) => o.to === i) || !shown[1 - m.lane].objections.some((o) => o.thesis === shown[m.lane].id && (o.step ?? 0) === m.n);
</script>

{#if shown}
	<div class="lanes">
		<h2>{t('threads.pairs')}</h2>
		<p class="dim">{t('threads.pairsHint')}</p>
		{#if met.length > 1}
			<div class="between" role="group" aria-label={t('camps.two')}>
				{#each ['', ...met] as m (m)}<button aria-pressed={m === (met.includes(two) ? two : '')} onclick={() => (two = m)}>{m || t('camps.every')}</button>{/each}
			</div>
			{#if two && !met.includes(two)}<p class="dim">{t('camps.apartYet', { x: two })}</p>{/if}
		{/if}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="scroll" tabindex="0" role="region" aria-label={t('threads.pairs')}>
			<div class="field" style="width: {end + END + LEFT}px">
				<svg width={end + END} height="540" aria-hidden="true">
					<defs>
						<marker id="met" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="9" markerHeight="9" orient="auto" markerUnits="userSpaceOnUse"><path d="M0 0 10 5 0 10z" /></marker>
						<marker id="waits" class="waits" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="9" markerHeight="9" orient="auto" markerUnits="userSpaceOnUse"><path d="M0 0 10 5 0 10z" /></marker>
					</defs>
					{#each shown as x, lane (x.id)}
						<path class="rail" style={colour(x)} d="M{places[moves.findIndex((m) => m.lane === lane)] + 20} {lane ? LOW : TOP}H{end + 20}" />
					{/each}
					{#each moves as m, i (i)}
						{#if m.to !== undefined && m.to >= 0}
							{@const x = places[i] + 30} {@const done = answered(m, i)}
							{@const to = Math.min(x, places[m.to] + WIDE - 24)}
							<path class="aim" class:waits={!done} d={m.lane ? `M${x} ${LOW - 4}L${to} ${TOP + 8}` : `M${x} ${TOP + 4}L${to} ${LOW - 8}`} marker-end="url(#{done ? 'met' : 'waits'})" />
						{/if}
					{/each}
				</svg>
				{#each moves as m, i (i)}
					{@const x = shown[m.lane]} {@const said = says(x, m)}
					<a class="box" class:low={m.lane} style="{colour(x)}; left: {places[i]}px; width: {WIDE}px" href={link(x, m.n + 1)} title={said.text}>
						<span>{said.title}{#if m.elsewhere}, {t('threads.elsewhere')}{/if}</span>
						<span class="text">{said.text}</span>
					</a>
				{/each}
				{#each shown as x, lane (x.id)}
					<a class="box end" class:low={lane} style="{colour(x)}; left: {end}px; width: {END}px" href={link(x)}>
						<span>{t(x.text === x.first ? 'threads.unmoved' : 'threads.now')}{#if campOf(x)}{' '}({campOf(x)}{x.person ? `, ${t('seat.aPerson')}` : ''}){/if}</span>
						<strong>{x.text}</strong>
						{#if x.objections.length}<span>{t('threads.waits', { n: x.objections.length })}</span>{/if}
					</a>
				{/each}
			</div>
		</div>
		{#if all.length > 1}
			<h3>{t('threads.others')}</h3>
			<ul>
				{#each all.filter((p) => p !== shown) as p (key(p))}
					<li><button onclick={() => (chosen = key(p))} aria-label={t('threads.pair', { a: p[0].text, b: p[1].text })}>
						{#each p as x (x.id)}
							<span class="mini"><span class="dots" style={colour(x)}>{#each { length: Math.min(8, x.steps.length + 1) } as _}<i></i>{/each}</span><span class="name">{x.text}</span></span>
						{/each}
					</button></li>
				{/each}
			</ul>
		{/if}
	</div>
{:else}
	<p class="none">{t('threads.alone')}</p>
{/if}

<style>
	.lanes { display: grid; gap: 10px; align-content: start; grid-auto-rows: max-content; height: 100%; overflow-y: auto; padding: 18px 20px; }
	h2, h3, p, ul { margin: 0; }
	h2 { font-size: 1.2rem; }
	h3 { margin-top: 8px; font-size: 1rem; }
	.dim { max-width: 56rem; color: var(--ink-3); }
	.none { padding: 24px; }
	.between { display: flex; flex-wrap: wrap; gap: 8px; }
	.between button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
	.scroll { overflow-x: auto; border: 1px solid var(--rule); border-radius: 12px; }
	.field { position: relative; height: 540px; }
	svg { position: absolute; inset: 0; }
	path { fill: none; }
	marker path { fill: var(--ink-3); }
	marker.waits path { fill: var(--attack); }
	.rail { stroke: var(--camp); stroke-width: 8; }
	.aim { stroke: var(--ink-3); stroke-width: 2; }
	.aim.waits { stroke: var(--attack); stroke-dasharray: 6 5; }
	.box { position: absolute; bottom: calc(540px - 218px); display: grid; gap: 2px; padding: 9px 12px; border-radius: 10px; background: var(--camp); color: var(--claim-ink); font-size: .88rem; line-height: 1.35; text-decoration: none; overflow-wrap: anywhere; }
	.box.low { top: 322px; bottom: auto; }
	.box:hover { outline: 2px solid var(--ink); outline-offset: 1px; }
	.text { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 6; line-clamp: 6; overflow: hidden; font-weight: 600; }
	.end { outline: 2px solid var(--ink); }
	ul { display: grid; gap: 8px; padding: 0; list-style: none; }
	li button { display: grid; gap: 6px; width: 100%; padding: 10px 14px; border-color: var(--rule); background: none; font-size: .95rem; text-align: left; }
	.mini { display: flex; align-items: center; gap: 12px; min-width: 0; }
	.name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.dots { flex: none; display: flex; gap: 5px; width: 8.5rem; }
	i { width: 13px; height: 13px; border-radius: 50%; background: var(--camp); }
	@media (max-width: 760px) {
		.lanes { padding: 14px 12px; }
		.mini { display: grid; gap: 4px; }
		.name { white-space: normal; }
	}
</style>
