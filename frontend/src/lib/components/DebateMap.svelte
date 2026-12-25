<script lang="ts">
	// The whole debate on one map: the points most discussed are written out, the others are dots.
	// Choosing a point writes out the way to it and what bears on it.
	import { untrack } from 'svelte';
	import { inOrder, isObjection, typeOf, type Point } from '$lib/argumentTree';
	import { drawMap, type MapItem } from '$lib/argumentMap';
	import { t, tOr } from '$lib/i18n.svelte';
	import { tint } from '$lib/typeColours.svelte';

	let { theses, statuses, current, lit, onpick, onmenu }: {
		theses: Point[];
		/** What holds for now, by statement. */
		statuses: Record<string, string>;
		current: Point | null;
		/** The points looked for, when only some are. */
		lit: ((p: Point) => boolean) | null;
		onpick: (p: Point) => void;
		/** Right click, on a point or beside them. */
		onmenu: (p: Point | null, at: { x: number; y: number }) => void;
	} = $props();

	let frame = $state<HTMLElement | null>(null);
	let wide = $state(0);
	let high = $state(0);
	const boxWidth = $derived(wide < 700 ? 230 : 300);

	// ---- The lines a text takes, in the font of the boxes.
	const pen = document.createElement('canvas').getContext('2d')!;
	let fonts = $state(0);
	document.fonts.ready.then(() => fonts++);
	function linesOf(p: Point): number {
		void fonts;
		pen.font = `${p.parent ? 400 : 700} 14px ${getComputedStyle(document.body).fontFamily}`;
		const max = boxWidth - 30;
		let lines = 1, at = 0;
		const space = pen.measureText(' ').width;
		for (const word of p.text.split(/\s+/)) {
			const w = pen.measureText(word).width;
			if (at && at + space + w > max) {
				lines++;
				at = 0;
			}
			lines += Math.floor(w / max);
			at += (at ? space : 0) + (w % max);
		}
		return lines;
	}

	const drawing = $derived(wide ? drawMap(theses, { current, lit, linesOf, width: boxWidth, gap: wide < 700 ? 56 : 78, room: Math.max(480, high - 8), wide: Math.max(wide, 900) }) : null);
	const items = $derived(new Map(drawing?.items.map((i) => [i.point.key, i])));
	const lines = $derived.by(() => (drawing?.items ?? []).flatMap((to) => {
		const from = to.point.parent && items.get(to.point.parent.key);
		// One line for a row of points side by side.
		if (!from || !drawing || (!to.box && to.x > columnOf(to))) return [];
		const a = to.x - 2, b = from.x + (from.box ? boxWidth : drawing.dot) + 3, bend = Math.min(46, (a - b) / 2);
		return [{ key: to.point.key, near: !!to.box, against: isObjection(to.point), off: off(to),
			d: `M${a} ${to.y}C${a - bend} ${to.y} ${b + bend} ${from.y} ${b} ${from.y}` }];
	}).sort((a, b) => Number(a.near) - Number(b.near)));
	const columnX = $derived.by(() => {
		const out: number[] = [];
		for (const i of drawing?.items ?? []) out[i.point.depth] = Math.min(out[i.point.depth] ?? Infinity, i.x);
		return out;
	});
	function columnOf(i: MapItem) {
		return columnX[i.point.depth];
	}

	// ---- What a point says of itself.
	const fails = (p: Point) => statuses[p.id] === 'REJECTED';
	const type = (p: Point) => (typeOf(p) === 'objection' ? t('steps.objection') : typeOf(p) ? tOr(`scheme.${typeOf(p)}`, typeOf(p)) : '');
	/** Not looked for, and hides nothing that is. */
	const off = (i: MapItem) => !!lit && !lit(i.point) && !(i.folded && inOrder(i.point.children).some(lit));
	const stateOf = (p: Point) =>
		p.pending ? t('graph.toReview') : fails(p) ? t('graph.fails') : statuses[p.id] === 'UNDECIDED' ? t('mark.undecided') : '';
	function below(p: Point) {
		if (p.elsewhere) return t('steps.elsewhere');
		const objections = p.children.filter(isObjection).length;
		const reasons = p.children.filter((c) => c.link === 'supports').length;
		const out = [reasons && t('graph.reasons', { n: reasons }), objections && t('count.objections', { n: objections })].filter(Boolean).join(', ');
		return out || (isObjection(p) ? t('graph.unanswered') : '');
	}
	const about = (p: Point) => [stateOf(p), below(p), items.get(p.key)?.folded && !items.get(p.key)?.box ? t('graph.folded', { n: items.get(p.key)!.folded }) : ''].filter(Boolean).join(' · ');
	const role = (p: Point) => (p.link ? [t(`steps.${p.link}`), typeOf(p) === 'objection' ? '' : type(p)].filter(Boolean).join(' · ') : t(p.answer ? 'steps.possibleAnswer' : 'steps.thesis'));

	// ---- Dots are small: the closest one to the pointer is meant.
	let pointed = $state<string | null>(null);
	const shown = $derived(pointed ? items.get(pointed) : undefined);
	function closest(e: MouseEvent, reach: number): Point | null {
		const on = (e.target as Element).closest<HTMLElement>('[data-key]');
		if (on && items.get(on.dataset.key!)?.box) return items.get(on.dataset.key!)!.point;
		const at = canvas!.getBoundingClientRect(), x = e.clientX - at.left, y = e.clientY - at.top;
		let best: Point | null = null, distance = reach;
		for (const i of drawing!.items) {
			if (i.box) continue;
			const d = Math.hypot(i.x + drawing!.dot / 2 - x, i.y - y);
			if (d < distance) [best, distance] = [i.point, d];
		}
		return best;
	}
	let canvas = $state<HTMLElement | null>(null);
	function click(e: MouseEvent) {
		// From the keyboard, the button itself.
		const own = e.detail === 0 ? items.get((e.target as HTMLElement).closest<HTMLElement>('[data-key]')?.dataset.key ?? '')?.point : null;
		const p = own ?? closest(e, 22);
		if (p) onpick(p);
	}
	function menu(e: MouseEvent) {
		e.preventDefault();
		onmenu(closest(e, 16), { x: e.clientX, y: e.clientY });
	}
	const bubble = $derived.by(() => {
		if (!shown || shown.box || !drawing) return null;
		const w = 300, left = Math.max(4, Math.min(Math.max(drawing.width, wide) - w - 4, shown.x - w / 2));
		return { left, w, top: shown.y < 150 ? shown.y + 16 : undefined, bottom: shown.y < 150 ? undefined : drawing.height - shown.y + 16 };
	});

	// ---- One tab stop. The arrows follow the drawing: right goes to what bears on the point.
	let focused = $state<string | null>(null);
	const list = $derived(inOrder(theses).filter((p) => items.has(p.key)));
	const stop = $derived(focused && items.has(focused) ? focused : (current?.key ?? theses[0]?.key));
	const siblings = (p: Point) => p.parent?.children ?? theses;
	function move(e: KeyboardEvent) {
		if (e.key === 'Escape' && pointed) pointed = null;
		const i = list.findIndex((p) => p.key === stop);
		const to =
			e.key === 'ArrowDown' ? list[i + 1]
			: e.key === 'ArrowUp' ? list[i - 1]
			: e.key === 'ArrowRight' ? list.find((p) => p.parent?.key === list[i].key)
			: e.key === 'ArrowLeft' ? (list[i].parent ?? undefined)
			: e.key === 'Home' ? list[0]
			: e.key === 'End' ? list.at(-1)
			: undefined;
		if (!to) return;
		e.preventDefault();
		canvas?.querySelector<HTMLElement>(`[data-key="${CSS.escape(to.key)}"]`)?.focus();
	}

	// ---- The chosen point stays in sight. Without one, the top of the map.
	$effect(() => {
		void current?.key;
		if (!drawing || !frame) return;
		untrack(() => {
			pointed = null;
			const i = current && items.get(current.key);
			if (!i) return frame!.scrollTo({ left: 0, top: 0 });
			// What bears on it matters as much as what it bears on.
			const right = i.x + boxWidth + 20 + (current!.children.length && wide > 2 * boxWidth ? boxWidth + 80 : 0);
			const left = Math.min(Math.max(frame!.scrollLeft, right - wide), i.x - 16);
			frame!.scrollTo({ left, top: i.y - high / 2 });
		});
	});
