// An argument or an objection awaits a review by somebody else than its author. What its past
// reviews allow each person to do: the server decides the same (httpapi/proposals.go).
import type { ObjectionType, Review } from './types';

interface Proposal { status?: string; created_by?: string; reviews?: Review[] }

/** Validated in other words than today's: somebody can check that it still holds. */
export const toCheck = (p: Proposal) => p.status === 'VALIDATED' && !!p.reviews?.at(-1)?.outdated;

/** Why this person cannot review it: they proposed it, or its author asked for another opinion than theirs. */
export function barred(p: Proposal, me?: string): 'own' | 'refused' | undefined {
	if (!me) return undefined;
	if (p.created_by === me) return 'own';
	return p.reviews?.some((r) => r.reviewer_id === me && r.reply && !r.outdated) ? 'refused' : undefined;
}

/** Whether the author of a refused one can ask for another opinion: two refusals in a row settle it. */
export function contestable(reviews: Review[]): boolean {
	const last = reviews.at(-1);
	return !!last && (last.outdated || !reviews.at(-2)?.reply);
}

/** What an objection can do, the strongest first. */
export const OBJECTION_TYPES: ObjectionType[] = ['CONTRADICTION', 'DOUBT', 'LIMIT'];
