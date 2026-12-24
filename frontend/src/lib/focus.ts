// Focus mode: the debate as a short deck of things one person can do right now, most
// consequential first. Each card is one small, concrete action; the formal machinery
// (schemes, semantics, review states) stays behind it.
import { barred } from './reviews';
import type { CriticalQuestion, CrucialQuestion, Graph, Review, Standing } from './types';

export interface Claim { id: string; label: string }
export interface Arg { id: string; premises: Claim[]; conclusion: Claim }

export type Card =
	| { kind: 'question'; key: string; questionId: string; prompt: string; arg: Arg; stakes: number; main: boolean }
	| { kind: 'argument'; key: string; arg: Arg; reviews: Review[]; main: boolean }
	| { kind: 'objection'; key: string; conflictId: string; from: Claim; to: Claim; onArgument: Arg | null; reason?: string; reviews: Review[]; main: boolean }
	| { kind: 'source'; key: string; claim: Claim; feeds: Claim; main: boolean }
	| { kind: 'judge'; key: string; questionId: string; prompt: string; answer: Claim; arg: Arg; main: boolean };

export interface DeckInput {
	graph: Graph;
	standing: Standing;
	crucial: CrucialQuestion[];
	questions: CriticalQuestion[];
	me?: string; // user id
	canReview: boolean;
	done: Set<string>; // card keys already handled or skipped in this session
	recent?: Card['kind'][]; // kinds of the last cards shown, newest last (variety when a new deck is dealt)
	touched?: Set<string>; // arguments already worked on in this session: let others come first
}

/** The argument a card is about, if any. */
export const argOf = (c: Card): string | null =>
	c.kind === 'question' || c.kind === 'argument' || c.kind === 'judge' ? c.arg.id : c.kind === 'objection' ? (c.onArgument?.id ?? null) : null;

