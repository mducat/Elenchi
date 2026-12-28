import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { apply, CalcError, footing, late, Run, span, useless } from '../src/lib/calc';
import type { CalcChange, CalcModel } from '../src/lib/types';

// The browser and the server work out calculations apart: the same cases hold both.
const cases: {
	model: CalcModel;
	versions: { name: string; changes: CalcChange[]; series: number[] }[];
	formulas: { formula: string; value?: number; error?: string }[];
} = JSON.parse(readFileSync('../backend/internal/calc/testdata/cases.json', 'utf8'));

test('the browser works out the calculations of the server', () => {
	for (const v of cases.versions) {
		const run = Run.of(apply(cases.model, v.changes));
		run.series.forEach((x, i) => expect(x.value, `${v.name} in ${x.year}`).toBeCloseTo(v.series[i], 9));
	}
});

test('the browser reads the formulas of the server', () => {
	for (const c of cases.formulas) {
		const model: CalcModel = {
			years: [2025, 2030], outcome: { id: 'test', name: 'Test', unit: '', year: 2027, goal: 0, goal_direction: 'at_least' },
			values: [{ id: 'a', name: 'A', unit: '', kind: 'decision', value: 2 }], lines: [{ id: 'test', name: 'Test', unit: '', formula: c.formula }],
			stocks: [{ id: 'grows', name: 'Grows', unit: '', start: '1', change: 'a' }], left_out: []
		};
		let got: number | string;
		try {
			got = Run.of(model).result;
		} catch (e) {
			got = e instanceof CalcError ? e.code : String(e);
		}
		if (c.error) expect(got, c.formula).toBe(c.error);
		else expect(got, c.formula).toBeCloseTo(c.value!, 9);
	}
});

test('what a comparison of answers rests on, and what was added after the critiques', () => {
	const shared: CalcModel = {
		years: [2025, 2030], outcome: { id: 'lack', name: 'Lack', unit: '', year: 2030, goal: 0, goal_direction: 'at_most' },
		values: [{ id: 'need', name: 'Need', unit: '', kind: 'sourced', value: 100, low: 50, high: 150 }, { id: 'pace', name: 'Pace', unit: '', kind: 'assumed', value: 10, low: 5, high: 20 }, { id: 'teams', name: 'Teams', unit: '', kind: 'decision', value: 0 }],
		lines: [{ id: 'lack', name: 'Lack', unit: '', formula: 'need - pace - teams' }], stocks: [], left_out: []
	};
	const set = (id: string, value: number, more = {}): CalcChange => ({ op: 'set', part: 'value', id, value, ...more });
	const answer = (name: string, changes: CalcChange[]) => ({ name, run: Run.of(apply(shared, changes)), changed: new Set(changes.map((c) => c.id)) });
	const base = Run.of(shared);

	const near = footing(base, [answer('A', [set('teams', 14)]), answer('B', [set('pace', 20, { low: 8, high: 30 })])]);
	expect(near).toMatchObject({ sourced: 1, of: 2, heavy: [{ value: { id: 'pace' }, low: 80, high: 95 }], turn: { value: { id: 'pace' }, at: 30, name: 'B', of: 'B' } });
	expect(footing(base, [answer('A', [set('teams', 60)]), answer('B', [set('teams', 10)])]).turn).toBeUndefined(); // what they share moves both alike
	expect(span(base)).toEqual([40, 140]); // what has a source moves it too
	expect(useless(answer('C', [set('pace', 5)]).run, base)).toBe(true);
	expect(useless(answer('A', [set('teams', 1)]).run, base)).toBe(false);

	const added = late(shared, [set('pace', 5)], [set('pace', 5), set('teams', 40)]);
	expect([added.ids, added.without?.result]).toEqual([['teams'], 95]);
	expect(late(shared, [set('teams', 40)], [set('teams', 40), set('teams', 30)]).ids).toEqual([]);
});
