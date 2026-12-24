// Icons shown on graph nodes in place of the "[FACT]", "(validated)", "?" … text markers.
// Paths are from Lucide (ISC licence), drawn on a 24×24 grid with a 2px stroke.
// The same definitions feed the canvas (as SVG data URIs) and the legend (inline SVG).

const PATHS = {
	fact: '<path d="M3 3v16a2 2 0 0 0 2 2h16"/><path d="M18 17V9"/><path d="M13 17V5"/><path d="M8 17v-3"/>',
	norm: '<path d="m16 16 3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1Z"/><path d="m2 16 3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1Z"/><path d="M7 21h10"/><path d="M12 3v18"/><path d="M3 7h2c2 0 5-1 7-2 2 1 5 2 7 2h2"/>',
	def: '<path d="M12 7v14"/><path d="M3 18a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h5a4 4 0 0 1 4 4 4 4 0 0 1 4-4h5a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-6a3 3 0 0 0-3 3 3 3 0 0 0-3-3z"/>',
	qual: '<path d="M21 4h-7M10 4H3M21 12h-9M8 12H3M21 20h-5M12 20H3M14 2v4M8 10v4M16 18v4"/>',
	modal: '<path d="M19 5 5 19"/><circle cx="6.5" cy="6.5" r="2.5"/><circle cx="17.5" cy="17.5" r="2.5"/>',
	question: '<circle cx="12" cy="12" r="10"/><path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3"/><path d="M12 17h.01"/>',
	source: '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 9H8M16 13H8M16 17H8"/>',
	ok: '<circle cx="12" cy="12" r="10"/><path d="m8.5 12 2.5 2.5 4.5-5"/>',
	pending: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
	contested: '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/>',
	rejected: '<circle cx="12" cy="12" r="10"/><path d="m15 9-6 6M9 9l6 6"/>',
	outdated: '<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>',
	conceded: '<path d="M4 15s1-1 4-1 5 2 8 2 4-1 4-1V3s-1 1-4 1-5-2-8-2-4 1-4 1z"/><path d="M4 22v-7"/>'
} as const;
export type IconName = keyof typeof PATHS;

/** CSS custom property holding each icon's colour. */
const COLOR: Record<IconName, string> = {
	fact: '--accent', norm: '--accent', def: '--accent', qual: '--accent', modal: '--accent',
	question: '--warn', source: '--ink-2',
	ok: '--ok', pending: '--ink-3', contested: '--warn', rejected: '--attack', outdated: '--ink-3', conceded: '--warn'
};

const KIND_ICON: Record<string, IconName> = { FACT: 'fact', NORM: 'norm', DEF: 'def', QUAL: 'qual', MODAL: 'modal' };
const TYPE_ICON: Record<string, IconName> = { CRITICAL_QUESTION: 'question', SOURCE: 'source' };

/**
 * Status → icon. Default states (a statement not yet verified, a question still open)
 * get no badge, so only what has changed draws the eye.
 */
const STATUS_ICON: Record<string, IconName | null> = {
	UNVERIFIED: null, OPEN: null, NOT_EVALUATED: null,
	VALIDATED: 'ok', SUPPORTED: 'ok', ANSWERED: 'ok', ACCEPTED: 'ok', SKEPTICALLY_ACCEPTED: 'ok', CREDULOUSLY_ACCEPTED: 'ok',
	PROPOSED: 'pending', PENDING: 'pending', DEFERRED: 'pending', UNDECIDED: 'pending',
	CONTESTED: 'contested',
	REJECTED: 'rejected', RETRACTED: 'rejected', ABANDONED: 'rejected',
	OUTDATED: 'outdated',
	CONCEDED: 'conceded'
};

/** The type/kind icon of a node, if any (inferences are told apart by their diamond). */
export function nodeTypeIcon(type: string, kind?: string): IconName | null {
	return (kind && KIND_ICON[kind]) || TYPE_ICON[type] || null;
}
/** undefined: a status this table does not know (shown as text instead). */
export function statusIcon(status?: string): IconName | null | undefined {
	if (!status) return null;
	return status in STATUS_ICON ? STATUS_ICON[status] : undefined;
}

function color(name: IconName): string {
	if (typeof document === 'undefined') return '#888';
	return getComputedStyle(document.documentElement).getPropertyValue(COLOR[name]).trim() || '#888';
}

/** Inline SVG markup (for the legend). */
export function iconSvg(name: IconName, size = 18, stroke = `var(${COLOR[name]})`): string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="${stroke}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${PATHS[name]}</svg>`;
}

const uriCache = new Map<string, string>();
/** Data URI for a canvas background image (colours resolved now, so call after theme load). */
export function iconUri(name: IconName): string {
	const key = `${name}:${color(name)}`;
	let uri = uriCache.get(key);
	if (!uri) {
		uri = 'data:image/svg+xml;utf8,' + encodeURIComponent(iconSvg(name, 48, color(name)));
		uriCache.set(key, uri);
	}
	return uri;
}
