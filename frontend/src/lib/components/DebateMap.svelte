<script lang="ts">
	// The whole debate on one map: the points most discussed are written out, the others are dots.
	// Choosing a point writes out the way to it and what bears on it.
	import { untrack } from 'svelte';
	import { fade } from 'svelte/transition';
	import { inOrder, isObjection, typeOf, type Point } from '$lib/argumentTree';
	import { drawMap, type MapItem } from '$lib/argumentMap';
	import { t, tOr } from '$lib/i18n.svelte';
	import { tint } from '$lib/typeColours.svelte';

	let { theses, statuses, current, lit, news, onpick, onmenu }: {
		theses: Point[];
		/** What holds for now, by statement. */
		statuses: Record<string, string>;
		current: Point | null;
		/** The points looked for, when only some are. */
		lit: ((p: Point) => boolean) | null;
		/** What just changed in the debate, by the first version of each claim. */
		news: Map<string, 'added' | 'changed'>;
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
		return [{ key: to.point.key, near: !!to.box, against: isObjection(to.point), off: off(to),
			d: course(areaOf(to), areaOf(from)) }];
	}).sort((a, b) => Number(a.near) - Number(b.near)));
	/** Of a point on the map: its top left corner, and its size. */
	interface Area { x: number; y: number; w: number; h: number }
	function areaOf(i: MapItem): Area {
		const h = i.box ? i.box.height : drawing!.dot;
		return { x: i.x, y: i.y - h / 2, w: i.box ? boxWidth : drawing!.dot, h };
	}
	function course(to: Area, from: Area): string {
		const a = to.x - 2, b = from.x + from.w + 3, bend = Math.min(46, (a - b) / 2);
		const y = to.y + to.h / 2, end = from.y + from.h / 2;
		return `M${a} ${y}C${a - bend} ${y} ${b + bend} ${end} ${b} ${end}`;
	}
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
	/** A folded point also tells what changed under it. */
	const newsOf = (i: MapItem) =>
		news.size ? (news.get(i.point.first) ?? (i.folded && inOrder(i.point.children).some((c) => news.has(c.first)) ? 'changed' : undefined)) : undefined;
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

	// ---- What stays in sight, and how the points get there. The drawing is replaced at once; each
	// point then glides from where it was seen, so that the reader can follow it.
	const still = matchMedia('(prefers-reduced-motion: reduce)');
	const GLIDE = { duration: 450, easing: 'cubic-bezier(.3, 0, .1, 1)', fill: 'backwards' } as const;
	/** Where the points were seen in the frame, by key, just before the drawing changed. */
	let before = new Map<string, Area>();
	let last: { theses: Point[]; current: string; lit: unknown; items: Map<string, MapItem>; news: unknown } | undefined;
	let movedAt = -Infinity;
	let newsAt = -Infinity;
	let running: Animation[] = [];

	$effect.pre(() => {
		void drawing;
		untrack(() => {
			before = new Map();
			if (!canvas || !frame) return;
			const at = frame.getBoundingClientRect();
			for (const el of canvas.querySelectorAll<HTMLElement>('button')) {
				const r = el.getBoundingClientRect();
				before.set(el.dataset.key!, { x: r.left - at.left, y: r.top - at.top, w: r.width, h: r.height });
			}
		});
	});
	$effect(() => {
		if (!drawing || !frame) return;
		untrack(() => {
			const now = performance.now();
			const key = current?.key ?? '';
			// The width also changes when the card of the chosen point opens: part of the same move.
			if (last && (last.theses !== theses || last.current !== key || last.lit !== lit)) movedAt = now;
			if (last && last.news !== news && news.size) newsAt = now;
			pointed = null;
			keepInSight(key);
			for (const a of running) a.cancel();
			running = [];
			if (now - movedAt < GLIDE.duration && !still.matches) glide(now - newsAt < GLIDE.duration);
			last = { theses, current: key, lit, items, news };
		});
	});

	function keepInSight(key: string) {
		const f = frame!;
		const chosen = items.get(key);
		const changed = !!last && last.theses !== theses;
		if (chosen && !(changed && last!.current === key && before.has(key))) {
			// What bears on it matters as much as what it bears on.
			const right = chosen.x + boxWidth + 20 + (chosen.point.children.length && wide > 2 * boxWidth ? boxWidth + 80 : 0);
			const left = Math.min(Math.max(f.scrollLeft, right - wide), chosen.x - 16);
			return f.scrollTo({ left, top: chosen.y - high / 2 });
		}
		// Without a choice, the top of the map.
		if (!chosen && (!last || last.current || last.lit !== lit)) return f.scrollTo({ left: 0, top: 0 });
		if (!changed) return;
		// The debate changed under the reader's eyes: what they were looking at stays where it is.
		const middle = (a: Area) => Math.hypot(a.x + a.w / 2 - wide / 2, a.y + a.h / 2 - high / 2);
		const anchor = chosen ?? [...items.values()].filter((i) => before.has(i.point.key))
			.sort((a, b) => middle(before.get(a.point.key)!) - middle(before.get(b.point.key)!))[0];
		if (anchor) {
			const was = before.get(anchor.point.key)!, is = areaOf(anchor);
			f.scrollTo({ left: is.x - was.x, top: is.y - was.y });
		}
		// Unless what changed is out of sight.
		const told = chosen ? [] : [...items.values()].filter(newsOf);
		if (told.length && !told.some((i) => inSight(seen(areaOf(i))))) f.scrollTo({ left: told[0].x - wide / 3, top: told[0].y - high / 2 });
	}
	const seen = (a: Area): Area => ({ ...a, x: a.x - frame!.scrollLeft, y: a.y - frame!.scrollTop });
	const inSight = (a: Area) => a.x < wide && a.x + a.w > 0 && a.y < high && a.y + a.h > 0;

	function glide(told: boolean) {
		const dot = drawing!.dot;
		// A claim can have changed places in the debate.
		const places = new Map([...last!.items.values()].filter((i) => !i.point.elsewhere).map((i) => [i.point.first, i.point.key]));
		const isAdded = (i: MapItem) => told && newsOf(i) === 'added';
		/** Where a point comes from: itself, or the point it was folded under. */
		const origin = (i: MapItem): Area | undefined => {
			const own = !isAdded(i) && (before.get(i.point.key) ?? (i.point.elsewhere ? undefined : before.get(places.get(i.point.first) ?? '')));
			if (own) return own;
			for (let p = i.point.parent; p; p = p.parent) {
				const a = before.get(p.key);
				if (a) return { x: a.x + a.w - dot, y: a.y + a.h / 2 - dot / 2, w: dot, h: dot };
			}
		};
		const run = (el: Element, frames: Keyframe[], options: KeyframeAnimationOptions = GLIDE) => running.push(el.animate(frames, options));
		for (const el of canvas!.querySelectorAll<HTMLElement>('button')) {
			const i = items.get(el.dataset.key!);
			if (!i) continue;
			const from = origin(i), to = seen(areaOf(i)), enters = !before.has(i.point.key);
			if (!inSight(to) && !(from && inSight(from))) continue;
			// A new point comes last, at the end of its line.
			if (isAdded(i) || !from) {
				run(el, [{ offset: 0, opacity: 0, transform: 'scale(.3)' }, { offset: 0.6, transform: 'scale(1.12)' }], { ...GLIDE, delay: isAdded(i) ? 350 : 0 });
				continue;
			}
			const frames: Keyframe[] = [{ offset: 0, transform: `translate(${from.x - to.x}px, ${from.y - to.y}px)` }];
			if (enters) frames[0].opacity = 0;
			if (Math.abs(from.w - to.w) > 1 || Math.abs(from.h - to.h) > 1) {
				Object.assign(frames[0], { width: `${from.w}px`, height: `${from.h}px`, borderRadius: '10px' });
				if (!i.box) frames.push({ offset: 1, borderRadius: '10px' });
				if (i.box && from.w < to.w) run(el.firstElementChild!, [{ offset: 0, opacity: 0 }, { offset: 0.4, opacity: 0 }]);
			}
			run(el, frames);
		}
		// Safari cannot bend a line: it shows up in its new place.
		const bends = CSS.supports('d', 'path("M0 0")');
		for (const el of canvas!.querySelectorAll<SVGPathElement>('path[data-to]')) {
			const i = items.get(el.dataset.to!)!, up = items.get(i.point.parent!.key)!;
			const a = origin(i), b = origin(up);
			const start: Keyframe = { offset: 0 };
			if (!before.has(i.point.key) || !bends) start.opacity = 0;
			if (bends && a && b) start.d = `path("${course(unseen(a), unseen(b))}")`;
			run(el, [start]);
		}
	}
	const unseen = (a: Area): Area => ({ ...a, x: a.x + frame!.scrollLeft, y: a.y + frame!.scrollTop });
