import type { PageReading, PageWatch } from './types';

/** What the last look at a page came to, in one word. */
export function stateOf(f: PageWatch) {
	const r = f.change ?? f.readings[0];
	return !r ? 'never' : r.trouble === 'GONE' ? 'GONE' : r.outcome;
}

/** A figure as it is read: the server writes 3.1M, 91900, 88% or 16/12. */
export function figure(f: string, locale: string) {
	const [, n, unit] = /^([\d.]+)(M|G|%)?$/.exec(f) ?? [];
	if (!n) return f;
	const words = { M: locale === 'fr' ? ' millions' : ' million', G: locale === 'fr' ? ' milliards' : ' billion', '%': locale === 'fr' ? ' %' : '%' };
	const year = !unit && /^(1[5-9]|20)\d\d$/.test(n);
	return (year ? n : Number(n).toLocaleString(locale, { maximumFractionDigits: 6 })) + (words[unit as 'M'] ?? '');
}

/** Whether a reading makes one ask what would fall: the fact is wrong, and not only older or without its page. */
export const isWrong = (r?: PageReading) => r?.outcome === 'CONTRADICTED' || r?.outcome === 'RETRACTED';
