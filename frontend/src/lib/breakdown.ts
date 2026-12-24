// What the rules read in a post, as its author corrects it before it is published: claims,
// how they bear on one another, and on the claim the post answers.
import type { BreakdownReview, ClaimRef, Side, StatementKind, Suggestion } from './types';

/** The claim answered, among the claims of a post. */
export const ANSWERED = 's0';

export interface ReadClaim {
	ref: string;
	text: string;
	kind: StatementKind;
	/** The words of the post it comes from. */
	quote: string;
	kept: boolean;
	/** Somebody else's, whom the post quotes. */
	reported: boolean;
	/** In the debate already: decided on before, or answered by someone since. */
	published?: 'decided' | 'answered';
	/** Claims of the debate, or of another one, that say the same, or nearly. */
	known: (ClaimRef & { same: boolean; elsewhere: boolean })[];
	/** The one published instead of it. */
	as: string;
	was: { text: string; kind: StatementKind };
}
/** Claims that speak together for one, or each against it. Ends are refs or ids of claims of the debate. */
export interface ReadLink { side: Side; from: string[]; to: string }

export interface Breakdown {
	/** What the post answers, if anything: a ref or the id of a claim of the debate. */
	about: string;
	/** What the rules took for it. It is among the claims too when the post says it itself. */
	answered?: ClaimRef;
	claims: ReadClaim[];
	links: ReadLink[];
	/** Claims of the debate that it contradicts without a word about them. */
	clashes: { from: string; to: ClaimRef }[];
}

const waiting = (s: Suggestion) => s.status === 'PENDING' || s.status === 'DEFERRED';

export function readBreakdown(items: Suggestion[]): Breakdown {
	const out: Breakdown = { about: '', claims: [], links: [], clashes: [] };
	for (const s of items) {
		const p = s.payload;
		if (s.status === 'REJECTED') continue;
		if (s.kind === 'SPAN' && s.ref === ANSWERED) {
			out.about = ANSWERED;
			out.answered = { id: s.result_id ?? p.statement_id ?? '', text: p.canonical_text };
		}
		if (s.kind === 'SPAN' && (s.ref !== ANSWERED || (!p.implicit && waiting(s)))) {
			const known = items
				.filter((d) => d.kind === 'DUPLICATE' && d.payload.span_ref === s.ref && waiting(d))
				.map((d) => ({ id: d.payload.candidate_statement_id, text: d.payload.candidate_text, same: d.payload.verdict === 'same', elsewhere: !!d.payload.elsewhere }))
				.sort((a, b) => Number(b.same) - Number(a.same));
			out.claims.push({
				ref: s.ref, text: p.canonical_text, kind: p.kind, quote: p.quote ?? '', kept: true, reported: !!p.reported,
				published: !waiting(s) ? 'decided' : s.result_id ? 'answered' : undefined,
				known, as: known.find((k) => k.same)?.id ?? '', was: { text: p.canonical_text, kind: p.kind }
			});
		} else if (s.kind === 'INFERENCE' && waiting(s)) {
			out.links.push({ side: 'FOR', from: [...p.premise_refs], to: p.conclusion_ref });
		} else if (s.kind === 'RELATION' && waiting(s)) {
			if (p.to_ref) out.links.push({ side: 'AGAINST', from: [p.from_ref], to: p.to_ref });
			else out.clashes.push({ from: p.from_ref, to: { id: p.to_statement_id, text: p.to_text } });
		}
	}
	const refs = new Set([ANSWERED, ...out.claims.map((c) => c.ref)]);
	out.links = out.links.filter((l) => refs.has(l.to) && l.from.every((f) => refs.has(f)));
	return out;
}

/** What the post answers, when it says it itself. */
const said = (b: Breakdown) => b.claims.find((c) => c.ref === b.about);
export const saysIt = (b: Breakdown) => !!said(b)?.kept;

/** The claims its author makes that serve no other: on these, the side of the post is theirs. */
export function heads(b: Breakdown): ReadClaim[] {
	const disputed = (ref: string) => b.links.some((l) => l.side === 'AGAINST' && l.to === ref);
	const own = b.claims.filter((c) => c.kept && !c.reported && c.ref !== b.about && !disputed(c.ref));
	const serves = (c: ReadClaim) => b.links.some((l) => l.side === 'FOR' && l.from.includes(c.ref) && own.some((o) => o.ref === l.to));
	return own.filter((c) => !serves(c));
}

/** The side the post takes on what it answers, when its claims all take the same. */
export function sideOf(b: Breakdown): Side | 'BOTH' | '' {
	const sides = new Set(b.links.filter((l) => l.to === b.about).map((l) => l.side));
	if (saysIt(b)) sides.add('FOR');
	return sides.size > 1 ? 'BOTH' : ([...sides][0] ?? '');
}

/** Puts the whole post on one side of what it answers, or on none. */
export function takeSide(b: Breakdown, side: Side | '') {
	const direct = b.links.filter((l) => l.to === b.about);
	const own = said(b);
	if (own) own.kept = side === 'FOR';
	if (!side) b.links = b.links.filter((l) => l.to !== b.about);
	else if (direct.length) for (const l of direct) l.side = side;
	else b.links.push(...heads(b).map((c) => ({ side, from: [c.ref], to: b.about })));
}

/**
 * Changes what the post answers: what was said of the former claim is said of the new one,
 * unless the post makes that claim itself.
 */
export function changeAbout(b: Breakdown, to: string) {
	if (!saysIt(b)) {
		if (to) for (const l of b.links) if (l.to === b.about) l.to = to;
		if (!to) takeSide(b, '');
	}
	b.about = to;
	for (const l of b.links) l.from = l.from.filter((f) => f !== l.to);
	b.links = b.links.filter((l) => l.from.length);
}

/** The links a claim is at the start of, or takes part in. */
export const linksFrom = (b: Breakdown, ref: string) => b.links.filter((l) => l.from.includes(ref));

/** Changes one link of a claim; the claims that shared it keep it. No side: the link goes. */
export function relink(b: Breakdown, ref: string, link: ReadLink | undefined, side: Side | '', to: string) {
	if (link) {
		link.from = link.from.filter((f) => f !== ref);
		b.links = b.links.filter((l) => l.from.length);
	}
	if (side && to && to !== ref) b.links.push({ side, from: [ref], to });
}

/** What is left once the claims dropped are gone, ready to publish. */
export function toPublish(b: Breakdown): BreakdownReview {
	const gone = new Set(b.claims.filter((c) => !c.kept && c.ref !== b.about).map((c) => c.ref));
	return {
		claims: b.claims
			.filter((c) => c.kept && c.published !== 'decided')
			.map((c) => ({
				ref: c.ref,
				...(c.as ? { statement_id: c.as } : {
					text: c.text.trim() !== c.was.text ? c.text.trim() : undefined,
					kind: c.kind !== c.was.kind ? c.kind : undefined
				})
			})),
		links: b.links
			.map((l) => ({ ...l, from: l.from.filter((f) => !gone.has(f)) }))
			.filter((l) => l.from.length && !gone.has(l.to))
	};
}
