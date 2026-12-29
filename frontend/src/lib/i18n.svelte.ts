// Minimal, dependency-free UI translation.
//
//   t('debate.contribute')                    → "Contribute" / "Contribuer"
//   t('count.arguments', { n: 3 })            → "3 arguments"
//   t('debates.created', { name: 'Martin' })  → interpolates {name}
//
// A message is a string or, when it depends on a count `n`, a { one, other } pair chosen
// with Intl.PluralRules — so French gets "0 thèse" and "1 thèse", English "0 claims".
// The locale is reactive ($state): every template that calls t() re-renders on switch.
// It is also sent to the API as Accept-Language, which localizes server-written text
// (the debate overview, the scheme catalog and its critical questions).
import { en, type Catalog, type Msg } from './i18n/en';

export type MessageKey = keyof typeof en;
export const LOCALES = [
	{ code: 'en', name: 'English' },
	{ code: 'fr', name: 'Français' },
	{ code: 'es', name: 'Español' },
	{ code: 'de', name: 'Deutsch' },
	{ code: 'it', name: 'Italiano' },
	{ code: 'pt', name: 'Português' }
] as const;
export type Locale = (typeof LOCALES)[number]['code'];

/** English comes with the page: its text stands in for what another language lacks. The others are fetched when chosen. */
const LOADERS: Record<Exclude<Locale, 'en'>, () => Promise<Catalog>> = {
	fr: () => import('./i18n/fr').then((m) => m.fr),
	es: () => import('./i18n/es').then((m) => m.es),
	de: () => import('./i18n/de').then((m) => m.de),
	it: () => import('./i18n/it').then((m) => m.it),
	pt: () => import('./i18n/pt').then((m) => m.pt)
};
const loaded: Partial<Record<Locale, Catalog>> = { en };
const KEY = 'elenchi.locale';

const known = (code: string | null | undefined) => LOCALES.find((l) => l.code === code)?.code;

function initial(): Locale {
	try {
		const saved = known(localStorage.getItem(KEY));
		if (saved) return saved;
	} catch {
		/* storage unavailable */
	}
	const asked = typeof navigator === 'undefined' ? [] : (navigator.languages ?? [navigator.language]);
	return asked.map((l) => known(l?.toLowerCase().split('-')[0])).find((l) => l) ?? 'en';
}

export const i18n = $state({ locale: initial() });

async function load(l: Locale) {
	if (l !== 'en') loaded[l] ??= await LOADERS[l]();
}

/** The texts of the first language are here. The page waits for it, so that it never shows in English first. */
export const ready = load(i18n.locale).catch(() => {
	i18n.locale = 'en'; // for this time: the choice stays saved
});

let wanted: Locale | undefined;
/** Once its texts are here: until then, or if they cannot be fetched, the page keeps its language. */
export async function setLocale(l: Locale) {
	wanted = l;
	await load(l);
	if (wanted !== l) return; // another was chosen meanwhile
	i18n.locale = l;
	try {
		localStorage.setItem(KEY, l);
	} catch {
		/* keep in memory */
	}
	if (typeof document !== 'undefined') document.documentElement.lang = l;
}

/** French puts a space by some marks: a line must not break on it. */
export const unbroken = (s: string) => s.replace(/« /g, '«\u00a0').replace(/ (?=[»:;?!])/g, '\u00a0');

/** With the quotation marks of the language of the site. */
const QUOTES: Record<Locale, [string, string]> = { en: ['“', '”'], fr: ['«\u00a0', '\u00a0»'], es: ['«', '»'], de: ['„', '“'], it: ['«', '»'], pt: ['“', '”'] };
export const quoted = (s: string) => QUOTES[i18n.locale].join(s);

type Params = Record<string, string | number>;

function format(msg: Msg, params?: Params): string {
	let s: string;
	if (typeof msg === 'string') s = msg;
	else {
		const n = Number(params?.n ?? 0);
		s = new Intl.PluralRules(i18n.locale).select(n) === 'one' ? msg.one : msg.other;
	}
	if (i18n.locale === 'fr') s = unbroken(s);
	if (!params) return s;
	return s.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));
}

/** Translates a key of the English catalog (falls back to English). */
export function t(key: MessageKey, params?: Params): string {
	return format(loaded[i18n.locale]?.[key] ?? en[key], params);
}

/** For keys built at runtime (e.g. `status.${code}`): returns `fallback` when unknown. */
export function tOr(key: string, fallback: string, params?: Params): string {
	const msg = (loaded[i18n.locale] as Record<string, Msg> | undefined)?.[key] ?? (en as Record<string, Msg>)[key];
	return msg === undefined ? fallback : format(msg, params);
}

/** Statement kind badge, e.g. FACT → "FAIT". */
export const kindLabel = (k: string | undefined) => (k ? tOr(`kind.${k}`, k) : '');
/** A value that arguments appeal to, from the list of the server; one added there since keeps its own words. */
export const nameOfValue = (v: { name: string }) => tOr(`value.${v.name}`, v.name.replaceAll('_', ' '));
export const definitionOfValue = (v: { name: string; definition: string }) => tOr(`value.${v.name}.definition`, v.definition);
/** Any status code, lower-case by default. */
export const statusLabel = (s: string | undefined) => (s ? tOr(`status.${s}`, s.replaceAll('_', ' ').toLowerCase()) : '');

/** "just now", "5 min ago", "il y a 3 h"… then a localized date. */
export function ago(iso: string): string {
	const s = (Date.now() - new Date(iso).getTime()) / 1000;
	const rtf = new Intl.RelativeTimeFormat(i18n.locale, { numeric: 'auto', style: 'short' });
	if (s < 60) return t('time.justNow');
	if (s < 3600) return rtf.format(-Math.floor(s / 60), 'minute');
	if (s < 86400) return rtf.format(-Math.floor(s / 3600), 'hour');
	return new Date(iso).toLocaleDateString(i18n.locale);
}
/** "24 December 2026", "24 décembre 2026". */
const FIRST: Partial<Record<Locale, string>> = { fr: '1er ', it: '1º ', pt: '1º ' };
export const day = (iso: string) => new Date(iso).toLocaleDateString(i18n.locale, { day: 'numeric', month: 'long', year: 'numeric' }).replace(/^1 (?=\D)/, FIRST[i18n.locale] ?? '1 ');
