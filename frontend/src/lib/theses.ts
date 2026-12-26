// A debate read as threads: theses that go on by steps, each answering an objection of another one.
// Any number of camps can take part: a camp is whoever wrote the thesis, and two theses are shown at a time.
import type { Thesis } from './types';

/** The words of a text, those that a former text did not have marked. */
export function changes(before: string, now: string): { text: string; added: boolean }[] {
	const a = before.split(/\s+/), b = now.split(/\s+/);
	const same = (x: string, y: string) => bare(x) === bare(y);
	// The longest sequence of words that both have, from each place on.
	const shared = Array.from({ length: a.length + 1 }, () => new Array<number>(b.length + 1).fill(0));
	for (let i = a.length - 1; i >= 0; i--) {
		for (let j = b.length - 1; j >= 0; j--) shared[i][j] = same(a[i], b[j]) ? shared[i + 1][j + 1] + 1 : Math.max(shared[i + 1][j], shared[i][j + 1]);
	}
	const out: { text: string; added: boolean }[] = [];
	const say = (word: string, added: boolean) => {
		const last = out.at(-1);
		if (last?.added === added) last.text += ' ' + word;
		else out.push({ text: word, added });
	};
	for (let i = 0, j = 0; j < b.length; ) {
		if (i < a.length && same(a[i], b[j])) {
			say(b[j++], false);
			i++;
		} else if (i < a.length && shared[i + 1][j] >= shared[i][j + 1]) i++;
		else say(b[j++], true);
	}
	return out;
}
const bare = (word: string) => word.toLowerCase().replace(/^[«“"(]+|[.,;:!?»”")]+$/g, '');

/** What a thesis said before each of its steps. */
export const before = (x: Thesis, step: number) => (step ? x.steps[step - 1].text : x.first);

/** A thesis that bears on an answer, or on a claim that has no thread, with those that face it, directly or not. */
export function families(theses: Thesis[]): { thesis: Thesis; facing: Thesis[] }[] {
	const known = new Set(theses.map((x) => x.id));
	const roots = theses.filter((x) => !x.about.some((a) => known.has(a.claim.id)));
	const told = new Set(roots.map((x) => x.id));
	const out = roots.map((thesis) => {
		const facing: Thesis[] = [];
		for (let next = [thesis]; next.length; ) {
			const at = next.shift()!;
			for (const x of theses) {
				if (!told.has(x.id) && x.about.some((a) => a.claim.id === at.id)) {
					told.add(x.id);
					facing.push(x);
					next.push(x);
				}
			}
		}
		return { thesis, facing };
	});
	// Claims that rest on each other in a circle.
	return [...out, ...theses.filter((x) => !told.has(x.id)).map((thesis) => ({ thesis, facing: [] }))];
}

/** Two theses, the second started as an objection to the first. */
export type Pair = [Thesis, Thesis];
export function pairs(theses: Thesis[]): Pair[] {
	const by = new Map(theses.map((x) => [x.id, x]));
	const out = theses.flatMap((x) => x.about.flatMap((a) => (a.side === 'AGAINST' && by.has(a.claim.id) ? [[by.get(a.claim.id)!, x] as Pair] : [])));
	return out.sort((a, b) => b[0].steps.length + b[1].steps.length - a[0].steps.length - a[1].steps.length);
}

/** What happened in a pair, in order. `n`: which step of its thesis, 0 for its start. `to`: what it aims at, by its place in the list. */
export interface Move { lane: 0 | 1; n: number; at: number; to?: number; elsewhere: boolean }
export function movesOf(pair: Pair): Move[] {
	const out: Move[] = pair.flatMap((x, i) => {
		const lane = i as 0 | 1, other = pair[1 - i].id;
		return [{ lane, n: 0, at: Date.parse(x.created_at), elsewhere: false }, ...x.steps.map((s, k) => ({ lane, n: k + 1, at: Date.parse(s.created_at), elsewhere: s.objection.thesis !== other }))];
	});
	out.sort((a, b) => a.at - b.at || a.n - b.n);
	for (const m of out) {
		if (m.lane === 1 && m.n === 0) m.to = out.findIndex((x) => x.lane === 0 && x.n === 0);
		else if (m.n && !m.elsewhere) {
			const said = pair[m.lane].steps[m.n - 1].objection.step ?? 0;
			m.to = out.findIndex((x) => x.lane !== m.lane && x.n === said);
		}
	}
	return out;
}

/** Who wrote a thesis, as a reader names them: the role of an agent, or the model. */
export const campOf = (x: { model?: string }) => x.model?.match(/\(([^()]*)\)$/)?.[1] ?? x.model ?? '';
/** One colour for each camp, in the order they are named, then came. */
export function colours(theses: Thesis[], named: string[] = []): (x: { model?: string }) => string {
	const camps = [...new Set([...named, ...theses.map(campOf)])];
	const tints = ['--claim-1', '--claim-3', '--claim-2', '--claim-0'];
	return (x) => `--camp: var(${tints[Math.max(0, camps.indexOf(campOf(x))) % tints.length]})`;
}
