// The calculation of a debate, worked out in the browser so that one can try things in it. The server reads the same
// language and has the last word (backend/internal/calc): backend/internal/calc/testdata/cases.json holds both to the
// same results. A formula is read here, never run as code.
import type { CalcChange, CalcLine, CalcModel, CalcStock, CalcValue } from './types';

export type CalcErrorCode = 'too_long' | 'too_deep' | 'unexpected' | 'incomplete' | 'parenthesis' | 'number' | 'unknown_function' | 'arguments'
	| 'unknown_name' | 'loop' | 'division' | 'delay' | 'not_a_number' | 'missing' | 'taken';

export class CalcError extends Error {
	/** `what` is the word or the sign that is wrong, or the id of what holds it. */
	constructor(public code: CalcErrorCode, public what = '') {
		super(what ? `${code}: ${what}` : code);
	}
}

export type Op = '+' | '-' | '*' | '/' | '**' | '>' | '>=' | '<' | '<=' | '==';
type Fn = 'min' | 'max' | 'when' | 'delay';
export type Formula = { number: number } | { name: string } | { year: true } | { minus: Formula } | { op: Op; a: Formula; b: Formula } | { fn: Fn; args: Formula[] };

/** What a camp did to a value, a line or a stock, on top of what it is. */
type Marked<T> = T & { changed?: 'set' | 'add'; why?: string };
export type CalcNode = Marked<CalcValue> | Marked<CalcLine> | Marked<CalcStock>;
export type Applied = Omit<CalcModel, 'values' | 'lines' | 'stocks'> & { values: Marked<CalcValue>[]; lines: Marked<CalcLine>[]; stocks: Marked<CalcStock>[] };

const ARGS: Record<Fn, number> = { min: 0, max: 0, when: 3, delay: 2 };
const MAX = { formula: 1000, depth: 40, args: 10 };

export function parse(text: string): Formula {
	if (new TextEncoder().encode(text).length > MAX.formula) throw new CalcError('too_long');
	const tokens = text.match(/\d+\.?\d*|\.\d+|[A-Za-z_][A-Za-z0-9_]*|\*\*|>=|<=|==|[^ \t\n\r]/gu) ?? [];
	let at = 0;
	let depth = 0;
	const take = (x: string) => tokens[at] === x && !!++at;
	const close = () => {
		if (!take(')')) throw new CalcError('parenthesis', tokens[at] ?? '');
	};
	const chain = (part: () => Formula, ops: Op[]) => () => {
		let a = part();
		while (ops.includes(tokens[at] as Op)) a = { op: tokens[at++] as Op, a, b: part() };
		return a;
	};
	const atom = (): Formula => {
		const x = tokens[at++];
		if (x === undefined) throw new CalcError('incomplete');
		if (x === '(') {
			const inside = comparison();
			close();
			return inside;
		}
		if (/^[\d.]/.test(x) && x !== '.') {
			if (!Number.isFinite(+x)) throw new CalcError('number', x);
			return { number: +x };
		}
		if (/^[A-Za-z_]/.test(x)) {
			if (!take('(')) return x === 'year' ? { year: true } : { name: x };
			if (!Object.hasOwn(ARGS, x)) throw new CalcError('unknown_function', x);
			const fn = x as Fn;
			const args = [comparison()];
			while (take(',')) args.push(comparison());
			if ((ARGS[fn] && args.length !== ARGS[fn]) || args.length > MAX.args) throw new CalcError('arguments', x);
			close();
			return { fn, args };
		}
		throw new CalcError('unexpected', x);
	};
	/** A sign comes after a power: -2 ** 2 is -4. */
	const signed = (): Formula => {
		if (++depth > MAX.depth) throw new CalcError('too_deep');
		try {
			if (take('-')) return { minus: signed() };
			const a = atom();
			return take('**') ? { op: '**', a, b: signed() } : a;
		} finally {
			depth--;
		}
	};
	const sum = chain(chain(signed, ['*', '/']), ['+', '-']);
	const comparison = (): Formula => {
		const a = sum();
		return ['>', '>=', '<', '<=', '=='].includes(tokens[at]) ? { op: tokens[at++] as Op, a, b: sum() } : a;
	};
	const all = comparison();
	if (at < tokens.length) throw new CalcError('unexpected', tokens[at]);
	return all;
}

/** The ids that a formula uses, in order. */
export function names(f: Formula, found = new Set<string>()): Set<string> {
	if ('name' in f) found.add(f.name);
	else if ('minus' in f) names(f.minus, found);
	else if ('op' in f) [f.a, f.b].forEach((x) => names(x, found));
	else if ('fn' in f) f.args.forEach((x) => names(x, found));
	return found;
}

