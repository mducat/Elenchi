import { i18n, t } from './i18n.svelte';
import type { DebateDocument, DocumentCitation } from './types';

/** 1 for A, and 27 for AA. */
export const columnNumber = (letters: string) => [...letters].reduce((n, l) => n * 26 + l.charCodeAt(0) - 64, 0);
export function columnName(n: number): string {
	let s = '';
	for (; n > 0; n = Math.floor((n - 1) / 26)) s = String.fromCharCode(65 + ((n - 1) % 26)) + s;
	return s;
}

export interface Block { column: number; row: number; lastColumn: number; lastRow: number }
/** Reads B2 or B2:C7, from any corner to the opposite one. */
export function readBlock(s: string): Block | null {
	const m = /^([A-Z]{1,3})([1-9]\d{0,6})(?::([A-Z]{1,3})([1-9]\d{0,6}))?$/.exec(s.trim().toUpperCase().replaceAll('$', ''));
	if (!m) return null;
	const [c, r, d, q] = [columnNumber(m[1]), +m[2], columnNumber(m[3] ?? m[1]), +(m[4] ?? m[2])];
	return { column: Math.min(c, d), row: Math.min(r, q), lastColumn: Math.max(c, d), lastRow: Math.max(r, q) };
}
export const within = (b: Block | null, column: number, row: number) => !!b && column >= b.column && column <= b.lastColumn && row >= b.row && row <= b.lastRow;

export function sizeOf(bytes: number): string {
	const mega = bytes >= 1e6;
	return new Intl.NumberFormat(i18n.locale, { style: 'unit', unit: mega ? 'megabyte' : 'kilobyte', maximumFractionDigits: mega ? 1 : 0 }).format(Math.max(1, bytes / (mega ? 1e6 : 1e3)));
}

/** Its length, in what it is made of. */
export function lengthOf(d: DebateDocument): string {
	if (d.sheets.length > 1) return t('docs.sheets', { n: d.sheets.length });
	if (d.sheets.length) return t('docs.rows', { n: d.sheets[0].rows });
	return d.pages ? t('docs.pages', { n: d.pages }) : '';
}

export function placeOf(c: DocumentCitation): string {
	const x = c.document ?? '';
	if (c.cells) return t('docs.place.cells', { x, s: c.sheet_name ?? '', c: c.cells });
	return c.page ? t('docs.place.page', { x, p: c.page, n: c.number ?? 0 }) : t('docs.place.paragraph', { x, n: c.number ?? 0 });
}
export const linkTo = (c: DocumentCitation) =>
	`/debates/${c.debate_id}/documents/${c.document_id}?${c.cells ? `sheet=${c.sheet}&cells=${c.cells}` : `at=${c.position}`}`;
