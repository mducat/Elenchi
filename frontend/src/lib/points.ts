// A debate point by point: what to look at first, and what a view is called in a sentence.
import { i18n, t } from './i18n.svelte';
import type { Point, PointPlace, PointView } from './types';

export const UNSURE = 'UNSURE';

/** What a view says in a few words: what it proposes, or whether it holds the point. A camp agrees with a claim, not with the question asked about it. */
export const headline = (v: PointView) => v.text ?? t(v.camps.length ? (v.stand ? 'points.agrees' : 'points.disagrees') : v.stand ? 'points.yes' : 'points.no');

/** On an issue where the camps say the same: what they all say. */
export function sameStand(p: Point): boolean | undefined {
	const all = p.views.filter((v) => v.camps.length).map((v) => v.stand);
	return p.kind === 'ISSUE' && all.length > 1 && all.every((x) => x === all[0]) ? all[0] : undefined;
}

const cut = (text: string, most: number) => {
	if (text.length <= most) return text;
	const at = text.lastIndexOf(' ', most);
	return text.slice(0, at > most / 2 ? at : most).replace(/[\s,;:.]+$/, '') + '…';
};
/** The same inside a sentence. The camp tells two views that both say no apart. */
export function named(v: PointView): string {
	const text = cut(headline(v).replace(/\.$/, ''), 60);
	const quoted = i18n.locale === 'fr' ? `«\u00a0${text}\u00a0»` : `“${text}”`;
	return v.text === undefined && v.camps.length ? `${quoted} (${v.camps.join(', ')})` : quoted;
}

/** What a message does on its point, in a few words. */
export function placed(p: Point, place: PointPlace): string {
	if (place.answers) return t(place.limits ? 'points.asLimit' : 'points.asObjection');
	const v = p.views.find((x) => x.key === place.view);
	return v ? t('points.asReason', { x: named(v) }) : t('points.asRemark');
}

/** Whether a debate has something to choose between, so that it opens there. */
export const opensOnPoints = (points: Point[] | undefined) => !!points?.some((p) => p.views.length > 1);
