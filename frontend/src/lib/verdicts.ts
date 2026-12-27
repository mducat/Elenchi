// What figures say of a forecast. The server decides (predictions.go): this is for the figures that a reader tries.
import type { Forecast, ForecastVerdict } from './types';

export type Expected = Pick<Forecast, 'low' | 'high'>;

export function verdictOf({ low, high }: Expected, margin: number, values: number[]): ForecastVerdict {
	const one = (v: number): ForecastVerdict => {
		const near = (x?: number) => x !== undefined && Math.abs(v - x) <= margin;
		if (margin > 0 && (near(low) || near(high))) return 'TOO_CLOSE';
		return (low !== undefined && v < low) || (high !== undefined && v > high) ? 'MISSED' : 'HELD';
	};
	const all = values.map(one);
	return all.every((v) => v === all[0]) ? all[0] : 'AMBIGUOUS';
}