</script>

<div class="frame" bind:this={frame} bind:clientWidth={wide} bind:clientHeight={high}>
	{#if drawing}
		<!-- svelte-ignore a11y_click_events_have_key_events -->
		<div class="map" bind:this={canvas} role="tree" tabindex="-1" aria-label={t('graphView.aria')} style:width={`${drawing.width}px`} style:height={`${drawing.height}px`}
			onclick={click} oncontextmenu={menu} onkeydown={move}
			onpointermove={(e) => e.pointerType === 'mouse' && (pointed = closest(e, 14)?.key ?? null)} onpointerleave={() => (pointed = null)}>
			<svg width={drawing.width} height={drawing.height} aria-hidden="true">
				<defs><marker id="map-tip" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="8" markerHeight="8" orient="auto" markerUnits="userSpaceOnUse"><path class="tip" d="M0 0 10 5 0 10z" /></marker></defs>
				{#key drawing}
					<g>{#each lines as l (l.key)}<path d={l.d} class:near={l.near} class:against={l.against} class:off={l.off} marker-end={l.near ? 'url(#map-tip)' : undefined} />{/each}</g>
				{/key}
			</svg>
			{#each drawing.items as i (i.point.key)}
				{@const p = i.point}
				{@const thesis = !p.parent}
				<button role="treeitem" data-key={p.key} tabindex={p.key === stop ? 0 : -1}
					class:box={i.box} class:dot={!i.box} class:thesis class:square={isObjection(p)} class:hollow={fails(p) || p.elsewhere} class:pending={p.pending} class:folded={i.folded && !i.box}
					class:current={p.key === current?.key} class:pointed={p.key === pointed && !i.box} class:off={off(i)}
					style={tint(typeOf(p))} style:left={`${i.x}px`} style:top={`${i.y - (i.box ? i.box.height : drawing.dot) / 2}px`}
					style:width={`${i.box ? boxWidth : drawing.dot}px`} style:height={`${i.box ? i.box.height : drawing.dot}px`}
					aria-level={p.depth + 1} aria-setsize={siblings(p).length} aria-posinset={siblings(p).indexOf(p) + 1}
					aria-selected={p.key === current?.key} aria-expanded={p.children.length ? !i.folded : undefined}
					aria-label={`${role(p)} : ${p.text}${about(p) ? ` (${about(p)})` : ''}`}
					onfocus={(e) => { focused = p.key; if (e.currentTarget.matches(':focus-visible')) pointed = p.key; }} onblur={() => (pointed = null)}>
					{#if i.box}
						<span class="text" style:-webkit-line-clamp={i.box.lines} style:line-clamp={i.box.lines}>{p.text}</span>
						<small>{about(p)}</small>
					{/if}
				</button>
			{/each}
			{#if shown && bubble}
				<div class="bubble" aria-hidden="true" style:width={`${bubble.w}px`} style:left={`${bubble.left}px`}
					style:top={bubble.top === undefined ? undefined : `${bubble.top}px`} style:bottom={bubble.bottom === undefined ? undefined : `${bubble.bottom}px`}>
					<strong>{role(shown.point)}</strong>{shown.point.text}{#if about(shown.point)}<small>{about(shown.point)}</small>{/if}
				</div>
			{/if}
		</div>
	{/if}
</div>

<style>
	.frame { width: 100%; height: 100%; overflow: auto; }
	.map { position: relative; min-width: 100%; }
	svg { position: absolute; inset: 0; }
	g { animation: in .25s ease-out; }
	@keyframes in { from { opacity: 0; } }
	path { fill: none; stroke: color-mix(in srgb, var(--field) 80%, transparent); stroke-width: 1; }
	path.against { stroke: var(--attack); stroke-dasharray: 3 3; }
	path.near { stroke: var(--ink); stroke-width: 2; }
	path.near.against { stroke-dasharray: 6 5; }
	path.off { opacity: .2; }
	.tip { fill: var(--ink); stroke: none; }

	button { position: absolute; padding: 0; color: var(--t-ink); transition: opacity .2s; }
	button:focus-visible { z-index: 1; }
	.box { display: block; padding: 8px 13px; border: 1.5px solid transparent; border-radius: 10px; background: var(--t); font-size: 14px; line-height: 19px; text-align: left; }
	.text { display: -webkit-box; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; }
	.box small { display: block; min-height: 19px; font-size: 13px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.box.thesis { border-color: var(--ink); background: var(--surface); color: var(--ink); font-weight: 700; }
	.box.thesis small { font-weight: 400; }
	.box.current { border: 3px solid var(--ink); padding: 6.5px 11.5px; }
	.box:hover { border-color: var(--ink); }
	.box.off { opacity: .45; }

	.dot { border: 1.5px solid color-mix(in srgb, var(--t) 45%, var(--ink)); border-radius: 50%; background: var(--t); }
	.dot.square { border-radius: 25%; }
	.dot.hollow { background: var(--surface); }
	.dot.pending { border-style: dashed; }
	.dot.off { opacity: .2; }
	.dot.pointed { outline: 2px solid var(--ink); outline-offset: 2px; cursor: pointer; }
	.dot.folded { border: 2.5px solid; border-color: var(--ink); }

	.bubble {
		position: absolute; z-index: 2; pointer-events: none; padding: 10px 14px; border-radius: 10px;
		background: var(--ink); color: var(--paper); font-size: .95rem; line-height: 1.35;
	}
	.bubble strong, .bubble small { display: block; font-size: .82rem; font-weight: 600; opacity: .85; }
	.bubble strong::first-letter { text-transform: uppercase; }
	.bubble small { margin-top: 4px; font-weight: 400; }
	@media (prefers-reduced-motion: reduce) { g { animation: none; } button { transition: none; } }
</style>
