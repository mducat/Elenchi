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
import { en, type Msg } from './i18n/en';
import { fr } from './i18n/fr';

export type Locale = 'en' | 'fr';
export type MessageKey = keyof typeof en;
export const LOCALES: { code: Locale; label: string; name: string }[] = [
	{ code: 'en', label: 'EN', name: 'English' },
	{ code: 'fr', label: 'FR', name: 'Français' }
];

const DICTS: Record<Locale, Record<MessageKey, Msg>> = { en, fr };
const KEY = 'elenchi.locale';

function initial(): Locale {
	try {
		const saved = localStorage.getItem(KEY);
		if (saved === 'en' || saved === 'fr') return saved;
	} catch {
		/* storage unavailable */
	}
	if (typeof navigator !== 'undefined' && navigator.language?.toLowerCase().startsWith('fr')) return 'fr';
	return 'en';
}

export const i18n = $state({ locale: initial() as Locale });

export function setLocale(l: Locale) {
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
export const quoted = (s: string) => (i18n.locale === 'fr' ? `«\u00a0${s}\u00a0»` : `“${s}”`);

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
	return format(DICTS[i18n.locale][key] ?? en[key], params);
}

/** For keys built at runtime (e.g. `status.${code}`): returns `fallback` when unknown. */
export function tOr(key: string, fallback: string, params?: Params): string {
	const msg = (DICTS[i18n.locale] as Record<string, Msg>)[key] ?? (en as Record<string, Msg>)[key];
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
export const day = (iso: string) => new Date(iso).toLocaleDateString(i18n.locale, { day: 'numeric', month: 'long', year: 'numeric' }).replace(/^1 (?=\D)/, i18n.locale === 'fr' ? '1er ' : '1 ');