/** The calculation with some changes, which stay marked on what they touch. */
export function apply(model: CalcModel | Applied, changes: CalcChange[]): Applied {
	const m = structuredClone(model) as Applied;
	const all = { value: m.values, line: m.lines, stock: m.stocks } as Record<string, CalcNode[]>;
	for (const { op, part, why, ...fields } of changes) {
		const holder = Object.values(all).find((list) => list.some((x) => x.id === fields.id));
		const now = holder?.find((x) => x.id === fields.id);
		if (op === 'add') {
			if (now) throw new CalcError('taken', fields.id);
			const empty = part === 'value' ? { name: '', unit: '', kind: 'assumed', value: 0 } : part === 'line' ? { name: '', unit: '', formula: '' } : { name: '', unit: '', start: '', change: '' };
			all[part!].push({ ...empty, ...fields, changed: 'add', why } as CalcNode);
			continue;
		}
		if (!now || (op === 'set' && !all[part!].includes(now))) throw new CalcError('missing', fields.id);
		if (op === 'remove') {
			holder!.splice(holder!.indexOf(now), 1);
			continue;
		}
		Object.assign(now, fields, { changed: now.changed ?? 'set', why: why ?? now.why });
		if ('value' in now) { // whoever only gives another value contests the range that leaves it out as well
			if (fields.low === undefined && now.low !== undefined && now.value < now.low) now.low = now.value;
			if (fields.high === undefined && now.high !== undefined && now.value > now.high) now.high = now.value;
		}
	}
	return m;
}

export class Run {
	readonly formulas = new Map<string, Formula>();
	private readonly starts = new Map<string, Formula>();
	private done = new Map<string, number>();
	private doing = new Set<string>();
	private constructor(readonly model: CalcModel | Applied, private values: Map<string, number>) {}

	static of(model: CalcModel | Applied): Run {
		const run = new Run(model, new Map(model.values.map((v) => [v.id, v.value])));
		for (const l of model.lines) run.formulas.set(l.id, parse(l.formula));
		for (const s of model.stocks) {
			run.starts.set(s.id, parse(s.start));
			run.formulas.set(s.id, parse(s.change));
		}
		for (const f of [...run.formulas.values(), ...run.starts.values()])
			for (const x of names(f)) if (!run.values.has(x) && !run.formulas.has(x)) throw new CalcError('unknown_name', x);
		return run;
	}

	/** The same calculation with other values. */
	with(tried: Record<string, number>): Run {
		const other = new Run(this.model, new Map([...this.values, ...Object.entries(tried).filter(([id]) => this.values.has(id))]));
		this.formulas.forEach((f, id) => other.formulas.set(id, f));
		this.starts.forEach((f, id) => other.starts.set(id, f));
		return other;
	}

	get(id: string, year: number): number {
		const value = this.values.get(id);
		if (value !== undefined) return value;
		const key = `${id} ${year}`;
		const known = this.done.get(key);
		if (known !== undefined) return known;
		if (this.doing.has(key)) throw new CalcError('loop', id);
		this.doing.add(key);
		try {
			const start = this.starts.get(id);
			const first = this.model.years[0];
			const x = !start ? this.work(this.formulas.get(id)!, year)
				: year <= first ? this.work(start, first)
				: this.get(id, year - 1) + this.work(this.formulas.get(id)!, year - 1);
			if (!Number.isFinite(x)) throw new CalcError('not_a_number', id);
			this.done.set(key, x);
			return x;
		} finally {
			this.doing.delete(key);
		}
	}

	private work(f: Formula, year: number): number {
		if ('number' in f) return f.number;
		if ('year' in f) return year;
		if ('name' in f) return this.get(f.name, year);
		if ('minus' in f) return -this.work(f.minus, year);
		if ('fn' in f) {
			if (f.fn === 'when') return this.work(f.args[this.work(f.args[0], year) ? 1 : 2], year);
			if (f.fn === 'delay') {
				const by = this.work(f.args[1], year);
				if (!(by >= 0)) throw new CalcError('delay');
				return this.work(f.args[0], Math.max(this.model.years[0], year - Math.trunc(by)));
			}
			return Math[f.fn](...f.args.map((x) => this.work(x, year)));
		}
		const [a, b] = [this.work(f.a, year), this.work(f.b, year)];
		switch (f.op) {
			case '+': return a + b;
			case '-': return a - b;
			case '*': return a * b;
			case '/':
				if (!b) throw new CalcError('division');
				return a / b;
			case '**': return a ** b;
			case '>': return +(a > b);
			case '>=': return +(a >= b);
			case '<': return +(a < b);
			case '<=': return +(a <= b);
			default: return +(a === b);
		}
	}

