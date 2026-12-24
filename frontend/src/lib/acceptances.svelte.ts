// What the reader accepts: claims, and arguments with the claims they link. Theirs alone: nobody
// else can read it, except for the groups they choose to show. It holds for the words they accepted; reworded since, a claim is to be read again.
import { api } from './api';
import { session } from './session.svelte';
import type { AcceptedArgument, AcceptedClaim, AcceptedInDebate } from './types';

let kept = $state<{ who: string; debates: AcceptedInDebate[] }>({ who: '', debates: [] });
const debates = $derived(kept.who === session.handle ? kept.debates : []);

/** Something it says was reworded or withdrawn since. */
export const holds = (c: AcceptedClaim) => c.former === undefined && !c.withdrawn;
const parts = (a: AcceptedArgument) => [...a.premises, a.conclusion];
const args = $derived(debates.flatMap((d) => d.arguments));
/** By the id that a claim keeps when it is reworded. */
const claims = $derived(new Set([...debates.flatMap((d) => d.claims), ...args.flatMap(parts)].filter(holds).map((c) => c.canonical_id)));
const whole = $derived(new Set(args.filter((a) => parts(a).every(holds)).map((a) => a.id)));

export const acceptances = {
	get debates() { return debates; },
	/** Whether it was read for the current person. */
	get loaded() { return !!session.handle && kept.who === session.handle; },
	claim: (canonical: string) => claims.has(canonical),
	argument: (id: string) => whole.has(id),
	/** The accepted arguments that a claim has a part in: they go with it. */
	using: (canonical: string) => args.filter((a) => parts(a).some((c) => c.canonical_id === canonical)).map((a) => a.id)
};

let last = 0;
export async function loadAcceptances() {
	const who = session.handle;
	if (!who) return;
	const turn = ++last;
	const found = await api.acceptances();
	if (turn === last && who === session.handle) kept = { who, debates: found };
}
