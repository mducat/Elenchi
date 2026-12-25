import { t } from './i18n.svelte';
import type { ClaimElsewhere } from './types';

/** What another debate makes of a claim. */
export function madeOfIt(l: ClaimElsewhere): string {
	if (!l.standing) return '';
	if (l.standing === 'UNARGUED') return t(l.reasons + l.objections ? 'links.pending' : 'links.unargued');
	return t(`links.${l.debate.concluded_at ? 'then' : 'now'}.${l.standing}`);
}
/** The claim, among the arguments of the other debate. */
export const placeOf = (l: ClaimElsewhere) => `/debates/${l.debate.id}?tab=arguments&point=${l.statement_id}`;
