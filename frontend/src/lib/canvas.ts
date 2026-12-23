// What the Cytoscape views share (GraphView, VocabularyGraph).
import type { Core } from 'cytoscape';

export const MIN_ZOOM = 0.08;
export const MAX_ZOOM = 5;

/** Value of a CSS custom property, for the canvas. */
export function cssVar(name: string): string {
	return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || '#888';
}

/** Runs fn with a seeded Math.random, so force layouts come out the same each time. */
export function seeded<T>(fn: () => T): T {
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

/** Zooms by a factor around a point of the container. */
export function zoomAt(cy: Core, factor: number, x: number, y: number) {
	const level = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, cy.zoom() * factor));
	cy.zoom({ level, renderedPosition: { x, y } });
}

/**
 * Wheel and trackpad zoom, consistent across devices (set userZoomingEnabled to false).
 * speed: 1 = moderate, 3 = very fast. Returns the function that stops it.
 */
export function wheelZoom(cy: Core, container: HTMLElement, speed: () => number): () => void {
	const wheel = (e: WheelEvent) => {
		e.preventDefault();
		// Normalise line/page deltas to pixels; trackpad pinch arrives as wheel + ctrlKey.
		const dy = e.deltaMode === 1 ? e.deltaY * 16 : e.deltaMode === 2 ? e.deltaY * 400 : e.deltaY;
		const rect = container.getBoundingClientRect();
		zoomAt(cy, Math.exp(-dy * 0.0025 * speed() * (e.ctrlKey ? 2 : 1)), e.clientX - rect.left, e.clientY - rect.top);
	};
	container.addEventListener('wheel', wheel, { passive: false });
	return () => container.removeEventListener('wheel', wheel);
}
