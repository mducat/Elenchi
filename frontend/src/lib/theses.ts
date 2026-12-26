// A debate read as threads: theses that go on by steps, each answering an objection of another one.
// Any number of camps can take part: a camp is whoever wrote the thesis, and two theses are shown at a time.
import type { Exchange, Thesis, ThesisObjection } from './types';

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

/** What theses are for or against: an answer, and the camp that defends it, if one does. */
export interface Root { id: string; text: string; name?: string }
export interface Group { root?: Root; theses: { thesis: Thesis; against: boolean }[] }

/** The theses under the answer that they are for or against, the most discussed first; those of a camp that aim at nothing
	are under its own answer. An objection to a thesis is read in the thread of that thesis: it is not in the list. */
export function groups(theses: Thesis[], roots: Root[]): Group[] {
	const known = new Set(theses.map((x) => x.id));
	const out: Group[] = roots.map((root) => ({ root, theses: [] })), rest: Group = { theses: [] };
	const told = new Set<string>();
	const tell = (id: string) => { // with what bears on it, directly or not
		if (told.has(id)) return;
		told.add(id);
		for (const x of theses) if (x.about.some((a) => a.claim.id === id)) tell(x.id);
	};
	for (const thesis of theses) {
		if (thesis.about.some((a) => known.has(a.claim.id))) continue;
		const at = thesis.about.find((a) => roots.some((r) => r.id === a.claim.id));
		const group = at ? out.find((g) => g.root!.id === at.claim.id) : thesis.about.length ? undefined : out.find((g) => g.root!.name && g.root!.name === campOf(thesis));
		(group ?? rest).theses.push({ thesis, against: at?.side === 'AGAINST' });
		tell(thesis.id);
	}
	// Claims that rest on each other in a circle.
	for (const thesis of theses) {
		if (told.has(thesis.id)) continue;
		rest.theses.push({ thesis, against: false });
		tell(thesis.id);
	}
	const weight = ({ thesis: x }: Group['theses'][number]) => [x.steps.length + x.objections.length, x.objections.length, +(x.text !== x.first)];
	for (const g of [...out, rest]) g.theses.sort((a, b) => weight(b).map((n, i) => n - weight(a)[i]).find((n) => n) ?? 0);
	return [...out, rest].filter((g) => g.theses.length);
}

/** An objection to a thesis, what the thesis answered, and what it says from there on. */
export interface Round {
	n: number; objection: ThesisObjection;
	/** The words of the objection, and when it was made. */
	text: string; at: string;
	/** The round after which the same thesis comes back with another objection. */
	again?: number;
	step?: Thesis['steps'][number];
	/** What the thesis became. `whole`: so many words are new that marking them would say nothing. */
	parts?: { text: string; added: boolean }[]; whole?: boolean;
}
export function rounds(x: Thesis, by: Map<string, Thesis>): Round[] {
	const met = new Map<string, number>();
	return [...x.steps.map((step) => ({ step, objection: step.objection })), ...x.objections.map((objection) => ({ step: undefined, objection }))].map(({ step, objection: o }, i) => {
		const from = by.get(o.thesis), said = o.step ? from?.steps[o.step - 1] : from;
		const round: Round = { n: i + 1, objection: o, text: o.step ? o.claim.text : (from?.first ?? o.claim.text), at: said?.created_at ?? '', again: met.get(o.thesis), step };
		met.set(o.thesis, i + 1);
		const was = step ? before(x, i) : '';
		if (step && step.text !== was) {
			round.parts = changes(was, step.text);
			const words = (text: string) => text.split(/\s+/).length;
			round.whole = round.parts.reduce((n, p) => n + (p.added ? words(p.text) : 0), 0) > 0.4 * words(step.text);
		}
		return round;
	});
}

/** The turn of an exchange in which something was written. None when it was not in one. */
export function turnAt(x: Exchange | undefined, at: string): number | undefined {
	if (!x || !at || Date.parse(at) < Date.parse(x.created_at)) return undefined;
	return x.turns.find((n) => Date.parse(n.created_at) >= Date.parse(at))?.number; // a turn is dated from its end
}
/** How many turns the author of a thesis had after something was said, in an exchange that is over. */
export function turnsAfter(x: Exchange | undefined, thesis: Thesis, at: string): number | undefined {
	if (!x || x.next || !turnAt(x, at)) return undefined;
	const sides: Record<string, string[]> = { FOR: ['pour', 'for'], AGAINST: ['contre', 'against'] }, who = campOf(thesis);
	return x.turns.filter((n) => (n.camp ? n.camp === who : sides[n.role]?.includes(who)) && !(x.updates_after && n.number > x.updates_after) && Date.parse(n.created_at) > Date.parse(at)).length;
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
