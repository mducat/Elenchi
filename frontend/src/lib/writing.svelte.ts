// Who can write in what is on screen. In a concluded debate, everybody reads the way a guest does.
import { session } from './session.svelte';

export const onScreen = $state({ concluded: false });

export const writer = {
	get handle() {
		return onScreen.concluded ? '' : session.handle;
	},
	get user() {
		return onScreen.concluded ? null : session.user;
	}
};

/** For the pages of a debate and of a claim, as they are set up. */
export function readOnlyWhen(concluded: () => boolean) {
	$effect.pre(() => {
		onScreen.concluded = concluded();
		return () => (onScreen.concluded = false);
	});
}
