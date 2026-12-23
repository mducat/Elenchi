// How the links of the dictionary look and read. Types come from the server and may be new:
// one without an entry here still gets a colour, a line and, at worst, its own name.
import { tOr } from './i18n.svelte';
import type { VocabularyNode } from './types';

export interface LinkStyle { color: string; line: 'solid' | 'dashed' | 'dotted' }

const KNOWN: Record<string, LinkStyle> = {
	BROADER: { color: '--accent', line: 'solid' },
	PART_OF: { color: '--ok', line: 'solid' },
	OPPOSITE: { color: '--attack', line: 'dashed' },
	SAME_EFFECT: { color: '--ink-3', line: 'dashed' },
	ACTS_ON: { color: '--norm', line: 'dashed' },
	CAUSES: { color: '--norm', line: 'solid' },
	USED_FOR: { color: '--qual', line: 'solid' },
	DOES: { color: '--qual', line: 'dashed' },
	MADE_OF: { color: '--ok', line: 'dashed' },
	HAS: { color: '--modal', line: 'solid' },
	LACKS: { color: '--modal', line: 'dashed' },
	ABOUT: { color: '--accent', line: 'dashed' },
	SAME_AS: { color: '--ink-3', line: 'dotted' }
};
const SPARE: LinkStyle[] = ['--qual', '--modal', '--norm', '--ok', '--accent', '--attack'].map((color) => ({ color, line: 'dotted' }));

/** A style for each type present, stable from one load to the next. */
export function linkStyles(types: string[]): Map<string, LinkStyle> {
	const unknown = types.filter((x) => !KNOWN[x]).sort();
	return new Map(types.map((x) => [x, KNOWN[x] ?? SPARE[unknown.indexOf(x) % SPARE.length]]));
}

/** The verb between the source and the target: "is a kind of". */
export const linkLabel = (type: string) => tOr(`voc.${type}`, type.replaceAll('_', ' ').toLowerCase());

export const termName = (n: VocabularyNode) => n.labels[0]?.text ?? n.key;

/** Lower case without accents, for searching. */
export const plain = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').replaceAll('œ', 'oe').replaceAll('’', "'").toLowerCase();
