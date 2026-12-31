// Who can write in what is on screen. In a debate closed to people, everybody reads the way a guest does.
import { session } from './session.svelte';
import { i18n } from './i18n.svelte';
import type { Debate } from './types';

/** Why nobody writes: moderation archived the debate, it is concluded, or only language models write in it. */
export type Closed = '' | 'archived' | 'concluded' | 'models';

export const onScreen = $state<{ closed: Closed; defining: boolean; language: string }>({ closed: '', defining: false, language: '' });

export const writer = {
	get handle() {
		return onScreen.closed ? '' : session.handle;
	},
	/** Whoever can argue: nobody does before the debate has defined its concepts, except about them. */
	get arguing() {
		return onScreen.defining ? '' : this.handle;
	},
	get user() {
		return onScreen.closed ? null : session.user;
	}
};

/** What somebody writes is taken to be in the language of the debate, whatever the language they read the site in. */
export const writingIn = () => onScreen.language || i18n.locale;

export function closedBy(d: Debate | null | undefined): Closed {
	return d?.archived_at ? 'archived' : d?.concluded_at ? 'concluded' : d?.settings.participants === 'MODELS' ? 'models' : '';
}

/** For the pages of a debate and of a claim, as they are set up. */
export function readOnlyWhen(closed: () => Closed, defining: () => boolean = () => false, language: () => string | undefined = () => undefined) {
	$effect.pre(() => {
		onScreen.closed = closed();
		onScreen.defining = defining();
		onScreen.language = language() ?? '';
		return () => {
			onScreen.closed = '';
			onScreen.defining = false;
			onScreen.language = '';
		};
	});
}
