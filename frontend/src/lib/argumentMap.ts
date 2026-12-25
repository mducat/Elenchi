// Where each point of a debate goes on its map. The theses are on the left, what bears on them
// to the right. A few points are written out, the way to the current one first; the others are
// dots, so that a large debate still shows whole.
import { inOrder, isObjection, pathTo, type Point } from './argumentTree';

export interface MapOptions {
	/** The point being looked at. */
	current?: Point | null;
	/** When only some points are looked for: these are the ones written out. */
	lit?: ((p: Point) => boolean) | null;
	/** Lines the text of a point takes in a box. */
	linesOf: (p: Point) => number;
	/** Width of a box, and the space to the next column. */
	width: number;
	gap: number;
	/** Height and width to stay within, as far as possible. */
	room: number;
	wide: number;
}
export interface MapItem {
	point: Point;
	/** Left edge, and middle. */
	x: number;
	y: number;
	/** Written out, on that many lines. */
	box?: { height: number; lines: number };
	/** How many points under it are not drawn. */
	folded: number;
}
export interface MapDrawing { items: MapItem[]; dot: number; width: number; height: number }

const LINE = 19;
/** What a box takes besides its text: its padding and the line that tells its state. */
const AROUND = 40;
/** Points with nothing drawn under them stand side by side. */
export const PER_ROW = 10;
const ROW = { min: 11, max: 22, comfortable: 13 };
/** Beyond that many lines of dots, the least discussed branches fold. */
const MAX_ROWS = 70;
const MARGIN = 20;
const MAX_BOXES = 16;

export function drawMap(theses: Point[], { current, lit, linesOf, width, gap, room, wide }: MapOptions): MapDrawing {
	const all = inOrder(theses);
	if (!all.length) return { items: [], dot: 0, width: 0, height: 0 };
	const under = new Map<Point, number>();
	for (const p of [...all].reverse()) under.set(p, p.children.reduce((n, c) => n + 1 + under.get(c)!, 0));
	// What supports first, then what objects; the most discussed on top.
	const children = new Map(all.map((p) => [p, [...p.children].sort((a, b) =>
		Number(isObjection(a)) - Number(isObjection(b)) || under.get(b)! - under.get(a)!)]));

	// ---- What is unfolded: the way to what the reader looks at, then the most discussed branches.
	const way = new Set(current ? pathTo(current) : []);
	const found = lit ? all.filter(lit) : [];
	const open = new Set<Point>([...theses, ...way, ...found.slice(0, 60).flatMap((p) => pathTo(p).slice(0, -1))]);
	// Reasons and objections do not share a row: one line leads to each row.
	const inRows = (points: Point[]) => {
		const rows: Point[][] = [];
		for (const side of [points.filter((p) => !isObjection(p)), points.filter(isObjection)])
			for (let i = 0; i < side.length; i += PER_ROW) rows.push(side.slice(i, i + PER_ROW));
		return rows;
	};
	// At worst, an unfolded point takes a row of its own on top of what is under it.
	const rowsOf = (p: Point) => Math.max(1, inRows(p.children).length);
	let rows = [...open].reduce((n, p) => n + rowsOf(p), 0);
	for (const p of [...all].sort((a, b) => under.get(b)! - under.get(a)!)) {
		if (!p.children.length || open.has(p) || !open.has(p.parent!) || rows + rowsOf(p) > MAX_ROWS) continue;
		open.add(p);
		rows += rowsOf(p);
	}
	const drawn = (p: Point) => (open.has(p) ? children.get(p)! : []);

	// ---- What is written out.
	const boxes = new Map<Point, { height: number; lines: number }>();
	const write = (p: Point, max: number) => {
		const lines = Math.min(max, linesOf(p));
		boxes.set(p, { lines, height: AROUND + LINE * lines });
	};
	const inGroup = (p: Point) => !!p.parent && !boxes.has(p) && !drawn(p).length;

	function place(row: number) {
		const size = new Map<Point, number>();
		const inner = new Map<Point, number>();
		const measure = (p: Point): number => {
			const kids = drawn(p);
			const h = kids.filter((c) => !inGroup(c)).reduce((n, c) => n + measure(c), 0) + inRows(kids.filter(inGroup)).length * row;
			inner.set(p, h);
			const box = boxes.get(p);
			const total = Math.max(box ? box.height + 12 : row, h + (kids.length > 1 ? 4 : 0));
			size.set(p, total);
			return total;
		};
		const height = theses.reduce((n, p) => n + measure(p) + 14, 0);
		return { row, size, inner, height };
	}

	theses.forEach((p) => write(p, !current || way.has(p) ? 6 : 2));
	way.forEach((p) => write(p, p === current ? 9 : 5));
	const writeFirst = (p: Point, reasons: number, objections: number) => {
		for (const c of drawn(p)) if (isObjection(c) ? objections-- > 0 : reasons-- > 0) write(c, 4);
	};
	if (current) {
		const against = current.children.filter(isObjection).length;
		writeFirst(current, Math.max(4, 7 - against), Math.max(3, 7 - (current.children.length - against)));
	} else if (!lit && theses.length <= 4) theses.forEach((p) => writeFirst(p, 1, 1));
	const columns = () => {
		const boxed = new Set([...boxes.keys()].map((p) => p.depth));
		const at = [MARGIN];
		for (let d = 0; d < Math.max(...all.map((p) => p.depth)); d++) at.push(at[d] + gap + (boxed.has(d) ? width : 0));
		return at;
	};
	// Then others, for as long as the debate stays within the room.
	const next = (lit ? found : all.filter((p) => p.children.length)).filter((p) => !p.elsewhere).sort((a, b) => under.get(b)! - under.get(a)!);
	let refused = 0;
	for (const p of next) {
		if (boxes.size >= MAX_BOXES || refused > 6) break;
		if (boxes.has(p) || !p.parent || !open.has(p.parent) || !(lit || boxes.has(p.parent))) continue;
		write(p, 4);
		if (place(lit ? ROW.min : ROW.comfortable).height > (lit ? room * 1.3 : room) || (!lit && columns()[p.depth] + width > wide)) {
			boxes.delete(p);
			refused++;
		}
	}

	// ---- The dots take what room is left.
	let fit = place(ROW.max);
	while (fit.row > ROW.min && fit.height > room) fit = place(fit.row - 1);
	const { row, size, inner } = fit;
	const dot = Math.min(15, row - 2);
	const height = Math.max(room, fit.height + 6);

	const x = columns();
	const items: MapItem[] = [];
	const put = (p: Point, top: number) => {
		const mid = top + size.get(p)! / 2;
		items.push({ point: p, x: x[p.depth], y: mid, box: boxes.get(p), folded: drawn(p).length ? 0 : under.get(p)! });
		let y = mid - inner.get(p)! / 2;
		const kids = drawn(p);
		for (const c of kids) {
			if (inGroup(c)) continue;
			put(c, y);
			y += size.get(c)!;
		}
		inRows(kids.filter(inGroup)).forEach((line, i) => line.forEach((c, j) => items.push({
			point: c, x: x[c.depth] + j * (dot + 4), y: y + (i + 0.5) * row, folded: under.get(c)!
		})));
	};
	let y = (height - fit.height) / 2 + 7;
	for (const p of theses) {
		put(p, y);
		y += size.get(p)! + 14;
	}
	return { items, dot, height, width: Math.max(...items.map((i) => i.x + (i.box ? width : dot))) + MARGIN };
}
