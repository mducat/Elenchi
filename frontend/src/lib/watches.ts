import { millions } from './calcView';
import { i18n } from './i18n.svelte';
import type { PageReading, PageWatch } from './types';

/** What the last look at a page came to, in one word. */
export function stateOf(f: PageWatch) {
	const r = f.change ?? f.readings[0];
	return !r ? 'never' : r.trouble === 'GONE' ? 'GONE' : r.outcome;
}

/** A figure as it is read: the server writes 3.1M, 91900, 88% or 16/12. */
export function figure(f: string) {
	const [, n, unit] = /^([\d.]+)(M|G|%)?$/.exec(f) ?? [];
	if (!n) return f;
	const year = !unit && /^(1[5-9]|20)\d\d$/.test(n);
	if (unit === '%') return (Number(n) / 100).toLocaleString(i18n.locale, { style: 'percent', maximumFractionDigits: 6 });
	const said = year ? n : Number(n).toLocaleString(i18n.locale, { maximumFractionDigits: 6 });
	return unit ? `${said}\u00a0${millions(Number(n), unit === 'G')}` : said;
}

/** Whether a reading makes one ask what would fall: the fact is wrong, and not only older or without its page. */
export const isWrong = (r?: PageReading) => r?.outcome === 'CONTRADICTED' || r?.outcome === 'RETRACTED';
