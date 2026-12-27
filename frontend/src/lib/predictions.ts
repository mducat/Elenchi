// What the sides of a debate expect to see by some date, as the pages show it. The verdicts are
// in verdicts.ts, which the tests read without a page.
import { number } from './calcView';
import { day, t } from './i18n.svelte';
import type { Prediction } from './types';
import type { Expected } from './verdicts';

export const figure = (x: number, unit: string) => (unit ? `${number(x)}\u00a0${unit}` : number(x));

export function expects({ low, high }: Expected, unit: string): string {
	if (low === undefined) return t('pred.atMost', { x: figure(high!, unit) });
	if (high === undefined) return t('pred.atLeast', { x: figure(low, unit) });
	return t('pred.between', { a: number(low), b: figure(high, unit) });
}

/** From where to where a line shows its forecasts and figures, and by how much a reader moves along it. */
export function scaleOf(p: Pick<Prediction, 'forecasts' | 'result'>): { from: number; to: number; step: number } {
	const known = [...p.forecasts.flatMap((f) => [f.low, f.high]), ...(p.result?.readings ?? []).map((r) => r.value)].filter((x) => x !== undefined);
	const [min, max] = [Math.min(...known), Math.max(...known)];
	const room = (max - min) * 0.4 || Math.abs(max) * 0.5 || 1;
	const step = 10 ** Math.floor(Math.log10((max - min + 2 * room) / 50));
	const from = min >= 0 ? Math.max(0, min - room) : min - room;
	return { from: Math.floor(from / step) * step, to: Math.ceil((max + room) / step) * step, step };
}

/** A date without an hour is the same day everywhere. */
export const dayOf = (date: string) => day(`${date}T12:00`);
export const today = () => new Date().toISOString().slice(0, 10);

export function stateOf(p: Prediction): string {
	if (!p.sealed_at) return t('pred.state.open');
	if (!p.result) return p.due > today() ? t('pred.state.sealed', { d: dayOf(p.due) }) : t('pred.state.due');
	if (p.result.settled_at) return t('pred.state.settled');
	return new Date(p.result.contestable_until) > new Date() ? t('pred.state.contestable', { d: day(p.result.contestable_until) }) : t('pred.state.read');
}
