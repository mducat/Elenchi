// What an answer rests on, laid out as a tree: each claim under the one it backs or disputes.
import type { AnswerSupport, ObjectionType, SupportClaim, SupportLink } from './types';

export type SupportRole = 'answer' | 'reason' | 'assumption' | 'objection' | 'reply' | 'undercut';
export interface SupportNode {
	/** Where it is in the tree: a claim can be in several places. */
	key: string; claim: SupportClaim; role: SupportRole;
	/** How many other premises its argument needs. */
	needs: number;
	/** What it does, for an objection or a reply. `limits`: it leaves what it aims at standing. */
	type?: ObjectionType; limits: boolean;
	/** Already read higher up, with what is said of it. */
	again: boolean;
	children: SupportNode[];
}

export function supportTree(a: AnswerSupport): SupportNode {
	const claims = new Map(a.claims.map((c) => [c.id, c]));
	const under = Map.groupBy(a.links, (l) => l.to);
	const premises = Map.groupBy(a.links.filter((l) => l.kind === 'REASON'), (l) => l.id);
	const seen = new Set<string>();
	/** `speaksFor`: whether the claim speaks for the answer. */
	const read = (id: string, key: string, role: SupportRole, speaksFor: boolean, needs: number, link?: SupportLink): SupportNode => {
		const again = seen.has(id);
		seen.add(id);
		return {
			key, claim: claims.get(id)!, role, needs, type: link?.objection_type, limits: !!link?.limits, again: again && under.has(id),
			children: again ? [] : (under.get(id) ?? []).map((l) => {
				const child = `${key}/${l.id}:${l.from}`;
				if (l.kind === 'REASON') return read(l.from, child, l.assumed ? 'assumption' : 'reason', speaksFor, premises.get(l.id)!.length - 1);
				return read(l.from, child, !speaksFor ? 'reply' : l.kind === 'UNDERCUT' ? 'undercut' : 'objection', !speaksFor, 0, l);
			})
		};
	};
	return read(a.statement_id, a.statement_id, 'answer', true, 0);
}

/** Whether a branch has one of these claims. */
export const reaches = (n: SupportNode, claims: Set<string>): boolean => claims.has(n.claim.id) || n.children.some((c) => reaches(c, claims));
export const size = (n: SupportNode): number => n.children.reduce((sum, c) => sum + size(c), 1);
