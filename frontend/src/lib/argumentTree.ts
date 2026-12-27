// A debate read point by point: a thesis, what supports it, what objects to it, and so on
// down. The graph is not a tree (a point can serve several arguments, two claims can object
// to each other), so each point is developed once, where it is closest to the thesis; any
// other place only refers to it.
import { toCheck } from './reviews';
import type { ClaimRef, Concept, Graph, GraphEdge, GraphNode, ObjectionType, ObjectionTypeSaid, Review } from './types';

export interface Argument {
	id: string;
	scheme: string;
	/** Who proposed it. */
	by?: string;
	/** How many points support the claim together. */
	size: number;
	pending: boolean;
	/** Validated, then reworded. */
	toCheck: boolean;
	openQuestions: number;
	/** What its conclusion said then, if it was reworded since. */
	former?: string;
	/** The other times it was proposed: the same type of argument, from the same claims to the same one. */
	again: { id: string; by?: string }[];
}

export interface Objection {
	id: string;
	/** Who made it, and why. */
	by?: string;
	reason?: string;
	/** What it objected to said then, if it was reworded since. */
	former?: string;
	toCheck: boolean;
	/** What it does, and what was said of that. */
	type?: ObjectionType;
	types: ObjectionTypeSaid[];
}

/** How a point bears on the one above it. `opposes`: each objects to the other. `implies`: it follows from the definition above it. */
export type Link = 'supports' | 'objects' | 'opposes' | 'undercuts' | 'answers' | 'refines' | 'repeats' | 'defines' | 'implies';

/** A claim confirmed to say the same as another, and who said so. */
export interface Wording { id: string; first: string; text: string; by?: string; repeat: { id: string; by?: string; toCheck: boolean } }

export interface Point {
	/** Its place in the tree: rewording a claim leaves it there. */
	key: string;
	/** The statement, in its current version. */
	id: string;
	/** Its first version. */
	first: string;
	text: string;
	/** That of the claim, or CONCEPT: a word that the debate defines. */
	kind: string;
	/** Who made the claim. */
	by?: string;
	sources: number;
	depth: number;
	parent: Point | null;
	/** None for the thesis. */
	link?: Link;
	/** A thesis that the debate lists as a possible answer to its question. */
	answer: boolean;
	/** The argument it belongs to, contests, or answers a question about. */
	argument?: Argument;
	/** The objection it makes. */
	objection?: Objection;
	/** Its type, when it is not that of its argument. */
	scheme?: string;
	/** Its argument takes it for granted. */
	assumed?: boolean;
	/** The question it answers. */
	question?: string;
	/** The link still waits for a review. */
	pending: boolean;
	/** The wording of the question that it was written under, when there is a later one. */
	asked?: number;
	/** Developed closer to the thesis; here it has no children. */
	elsewhere: boolean;
	children: Point[];
	/** The claims confirmed to say the same, which this one stands for. */
	wordings: Wording[];
}

/** What is out of the debate: refused by a review, removed by moderation or withdrawn by its author. */
export interface SetAside {
	id: string;
	kind: 'claim' | 'argument' | 'objection';
	why: 'refused' | 'moderated' | 'withdrawn';
	/** The claim itself, the reasons of the argument, or the claim that objects. */
	points: ClaimRef[];
	/** The claim that the argument supports or that the objection is about. */
	on?: ClaimRef;
	by?: string;
	/** The reason its author gave for an objection. */
	reason?: string;
	/** Decisions on it, oldest first. */
	reviews: Review[];
	/** When it was withdrawn. */
	at?: string;
}

export interface Reading {
	/** The claims a reading starts from, the one with the most under it first. */
	theses: Point[];
	/** Statements linked to nothing yet, proposals first. */
	loose: Point[];
	aside: SetAside[];
}

const ATTACKS = new Set(['REBUT', 'UNDERCUT', 'UNDERMINE']);
const OBJECTIONS = new Set<Link | undefined>(['objects', 'opposes', 'undercuts']);
const live = (status?: string) => status !== 'REJECTED' && status !== 'RETRACTED';

