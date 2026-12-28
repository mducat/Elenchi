// An exchange between camps: where each stands on what sets them apart, as it was after any turn, and
// what each granted to the others over time.
import { campOf, rounds, turnAt } from './theses';
import type { Exchange, Thesis } from './types';

type Issue = Exchange['issues'][number];

/** The stances of a camp that are a change of mind, and not the same one for another reason. */
const turned = (said: Issue['stances']) => said.filter((s, i) => i && s.holds !== said[i - 1].holds);

/** Where a camp stood after a turn, with the turn at which it changed its mind, or only made it more precise, if it did. None when it had not said. */
export function stand(issue: Issue, camp: string, turn: number) {
	const said = issue.stances.filter((s) => s.camp === camp && s.turn <= turn);
	const now = said.at(-1), was = said.at(-2);
	// What it proposes, said for the first time, changes nothing in where it stood.
	const more = !!now && was?.holds === now.holds && (was.reason !== now.reason || (!!was.proposes && was.proposes !== now.proposes));
	return now && { holds: now.holds, reason: now.reason, proposes: now.proposes, changed: turned(said).at(-1)?.turn, precised: more ? now.turn : undefined };
}

/** What is told of a camp that did not say where it stands: nobody could any more on what the summary itself brought up. */
export const silence = (x: Exchange, issue: Issue) => (x.ended_at && issue.turn === x.turns.length && !issue.stances.length ? 'camps.late' : 'camps.silent');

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
	const out: Concession[] = x.turns.flatMap((n) => n.granted.map((c) => ({ turn: n.number, camp: n.camp ?? '', kind: 'CLAIM' as const, text: c.said ?? c.text })));
	for (const i of x.issues) {
		for (const name of names) {
			for (const s of turned(i.stances.filter((s) => s.camp === name))) out.push({ turn: s.turn, camp: name, kind: s.holds ? 'HOLDS' : 'CONTESTS', text: i.text, why: s.reason });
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

/** What a camp says on an issue: a thesis of its own, or the answer that one of them gave to an objection. */
export interface Argument {
	thesis: Thesis; text: string;
	/** The step of the thesis that says it, from 1. None for the thesis itself. */
	step?: number;
	/** What it was said against. */
	against?: { text: string; camp: string };
	/** What was objected to it, with what the camp granted then. `answered`: the camp replied. */
	objections: { text: string; camp: string; granted?: string; answered: boolean }[];
}
/** The arguments that the texts of a camp give on an issue, as they were after a turn, the most discussed first. */
export function argumentsOn(x: Exchange, issue: Issue, camp: string, theses: Thesis[], at: number): Argument[] {
	const on = new Set(issue.claims), by = new Map(theses.map((th) => [th.id, th]));
	const said = (date: string) => at >= x.turns.length || !date || (turnAt(x, date) ?? (Date.parse(date) < Date.parse(x.created_at) ? 0 : Infinity)) <= at;
	return theses.filter((th) => campOf(th) === camp && said(th.created_at)).flatMap((thesis): Argument[] => {
		const met = rounds(thesis, by).filter((r) => said(r.at));
		const steps = met.filter((r) => r.step && said(r.step.created_at));
		if (on.has(thesis.id)) {
			const target = thesis.about.find((a) => a.side === 'AGAINST' && by.has(a.claim.id));
			return [{
				thesis, text: steps.at(-1)?.step!.text ?? thesis.first, against: target && { text: target.claim.text, camp: campOf(by.get(target.claim.id)!) },
				objections: met.map((r) => ({ text: r.text, camp: campOf(r.objection), answered: steps.includes(r), granted: steps.includes(r) ? r.step!.granted : undefined })),
			}];
		}
		return steps.filter((r) => on.has(r.step!.words.id)).map((r) => ({
			thesis, text: r.step!.words.text, step: r.n, against: { text: r.text, camp: campOf(r.objection) }, objections: [],
		}));
	}).sort((a, b) => b.objections.length - a.objections.length);
}
