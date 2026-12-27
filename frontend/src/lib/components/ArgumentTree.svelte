<script lang="ts">
	// The points of a debate as trees, the theses on the left. One dot per point: its text
	// shows next to it, and choosing it opens it in the step-by-step reading.
	import { isObjection, lookOf, openPoints, pathTo, placePoints, typeOf, type Placed, type Point } from '$lib/argumentTree';
	import { t } from '$lib/i18n.svelte';
	import { lookName } from '$lib/typeColours.svelte';
	import PointDot from './PointDot.svelte';

	let { theses, loose, current, read, onpick }: {
		theses: Point[];
		/** Linked to nothing: side by side under the trees. */
		loose: Point[];
		current: Point; read: { has(id: string): boolean };
		onpick: (p: Point) => void;
	} = $props();

	const ROWS = 26; // beyond that, branches fold until the reader gets there
	const ROW = 30;
	const PAD = 18;

	const way = $derived(new Set(pathTo(current).map((p) => p.key)));
	const drawing = $derived(placePoints(theses, openPoints(theses, current, ROWS), way));
	let width = $state(0);
	const depth = $derived(Math.max(1, ...drawing.placed.map((d) => d.point.depth)));
	const step = $derived(Math.min(104, (width - 2 * PAD - 18) / depth));

	// ---- One dot per point, at x and y.
	interface Dot extends Placed { x: number; y: number }
	let titleHeight = $state(30); // it takes two lines on a phone
	const inLine = $derived(Math.max(1, Math.floor((width - 2 * PAD) / 34) + 1));
	const looseRow = $derived(drawing.rows ? drawing.rows + (titleHeight + 12) / ROW : 0.7); // leaves room for its title
	const dots = $derived<Dot[]>([
		...drawing.placed.map((d) => ({ ...d, x: PAD + d.point.depth * step, y: PAD + d.row * ROW })),
		...loose.map((point, i) => ({
			point, folded: 0, row: 0, x: PAD + (i % inLine) * 34, y: PAD + (looseRow + Math.floor(i / inLine) * 1.1) * ROW
		}))
	]);

	const lines = $derived.by(() => {
		const at = new Map(dots.map((d) => [d.point.key, d]));
		return dots.flatMap((to) => {
			const from = to.point.parent && at.get(to.point.parent.key);
			if (!from) return [];
			const bend = step / 2;
			return [{
				key: to.point.key, on: way.has(to.point.key), dashed: isObjection(to.point),
				d: `M${from.x} ${from.y}C${from.x + bend} ${from.y} ${to.x - bend} ${to.y} ${to.x} ${to.y}`
			}];
		}).sort((a, b) => Number(a.on) - Number(b.on)); // the current way is drawn over the rest
	});

	const rests = $derived(dots.flatMap((d) => (d.rest ? [{ of: d.point, n: d.rest.n, x: d.x + step, y: PAD + d.rest.row * ROW }] : [])));
	const height = $derived(Math.max(0, ...[...dots, ...rests].map((d) => d.y)) + PAD);

	// ---- Reading a dot without opening it: under the pointer, or with the keyboard.
	let pointed = $state<string | null>(null);
	const shown = $derived(dots.find((d) => d.point.key === pointed));
	const bubble = $derived.by(() => {
		if (!shown) return null;
		const w = Math.min(300, width);
		const left = Math.max(0, Math.min(width - w, shown.x - w / 2));
		return shown.y < height / 2 ? { w, left, top: shown.y + 20 } : { w, left, bottom: height - shown.y + 20 };
	});
	const role = (p: Point) =>
		p.link ? t(p.assumed ? 'steps.assumed' : `steps.${p.link}`) + (p.link === 'supports' ? ` · ${lookName(typeOf(p))}` : '')
		: lookName(lookOf(p)) + (p.children.length || p.answer ? '' : `, ${t('steps.loose')}`);

	// ---- One tab stop; the arrows follow the drawing: right goes deeper, down to the next line.
	let box = $state<HTMLElement | null>(null);
	let focused = $state<string | null>(null);
	const stop = $derived(dots.some((d) => d.point.key === focused) ? focused : current.key);
	function move(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			pointed = null;
			return;
		}
		const list = dots.map((d) => d.point);
		const i = list.findIndex((p) => p.key === stop);
		const to =
			e.key === 'ArrowDown' ? list[i + 1]
			: e.key === 'ArrowUp' ? list[i - 1]
			: e.key === 'ArrowRight' ? list.find((p) => p.parent?.key === list[i].key)
			: e.key === 'ArrowLeft' ? (list[i].parent ?? undefined)
			: e.key === 'Home' ? list[0]
			: e.key === 'End' ? list[list.length - 1]
			: undefined;
		if (!to) return;
		e.preventDefault();
		box?.querySelector<HTMLElement>(`[data-key="${to.key}"]`)?.focus();
	}
	const siblings = (p: Point) => p.parent?.children ?? [...theses, ...loose];