export const isObjection = (p: Point) => OBJECTIONS.has(p.link);
/** What gives a point its colour: its own type or that of its argument, or being an objection. */
export const typeOf = (p: Point): string => (p.link === 'supports' ? (p.scheme ?? p.argument!.scheme) : isObjection(p) ? 'objection' : '');
/** The same, for the points that are there for themselves too: the possible answers, theses, concepts and definitions. */
export const lookOf = (p: Point): string =>
	typeOf(p) || (p.kind === 'CONCEPT' ? 'concept' : p.answer ? 'answer' : p.kind === 'DEF' || p.link === 'defines' ? 'definition' : !p.link || p.link === 'implies' ? 'thesis' : '');
/** All that some points are coloured for, in the order it is explained: what is there for itself, then the types of argument. */
export function looksOf(points: Point[]): string[] {
	const seen = new Set(points.map(lookOf).filter(Boolean));
	return [...['answer', 'thesis', 'concept', 'definition'].filter((x) => seen.delete(x)), ...seen];
}

interface Incoming { from: string; link: Link; argument?: Argument; objection?: Objection; scheme?: string; assumed?: boolean; question?: string; pending: boolean }

/**
 * `answers`: the claims put forward as answers to the question, when the debate lists them.
 * `asWritten`: the reader wants long lists in the order they were written.
 * `concepts`: when given, each is a tree too: its definitions, and what follows from them alone.
 */
