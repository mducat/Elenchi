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

/** A number with its unit. A share is written as a percentage. */
export function amount(x: number, unit: string): string {
	if (isYear(unit)) return String(Math.round(x));
	if (!share(unit)) return unit ? `${number(x)}\u00a0${unit}` : number(x);
	const rest = unit.replace(/^\S+\s*/, '');
	return `${number(x * 100)}\u00a0%${/^(par|per|a)\b/i.test(rest) ? ` ${rest}` : ''}`;
}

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
