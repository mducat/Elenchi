import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { apply, CalcError, Run } from '../src/lib/calc';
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
