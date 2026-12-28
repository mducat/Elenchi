import { i18n, LOCALES, type Locale } from './i18n.svelte';

/** "fr-BE" is French. */
export const base = (language: string) => language.toLowerCase().split('-')[0];

/** As its own speakers call it. */
export function languageName(language: string): string {
	const known = LOCALES.find((l) => l.code === base(language));
	if (known) return known.name;
	try {
		return new Intl.DisplayNames([language], { type: 'language' }).of(language) ?? language;
	} catch {
		return language; // not the code of a language
	}
}

/** What to choose from: the languages of the site, and the one in place when it is another. */
export const languagesWith = (current: string) => [...new Set([...LOCALES.map((l) => l.code as string), base(current)])];

/** Words that one language has and not the other. */
const WORDS: Record<Locale, Set<string>> = {
	en: new Set('the of and to is are was were be been should would could can will must do does did we they he she it its this that these those with without from by for at an or not than more less what which who whom why how when where there have has had if'.split(' ')),
	fr: new Set('le la les un une des du de et est sont était être faut il elle ils elles nous vous ce cet cette ces avec sans dans pour par au aux ou où ne pas plus moins que qui quoi quel quelle quels quelles pourquoi comment quand se sa ses son leur leurs peut doit doivent en y a-t-il est-ce'.split(' '))
};

/** The language that a text is written in, when its little words tell. */
export function guessLanguage(text: string): Locale | null {
	const words = text.toLowerCase().replaceAll('’', "'").split(/[^\p{L}'-]+/u).flatMap((w) => {
		const elided = w.match(/^(?:l|d|j|m|t|s|c|n|qu|jusqu|lorsqu|puisqu)'(.+)$/); // "l'air"
		return elided ? ['le', elided[1]] : [w];
	});
	const seen = (l: Locale) => words.filter((w) => WORDS[l].has(w)).length;
	const [en, fr] = [seen('en'), seen('fr')];
	return en === fr ? null : en > fr ? 'en' : 'fr';
}

/** Which debates to list, from `?lang=`: those in the language of the site, in another one, or all of them. */
export function listedLanguage(url: URL): string | undefined {
	const asked = url.searchParams.get('lang');
	return asked === 'all' ? undefined : asked && /^[a-z]{2,3}$/.test(asked) ? asked : i18n.locale;
}
