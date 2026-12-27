import { day, i18n, t } from './i18n.svelte';
import type { DebateDocument, DocumentCitation, DocumentSent } from './types';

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

function sizeOf(bytes: number): string {
	const mega = bytes >= 1e6;
	return new Intl.NumberFormat(i18n.locale, { style: 'unit', unit: mega ? 'megabyte' : 'kilobyte', maximumFractionDigits: mega ? 1 : 0 }).format(Math.max(1, bytes / (mega ? 1e6 : 1e3)));
}

/** What is told of it below its name. */
export const aboutOf = (d: DebateDocument) =>
	[lengthOf(d), d.kind === 'SITE' ? '' : sizeOf(d.size), t(d.url ? 'docs.copiedBy' : 'docs.by', { x: d.added_by, date: day(d.created_at) })].filter(Boolean).join(' · ');

/** Its length, in what it is made of. */
function lengthOf(d: DebateDocument): string {
	if (d.sheets.length > 1) return t('docs.sheets', { n: d.sheets.length });
	if (d.sheets.length) return t('docs.rows', { n: d.sheets[0].rows });
	return d.pages ? t('docs.pages', { n: d.pages }) : '';
}

export function placeOf(c: DocumentCitation): string {
	const x = c.document ?? '';
	if (c.cells) return t('docs.place.cells', { x, s: c.sheet_name ?? '', c: c.cells });
	return c.page ? t('docs.place.page', { x, p: c.page, n: c.number ?? 0 }) : t('docs.place.paragraph', { x, n: c.number ?? 0 });
}
export const linkTo = (c: DocumentCitation | DocumentSent) =>
	`/debates/${c.document_debate_id ?? c.debate_id}/documents/${c.document_id}?${c.cells ? `sheet=${c.sheet}&cells=${c.cells}` : `at=${c.position}`}`;

/** A result, which is a figure or the values that were found, as the reader writes figures. */
export const resultOf = (r: string) => (/^-?\d+(\.\d+)?$/.test(r) ? new Intl.NumberFormat(i18n.locale, { maximumFractionDigits: 10 }).format(Number(r)) : r);

/** What agents were given, told next to the name of the document. */
export function placeOfSent(s: DocumentSent): string {
	if (s.kind === 'OUTLINE') return t(!s.document ? 'sent.outline' : /\.(xlsx|csv)$/i.test(s.document) ? 'sent.columns' : 'sent.titles');
	if (s.kind === 'RESULT') return s.formula ? t('sent.result', { x: s.formula, s: s.sheet_name ?? '' }) : t('sent.someResult');
	if (!s.number) return t('sent.passage');
	const [n, m] = [s.number, s.last_number ?? s.number];
	if (s.page && s.last_page && s.last_page !== s.page) return t('sent.toPage', { p: s.page, n, q: s.last_page, m });
	return s.page ? t(n === m ? 'sent.page' : 'sent.pageTo', { p: s.page, n, m }) : t(n === m ? 'sent.paragraph' : 'sent.paragraphTo', { n, m });
}