	/** The outcome in its year. */
	get result(): number {
		return this.get(this.model.outcome.id, this.model.outcome.year);
	}

	/** The outcome every year. */
	get series(): { year: number; value: number }[] {
		const [first, last] = this.model.years;
		return Array.from({ length: last - first + 1 }, (_, i) => ({ year: first + i, value: this.get(this.model.outcome.id, first + i) }));
	}

	/** Where each value that is not a decision can bring the outcome, the heaviest first. */
	weights(): Map<string, [number, number]> {
		const out: [string, [number, number]][] = [];
		for (const v of this.model.values) {
			if (v.kind === 'decision' || v.low === undefined || v.high === undefined) continue;
			try {
				const ends = [v.low, v.high].map((x) => this.with({ [v.id]: x }).result).sort((a, b) => a - b);
				if (ends[0] !== ends[1]) out.push([v.id, [ends[0], ends[1]]]);
			} catch {
				/* its range breaks the calculation: nothing to say of it */
			}
		}
		return new Map(out.sort(([, a], [, b]) => b[1] - b[0] - (a[1] - a[0])));
	}

	/** What an id is worked out from. */
	inputs(id: string): string[] {
		const f = this.formulas.get(id);
		return f ? [...names(f)] : [];
	}

	/** The shortest way from the outcome down to an id. */
	path(id: string): string[] {
		const from = this.model.outcome.id;
		const ways: string[][] = [[from]];
		const seen = new Set([from]);
		for (let way = ways.shift(); way; way = ways.shift()) {
			const at = way[way.length - 1];
			if (at === id) return way;
			const start = this.starts.get(at);
			for (const x of [...this.inputs(at), ...(start ? names(start) : [])]) if (!seen.has(x)) {
				seen.add(x);
				ways.push([...way, x]);
			}
		}
		return [id];
	}
}

export interface Answer { name: string; run: Run; /** The ids that it changes or adds. */ changed: Set<string> }
type Ranged = CalcValue & { low: number; high: number };
const ranged = (m: CalcModel | Applied) => m.values.flatMap((v) => (v.kind !== 'decision' && v.low !== undefined && v.high !== undefined ? [v as Ranged] : []));

/** The least and the most that a result comes to when one value alone moves within its range. */
export function span(run: Run): [number, number] | null {
	const ends = [run.result, ...[...run.weights().values()].flat()];
	const [low, high] = [Math.min(...ends), Math.max(...ends)];
	return low < high ? [low, high] : null;
}

const SHOWN = 3; // values without a source
const WEIGHS = 0.05; // of the result or of the goal: what one has to move to be told, as in scripts/calculate.py

/** What a calculation rests on: how many of its starting values come from a page, those without one that weigh the most, and one
 *  that would put another answer first if it alone were at an end of its range. */
export function footing(shared: Run, answers: Answer[]) {
	const given = shared.model.values.filter((v) => v.kind !== 'decision');
	const least = WEIGHS * Math.max(Math.abs(shared.result), Math.abs(shared.model.outcome.goal));
	const heavy = [...shared.weights()].flatMap(([id, [a, b]]) => {
		const value = given.find((v) => v.id === id);
		return value && value.kind !== 'sourced' && !value.url && Math.abs(a - b) > least ? [{ value, low: Math.min(a, b), high: Math.max(a, b) }] : [];
	}).slice(0, SHOWN);
	const gain = shared.model.outcome.goal_direction === 'at_most' ? -1 : 1;
	const first = (results: number[]) => results.reduce((best, r, i) => (gain * (r - results[best]) > 0 ? i : best), 0);
	const now = answers.map((a) => a.run.result);
	const best = first(now);
	let turn: { value: Ranged; at: number; name: string; /** The answer that has its own figure for this value, if only it moves. */ of?: string; by: number } | undefined;
	/** With a value at each end, in some of the answers only. */
	const moves = (value: Ranged, some: (a: Answer) => boolean, of?: string) => {
		for (const at of [value.low, value.high])
			try {
				const then = answers.map((a, i) => (some(a) ? a.run.with({ [value.id]: at }).result : now[i]));
				const by = gain * (then[first(then)] - then[best]);
				if (by > (turn?.by ?? 0)) turn = { value, at, name: answers[first(then)].name, of, by };
			} catch {
				/* its range breaks the calculation: nothing to say of it */
			}
	};
	if (answers.length > 1) {
		for (const v of ranged(shared.model)) moves(v, (a) => !a.changed.has(v.id));
		for (const a of answers) for (const v of ranged(a.run.model)) if (a.changed.has(v.id)) moves(v, (x) => x === a, a.name);
	}
	return { sourced: given.filter((v) => v.kind === 'sourced').length, of: given.length, heavy, turn, compared: answers.length > 1 };
}