</script>

<div class="frame" bind:this={frame} bind:clientWidth={wide} bind:clientHeight={high}>
	{#if drawing}
		<!-- Choosing a point fetches what its card says: the point itself has nothing to wait for. -->
		<!-- svelte-ignore a11y_click_events_have_key_events -->
		<div class="map" data-no-busy bind:this={canvas} role="tree" tabindex="-1" aria-label={t('graphView.aria')} style:width={`${drawing.width}px`} style:height={`${drawing.height}px`}
			onclick={click} oncontextmenu={menu} onkeydown={move}
			onpointermove={(e) => e.pointerType === 'mouse' && (pointed = closest(e, 14)?.key ?? null)} onpointerleave={() => (pointed = null)}>
			<svg width={drawing.width} height={drawing.height} aria-hidden="true">
				<defs><marker id="map-tip" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="8" markerHeight="8" orient="auto" markerUnits="userSpaceOnUse"><path class="tip" d="M0 0 10 5 0 10z" /></marker></defs>
				{#each lines as l (l.key)}<path data-to={l.key} d={l.d} class:near={l.near} class:against={l.against} class:off={l.off} marker-end={l.near ? 'url(#map-tip)' : undefined} />{/each}
			</svg>
			{#each drawing.items as i (i.point.key)}
				{@const p = i.point}
				{@const thesis = !p.parent}
				{@const at = areaOf(i)}
				{@const told = newsOf(i)}
				<button out:fade={{ duration: still.matches ? 0 : 150 }} role="treeitem" data-key={p.key} tabindex={p.key === stop ? 0 : -1}
					class:box={i.box} class:dot={!i.box} class:thesis class:square={isObjection(p)} class:hollow={fails(p) || p.elsewhere} class:pending={p.pending} class:folded={i.folded && !i.box}
					class:current={p.key === current?.key} class:pointed={p.key === pointed && !i.box} class:off={off(i)} class:added={told === 'added'} class:changed={told === 'changed'}
					style={tint(typeOf(p))} style:left={`${at.x}px`} style:top={`${at.y}px`} style:width={`${at.w}px`} style:height={`${at.h}px`}
					aria-level={p.depth + 1} aria-setsize={siblings(p).length} aria-posinset={siblings(p).indexOf(p) + 1}
					aria-selected={p.key === current?.key} aria-expanded={p.children.length ? !i.folded : undefined}
					aria-label={`${role(p)} : ${p.text}${about(p) ? ` (${about(p)})` : ''}`}
					onfocus={(e) => { focused = p.key; if (e.currentTarget.matches(':focus-visible')) pointed = p.key; }} onblur={() => (pointed = null)}>
					{#if i.box}
						<span class="in" style:width={`${boxWidth}px`}>
							<span class="text" style:-webkit-line-clamp={i.box.lines} style:line-clamp={i.box.lines}>{p.text}</span>
							<small>{about(p)}</small>
						</span>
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
	.map { position: relative; min-width: 100%; overflow: clip; }
	svg { position: absolute; inset: 0; }
	path { fill: none; stroke: color-mix(in srgb, var(--field) 80%, transparent); stroke-width: 1; transition: stroke .3s, opacity .3s; }
	path.against { stroke: var(--attack); stroke-dasharray: 3 3; }
	path.near { stroke: var(--ink); stroke-width: 2; }
	path.near.against { stroke-dasharray: 6 5; }
	path.off { opacity: .2; }
	.tip { fill: var(--ink); stroke: none; }

	button { position: absolute; padding: 0; color: var(--t-ink); transition: opacity .2s; }
	button:focus-visible { z-index: 1; }
	/* The text keeps its width while the box opens. */
	.in { position: absolute; top: 0; left: 0; padding: 8px 13px; margin: -1.5px; border: 1.5px solid transparent; }
	.box { display: block; overflow: hidden; border: 1.5px solid transparent; border-radius: 10px; background: var(--t); font-size: 14px; line-height: 19px; text-align: left; }
	.text { display: -webkit-box; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; }
	.box small { display: block; min-height: 19px; font-size: 13px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.box.thesis { border-color: var(--ink); background: var(--surface); color: var(--ink); font-weight: 700; }
	.box.thesis small { font-weight: 400; }
	.box.current { z-index: 1; border: 3px solid var(--ink); }
	.box.current .in { margin: -3px; }
	.box:hover { border-color: var(--ink); }
	.box.off { opacity: .45; }

	.dot { border: 1.5px solid color-mix(in srgb, var(--t) 45%, var(--ink)); border-radius: 50%; background: var(--t); }
	.dot.square { border-radius: 25%; }
	.dot.hollow { background: var(--surface); }
	.dot.pending { border-style: dashed; }
	.dot.off { opacity: .2; }
	.dot.pointed { outline: 2px solid var(--ink); outline-offset: 2px; cursor: pointer; }
	.dot.folded { border: 2.5px solid; border-color: var(--ink); }

	/* What was just added or changed calls for a look, once everything is in place. */
	.added, .changed { z-index: 1; transition: opacity .2s, background-color .5s; animation: call 1s ease-out .5s 3; }
	.changed { animation-iteration-count: 2; }
	@keyframes call { from { outline: 3px solid var(--accent); outline-offset: 0; } to { outline: 3px solid transparent; outline-offset: 12px; } }

	.bubble {
		position: absolute; z-index: 2; pointer-events: none; padding: 10px 14px; border-radius: 10px;
		background: var(--ink); color: var(--paper); font-size: .95rem; line-height: 1.35;
	}
	.bubble strong, .bubble small { display: block; font-size: .82rem; font-weight: 600; opacity: .85; }
	.bubble strong::first-letter { text-transform: uppercase; }
	.bubble small { margin-top: 4px; font-weight: 400; }
	@media (prefers-reduced-motion: reduce) {
		button, path { transition: none; }
		.added, .changed { animation: none; outline: 3px solid var(--accent); outline-offset: 2px; }
	}
</style>
