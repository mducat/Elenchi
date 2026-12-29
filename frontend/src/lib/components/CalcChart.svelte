<script lang="ts" module>
	export interface Curve { name: string; points: { year: number; value: number }[] | null; colour: string; dashed?: boolean }
</script>

<script lang="ts">
	// What each version of a calculation comes to, year after year, against the goal. The selected one is thicker, and on top.
	import { isShare, number, short } from '$lib/calcView';
	import { t } from '$lib/i18n.svelte';
	import type { CalcModel } from '$lib/types';

	let { curves, selected, model }: { curves: Curve[]; selected: number; model: CalcModel } = $props();

	let width = $state(700);
	const height = 290;
	const all = $derived([...curves.flatMap((c) => c.points?.map((p) => p.value) ?? []), model.outcome.goal]);

	/** About five round numbers that hold every curve. */
	const ticks = $derived.by(() => {
		let [low, high] = [Math.min(0, ...all), Math.max(0, ...all)];
		if (Math.min(...all) > high / 2) low = Math.min(...all); // far from nothing: the curves would all lie on one another
		if (low === high) high = low + 1;
		const rough = (high - low) / 5;
		const ten = 10 ** Math.floor(Math.log10(rough));
		const step = ten * ([1, 2, 5, 10].find((k) => k * ten >= rough) ?? 10);
		const from = Math.floor(low / step);
		return Array.from({ length: Math.ceil(high / step) - from + 1 }, (_, i) => (from + i) * step);
	});
	const label = (v: number) => (isShare(model.outcome.unit) ? `${number(v * 100)}\u00a0%` : short(v));
	const pad = $derived({ left: 16 + 8 * Math.max(4, ...ticks.map((v) => label(v).length)), right: 14, top: 14, bottom: 26 });
	const [first, last] = $derived(model.years);
	const x = (year: number) => pad.left + ((year - first) / (last - first)) * (width - pad.left - pad.right);
	const y = (v: number) => pad.top + (1 - (v - ticks[0]) / (ticks[ticks.length - 1] - ticks[0])) * (height - pad.top - pad.bottom);
	const years = $derived([...new Set([first, model.outcome.year, last])]);
	const order = $derived(curves.map((c, i) => ({ ...c, i })).sort((a, b) => +(a.i === selected) - +(b.i === selected)));
	const goal = $derived(t(model.outcome.goal_direction === 'at_most' ? 'calc.goalMost' : 'calc.goalLeast', { x: label(model.outcome.goal) }));
</script>

<div bind:clientWidth={width}>
	<svg {width} {height} role="img" aria-label={t('calc.chart', { x: model.outcome.name, a: first, b: last })}>
		{#each ticks as v (v)}
			<line class="rule" x1={pad.left} x2={width - pad.right} y1={y(v)} y2={y(v)} />
			<text x={pad.left - 8} y={y(v) + 4} text-anchor="end">{label(v)}</text>
		{/each}
		{#each years as at (at)}
			<text x={x(at)} y={height - 6} text-anchor={at === first ? 'start' : at === last ? 'end' : 'middle'}>{at}</text>
		{/each}
		<line class="when" x1={x(model.outcome.year)} x2={x(model.outcome.year)} y1={pad.top} y2={height - pad.bottom} />
		<line class="goal" x1={pad.left} x2={width - pad.right} y1={y(model.outcome.goal)} y2={y(model.outcome.goal)} />
		{#each order as c (c.i)}
			{#if c.points}<path d={c.points.map((p, i) => `${i ? 'L' : 'M'}${x(p.year)} ${y(p.value)}`).join('')} stroke={c.colour} stroke-width={c.i === selected ? 4 : 2} stroke-dasharray={c.dashed ? '7 5' : undefined} />{/if}
		{/each}
		<text class="goal" x={pad.left + 8} y={y(model.outcome.goal) + (y(model.outcome.goal) < 34 ? 18 : -7)}>{goal}</text>
	</svg>
</div>

<style>
	div { min-width: 0; overflow: hidden; }
	svg { display: block; }
	text { font-size: 13px; fill: var(--ink-3); font-variant-numeric: tabular-nums; }
	.rule { stroke: var(--rule); }
	.when { stroke: var(--field); stroke-dasharray: 3 4; }
	line.goal { stroke: var(--attack); stroke-width: 2; }
	text.goal { fill: var(--attack); font-weight: 600; paint-order: stroke; stroke: var(--surface); stroke-width: 4px; }
	path { fill: none; stroke-linejoin: round; }
</style>
