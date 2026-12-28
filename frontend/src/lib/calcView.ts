// How the numbers of a calculation are written, and what their errors say.
import { CalcError, type CalcNode, type Phrases } from './calc';
import { i18n, t } from './i18n.svelte';

const share = (unit: string) => /^(part|share|fraction)\b/i.test(unit);
export const isYear = (unit: string) => /^(année|year)$/i.test(unit.trim());
export const isShare = share;

export function number(x: number): string {
	const size = Math.abs(x);
	return (Object.is(x, -0) ? 0 : x).toLocaleString(i18n.locale, { maximumFractionDigits: size >= 100 ? 0 : size >= 10 ? 1 : size >= 1 ? 2 : 4 });
}

/** A large number the way it is said: 52.4 million. */
function large(x: number): { text: string; said: boolean } {
	const size = Math.abs(x);
	if (size < 999_500) return { text: number(x), said: false };
	const billions = size >= 999.5e6;
	const by = billions ? 1e9 : 1e6;
	const one = size / by < 1.995;
	return { text: `${number(x / by)}\u00a0${t(billions ? (one ? 'calc.billion' : 'calc.billions') : one ? 'calc.million' : 'calc.millions')}`, said: true };
}

export const short = (x: number) => large(x).text;

const counted = (unit: string) => /^(million|milliard|billion|thousand|millier)/i.test(unit);

/** A number with its unit. A share is written as a percentage. */
export function amount(x: number, unit: string): string {
	if (isYear(unit)) return String(Math.round(x));
	if (!share(unit)) {
		const { text, said } = counted(unit) ? { text: number(x), said: false } : large(x);
		if (!unit) return text;
		return said && i18n.locale === 'fr' ? `${text} ${/^[aeiouyàâéèêîôh€]/i.test(unit) ? 'd’' : 'de '}${unit.replace(/^€/, 'euros')}` : `${text}${said ? ' ' : '\u00a0'}${unit}`;
	}
	const rest = unit.replace(/^\S+\s*/, '');
	return `${number(x * 100)}\u00a0%${/^(par|per|a)\b/i.test(rest) ? ` ${rest}` : ''}`;
}

/** A unit that is too long to repeat beside each result of a list: it is said once, above. */
export const apartUnit = (unit: string) => (unit.length > 14 && !share(unit) && !counted(unit) ? unit : '');
/** A result in such a list. */
export const listed = (x: number, unit: string) => (apartUnit(unit) ? short(x) : amount(x, unit));

/** The ends of a range beside a result, that already has the unit. */
export const ends = ([a, b]: [number, number], unit: string) => (share(unit) ? { a: amount(a, unit), b: amount(b, unit) } : counted(unit) ? { a: number(a), b: number(b) } : { a: short(a), b: short(b) });

export const kindOf = (n: CalcNode) => ('kind' in n ? n.kind : 'calculated');

export function phrases(year: number, first: number): Phrases {
	const parts = (x: string) => x.split('|');
	return {
		year: t('calc.w.year', { y: year }), when: parts(t('calc.w.when')) as Phrases['when'], ago: parts(t('calc.w.ago')) as Phrases['ago'],
		first: t('calc.w.first', { y: first }), most: parts(t('calc.w.most')) as Phrases['most'], least: parts(t('calc.w.least')) as Phrases['least'], number
	};
}

/** Why something cannot be worked out. */
export function calcError(e: unknown): string {
	return e instanceof CalcError ? t(`calc.err.${e.code}`, { x: e.what }) : String(e);
}