export function readDebate(graph: Graph, answers: string[] = [], asWritten = false, concepts: Concept[] = []): Reading {
	const nodes = new Map(graph.nodes.map((n) => [n.id, n]));
	// A claim confirmed to repeat another is read as that one, as it is when the debate is evaluated.
	const repeated = new Map(graph.edges.filter((e) => e.type === 'DUPLICATE_OF' && e.status === 'VALIDATED').map((e) => [e.source, e]));
	const same = (id: string) => {
		const seen = new Set<string>();
		for (let e = repeated.get(id); e && !seen.has(id); e = repeated.get(id)) {
			seen.add(id);
			id = e.target;
		}
		return id;
	};
	const push = <V>(map: Map<string, V[]>, key: string, value: V) => void (map.get(key)?.push(value) ?? map.set(key, [value]));
	const wordings = new Map<string, Wording[]>();
	for (const n of graph.nodes) {
		const e = repeated.get(n.id);
		if (!e || same(n.id) === n.id) continue;
		push(wordings, same(n.id), { id: n.id, first: n.canonical_id ?? n.id, text: n.label, by: n.created_by, repeat: { id: e.id.replace('r:', ''), by: e.created_by, toCheck: toCheck(e) } });
	}
	const edges = repeated.size ? graph.edges.map((e) => ({ ...e, source: same(e.source), target: same(e.target) })).filter((e) => e.source !== e.target) : graph.edges;
	answers = [...new Set(answers.map(same))];

	const conclusionOf = new Map<string, string>();
	const formerly = new Map<string, string | undefined>(); // what an argument led to, in its words of then
	const premisesOf = new Map<string, GraphEdge[]>();
	const questionsOf = new Map<string, GraphNode[]>();
	const answersTo = new Map<string, string[]>();
	const sources = new Map<string, number>();
	const attacksOn = new Map<string, GraphEdge[]>();
	const related: GraphEdge[] = [];
	for (const e of edges) {
		if (e.type === 'HAS_CONCLUSION') {
			conclusionOf.set(e.source, e.target);
			formerly.set(e.source, e.former);
		}
		else if (e.type === 'HAS_PREMISE') {
			if (!premisesOf.get(e.target)?.some((x) => x.source === e.source)) push(premisesOf, e.target, e);
		}
		else if (e.type === 'HAS_QC') push(questionsOf, e.source, nodes.get(e.target)!);
		else if (e.type === 'ANSWERS') push(answersTo, e.target, e.source);
		else if (e.type === 'CITES') sources.set(e.source, (sources.get(e.source) ?? 0) + 1);
		else if (ATTACKS.has(e.type)) push(attacksOn, e.target, e);
		else if (live(e.status)) related.push(e);
	}
	// An objection made by a whole argument is read through what the argument concludes.
	const speaker = (id: string) => (nodes.get(id)?.type === 'INFERENCE' ? conclusionOf.get(id) : id);

	// ---- What bears on each statement, in reading order: its arguments, then the objections.
	const incoming = new Map<string, Incoming[]>();
	const bear = (on: string, x: Incoming) => {
		if (x.from !== on && !incoming.get(on)?.some((y) => y.from === x.from && y.argument?.id === x.argument?.id)) push(incoming, on, x);
	};
	const objection = (e: GraphEdge): Objection => ({ id: e.id.replace('x:', ''), by: e.created_by, reason: e.rationale, former: e.former, toCheck: toCheck(e), type: e.objection_type, types: e.types ?? [] });
	const ref = (id: string): ClaimRef => ({ id, text: nodes.get(id)?.label ?? '' });
	const refused: SetAside[] = [];
	const refuse = (x: GraphNode | GraphEdge, points: (string | undefined)[], on: string) => {
		const o = 'source' in x ? objection(x) : undefined;
		refused.push({
			id: o?.id ?? x.id, kind: o ? 'objection' : 'argument', why: x.status === 'REJECTED' ? 'refused' : 'moderated', reason: o?.reason,
			points: points.filter((p) => p !== undefined).map(ref), on: ref(on), by: x.created_by, reviews: x.reviews ?? []
		});
	};

	const claims = new Set<string>(); // conclusions of live arguments…
	const used = new Set<string>(); // …and what they rest on
	const statements = graph.nodes.filter((n) => n.type === 'STATEMENT' && same(n.id) === n.id);
	// Many people give the same reason: the arguments that differ in nothing are read once.
	const alike = new Map<string, GraphNode[]>();
	for (const n of graph.nodes) {
		const claim = conclusionOf.get(n.id);
		if (n.type !== 'INFERENCE' || !claim) continue;
		const premises = premisesOf.get(n.id) ?? [];
		if (live(n.status)) push(alike, [claim, n.label, ...premises.map((e) => `${e.source} ${e.scheme ?? ''}`).sort()].join('|'), n);
		else refuse(n, premises.map((e) => e.source), claim);
	}
	for (const times of alike.values()) {
		const n = times.find((x) => x.status === 'VALIDATED') ?? times[0];
		const again = times.filter((x) => x !== n);
		const claim = conclusionOf.get(n.id)!;
		const premises = premisesOf.get(n.id) ?? [];
		const argument: Argument = {
			id: n.id, scheme: n.label, by: n.created_by, size: premises.length, pending: n.status === 'PROPOSED', toCheck: times.some(toCheck),
			openQuestions: times.reduce((sum, x) => sum + (x.open_questions ?? 0), 0), again: again.map((x) => ({ id: x.id, by: x.created_by })),
			former: times.every((x) => formerly.get(x.id)) ? formerly.get(n.id) : undefined
		};
		claims.add(claim);
		for (const e of premises) {
			used.add(e.source);
			bear(claim, { from: e.source, link: 'supports', argument, scheme: e.scheme, assumed: e.assumed, pending: argument.pending });
		}
		for (const x of [n, ...again]) {
			for (const e of attacksOn.get(x.id) ?? []) {
				const from = speaker(e.source);
				if (!live(e.status)) refuse(e, [from], claim);
				else if (from) bear(claim, { from, link: 'undercuts', argument, objection: objection(e), pending: e.status === 'PROPOSED' });
			}
			for (const q of questionsOf.get(x.id) ?? []) {
				for (const from of answersTo.get(q.id) ?? []) bear(claim, { from, link: 'answers', argument, question: q.label, pending: false });
			}
		}
	}
	const objectsTo = (from: string, to: string) => (attacksOn.get(to) ?? []).some((e) => live(e.status) && speaker(e.source) === from);
	for (const n of statements) {
		for (const e of attacksOn.get(n.id) ?? []) {
			const from = speaker(e.source);
			if (!live(e.status)) refuse(e, [from], n.id);
			else if (from) bear(n.id, { from, link: objectsTo(n.id, from) ? 'opposes' : 'objects', objection: objection(e), pending: e.status === 'PROPOSED' });
		}
	}
	for (const e of related) bear(e.target, { from: e.source, link: e.type === 'REFINES' ? 'refines' : 'repeats', pending: e.status === 'PROPOSED' });

	// ---- Where to start: the claims no argument rests on, the one with the most under it first.
	const mains = statements.filter((n) => claims.has(n.id) && !used.has(n.id));
	const isMain = new Set(mains.map((n) => n.id));
	const speaks = new Set([...incoming.values()].flat().map((x) => x.from));
	const meanings = concepts.map((c) => c.meanings.map((m) => same(m.statement_id)).filter((id) => nodes.has(id)));
	const defined = new Set(meanings.flat());
	for (const n of mains) {
		const reasons = incoming.get(n.id)!.filter((x) => x.link === 'supports');
		if (answers.includes(n.id) || speaks.has(n.id) || !reasons.every((x) => defined.has(x.from))) continue;
		for (const x of reasons) bear(x.from, { from: n.id, link: 'implies', argument: x.argument, pending: x.pending });
	}
	concepts.forEach((c, i) => meanings[i].forEach((from) => bear(c.id, { from, link: 'defines', pending: false })));
	/** Every statement under one, stopping at those `stop` holds. */
	const under = (id: string, stop?: Set<string>) => {
		const seen = new Set([id]);
		for (const s of seen) {
			for (const x of incoming.get(s) ?? []) if (!stop?.has(x.from)) seen.add(x.from);
		}
		return seen;
	};
	const own = new Map(mains.map((n) => [n.id, under(n.id, isMain).size]));
	const starts: string[] = [];
	const covered = new Set<string>();
	const start = (id: string) => {
		starts.push(id);
		under(id).forEach((x) => covered.add(x));
	};
	concepts.forEach((c) => start(c.id));
	answers.filter((id) => nodes.has(id)).forEach(start); // in the order they were given
	mains
		.filter((n) => !answers.includes(n.id))
		.sort((a, b) => own.get(b.id)! - own.get(a.id)! || Number(b.kind === 'NORM') - Number(a.kind === 'NORM'))
		// Reached from another thesis, a claim is one of its points; a rival is a thesis too.
		.forEach((n) => (!covered.has(n.id) || starts.some((id) => objectsTo(n.id, id) && objectsTo(id, n.id))) && start(n.id));
	// The rest is discussed apart from any argument (two definitions, say).
	statements
		.filter((n) => incoming.has(n.id))
		.sort((a, b) => Number(speaks.has(a.id)) - Number(speaks.has(b.id)))
		.forEach((n) => !covered.has(n.id) && start(n.id));

	// ---- The trees, breadth first, so that the first place found is the closest to a thesis.
	const words = new Map<string, Partial<GraphNode>>(concepts.map((c) => [c.id, { kind: 'CONCEPT', label: c.name.charAt(0).toLocaleUpperCase() + c.name.slice(1) }]));
	const point = (id: string, parent: Point | null, x?: Incoming): Point => {
		const n = nodes.get(id) ?? words.get(id);
		const first = n?.canonical_id ?? id;
		return {
			key: parent ? `${parent.key}/${x?.argument?.id ?? ''}:${first}` : first,
			id, first, text: n?.label ?? '', kind: n?.kind ?? '', by: n?.created_by, sources: sources.get(id) ?? 0,
			depth: parent ? parent.depth + 1 : 0, parent, link: x?.link, answer: !parent && answers.includes(id),
			argument: x?.argument, objection: x?.objection, scheme: x?.scheme, assumed: x?.assumed, question: x?.question,
			pending: x?.pending ?? false, asked: n?.question, elsewhere: false, children: [], wordings: wordings.get(id) ?? []
		};
	};
	const theses = starts.map((id) => point(id, null));
	const placed = new Set(starts);
	const queue = [...theses];
	for (const p of queue) {
		for (const x of incoming.get(p.id) ?? []) {
			if ((x.link === 'opposes' || p.link === 'implies') && x.from === p.parent?.id) continue; // said once, on the way down
			const child = point(x.from, p, x);
			child.elsewhere = placed.has(x.from);
			p.children.push(child);
			if (child.elsewhere) continue;
			placed.add(x.from);
			queue.push(child);
		}
	}
	if (!asWritten) for (const p of queue) if (p.children.length > MANY) p.children = heaviestFirst(p.children);
	const inRefused = new Set(refused.flatMap((d) => [d.on!, ...d.points]).map((c) => c.id));
	const loose = statements
		.filter((n) => !covered.has(n.id) && !inRefused.has(n.id))
		.sort((a, b) => Number(b.kind === 'NORM') - Number(a.kind === 'NORM'))
		.map((n) => point(n.id, null));
	const withdrawn = graph.withdrawn.map((w): SetAside => ({
		id: w.id, kind: w.kind.toLowerCase() as SetAside['kind'], why: 'withdrawn', points: w.claims, on: w.about, by: w.withdrawn_by, reviews: [], at: w.withdrawn_at
	}));
	// The concepts were first so that a definition is developed under its own: they come after the answers.
	const possible = theses.filter((p) => p.answer);
	return { theses: [...possible, ...theses.filter((p) => !p.answer)], loose, aside: [...refused, ...withdrawn] };
}

