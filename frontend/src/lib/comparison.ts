import type { ComparedDebate, ComparedPoint, Comparison, ComparisonMatch } from './types';

// How two debates of agents are read side by side (see backend/internal/httpapi/comparisons.go).

type Stand = 'ANSWER' | 'YES' | 'NO' | 'DISPUTED' | 'SAID';
/** What a debate made of a point. YES: somebody granted it, or two camps hold it and none contests it. NO: the contrary. */
function standOf(p: ComparedPoint): Stand {
	if (p.kind === 'ANSWER') return 'ANSWER';
	if (p.kind === 'GRANTED') return 'YES';
	const holds = p.stances?.filter((s) => s.holds).length ?? 0;
	const contest = (p.stances?.length ?? 0) - holds;
	if (holds && contest) return 'DISPUTED';
	return holds > 1 ? 'YES' : contest > 1 ? 'NO' : 'SAID';
}

const GROUPS = ['agreed', 'disputed', 'answers', 'cases', 'measures'] as const;
export type Group = (typeof GROUPS)[number];
/** Where a point is listed, or none if it is only one claim among others. */
function groupOf(p: ComparedPoint): Group | null {
	return ({ ANSWER: 'answers', YES: 'agreed', NO: 'agreed', DISPUTED: 'disputed', SAID: null } as const)[standOf(p)];
}

/** A match with the points of each debate. */
export interface Met { match: ComparisonMatch; sides: [ComparedPoint[], ComparedPoint[]] }
/** What one debate has and the other does not. `name`: of a case or a measure. */
export interface Alone { key: string; name?: string; points: ComparedPoint[] }
export type Listed<T> = { group: Group; items: T[] }[];

const listed = <T>(items: [Group, T][]): Listed<T> =>
	GROUPS.map((group) => ({ group, items: items.filter(([g]) => g === group).map(([, x]) => x) })).filter((g) => g.items.length);

const isSame = (m: ComparisonMatch) => m.judged ?? m.relation !== 'CLOSE';

function placeOf({ match, sides: [[a], [b]] }: Met): Group | 'mixed' {
	if (match.kind !== 'POINT') return match.kind === 'CASE' ? 'cases' : 'measures';
	let [x, y] = [standOf(a), standOf(b)];
	if (match.relation === 'OPPOSITE') y = y === 'YES' ? 'NO' : y === 'NO' ? 'YES' : y; // one is the other the wrong way round
	return x === y && x !== 'SAID' ? groupOf(a)! : 'mixed';
}

export function sortOut(debates: [ComparedDebate, ComparedDebate], found?: Comparison) {
	const known = debates.map((d) => new Map(d.points.map((p) => [p.id, p])));
	const met = (found?.matches ?? []).map((match): Met => ({ match, sides: [match.first, match.second].map((ids, i) => ids.flatMap((id) => known[i].get(id) ?? [])) as Met['sides'] }));
	const pairs = met.filter((m) => m.match.relation);
	const same = pairs.filter((m) => isSame(m.match));
	const refused = pairs.filter((m) => m.match.judged === false);
	const unsure = pairs.filter((m) => !isSame(m.match) && m.match.judged === undefined);
	const placed = same.map((m) => [placeOf(m), m] as const);
	const alone = debates.map((d, i): Listed<Alone> => {
		const used = new Set([...same, ...unsure].filter((m) => m.match.kind === 'POINT').map((m) => m.sides[i][0].id));
		const points = d.points.flatMap((p): [Group, Alone][] => { const g = groupOf(p); return g && !used.has(p.id) ? [[g, { key: p.id, points: [p] }]] : []; });
		const named = met.filter((m) => m.match.kind !== 'POINT' && m.sides[i].length && (!m.match.relation || m.match.judged === false))
			.map((m): [Group, Alone] => [m.match.kind === 'CASE' ? 'cases' : 'measures', { key: `${m.match.number}`, name: m.match.name, points: m.sides[i] }]);
		return listed([...points, ...named]);
	});
	return { both: listed(placed.filter((p): p is [Group, Met] => p[0] !== 'mixed')), mixed: placed.filter(([g]) => g === 'mixed').map(([, m]) => m), unsure, refused, alone };
}

/** About how many tokens a comparison takes: the debates are read once, the pairs once more, and both answers are written. Measured twice with Claude Sonnet on one pair: 53,000 and 60,000. */
export function costOf(debates: ComparedDebate[]): number {
	const letters = debates.flatMap((d) => d.points).reduce((n, p) => n + p.text.length + 40, 0);
	return Math.ceil((letters / 3 * 1.3 + 33_000) / 5000) * 5000;
}
