import { join } from 'node:path';

/** Where the pictures go, on the disk of whoever runs this: git ignores it. */
export const OUT = process.env.SHOTS_DIR ?? join(import.meta.dirname, '..', 'shots-out');
export const SCENE = join(OUT, 'scene.json');

/** The debates and people the pictures show. All invented. */
export interface Scene {
	posts: string; // a debate written as messages, read by the analysis
	heated: string; // two answers, incivility, moderation
	tram: string; // a small one, with proposals of a language model and groups to compare
	freedom: string; // at its first step: two definitions of freedom
	senses: string; // the same debate later, where a word is taken in two senses
	concluded: string;
	thesis: string; // the answer of the tram debate
	group: string;
	invite: string;
	action: string; // a moderation action
}
