import type { Resolution, ResolutionJudgement, ResolutionPivot, ResolutionProposal } from './types';

/** What a side says of a proposal. `answer`: why it does not stand, for the agent that concluded. */
export interface Judged extends ResolutionJudgement { side: string; person: boolean; answer?: string }
/** `proposal`: none once it was erased with the account of its author. */
export interface Proposed { number: number; side: string; person: boolean; proposal?: ResolutionProposal; judged: Judged[] }
type Finding = NonNullable<Resolution['steps'][number]['content']['findings']>[number];
export interface Pivots { side: string; person: boolean; pivots: (ResolutionPivot & { finding?: Finding })[] }

/** A resolution as readers follow it: by what would change the mind of each side, then by proposal. */
export function readResolution({ sides, steps }: Resolution) {
	const conclusion = steps.find((s) => s.content.conclusion)?.content.conclusion;
	const findings = steps.flatMap((s) => s.content.findings ?? []);
	const chosen = conclusion?.choices?.map((c) => c.proposal) ?? (conclusion?.proposal ? [conclusion.proposal] : []);
	const pivots: Pivots[] = steps.filter((s) => s.kind === 'PIVOT').map((s) => ({
		side: s.side!, person: s.person, pivots: (s.content.pivots ?? []).map((p, i) => ({ ...p, finding: findings.find((f) => f.side === s.side && f.pivot === i + 1) }))
	}));
	const proposals: Proposed[] = steps.flatMap((s) => {
		const number = sides.indexOf(s.side ?? '') + 1;
		// A turn that was passed proposes nothing. One that was recommended is there, even erased.
		if (s.kind !== 'PROPOSAL' || (!s.content.proposal && !chosen.includes(number))) return [];
		const judged = steps.flatMap((x) => (x.content.judgements ?? []).filter((j) => j.proposal === number).map((j) => ({
			...j, side: x.side!, person: x.person, answer: conclusion?.answered.find((a) => a.proposal === number && a.side === x.side)?.text
		})));
		return [{ number, side: s.side!, person: s.person, proposal: s.content.proposal, judged }];
	});
	const weighed = (conclusion?.weighed ?? []).flatMap((w) => {
		const finding = findings.find((f) => f.side === w.side && f.pivot === w.pivot);
		return finding ? [{ ...w, finding }] : [];
	});
	return {
		conclusion, pivots, proposals, weighed, situation: steps.flatMap((s) => s.content.situation ?? []),
		recommended: chosen.map((n) => proposals.find((p) => p.number === n)!).filter(Boolean),
		others: proposals.filter((p) => !chosen.includes(p.number))
	};
}

/** About how many tokens the turns take, at least and at most: from the first search with Claude: 259,000 for 11 turns. */
export const costOf = (turns: number) => [18_000, 28_000].map((n) => Math.round((turns * n) / 10_000) * 10_000);
