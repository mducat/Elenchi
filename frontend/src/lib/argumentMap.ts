// Where each point of a debate goes on its map. The theses are on the left, what bears on them
// to the right. A few points are written out, the way to the current one first; the others are
// dots, so that a large debate still shows whole.
import { inOrder, isObjection, lookOf, pathTo, typeOf, type Point } from './argumentTree';

export interface MapOptions {
	/** The point being looked at. */
	current?: Point | null;
	/** When only some points are looked for: these are the ones written out. */
	lit?: ((p: Point) => boolean) | null;
	/** Lines the text of a point takes in a box. */
	linesOf: (p: Point) => number;
	/** Width of a box, the most it can be, and the space to the next column. */
	widthOf: (p: Point) => number;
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
	box?: { width: number; height: number; lines: number };
	/** Where the line that leads to it arrives. None beside another point: one line leads to a row of them. */
	line?: 'side' | 'top';
	/** How many points under it are not drawn. */
	folded: number;
}
export interface MapDrawing {
	items: MapItem[]; dot: number; width: number; height: number;
	/** Where the points linked to nothing are announced, when they are drawn. */
	apart?: { x: number; y: number };
}

const LINE = 19;
/** What a box takes besides its text: its padding and the line that tells its state. */
const AROUND = 40;
/** A point that is there for itself says what it is: a thesis, a definition… */
export const hasTitle = (p: Point) => !typeOf(p) && !!lookOf(p);
const TITLE = 18;
/** Points with nothing drawn under them stand side by side. */
export const PER_ROW = 10;
const ROW = { min: 11, max: 22, comfortable: 13 };
/** Beyond that many lines of dots, the least discussed branches fold. */
const MAX_ROWS = 70;
const MARGIN = 20;
const MAX_BOXES = 16;

export function drawMap(theses: Point[], { current, lit, linesOf, widthOf, width, gap, room, wide }: MapOptions): MapDrawing {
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
	const boxes = new Map<Point, { width: number; height: number; lines: number }>();
	const write = (p: Point, max: number) => {
		const lines = Math.min(max, linesOf(p));
		boxes.set(p, { width: widthOf(p), lines, height: AROUND + LINE * lines + (hasTitle(p) ? TITLE : 0) });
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
	const next = (lit ? found : all.filter((p) => p.children.length || p.link === 'defines')).filter((p) => !p.elsewhere).sort((a, b) => under.get(b)! - under.get(a)!);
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
		items.push({ point: p, x: x[p.depth], y: mid, box: boxes.get(p), line: p.parent ? 'side' : undefined, folded: drawn(p).length ? 0 : under.get(p)! });
		let y = mid - inner.get(p)! / 2;
		const kids = drawn(p);
		for (const c of kids) {
			if (inGroup(c)) continue;
			put(c, y);
			y += size.get(c)!;
		}
		inRows(kids.filter(inGroup)).forEach((line, i) => line.forEach((c, j) => items.push({
			point: c, x: x[c.depth] + j * (dot + 4), y: y + (i + 0.5) * row, line: j ? undefined : 'side', folded: under.get(c)!
		})));
	};
	let y = (height - fit.height) / 2 + 7;
	for (const p of theses) {
		put(p, y);
		y += size.get(p)! + 14;
	}
	return { items, dot, height, width: Math.max(...items.map((i) => i.x + (i.box?.width ?? dot))) + MARGIN };
}

// ---- The same with everything reduced: the whole debate in the frame, whatever its size.

export interface FitOptions {
	/** The frame. */
	wide: number;
	high: number;
	/** What the first line of a thesis takes, `roomy` or not. */
	widthOf: (p: Point, roomy: boolean) => number;
	/** What the title of the points linked to nothing takes. */
	apart: number;
}
/** A point, with what is under it to its right. */
interface Block {
	point?: Point;
	w: number;
	h: number;
	own: { w: number; h: number };
	/** Where the blocks under it go, from its top left corner. */
	under: { block: Block; x: number; y: number; line?: 'side' | 'top' }[];
}
/** Height of a thesis written on one line. */
const LABEL = 26;
/** Below that size, the theses are dots as well. */
const SMALL = 8;
const LARGE = 18;

/**
 * Every point is a dot, but the theses while there is room for their first words. What bears on
 * a point fills lines to its right, like words in a text, so that the dots stay as large as the
 * frame allows.
 */
