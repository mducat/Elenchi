// One colour per type of argument, one for objections, and one for each sort of point that
// stands for itself (see `lookOf`). Each can be changed by the reader; the choice is kept in
// this browser and serves in both themes.
import { t, tOr } from './i18n.svelte';
import { theme } from './theme.svelte';

const KEY = 'elenchi.typeColours';

/** Light, then dark; always read under a dark text, like the claims in app.css. */
const DEFAULTS: Record<string, [string, string]> = {
	practical_reasoning: ['#d3c6ff', '#bba8ff'],
	consequences: ['#ffd88f', '#ffc973'],
	expert_opinion: ['#b3d9ff', '#93cbff'],
	causal_reasoning: ['#a5ebcb', '#86e3bd'],
	correlation_to_cause: ['#a3e6ee', '#7fd8e4'],
	analogy: ['#f6c3ee', '#efa6e4'],
	sign: ['#ddeb8c', '#cde06a'],
	definition: ['#ffc9a3', '#ffb380'],
	objection: ['#ffb3ad', '#ff9c94']
};
/** The types a point can be given. */
export const TYPES = Object.keys(DEFAULTS).filter((type) => type !== 'objection');
/** Stronger, or without a hue: they are not reasons. A definition has the colour of the arguments that rest on one. */
const SORTS: Record<string, [string, string]> = {
	answer: ['#2450a8', '#5c92ff'],
	thesis: ['#cbd2dd', '#a7b1c2'],
	concept: ['#94410b', '#ff8b3d']
};
const NEUTRAL: [string, string] = ['#dfe3e9', '#b9bfca'];
/** Offered first by the colour picker. */
export const PRESETS = [...Object.values(DEFAULTS).map((c) => c[0]), ...Object.values(SORTS).map((c) => c[0]), NEUTRAL[0]];

const HEX = /^#[0-9a-f]{6}$/i;

function load(): Record<string, string> {
	try {
		const kept = JSON.parse(localStorage.getItem(KEY) ?? '{}') as Record<string, unknown>;
		return Object.fromEntries(Object.entries(kept).filter((e): e is [string, string] => typeof e[1] === 'string' && HEX.test(e[1])));
	} catch {
		return {}; // no storage, or something else's
	}
}
let chosen = $state<Record<string, string>>(load());

function keep() {
	try {
		localStorage.setItem(KEY, JSON.stringify(chosen));
	} catch {
		/* storage unavailable: until the page is reloaded */
	}
}
export function setColour(type: string, colour: string) {
	if (!HEX.test(colour)) return;
	chosen[type] = colour;
	keep();
}
export function resetColours() {
	chosen = {};
	keep();
}
export const isChanged = () => Object.keys(chosen).length > 0;

export const colourOf = (type: string): string => chosen[type] ?? (DEFAULTS[type] ?? SORTS[type] ?? NEUTRAL)[theme.dark ? 1 : 0];

const SORT_NAMES = { answer: 'steps.possibleAnswer', thesis: 'steps.thesis', concept: 'steps.concept', objection: 'steps.objection' } as const;
/** What a colour stands for, in words. */
export const lookName = (type: string): string => (type in SORT_NAMES ? t(SORT_NAMES[type as keyof typeof SORT_NAMES]) : tOr(`scheme.${type}`, type));

/** The text colour that reads best on a background: dark ink unless the colour is too deep. */
export function inkOn(colour: string): string {
	const [r, g, b] = [1, 3, 5].map((i) => {
		const c = parseInt(colour.slice(i, i + 2), 16) / 255;
		return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
	});
	const l = 0.2126 * r + 0.7152 * g + 0.0722 * b;
	if ((l + 0.05) / 0.06 >= 4.5) return '#17191d';
	return 1.05 / (l + 0.05) >= 4.5 ? '#ffffff' : '#000000';
}

/** Inline style of anything drawn in the colour of a type. */
export const tint = (type: string): string => `--t:${colourOf(type)};--t-ink:${inkOn(colourOf(type))}`;
