<script lang="ts" module>
	import cytoscape from 'cytoscape';
	import fcose from 'cytoscape-fcose';

	cytoscape.use(fcose);

	export type VocabularyShape = 'concept' | 'place' | 'action' | 'synonym';
	export interface DrawnNode { id: string; label: string; shape: VocabularyShape; added: boolean }
	export interface DrawnEdge { source: string; target: string; type: string; directed: boolean }
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import { t } from '$lib/i18n.svelte';
	import { MAX_ZOOM, MIN_ZOOM, cssVar, seeded, wheelZoom, zoomAt } from '$lib/canvas';
	import { linkLabel, type LinkStyle } from '$lib/vocabulary';

	let {
		nodes,
		edges,
		styles,
		centre = null,
		selected = null,
		onselect,
		onopen
	}: {
		nodes: DrawnNode[];
		edges: DrawnEdge[];
		styles: Map<string, LinkStyle>;
		/** The notion the view is built around, if any. */
		centre?: string | null;
		selected?: string | null;
		onselect?: (id: string | null) => void;
		/** Double-click on a node. */
		onopen?: (id: string) => void;
	} = $props();

	let container: HTMLDivElement;
	let cy: cytoscape.Core | null = null;

	const FONT = 16;
	// Told apart by shape, never by colour alone (§12.6).
	const SHAPE: Record<VocabularyShape, string> = { concept: 'round-rectangle', place: 'hexagon', action: 'ellipse', synonym: 'round-rectangle' };
	const PAD: Record<VocabularyShape, number> = { concept: 20, place: 44, action: 40, synonym: 12 };

	const measureCtx = document.createElement('canvas').getContext('2d');
	function textWidth(label: string) {
		if (!measureCtx) return label.length * FONT * 0.55;
		measureCtx.font = `600 ${FONT}px system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif`;
		return measureCtx.measureText(label).width;
	}

	function mark() {
		if (!cy) return;
		cy.elements().removeClass('faded').unselect();
		const n = selected ? cy.getElementById(selected) : cy.collection();
		if (n.empty()) return;
		n.select();
		if (selected === centre) return; // everything shown is already about it
		cy.elements().addClass('faded');
		n.closedNeighborhood().removeClass('faded');
	}

	/**
	 * The dictionary is many small groups: each is laid out on its own, then they are set in
	 * rows, the largest first, filling the shape of the window without overlapping.
	 */
	function arrange(instance: cytoscape.Core) {
		const GAP = 45;
		const groups = instance.elements().components().map((group) => {
			if (group.nodes().length > 1) {
				group.layout({
					name: 'fcose', quality: 'proof', randomize: true, animate: false, fit: false, nodeDimensionsIncludeLabels: true,
					idealEdgeLength: () => 110, nodeRepulsion: () => 9000, nodeSeparation: 60, gravity: 0.3
				} as any).run();
			}
			return { group, box: group.boundingBox() };
		});
		groups.sort((a, b) => b.box.h - a.box.h || b.box.w - a.box.w);
		const area = groups.reduce((sum, { box }) => sum + (box.w + GAP) * (box.h + GAP), 0);
		const ratio = container.clientWidth / Math.max(1, container.clientHeight);
		const width = Math.max(groups[0]?.box.w ?? 0, Math.sqrt(area * ratio) * 1.05);
		let x = 0, y = 0, row = 0;
		for (const { group, box } of groups) {
			if (x > 0 && x + box.w > width) {
				x = 0;
				y += row + GAP;
				row = 0;
			}
			group.nodes().shift({ x: x - box.x1, y: y - box.y1 });
			x += box.w + GAP;
			row = Math.max(row, box.h);
		}
	}

	$effect(() => {
		const instance = cytoscape({
			container,
			elements: [
				...nodes.map((n) => ({ data: { id: n.id, label: n.label, shape: n.shape, w: textWidth(n.label) + PAD[n.shape] },
					classes: `${n.shape}${n.added ? ' added' : ''}${n.id === centre ? ' centre' : ''}` })),
				...edges.map((e, i) => {
					const s = styles.get(e.type);
					return { data: { id: `e${i}`, source: e.source, target: e.target, label: linkLabel(e.type), color: cssVar(s?.color ?? '--ink-3'),
						line: s?.line ?? 'solid', arrow: e.directed ? 'triangle' : 'none' } };
				})
			],
			style: [
				{ selector: 'node', style: {
					shape: (el: any) => SHAPE[el.data('shape') as VocabularyShape], label: 'data(label)', width: 'data(w)', height: 36,
					'font-size': FONT, 'text-valign': 'center', 'text-halign': 'center', color: cssVar('--ink'),
					'background-color': cssVar('--surface'), 'border-width': 2, 'border-color': cssVar('--ink-3')
				} },
				{ selector: 'node.synonym', style: { height: 28, 'font-size': FONT * 0.85, 'border-style': 'dotted', 'background-color': cssVar('--paper'), color: cssVar('--ink-2') } },
				{ selector: 'node.added', style: { 'border-style': 'double', 'border-width': 5, 'border-color': cssVar('--warn') } },
				{ selector: 'node.centre', style: { 'background-color': cssVar('--accent'), color: cssVar('--accent-ink'), 'font-weight': 'bold' } },
				{ selector: 'node:selected', style: { 'border-color': cssVar('--accent'), 'border-width': 5 } },
				{ selector: 'edge', style: {
					width: 2, 'curve-style': 'bezier', 'line-color': 'data(color)', 'target-arrow-color': 'data(color)', 'line-style': 'data(line)' as any,
					'target-arrow-shape': 'data(arrow)' as any, 'arrow-scale': 1.2, label: 'data(label)', 'font-size': 11, 'min-zoomed-font-size': 7,
					color: cssVar('--ink-2'), 'text-background-color': cssVar('--paper'), 'text-background-opacity': 1, 'text-background-padding': '2px',
					'text-rotation': 'autorotate'
				} },
				{ selector: '.faded', style: { opacity: 0.2 } }
			] as any,
			minZoom: MIN_ZOOM,
			maxZoom: MAX_ZOOM,
			userZoomingEnabled: false,
			boxSelectionEnabled: false
		});
		cy = instance;
		instance.on('tap', (ev: any) => onselect?.(ev.target === instance || !ev.target.isNode?.() ? null : ev.target.id()));
		instance.on('dbltap', 'node', (ev: any) => onopen?.(ev.target.id()));
		instance.on('mouseover', 'node', () => (container.style.cursor = 'pointer'));
		instance.on('mouseout', 'node', () => (container.style.cursor = ''));
		seeded(() => arrange(instance));
		instance.fit(undefined, 40);
		if (instance.zoom() > 1.4) {
			instance.zoom(1.4);
			instance.center();
		}
		const stopWheel = wheelZoom(instance, container, () => 1.5);
		untrack(mark);
		return () => {
			stopWheel();
			instance.destroy();
			if (cy === instance) cy = null;
		};
	});
	$effect(() => {
		void selected;
		untrack(mark);
	});

	// ---- Imperative controls (use with bind:this) ----
	export function zoomBy(factor: number) {
		if (cy) zoomAt(cy, factor, container.clientWidth / 2, container.clientHeight / 2);
	}
	export function fit() {
		cy?.fit(undefined, 40);
	}
</script>

<div class="graph" bind:this={container} role="img" aria-label={t('dict.aria')}></div>

<style>
	.graph { width: 100%; height: 100%; background: var(--paper); touch-action: none; }
</style>
