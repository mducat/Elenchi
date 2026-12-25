/** The words of a text that tell what it is about, without accents, short words nor endings. */
export function wordsOf(text: string): string[] {
	const words = text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().match(/[\p{L}\p{N}]+/gu) ?? [];
	return [...new Set(words.filter((w) => w.length > 3 || /\d/.test(w)).map((w) => w.slice(0, 6)))];
}

/** How much two texts share, from 0 to 1. */
export function likeness(a: string[], b: string[]): number {
	const both = a.filter((w) => b.includes(w)).length;
	return both ? (2 * both) / (a.length + b.length) : 0;
}