export function fitMap(theses: Point[], loose: Point[], { wide, high, widthOf, apart }: FitOptions): MapDrawing {
	const w = wide - 2 * MARGIN, h = high - 2 * MARGIN;
	const size = new Map<Point, number>();
	for (const p of inOrder(theses).reverse()) size.set(p, p.children.reduce((n, c) => n + size.get(c)!, 1));
	// As on the other map: what supports, then what objects, the most discussed first; then those with nothing under them.
	const heads = new Map<Point, Point[]>();
	const leaves = new Map<Point, Point[][]>();
	for (const p of size.keys()) {
		heads.set(p, p.children.filter((c) => c.children.length).sort((a, b) => Number(isObjection(a)) - Number(isObjection(b)) || size.get(b)! - size.get(a)!));
		const single = p.children.filter((c) => !c.children.length);
		leaves.set(p, [single.filter((c) => !isObjection(c)), single.filter(isObjection)]);
	}

	function lay(dot: number, room: number, { labels = false, roomy = false, air = 1 } = {}) {
		const step = dot * 1.6, beside = dot * 1.3, line = dot * 0.6 * air + 2;
		const pitch = dot + Math.max(1, dot * 0.3);
		/** Blocks side by side for as long as they fit, then on the next line; with room to spare, one under the other. */
		const flow = (blocks: Block[], from: { x: number; y: number }, right: number, gap: { x: number; y: number }): Pick<Block, 'under' | 'w' | 'h'> => {
			const under: Block['under'] = [];
			let { x, y } = from, tall = 0, far = 0;
			for (const block of blocks) {
				if (x > from.x && (roomy || x + block.w > right)) {
					x = from.x;
					y += tall + gap.y;
					tall = 0;
				}
				under.push({ block, x, y, line: x > from.x ? 'top' : 'side' });
				x += block.w;
				far = Math.max(far, x);
				x += gap.x;
				tall = Math.max(tall, block.h);
			}
			return { under, w: far, h: y + tall };
		};
		const rowsOf = (points: Point[], room: number): Block[] => {
			const n = Math.max(3, Math.min(PER_ROW, Math.floor(room / pitch)));
			return Array.from({ length: Math.ceil(points.length / n) }, (_, i) => row(points.slice(i * n, (i + 1) * n)));
		};
		const row = (points: Point[]): Block => ({
			w: points.length * pitch - (pitch - dot), h: dot, own: { w: 0, h: dot },
			under: points.map((point, i) => ({ x: i * pitch, y: 0, line: i ? undefined : 'side', block: { point, w: dot, h: dot, own: { w: dot, h: dot }, under: [] } }))
		});
		const block = (own: Block['own'], blocks: (right: number) => Block[], right: number, point?: Point): Block => {
			const x = own.w ? own.w + step : 0;
			const inner = flow(blocks(right - x), { x, y: (own.h - dot) / 2 }, right, { x: beside, y: line });
			return { point, own, under: inner.under, w: Math.max(own.w, inner.w), h: Math.max(own.h, inner.h) };
		};
		const tree = (p: Point, right: number): Block =>
			block(labels && !p.parent ? { w: widthOf(p, roomy), h: LABEL } : { w: dot, h: dot }, (r) => [...heads.get(p)!.map((c) => tree(c, r)), ...leaves.get(p)!.flatMap((side) => rowsOf(side, r))], right, p);
		const blocks = theses.map((p) => tree(p, room));
		if (loose.length) blocks.push(block({ w: labels ? apart : 0, h: labels ? LABEL : dot }, (r) => rowsOf(loose, r), room));
		return { dot, ...flow(blocks, { x: 0, y: 0 }, room, { x: dot * 2.5, y: line + dot * 0.7 * air }) };
	}
	const fits = (b: { w: number; h: number }) => b.w <= w && b.h <= h;

	const tries = function* () {
		for (const air of [2, 1.4, 1]) yield lay(LARGE, w, { labels: true, roomy: true, air });
		for (const air of [1.4, 1]) for (const part of [0.5, 0.7, 1]) yield lay(LARGE, w * part, { labels: true, air });
		for (let dot = LARGE - 1; dot >= SMALL; dot--) yield lay(dot, w, { labels: true });
		for (let dot = LARGE; dot > 2; dot -= 0.5) yield lay(dot, w);
	};
	let best = lay(2, w, { air: 0 });
	for (const next of tries()) {
		if (!fits(next)) continue;
		best = next;
		break;
	}

	const items: MapItem[] = [];
	let title: MapDrawing['apart'];
	const put = ({ point, own, under }: Block, x: number, y: number, line?: 'side' | 'top') => {
		if (point) items.push({ point, x, y: y + own.h / 2, box: own.h > best.dot ? { width: own.w, height: own.h, lines: 1 } : undefined, line: point.parent ? line : undefined, folded: 0 });
		else if (own.w) title = { x, y };
		// The line to a row leads to its first point.
		for (const u of under) put(u.block, x + u.x, y + u.y, point ? u.line : u.line && line);
	};
	const top = Math.max(MARGIN, (high - best.h) / 2);
	best.under.forEach((u) => put(u.block, MARGIN + u.x, top + u.y));
	return { items, dot: best.dot, width: wide, height: high, apart: title };
}
