// How ideas are drawn: names, colours of the debates, and the places of the map.
import { i18n } from './i18n.svelte';

/** Names are written in lower case, as in a sentence. A title starts with a capital. */
export const titled = (name: string) => name.charAt(0).toLocaleUpperCase(i18n.locale) + name.slice(1);

export interface Source { id: string; label: string; title: string; colour: string }

/** A short name and a colour for each debate, the first ones being the most talkative. Two with the same title are numbered by age. */
export function sources(debates: { id: string; title: string; created_at: string }[]): Map<string, Source> {
	const same = new Map<string, string[]>();
	for (const d of [...debates].sort((a, b) => a.created_at.localeCompare(b.created_at))) same.set(d.title, [...(same.get(d.title) ?? []), d.id]);
	return new Map(debates.map((d, i) => {
		const twins = same.get(d.title)!;
		const label = twins.length > 1 ? `${twins.indexOf(d.id) + 1}. ${d.title}` : d.title;
		return [d.id, { id: d.id, label, title: d.title, colour: `var(--claim-${i % 4})` }];
	}));
}

export interface Place { id: string; x: number; y: number }

/** The size that a node takes, from its longest line. */
function boxOf(name: string, width: number) {
	const letter = 8.4, padding = 30, most = Math.min(210, width * .39);
	const longest = Math.max(...name.split(' ').map((w) => w.length)) * letter + padding;
	const w = Math.min(Math.max(most, longest), Math.max(name.length * letter + padding, 74));
	return { w, h: 34 + 20 * Math.ceil((name.length * letter) / (w - padding + 4)) };
}

/** Places ideas near those they are discussed with, none over another. The same ideas always get the same map. */
export function layout(ideas: { id: string; name: string }[], links: { a: string; b: string; claims: number }[], width: number): { places: Map<string, Place>; height: number } {
	const gap = width < 600 ? 14 : 34;
	const nodes = ideas.map((idea, i) => {
		const angle = i * 2.4, far = Math.sqrt(i) * 70; // a sunflower, the most discussed in the middle
		return { id: idea.id, x: width / 2 + Math.cos(angle) * far * (width < 600 ? .7 : 1.6), y: Math.sin(angle) * far, ...boxOf(idea.name, width) };
	});
	const at = new Map(nodes.map((n) => [n.id, n]));
	const most = Math.max(1, ...links.map((l) => l.claims));
	const inside = (n: (typeof nodes)[number]) => (n.x = Math.min(width - n.w / 2, Math.max(n.w / 2, n.x)));
	const steps = 260, apart = 60; // the last ones only push boxes apart
	for (let step = 0; step < steps + apart; step++) {
		if (step < steps) {
			const heat = 1 - step / steps;
			for (const l of links) {
				const [a, b] = [at.get(l.a), at.get(l.b)];
				if (!a || !b) continue;
				const pull = .05 * heat * (.3 + l.claims / most);
				const [dx, dy] = [(b.x - a.x) * pull, (b.y - a.y) * pull];
				a.x += dx; a.y += dy; b.x -= dx; b.y -= dy;
			}
			for (const n of nodes) {
				n.x += (width / 2 - n.x) * .004;
				n.y -= n.y * .012;
			}
		}
		for (let i = 0; i < nodes.length; i++)
			for (let j = i + 1; j < nodes.length; j++) {
				const [a, b] = [nodes[i], nodes[j]];
				const over = { x: (a.w + b.w) / 2 + gap - Math.abs(a.x - b.x), y: (a.h + b.h) / 2 + gap - Math.abs(a.y - b.y) };
				if (over.x <= 0 || over.y <= 0) continue;
				if (over.x < over.y && a.w + b.w + gap < width) {
					const push = (over.x / 2) * (a.x < b.x || (a.x === b.x && i % 2) ? -1 : 1);
					a.x += push; b.x -= push;
				} else {
					const push = (over.y / 2) * (a.y < b.y || (a.y === b.y && i % 2) ? -1 : 1);
					a.y += push; b.y -= push;
				}
			}
		nodes.forEach(inside);
	}
	const top = Math.min(...nodes.map((n) => n.y - n.h / 2)), bottom = Math.max(...nodes.map((n) => n.y + n.h / 2));
	const height = Math.max(200, bottom - top + 24);
	const down = (height - (bottom - top)) / 2 - top;
	return { places: new Map(nodes.map((n) => [n.id, { id: n.id, x: n.x, y: n.y + down }])), height };
}
