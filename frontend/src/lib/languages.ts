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

/** The little words of each language. Two languages can have the same one: the others of the text tell them apart. */
const WORDS = Object.fromEntries(Object.entries({
	en: 'the a an of and to is are was were be been should would could can will must do does did we they he she it its this that these those with without from by for at or not than more less what which who whom why how when where there have has had if',
	fr: "le la les l' un une des du de d' et est sont était être faut il elle ils elles nous vous ce cet cette ces avec sans dans pour par à au aux ou où ne n' pas plus moins que qu' qui quoi quel quelle quels quelles pourquoi comment quand se s' sa ses son leur leurs peut doit doivent en y ce j' m' t' c' jusqu' lorsqu' puisqu'",
	es: 'el la los las un una unos unas de del al y e o es son está están era ser hay debe deben debería deberían puede pueden se nos su sus lo que qué quién quiénes cuál cuáles cómo cuándo dónde por para con sin en entre sobre no más menos si sí este esta estos estas ese esa eso muy también pero porque ya',
	de: 'der die das den dem des ein eine einen einem einer eines und oder ist sind war waren sein wird werden soll sollen sollte sollten kann können muss müssen darf dürfen man wir sie er es ihr nicht kein keine mehr weniger als für mit ohne von vom zu zum zur im in auf aus bei nach über unter durch wie was wer wen warum wann wo welche welcher welches ob wenn dass auch noch nur',
	it: "il lo la i gli le l' un un' uno una di del dello della dell' dei degli delle e ed o è sono era essere c' ci si deve devono dovrebbe può possono bisogna che chi cosa cos' quale quali quanto come com' perché quando dove dov' per con senza da dal dalla dall' dai nel nello nella nell' nei nelle in al allo alla all' ai alle su sul sulla sull' tra fra non più meno questo questa quest' questi queste anche ma se",
	pt: 'o a os as um uma uns umas de do da dos das no na nos nas ao à aos às e ou é são está estão era ser há deve devem deveria deveriam pode podem se que quem qual quais como quando onde por pelo pela pelos pelas para com sem em entre sobre não mais menos sim este esta isso isto esse essa muito também mas porque já seu sua'
} satisfies Record<Locale, string>).map(([l, words]) => [l, new Set(words.split(' '))])) as Record<Locale, Set<string>>;

/** Letters and marks that one of them has alone. */
const MARKS: Partial<Record<Locale, RegExp>> = { es: /[¿¡ñ]/, de: /[ßäöü]/, pt: /[ãõ]/ };

/** The language that a text is written in, when its little words tell. */
export function guessLanguage(text: string): Locale | null {
	const words = text.toLowerCase().replaceAll('’', "'").split(/[^\p{L}']+/u).flatMap((w) => {
		const elided = w.match(/^(\p{L}+')(.+)$/u); // "l'air", "dell'aria"
		return elided ? [w, elided[1], elided[2]] : [w];
	});
	const seen = LOCALES.map(({ code }) => ({ code, n: words.filter((w) => WORDS[code].has(w)).length + (MARKS[code]?.test(text.toLowerCase()) ? 1 : 0) })).sort((a, b) => b.n - a.n);
	return seen[0].n > seen[1].n ? seen[0].code : null;
}

/** Which debates to list, from `?lang=`: those in the language of the site, in another one, or all of them. */
export function listedLanguage(url: URL): string | undefined {
	const asked = url.searchParams.get('lang');
	return asked === 'all' ? undefined : asked && /^[a-z]{2,3}$/.test(asked) ? asked : i18n.locale;
}