/** From here on, what bears on a point is too much to be read in the order it came, unless the reader wants to. */
export const MANY = 12;

/**
 * What bears on a point, argument by argument: those reviewed first, then those with the most
 * under them. A reason and an objection take turns, so that neither side hides the other.
 */
function heaviestFirst(children: Point[]): Point[] {
	const groups = new Map<string, { points: Point[]; side: 'for' | 'against' | 'other'; pending: boolean; size: number }>();
	for (const p of children) {
		// What is said about an argument stays with it.
		const key = p.argument?.id ?? p.key;
		const g = groups.get(key) ?? { points: [], side: p.argument ? 'for' : isObjection(p) ? 'against' : 'other', pending: p.argument?.pending ?? p.pending, size: 0 };
		g.points.push(p);
		g.size += inOrder([p]).length;
		groups.set(key, g);
	}
	const sorted = [...groups.values()].sort((a, b) => Number(a.pending) - Number(b.pending) || b.size - a.size);
	const [reasons, objections, others] = (['for', 'against', 'other'] as const).map((side) => sorted.filter((g) => g.side === side));
	const turns = Array.from({ length: Math.max(reasons.length, objections.length) }, (_, i) => [reasons[i], objections[i]]).flat().filter((g) => !!g);
	return [...turns, ...others].flatMap((g) => g.points);
}