/** Whether an answer brings nothing, or does worse than nothing. */
export const useless = (answer: Run, shared: Run) => (shared.model.outcome.goal_direction === 'at_most' ? answer.result >= shared.result : answer.result <= shared.result);

/** What was corrected for everybody and that a version has in its own former way, without a word: its result does not compare with the others. */
export const outdated = (v: { behind: { id: string; why?: string }[] }) => v.behind.filter((b) => !b.why).map((b) => b.id);

/** What a version and the shared calculation come to in the first year, when they are apart already: a part of the gap can come from how it counts. */
export function apart(answer: Run, shared: Run): { mine: number; shared: number; year: number } | null {
	const [mine, base] = [answer.series[0], shared.series[0]];
	return Math.abs(mine.value - base.value) > 0.005 * Math.abs(base.value) ? { mine: mine.value, shared: base.value, year: base.year } : null;
}

/** The decisions that a version made only after the critiques, and it without them. */
export function late(shared: CalcModel, first: CalcChange[], changes: CalcChange[]): { ids: string[]; without: Run | null } {
	const now = new Map(apply(shared, changes).values.map((v) => [v.id, v]));
	const was = new Map(shared.values.map((v) => [v.id, v]));
	const ids = [...new Set(changes.map((c) => c.id))].filter((id) => now.get(id)?.kind === 'decision' && now.get(id)!.value !== was.get(id)?.value && !first.some((c) => c.id === id));
	let without: Run | null = null;
	try {
		if (ids.length) without = Run.of(apply(shared, changes.filter((c) => !ids.includes(c.id))));
		void without?.series;
	} catch {
		without = null; // the rest hangs on them
	}
	return { ids, without };
}

export const nodes = (m: CalcModel | Applied): CalcNode[] => [...m.lines, ...m.stocks, ...m.values];

/** The part of a formula as it is read: a piece of text, or the name of something. */
export type Word = { text: string } | { id: string };
export interface Phrases { year: string; when: [string, string, string, string]; ago: [string, string]; first: string; most: [string, string]; least: [string, string]; number: (x: number) => string }

/** A formula in words, for whoever does not read it as it is written. */
export function words(f: Formula, p: Phrases, span: number): Word[] {
	const say = (x: Formula) => words(x, p, span);
	const text = (s: string): Word => ({ text: s });
	if ('number' in f) return [text(p.number(f.number))];
	if ('name' in f) return [{ id: f.name }];
	if ('year' in f) return [text(p.year)];
	const rank = (x: Formula) => ('minus' in x ? 1.5 : !('op' in x) ? 9 : x.op === '**' ? 3 : '*/'.includes(x.op) ? 2 : '+-'.includes(x.op) ? 1 : 0);
	const within = (x: Formula, wrap: boolean) => (wrap ? [text('('), ...say(x), text(')')] : say(x));
	if ('minus' in f) return [text('−'), ...within(f.minus, rank(f.minus) < 3)];
	if ('fn' in f) {
		const list = (xs: Formula[]) => xs.flatMap((x, i) => (i ? [text(' ; '), ...say(x)] : say(x)));
		if (f.fn === 'when') return [text(p.when[0]), ...say(f.args[0]), text(p.when[1]), ...say(f.args[1]), text(p.when[2]), ...say(f.args[2]), text(p.when[3])];
		if (f.fn === 'delay') {
			const by = f.args[1];
			const what = within(f.args[0], rank(f.args[0]) < 9);
			return 'number' in by && by.number >= span ? [...what, text(` ${p.first}`)] : [...what, text(` ${p.ago[0]}`), ...say(by), text(p.ago[1])];
		}
		const [open, end] = f.fn === 'max' ? p.most : p.least;
		return [text(open), ...list(f.args), text(end)];
	}
	const sign = { '+': '+', '-': '−', '*': '×', '/': '÷', '**': '^', '>': '>', '>=': '≥', '<': '<', '<=': '≤', '==': '=' }[f.op];
	const mine = rank(f);
	return [...within(f.a, rank(f.a) < mine || (f.op === '**' && rank(f.a) === mine)), text(` ${sign} `), ...within(f.b, rank(f.b) < mine || (rank(f.b) === mine && (f.op === '-' || f.op === '/')))];
}