</script>

<div class="tree" bind:clientWidth={width} style:height={`${height}px`}>
	{#if width}
		<svg {width} {height} aria-hidden="true">
			{#each lines as l (l.key)}<path d={l.d} class:on={l.on} class:dashed={l.dashed} />{/each}
		</svg>
		<div role="tree" tabindex="-1" aria-label={t('steps.tree')} bind:this={box} onkeydown={move} onpointerleave={() => (pointed = null)}>
			{#each dots as d (d.point.key)}
				{@const p = d.point}
				<button role="treeitem" data-key={p.key} tabindex={p.key === stop ? 0 : -1} class:elsewhere={p.elsewhere} style:left={`${d.x}px`} style:top={`${d.y}px`}
					aria-level={p.depth + 1} aria-setsize={siblings(p).length} aria-posinset={siblings(p).indexOf(p) + 1}
					aria-selected={p.key === current.key} aria-expanded={p.children.length ? !d.folded : undefined}
					aria-label={`${role(p)} : ${p.text}${read.has(p.id) ? '' : ` (${t('steps.unread')})`}`}
					onclick={() => { pointed = null; onpick(p); }}
					onpointerenter={(e) => e.pointerType === 'mouse' && (pointed = p.key)}
					onfocus={() => { focused = p.key; pointed = p.key; }} onblur={() => (pointed = null)}>
					<PointDot type={lookOf(p)} square={isObjection(p)} read={read.has(p.id)} current={p.key === current.key} />
					{#if d.folded}<span class="folded">+{d.folded}</span>{/if}
				</button>
			{/each}
		</div>
		{#each rests as r (r.of.key)}
			<button class="rest" style:left={`${r.x - 15}px`} style:top={`${r.y}px`} title={t('steps.restHint')} onclick={() => onpick(r.of)}>{t('summary.more', { n: r.n })}</button>
		{/each}
		{#if loose.length && drawing.rows}<p class="title" style:top={`${PAD + (drawing.rows - .1) * ROW}px`} bind:offsetHeight={titleHeight}>{t('map.other')} <span>{t('map.otherNote')}</span></p>{/if}
		{#if shown && bubble}
			<div class="bubble" aria-hidden="true" style:width={`${bubble.w}px`} style:left={`${bubble.left}px`}
				style:top={bubble.top === undefined ? undefined : `${bubble.top}px`} style:bottom={bubble.bottom === undefined ? undefined : `${bubble.bottom}px`}>
				<strong>{role(shown.point)}</strong>{shown.point.text}{#if shown.point.elsewhere}<small>{t('steps.elsewhere')}</small>{/if}
			</div>
		{/if}
	{/if}
</div>

<style>
	.tree { position: relative; }
	svg { position: absolute; inset: 0; overflow: visible; }
	path { fill: none; stroke: color-mix(in srgb, var(--field) 70%, transparent); stroke-width: 1.5; }
	path.dashed { stroke-dasharray: 5 4; }
	path.on { stroke: var(--ink); stroke-width: 3; }
	button {
		position: absolute; width: 30px; height: 30px; margin: -15px 0 0 -15px; padding: 0; border: none; background: none;
		display: grid; place-items: center; border-radius: 50%;
	}
	.rest { width: auto; margin-left: 0; padding: 0 6px; border-radius: 6px; font-size: .9rem; color: var(--accent); white-space: nowrap; text-decoration: underline; text-underline-offset: 3px; }
	button:hover :global(.dot) { outline: 2px solid var(--ink-3); outline-offset: 3px; }
	button[aria-selected='true']:hover :global(.dot) { outline: 2.5px solid var(--ink); }
	/* Developed at another place of the tree: a small sign towards it. */
	.elsewhere :global(.dot) { transform: scale(.65); }
	.title { position: absolute; left: 0; margin: 0; font-size: .92rem; font-weight: 600; }
	.title span { font-weight: 400; color: var(--ink-3); }
	.folded { position: absolute; left: 30px; font-size: .8rem; font-weight: 700; color: var(--ink-3); }
	.bubble {
		position: absolute; z-index: 2; pointer-events: none; padding: 10px 14px; border-radius: 10px;
		background: var(--ink); color: var(--paper); font-size: .95rem; line-height: 1.35;
	}
	.bubble strong { display: block; font-size: .8rem; font-weight: 600; opacity: .8; }
	.bubble strong::first-letter { text-transform: uppercase; }
	.bubble small { display: block; margin-top: 4px; font-size: .8rem; opacity: .8; }
</style>