/** The points drawn under one: when there are many, the first ones and the one on the way to the current point. */
export function drawnUnder(p: Point, way: Set<string>): Point[] {
	return p.children.length > MANY ? p.children.filter((c, i) => i < MANY || way.has(c.key)) : p.children;
}

/** Whether a claim, by its id or that of its first version, is read in a point. */
export const saidIn = (p: Point, id: string) => [p, ...p.wordings].some((x) => x.id === id || x.first === id);

/** Every point, each followed by what is under it. */
export function inOrder(tops: Point[]): Point[] {
	return tops.flatMap((p) => [p, ...inOrder(p.children)]);
}

/** From the thesis down to a point. */
export function pathTo(p: Point): Point[] {
	const out = [p];
	for (let up = p.parent; up; up = up.parent) out.unshift(up);
	return out;
}

/**
 * The points whose children are drawn, by key. The way to the current point is always open;
 * the rest opens from the theses down, as long as the drawing stays within `rows` lines.
 */
export function openPoints(theses: Point[], current: Point, rows: number): Set<string> {
	const way = new Set(pathTo(current).map((p) => p.key));
	const open = new Set(way);
	const lines = (ps: Point[]): number => ps.reduce((n, p) => n + (open.has(p.key) && p.children.length ? lines(drawnUnder(p, way)) : 1), 0);
	let used = lines(theses);
	const queue = [...theses];
	for (const p of queue) {
		if (!open.has(p.key) && p.children.length) {
			const more = drawnUnder(p, way).length - 1;
			if (used + more > rows) continue;
			open.add(p.key);
			used += more;
		}
		if (open.has(p.key)) queue.push(...drawnUnder(p, way));
	}
	return open;
}

export interface Placed {
	point: Point;
	/** Line it sits on; a point is level with the middle of its children. */
	row: number;
	/** Points under it that are not drawn. */
	folded: number;
	/** When only some of its points are drawn: how many are not, with what is under them, and the line that says so. */
	rest?: { n: number; row: number };
}

/** Lines left empty between two theses. */
const GAP = 0.7;

/** The points to draw, in reading order, and how many lines they take. */
export function placePoints(theses: Point[], open: Set<string>, way = new Set<string>()): { placed: Placed[]; rows: number } {
	const placed: Placed[] = [];
	let next = 0;
	const place = (point: Point): number => {
		const at: Placed = { point, row: 0, folded: 0 };
		placed.push(at);
		if (point.children.length && open.has(point.key)) {
			const drawn = drawnUnder(point, way);
			const rows = drawn.map(place);
			at.row = (rows[0] + rows[rows.length - 1]) / 2;
			if (drawn.length < point.children.length) {
				at.rest = { n: inOrder(point.children.filter((c) => !drawn.includes(c))).length, row: next++ };
			}
		} else {
			at.folded = inOrder(point.children).length;
			at.row = next++;
		}
		return at.row;
	};
	theses.forEach((p, i) => {
		if (i) next += GAP;
		place(p);
	});
	return { placed, rows: next };
}
