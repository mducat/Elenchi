// Who can write in what is on screen. In a debate closed to people, everybody reads the way a guest does.
import { session } from './session.svelte';
import type { Debate } from './types';

/** Why nobody writes: the debate is concluded, or only language models write in it. */
export type Closed = '' | 'concluded' | 'models';

export const onScreen = $state<{ closed: Closed }>({ closed: '' });

export const writer = {
	get handle() {
		return onScreen.closed ? '' : session.handle;
	},
	get user() {
		return onScreen.closed ? null : session.user;
	}
};

export function closedBy(d: Debate | null | undefined): Closed {
	return d?.concluded_at ? 'concluded' : d?.settings.participants === 'MODELS' ? 'models' : '';
}

/** For the pages of a debate and of a claim, as they are set up. */
export function readOnlyWhen(closed: () => Closed) {
	$effect.pre(() => {
		onScreen.closed = closed();
		return () => (onScreen.closed = '');
	});
}
