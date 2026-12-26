// An exchange between camps: where each stands on what sets them apart, as it was after any turn, and
// what each granted to the others over time.
import { campOf } from './theses';
import type { Exchange, Thesis } from './types';

type Issue = Exchange['issues'][number];

/** Where a camp stood after a turn, with the turn at which it changed its mind, if it did. None when it had not said. */
export function stand(issue: Issue, camp: string, turn: number) {
	const said = issue.stances.filter((s) => s.camp === camp && s.turn <= turn);
	const now = said.at(-1);
	return now && { holds: now.holds, reason: now.reason, changed: said.length > 1 ? now.turn : undefined };
}

/** Two camps, with what both hold or contest, and what one holds and the other contests. */
export interface CampPair { a: string; b: string; same: { issue: Issue; holds: boolean }[]; apart: { issue: Issue; holds: string; contests: string }[] }
export function campPairs(x: Exchange, turn: number): CampPair[] {
	const names = joined(x).map((c) => c.name);
	return names.flatMap((a, i) => names.slice(i + 1).map((b) => {
		const pair: CampPair = { a, b, same: [], apart: [] };
		for (const issue of x.issues) {
			const one = stand(issue, a, turn), two = stand(issue, b, turn);
			if (!one || !two) continue;
			if (one.holds === two.holds) pair.same.push({ issue, holds: one.holds });
			else pair.apart.push({ issue, holds: one.holds ? a : b, contests: one.holds ? b : a });
		}
		return pair;
	}));
}
export const joined = (x: Exchange) => x.camps.filter((c) => c.joined);

/** What a camp gave to the others: a point that an objection was right about, a whole claim of another camp, or its mind on an issue. */
export interface Concession { turn: number; camp: string; kind: 'STEP' | 'CLAIM' | 'HOLDS' | 'CONTESTS'; text: string; why?: string; thesis?: string; step?: number }
export function concessions(x: Exchange, theses: Thesis[]): Concession[] {
	const names = new Set(joined(x).map((c) => c.name));
	// A thesis may have been worded again since it was accepted.
	const then = (c: { id: string; text: string }, at: string) => {
		const th = theses.find((o) => o.id === c.id);
		return th ? (th.steps.findLast((s) => Date.parse(s.created_at) <= Date.parse(at))?.text ?? th.first) : c.text;
	};
	const out: Concession[] = x.turns.flatMap((n) => n.granted.map((c) => ({ turn: n.number, camp: n.camp ?? '', kind: 'CLAIM' as const, text: then(c, n.created_at) })));
	for (const i of x.issues) {
		for (const name of names) {
			for (const s of i.stances.filter((s) => s.camp === name).slice(1)) out.push({ turn: s.turn, camp: name, kind: s.holds ? 'HOLDS' : 'CONTESTS', text: i.text, why: s.reason });
		}
	}
	for (const th of theses) {
		if (!names.has(campOf(th))) continue;
		th.steps.forEach((s, k) => {
			const at = Date.parse(s.created_at);
			if (!s.granted || at < Date.parse(x.created_at)) return;
			// A turn is dated from its end.
			const turn = x.turns.find((n) => Date.parse(n.created_at) >= at)?.number ?? x.turns.length + 1;
			out.push({ turn, camp: campOf(th), kind: 'STEP', text: s.granted, thesis: th.id, step: k + 2 });
		});
	}
	return out.sort((a, b) => a.turn - b.turn);
}
