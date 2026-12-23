<script lang="ts" module>
	import cytoscape from 'cytoscape';
	import fcose from 'cytoscape-fcose';

	cytoscape.use(fcose);

	/**
	 * elk: layered (ELK), arranged to minimise edge crossings — the thesis at the top, what
	 *      supports or attacks it below.
	 * fcose: compact force-directed; related nodes pulled close together.
	 * breadthfirst: simple tree layers. concentric: rings by connectedness.
	 */
	export type LayoutName = 'elk' | 'fcose' | 'breadthfirst' | 'concentric';
	export const LAYOUT_NAMES: LayoutName[] = ['elk', 'fcose', 'breadthfirst', 'concentric'];
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import type { Graph, GraphNode } from '$lib/types';
	import { nodeTypeIcon, statusIcon, iconUri, type IconName } from '$lib/graphIcons';
	import { t, tOr, statusLabel } from '$lib/i18n.svelte';

	let {
		graph,
		fontSize = 16,
		zoomSpeed = 1.5,
		layout = 'elk',
		edgeLabels = true,
		height = '560px',
		bare = false,
		onselect,
		onopen,
		oncontext,
		onplaced
	}: {
		graph: Graph;
		/** Node label size in px at zoom 1. */
		fontSize?: number;
		/** Wheel/trackpad zoom speed multiplier (1 = moderate, 3 = very fast). */
		zoomSpeed?: number;
		layout?: LayoutName;
		edgeLabels?: boolean;
		height?: string;
		/** Borderless, for full-screen use. */
		bare?: boolean;
		onselect?: (node: GraphNode | null) => void;
		/** Double-click on a node. */
		onopen?: (node: GraphNode) => void;
		/** Right-click (or long-press) on a node, or on empty space (node = null); viewport coordinates. */
		oncontext?: (node: GraphNode | null, at: { x: number; y: number }) => void;
		/** Called each time a layout has placed the nodes. */
		onplaced?: () => void;
	} = $props();

	let container: HTMLDivElement;
	let cy: cytoscape.Core | null = null;

	// Types are distinguished by shape AND text label, never by color alone (§12.6).
	const SHAPE: Record<string, string> = {
		STATEMENT: 'round-rectangle',
		INFERENCE: 'diamond',
		CRITICAL_QUESTION: 'ellipse',
		SOURCE: 'barrel'
	};
	// Extra room for shapes whose usable inner area is smaller than their bounding box.
	const SHAPE_PAD: Record<string, number> = { STATEMENT: 1, INFERENCE: 1.55, CRITICAL_QUESTION: 1.3, SOURCE: 1.1 };
	const REVIEW = new Set(['PROPOSED', 'VALIDATED', 'REJECTED']);
	const MIN_ZOOM = 0.08;
	const MAX_ZOOM = 5;

	// Kind and status are shown as icons above the text (see graphIcons.ts and the legend);
	// only a status without an icon is still written out.
	function labelOf(n: GraphNode): string {
		// Inference nodes are labelled with their scheme id: show its readable name.
		const raw = n.type === 'INFERENCE' ? tOr(`scheme.${n.label}`, n.label) : n.label;
		const text = raw.length > 160 ? raw.slice(0, 159) + '…' : raw;
		return text + (statusIcon(n.status) === undefined ? `\n(${statusLabel(n.status!)})` : '');
	}
	function iconsOf(n: GraphNode): IconName[] {
		return [nodeTypeIcon(n.type, n.kind), statusIcon(n.status)].filter((x): x is IconName => !!x);
	}

	// Measure wrapped labels so each node box fits its text at the chosen font size.
	const measureCtx = typeof document !== 'undefined' ? document.createElement('canvas').getContext('2d') : null;
	function measure(label: string, size: number, maxWidth: number) {
		if (!measureCtx) return { w: maxWidth, h: size * 3 };
		measureCtx.font = `${size}px system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif`;
		let lines = 0;
		let widest = 0;
		for (const para of label.split('\n')) {
			let line = '';
			for (const word of para.split(/\s+/)) {
				const next = line ? `${line} ${word}` : word;
				if (line && measureCtx.measureText(next).width > maxWidth) {
					widest = Math.max(widest, measureCtx.measureText(line).width);
					lines++;
					line = word;
				} else line = next;
			}
			widest = Math.max(widest, measureCtx.measureText(line).width);
			lines++;
		}
		return { w: Math.min(widest, maxWidth), h: lines * size * 1.25 };
	}

	function cssVar(name: string) {
		return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || '#888';
	}

	function applySizes() {
		if (!cy) return;
		const maxWidth = fontSize * 15;
		const pad = fontSize * 0.8;
		const icon = Math.round(fontSize * 1.2);
		const gap = Math.round(fontSize * 0.4);
		cy.batch(() => {
			cy!.nodes().forEach((n) => {
				const { w: tw, h: th } = measure(n.data('label'), fontSize, maxWidth);
				const icons: IconName[] = n.data('icons');
				// A row of icons centred above the text; icons and text centred together.
				const rowW = icons.length ? icons.length * icon + (icons.length - 1) * gap : 0;
				const rowH = icons.length ? icon + gap : 0;
				const k = SHAPE_PAD[n.data('type')] ?? 1;
				const w = (Math.max(tw, rowW) + 2 * pad) * k;
				const h = (th + rowH + 2 * pad) * k;
				const top = (h - (th + rowH)) / 2;
				const left = (w - rowW) / 2;
				n.data({
					w, h,
					ty: rowH / 2,
					bg: icons.map(iconUri),
					bx: icons.map((_, i) => `${left + i * (icon + gap)}px`),
					by: icons.map(() => `${top}px`),
					bs: icons.map(() => `${icon}px`)
				});
			});
		});
		(cy.style() as any)
			.selector('node')
			.style({ 'font-size': fontSize, 'text-max-width': `${maxWidth}px` })
			.selector('edge')
			.style({ 'font-size': Math.round(fontSize * 0.75), label: edgeLabels ? 'data(label)' : '' })
			.update();
	}

	// The ELK engine is large (~1.5 MB): loaded the first time the layout is used.
	let elkEngine: Promise<{ layout: (g: any) => Promise<any> }> | null = null;
	const loadElk = () => (elkEngine ??= import('elkjs/lib/elk.bundled.js').then((m: any) => new (m.default ?? m)()));
	let layoutRun = 0;
	// A fit requested by a run that a newer run superseded still has to happen.
	let fitPending = false;
	/** Hidden until the first layout has placed the nodes (ELK is asynchronous). */
	let placed = $state(false);

	async function runElk(instance: cytoscape.Core, fit: boolean, run: number) {
		const elk = await loadElk();
		const ids = new Set(instance.nodes().map((n) => n.id()));
		const res = await elk.layout({
			id: 'root',
			layoutOptions: {
				'elk.algorithm': 'layered',
				// Edges run premise → inference → conclusion and attacker → attacked:
				// pointing them up puts the debated thesis on top.
				'elk.direction': 'UP',
				'elk.edgeRouting': 'POLYLINE',
				'elk.spacing.nodeNode': String(Math.round(fontSize * 1.4)),
				'elk.layered.spacing.nodeNodeBetweenLayers': String(Math.round(fontSize * 3.2)),
				'elk.spacing.componentComponent': String(Math.round(fontSize * 4)),
				'elk.layered.crossingMinimization.strategy': 'LAYER_SWEEP',
				'elk.layered.crossingMinimization.greedySwitch.type': 'TWO_SIDED',
				'elk.layered.thoroughness': '40',
				// Short, straight links: the network-simplex placement minimises total edge length.
				'elk.layered.nodePlacement.strategy': 'NETWORK_SIMPLEX',
				'elk.layered.cycleBreaking.strategy': 'GREEDY',
				'elk.separateConnectedComponents': 'true',
				'elk.aspectRatio': String(Math.max(1, container.clientWidth / Math.max(1, container.clientHeight)))
			},
			children: instance.nodes().map((n) => ({ id: n.id(), width: n.outerWidth(), height: n.outerHeight() })),
			edges: instance
				.edges()
				.map((e) => ({ id: e.id(), sources: [e.source().id()], targets: [e.target().id()] }))
				.filter((e) => ids.has(e.sources[0]) && ids.has(e.targets[0]) && e.sources[0] !== e.targets[0])
		});
		if (run !== layoutRun || cy !== instance) return; // superseded or destroyed meanwhile
		const pos = new Map<string, { x: number; y: number }>();
		for (const c of res.children ?? []) pos.set(c.id, { x: c.x + c.width / 2, y: c.y + c.height / 2 });
		instance.nodes().positions((n: any) => pos.get(n.id()) ?? n.position());
		if (fit) instance.fit(undefined, 40);
	}

	/** Runs fn with a seeded Math.random, so force layouts come out the same each time. */
	function seeded<T>(fn: () => T): T {
		const real = Math.random;
		let s = 0x2f6b9a3d;
		Math.random = () => {
			s = (s + 0x6d2b79f5) | 0;
			let t = Math.imul(s ^ (s >>> 15), 1 | s);
			t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
			return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
		};
		try {
			return fn();
		} finally {
			Math.random = real;
		}
	}

	function runLayout(fit = true) {
		const instance = cy;
		if (!instance) return;
		const run = ++layoutRun;
		fit = fitPending = fit || fitPending;
		const common = { fit, padding: 40, animate: false, nodeDimensionsIncludeLabels: true };
		const done = () => {
			if (run !== layoutRun) return;
			placed = true;
			fitPending = false;
			onplaced?.();
		};
		if (layout === 'elk') {
			runElk(instance, fit, run)
				.catch(() => instance.layout({ name: 'breadthfirst', directed: true, ...common }).run())
				.finally(done);
			return;
		}
		const opts: Record<Exclude<LayoutName, 'elk'>, any> = {
			fcose: {
				name: 'fcose', quality: 'proof', randomize: true, ...common,
				idealEdgeLength: () => fontSize * 4,
				edgeElasticity: () => 0.55,
				nodeRepulsion: () => fontSize * fontSize * 60,
				nodeSeparation: fontSize * 3,
				gravity: 0.4, gravityRange: 2.5, numIter: 4000,
				packComponents: true, tile: true
			},
			breadthfirst: { name: 'breadthfirst', directed: true, spacingFactor: 1.1, avoidOverlap: true, ...common },
			concentric: { name: 'concentric', minNodeSpacing: fontSize * 2, ...common }
		};
		seeded(() => instance.layout(opts[layout]).run());
		done();
	}

	// (Re)build the graph when the data or the layout changes.
	$effect(() => {
		const g = graph;
		void layout;
		placed = false;
		const byId = new Map(g.nodes.map((n) => [n.id, n]));
		const instance = cytoscape({
			container,
			elements: [
				...g.nodes.map((n) => ({ data: { id: n.id, type: n.type, status: n.status ?? '', label: labelOf(n), icons: iconsOf(n), w: 120, h: 60, ty: 0, bg: [], bx: [], by: [], bs: [] } })),
				...g.edges.map((e) => {
					// Links of a reasoning carry its review state: pale while proposed; faint, dotted
					// and in the negative ("does not support") once rejected.
					const inf = e.type === 'HAS_PREMISE' ? byId.get(e.target) : e.type === 'HAS_CONCLUSION' ? byId.get(e.source) : undefined;
					const infStatus = inf?.status === 'RETRACTED' ? 'REJECTED' : inf?.status;
					const review = REVIEW.has(e.status ?? '') ? e.status : infStatus && REVIEW.has(infStatus) ? infStatus : '';
					const label = e.type === 'HAS_CONCLUSION' && infStatus === 'REJECTED' ? t('edge.notSupports') : tOr(`edge.${e.type}`, e.type);
					return {
						data: {
							id: e.id, source: e.source, target: e.target, type: e.type, review,
							// Review states are drawn (see the edge styles); other statuses (a source's role) stay written.
							label: label + (e.status && !REVIEW.has(e.status) ? ` · ${statusLabel(e.status)}` : '')
						}
					};
				})
			],
			style: [
				{
					selector: 'node',
					style: {
						shape: (el: any) => SHAPE[el.data('type')] ?? 'ellipse',
						label: 'data(label)',
						width: 'data(w)',
						height: 'data(h)',
						'text-wrap': 'wrap',
						'text-valign': 'center',
						'text-halign': 'center',
						'line-height': 1.25,
						color: cssVar('--ink'),
						'background-color': cssVar('--surface'),
						'border-width': 2,
						'border-color': cssVar('--ink-3'),
						'text-margin-y': 'data(ty)',
						// Kind / status icons (positions computed in applySizes).
						'background-image': (el: any) => (el.data('bg').length ? el.data('bg') : 'none'),
						'background-position-x': (el: any) => (el.data('bx').length ? el.data('bx') : '0px'),
						'background-position-y': (el: any) => (el.data('by').length ? el.data('by') : '0px'),
						'background-width': (el: any) => (el.data('bs').length ? el.data('bs') : 'auto'),
						'background-height': (el: any) => (el.data('bs').length ? el.data('bs') : 'auto'),
						'background-fit': 'none',
						'background-clip': 'none',
						'background-image-containment': 'over'
					}
				},
				{ selector: 'node[type = "INFERENCE"]', style: { 'border-color': cssVar('--accent'), 'border-width': 3 } },
				{ selector: 'node[type = "CRITICAL_QUESTION"]', style: { 'border-style': 'dashed' } },
				// A reasoning rejected in review stays visible (traceability) but recedes.
				{ selector: 'node[type = "INFERENCE"][status = "REJECTED"], node[type = "INFERENCE"][status = "RETRACTED"]',
					style: { 'border-style': 'dashed', 'border-color': cssVar('--ink-3'), opacity: 0.6 } },
				{ selector: 'node:selected', style: { 'border-color': cssVar('--accent'), 'border-width': 5 } },
				{
					selector: 'edge',
					style: {
						width: 2,
						'curve-style': 'bezier',
						'target-arrow-shape': 'triangle',
						'arrow-scale': 1.3,
						'line-color': cssVar('--ink-3'),
						'target-arrow-color': cssVar('--ink-3'),
						color: cssVar('--ink-2'),
						'text-background-color': cssVar('--paper'),
						'text-background-opacity': 1,
						'text-background-padding': '2px',
						'text-rotation': 'autorotate'
					}
				},
				{
					selector: 'edge[type = "REBUT"], edge[type = "UNDERCUT"], edge[type = "UNDERMINE"]',
					style: { 'line-color': cssVar('--attack'), 'target-arrow-color': cssVar('--attack'), 'line-style': 'dashed', 'target-arrow-shape': 'tee', width: 3 }
				},
				// Awaiting review: lighter. Rejected by reviewers: faint and dotted.
				{ selector: 'edge[review = "PROPOSED"]', style: { opacity: 0.5 } },
				{ selector: 'edge[review = "REJECTED"]', style: { opacity: 0.3, 'line-style': 'dotted' } },
				{ selector: '.faded', style: { opacity: 0.18 } },
				{ selector: 'node.match', style: { 'border-color': cssVar('--warn'), 'border-width': 5 } }
			] as any,
			minZoom: MIN_ZOOM,
			maxZoom: MAX_ZOOM,
			// Wheel zoom is handled below so its speed is adjustable and consistent across devices.
			userZoomingEnabled: false,
			boxSelectionEnabled: false
		});
		cy = instance;

		instance.on('tap', 'node', (ev: any) => {
			const n = ev.target;
			instance.elements().removeClass('match');
			instance.elements().addClass('faded');
			n.closedNeighborhood().removeClass('faded');
			onselect?.(g.nodes.find((x) => x.id === n.id()) ?? null);
		});
		instance.on('dbltap', 'node', (ev: any) => {
			const n = g.nodes.find((x) => x.id === ev.target.id());
			if (n) onopen?.(n);
		});
		// Right-click / long-press. cxttap fires for nodes and for the background.
		instance.on('cxttap', (ev: any) => {
			const rect = container.getBoundingClientRect();
			const at = ev.originalEvent?.clientX !== undefined
				? { x: ev.originalEvent.clientX, y: ev.originalEvent.clientY }
				: { x: rect.left + ev.renderedPosition.x, y: rect.top + ev.renderedPosition.y };
			if (ev.target === instance) return oncontext?.(null, at);
			if (!ev.target.isNode?.()) return;
			const n = g.nodes.find((x) => x.id === ev.target.id());
			if (n) oncontext?.(n, at);
		});
		instance.on('mouseover', 'node', () => (container.style.cursor = 'pointer'));
		instance.on('mouseout', 'node', () => (container.style.cursor = ''));
		instance.on('tap', (ev: any) => {
			if (ev.target === instance) {
				instance.elements().removeClass('faded');
				onselect?.(null);
			}
		});

		untrack(() => {
			applySizes();
			runLayout();
		});

		const wheel = (e: WheelEvent) => {
			e.preventDefault();
			// Normalise line/page deltas to pixels; trackpad pinch arrives as wheel + ctrlKey.
			const dy = e.deltaMode === 1 ? e.deltaY * 16 : e.deltaMode === 2 ? e.deltaY * 400 : e.deltaY;
			const factor = Math.exp(-dy * 0.0025 * zoomSpeed * (e.ctrlKey ? 2 : 1));
			const rect = container.getBoundingClientRect();
			const level = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, instance.zoom() * factor));
			instance.zoom({ level, renderedPosition: { x: e.clientX - rect.left, y: e.clientY - rect.top } });
		};
		container.addEventListener('wheel', wheel, { passive: false });
		const noMenu = (e: Event) => oncontext && e.preventDefault(); // our menu replaces the browser's
		container.addEventListener('contextmenu', noMenu);

		return () => {
			container.removeEventListener('wheel', wheel);
			container.removeEventListener('contextmenu', noMenu);
			instance.destroy();
			if (cy === instance) cy = null;
		};
	});

	// Text size / edge labels change without rebuilding; the layout re-runs to fit new sizes.
	$effect(() => {
		void fontSize;
		void edgeLabels;
		untrack(() => {
			applySizes();
			runLayout(false);
		});
	});

	// ---- Imperative controls (use with bind:this) ----
	export function zoomBy(factor: number) {
		if (!cy) return;
		const level = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, cy.zoom() * factor));
		cy.zoom({ level, renderedPosition: { x: container.clientWidth / 2, y: container.clientHeight / 2 } });
	}
	export function fit() {
		cy?.fit(undefined, 40);
	}
	export function relayout() {
		runLayout();
	}
	export function clearSelection() {
		cy?.elements().removeClass('faded match').unselect();
	}
	/** Selects one node, highlights its neighbourhood and brings it into view. */
	export function selectNode(id: string) {
		if (!cy) return;
		const n = cy.getElementById(id);
		if (n.empty()) return;
		cy.elements().removeClass('match').unselect().addClass('faded');
		n.closedNeighborhood().removeClass('faded');
		n.select();
		cy.animate({ center: { eles: n }, zoom: Math.max(cy.zoom(), 0.9), duration: 250 });
		onselect?.(graph.nodes.find((x) => x.id === id) ?? null);
	}
	/** Marks nodes containing query (live search). frame=true also zooms onto them. */
	export function highlight(query: string, frame = false): number {
		if (!cy) return 0;
		const q = query.trim().toLowerCase();
		cy.elements().removeClass('faded match');
		if (!q) return 0;
		const hits = cy.nodes().filter((n) => String(n.data('label')).toLowerCase().includes(q));
		if (hits.length) {
			cy.elements().addClass('faded');
			hits.closedNeighborhood().removeClass('faded');
			hits.addClass('match');
			if (frame) {
				cy.animate({ fit: { eles: hits, padding: 120 }, duration: 250 });
			}
		}
		return hits.length;
	}
	/** Highlights and frames nodes whose text contains query; returns the number of matches. */
	export function focus(query: string): number {
		if (!cy) return 0;
		const q = query.trim().toLowerCase();
		cy.elements().removeClass('faded').unselect();
		if (!q) return 0;
		const hits = cy.nodes().filter((n) => String(n.data('label')).toLowerCase().includes(q));
		if (hits.length) {
			cy.elements().addClass('faded');
			hits.closedNeighborhood().removeClass('faded');
			hits.select();
			cy.fit(hits, 120);
			if (cy.zoom() > 1.5) cy.zoom(1.5);
		}
		return hits.length;
	}
</script>

<div class="graph" class:bare class:placing={!placed} style:height bind:this={container} role="img"
	aria-label={t('graphView.aria')}></div>
{#if graph.truncated}<p class="small muted">{t('graphView.truncated')}</p>{/if}

<style>
	.graph { width: 100%; border: 1px solid var(--rule); border-radius: var(--radius); background: var(--paper); touch-action: none; }
	.graph.bare { border: none; border-radius: 0; }
	.graph.placing { opacity: 0; }
	.graph { transition: opacity .15s; }
</style>