export function buildDeck(x: DeckInput, max = 15): Card[] {
	const label = new Map(x.graph.nodes.map((n) => [n.id, n.label]));
	const claim = (id: string): Claim => ({ id, label: label.get(id) ?? '…' });
	const premisesOf = new Map<string, string[]>();
	const conclusionOf = new Map<string, string>();
	const usedBy = new Map<string, string[]>(); // statement -> inferences using it
	const cited = new Set<string>();
	for (const e of x.graph.edges) {
		if (e.type === 'HAS_PREMISE') {
			premisesOf.set(e.target, [...(premisesOf.get(e.target) ?? []), e.source]);
			usedBy.set(e.source, [...(usedBy.get(e.source) ?? []), e.target]);
		} else if (e.type === 'HAS_CONCLUSION') conclusionOf.set(e.source, e.target);
		else if (e.type === 'CITES') cited.add(e.source);
	}
	const arg = (inf: string): Arg | null => {
		const c = conclusionOf.get(inf);
		return c ? { id: inf, premises: (premisesOf.get(inf) ?? []).map(claim), conclusion: claim(c) } : null;
	};
	const main = new Set(x.standing.main_claims);
	// Statements a main claim rests on (directly or through other arguments).
	const underMain = new Set<string>();
	const walk = (st: string) => {
		for (const [inf, c] of conclusionOf) {
			if (c !== st) continue;
			for (const p of premisesOf.get(inf) ?? []) if (!underMain.has(p)) { underMain.add(p); walk(p); }
		}
	};
	main.forEach((m) => { underMain.add(m); walk(m); });
	const node = new Map(x.graph.nodes.map((n) => [n.id, n]));

	const scored: { card: Card; score: number }[] = [];
	const add = (card: Card, score: number) => {
		if (x.done.has(card.key)) return;
		const a = argOf(card);
		scored.push({ card, score: a && x.touched?.has(a) ? score - 60 : score });
	};

	// Weak spots: open critical questions, by what hangs on them. Further questions on the
	// same argument step back, so the deck does not dwell on one argument.
	const perArg = new Map<string, number>();
	const repeat = (inf: string) => {
		const k = perArg.get(inf) ?? 0;
		perArg.set(inf, k + 1);
		return 45 * k;
	};
	for (const q of x.crucial) {
		const a = arg(q.inference_id);
		if (!a || x.done.has(`q:${q.question_id}`)) continue;
		add({ kind: 'question', key: `q:${q.question_id}`, questionId: q.question_id, prompt: q.prompt, arg: a,
			stakes: q.would_change.length, main: q.affects_main_claim },
			(q.affects_main_claim ? 100 : 40) + 6 * q.would_change.length - repeat(q.inference_id));
	}
	if (x.canReview) {
		// Proposed arguments and objections near a main claim come first: until someone checks
		// them they count for nothing, so a check is often what moves the debate.
		// Proposed arguments: does it follow?
		for (const n of x.graph.nodes) {
			if (n.type !== 'INFERENCE' || n.status !== 'PROPOSED' || barred(n, x.me)) continue;
			const a = arg(n.id);
			if (a) add({ kind: 'argument', key: `a:${n.id}`, arg: a, reviews: n.reviews ?? [], main: main.has(a.conclusion.id) }, main.has(a.conclusion.id) ? 135 : 58);
		}
		// Proposed objections: is it fair?
		for (const e of x.graph.edges) {
			if (!['REBUT', 'UNDERCUT', 'UNDERMINE'].includes(e.type) || e.status !== 'PROPOSED' || barred(e, x.me)) continue;
			const onArg = node.get(e.target)?.type === 'INFERENCE' ? arg(e.target) : null;
			const to = onArg ? onArg.conclusion : claim(e.target);
			const from = node.get(e.source)?.type === 'INFERENCE' ? (arg(e.source)?.conclusion ?? claim(e.source)) : claim(e.source);
			const m = underMain.has(to.id);
			add({ kind: 'objection', key: `o:${e.id}`, conflictId: e.id.slice(2), from, to, onArgument: onArg, reason: e.rationale, reviews: e.reviews ?? [], main: m }, m ? 140 : 60);
		}
	}
	// Facts others rest on, with no source yet.
	for (const n of x.graph.nodes) {
		if (n.type !== 'STATEMENT' || n.kind !== 'FACT' || cited.has(n.id)) continue;
		const infs = usedBy.get(n.id);
		if (!infs?.length) continue;
		const feeds = arg(infs[0])?.conclusion;
		if (feeds) add({ kind: 'source', key: `s:${n.id}`, claim: claim(n.id), feeds, main: underMain.has(n.id) }, underMain.has(n.id) ? 70 : 35);
	}
	// Answers waiting for someone to say whether they settle the question.
	for (const q of x.questions) {
		if (q.status !== 'ANSWERED' || q.answer_assessment !== 'UNASSESSED' || q.my_verdict || !q.answer_statement_id || !q.inference_id) continue;
		if (x.me && q.answered_by === x.me) continue;
		if (x.done.has(`j:${q.id}`)) continue;
		const a = arg(q.inference_id);
		if (a) add({ kind: 'judge', key: `j:${q.id}`, questionId: q.id, prompt: q.prompt, answer: claim(q.answer_statement_id), arg: a,
			main: underMain.has(a.conclusion.id) }, (underMain.has(a.conclusion.id) ? 75 : 45) - repeat(`j:${q.inference_id}`));
	}

	scored.sort((a, b) => b.score - a.score);
	// Variety: avoid three cards of the same kind in a row when another kind is waiting.
	const out: Card[] = [];
	const pool = scored.map((s) => s.card);
	const seen = [...(x.recent ?? [])];
	while (pool.length && out.length < max) {
		const last2 = [...seen, ...out.map((c) => c.kind)].slice(-2);
		let i = pool.findIndex((c) => !(last2.length === 2 && last2[0] === c.kind && last2[1] === c.kind));
		if (i < 0) i = 0;
		out.push(pool.splice(i, 1)[0]);
	}
	return out;
}

/** Claims whose status changed between two standings. */
export function changes(before: Standing, after: Standing): { id: string; from: string; to: string; main: boolean }[] {
	const main = new Set(after.main_claims);
	return Object.entries(after.statuses)
		.filter(([id, st]) => before.statuses[id] !== undefined && before.statuses[id] !== st)
		.map(([id, to]) => ({ id, from: before.statuses[id], to, main: main.has(id) }))
		.sort((a, b) => Number(b.main) - Number(a.main));
}

/** Plain words for a grounded status. */
export type Tone = 'stands' | 'falls' | 'open';
export const tone = (status?: string): Tone => (status === 'ACCEPTED' ? 'stands' : status === 'REJECTED' ? 'falls' : 'open');
