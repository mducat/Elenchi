import { expect, test } from '@playwright/test';
import { inOrder, isObjection, openPoints, pathTo, placePoints, readDebate, type Point } from '../src/lib/argumentTree';
import type { Graph } from '../src/lib/types';
import { api, handle, newDebate, pageAs } from './helpers';

// ---- The graph read as a tree (no page involved).

type Status = 'VALIDATED' | 'PROPOSED' | 'REJECTED';
/** Arguments are [premises, claim], objections [from, to]; a name in capitals is a proposal. */
function graph(statements: string, args: [string, string, Status?][] = [], objections: [string, string, Status?][] = []): Graph {
	return {
		truncated: false,
		total_arguments: args.length,
		withdrawn: [],
		nodes: [
			...statements.split(' ').map((id) => ({ id, type: 'STATEMENT' as const, label: id, kind: id === id.toUpperCase() ? 'NORM' : 'FACT' })),
			...args.map(([, , status = 'VALIDATED'], i) => ({ id: `arg${i}`, type: 'INFERENCE' as const, label: 'consequences', status }))
		],
		edges: [
			...args.flatMap(([premises, claim], i) => [
				...premises.split(' ').map((p) => ({ id: `${p}>arg${i}`, source: p, target: `arg${i}`, type: 'HAS_PREMISE' })),
				{ id: `arg${i}>${claim}`, source: `arg${i}`, target: claim, type: 'HAS_CONCLUSION' }
			]),
			...objections.map(([from, to, status = 'VALIDATED']) => ({
				id: `${from}!${to}`, source: from, target: to, type: to.startsWith('arg') ? 'UNDERCUT' : 'REBUT', status
			}))
		]
	};
}
/** A tree on one line: "!" objects, "*" is developed elsewhere. */
const line = (ps: Point[]): string =>
	ps.map((p) => `${isObjection(p) ? '!' : ''}${p.id}${p.elsewhere ? '*' : ''}${p.children.length ? `(${line(p.children)})` : ''}`).join(' ');
const read = (g: Graph, answers?: string[]) => line(readDebate(g, answers).theses);

test('a debate reads as trees, whatever its loops', () => {
	// Used by two arguments: developed where it is closest to the thesis.
	expect(read(graph('T a b c', [['a b', 'T'], ['b c', 'a']]))).toBe('T(a(b* c) b)');
	// An objection to the reasoning sits with the argument it contests.
	expect(read(graph('T a b o', [['a', 'T'], ['b', 'T']], [['o', 'arg0']]))).toBe('T(a !o b)');
	// Rivals are two theses, each with the other against it; between two points, it is said once.
	expect(read(graph('T U a b', [['a', 'T'], ['b', 'U']], [['T', 'U'], ['U', 'T']]))).toBe('T(a !U*) U(b !T*)');
	expect(read(graph('T a b', [['a', 'T']], [['a', 'b'], ['b', 'a']]))).toBe('T(a(!b))');
	// Circular reasoning.
	expect(read(graph('a b', [['a', 'b'], ['b', 'a']]))).toMatch(/^a\(b\(a\*\)\)$|^b\(a\(b\*\)\)$/);
	// The answers the debate lists come first, in their order, even without an argument.
	expect(read(graph('T U V a b', [['a b', 'T'], ['b', 'U']]), ['V', 'U'])).toBe('V U(b) T(a b*)');
});

test('what the review refused and what is not linked yet are kept apart', () => {
	const r = readDebate(graph('T a b o l N', [['a', 'T'], ['b', 'T', 'REJECTED']], [['o', 'T', 'REJECTED']]));
	expect(line(r.theses)).toBe('T(a)');
	expect(r.aside.map((d) => [d.kind, d.points.map((p) => p.id).join(' '), d.on?.id])).toEqual([['argument', 'b', 'T'], ['objection', 'o', 'T']]);
	expect(line(r.loose)).toBe('N l');
	expect(readDebate(graph('T a', [['a', 'T', 'PROPOSED']])).theses[0].children[0].pending).toBe(true);
});

test('a large debate folds, never the way to the point being read', () => {
	const branches = Array.from({ length: 10 }, (_, i) => `b${i}`);
	const leaves = (b: string) => Array.from({ length: 6 }, (_, i) => `${b}_${i}`);
	const g = graph(['T', ...branches, ...branches.flatMap(leaves)].join(' '), [[branches.join(' '), 'T'], ...branches.map((b): [string, string] => [leaves(b).join(' '), b])]);
	const { theses } = readDebate(g);
	const all = inOrder(theses);
	for (const current of [all[0], all.at(-1)!]) {
		const { placed, rows } = placePoints(theses, openPoints(theses, current, 26));
		expect(rows).toBeLessThanOrEqual(26);
		expect(placed.reduce((n, d) => n + 1 + d.folded, 0)).toBe(all.length);
		for (const p of pathTo(current)) expect(placed.some((d) => d.point === p)).toBe(true);
	}
});

test('when a point has too many under it, the most developed come first and both sides are drawn', () => {
	const names = (x: string, n: number) => Array.from({ length: n }, (_, i) => `${x}${i}`);
	const [reasons, objections] = [names('r', 30), names('o', 5)];
	const g = graph(['T', ...reasons, ...objections, 'x', 'y', 'p'].join(' '),
		[...reasons.map((r): [string, string] => [r, 'T']), ['x y', 'r29'], ['p', 'T', 'PROPOSED']], objections.map((o) => [o, 'T']));
	const { theses } = readDebate(g);
	const under = theses[0].children.map((p) => p.id);
	expect(under.slice(0, 4)).toEqual(['r29', 'o0', 'r0', 'o1']);
	expect(under.at(-1)).toBe('p');
	expect(under).toHaveLength(36);
	const all = inOrder(theses);
	for (const current of [all[0], all.at(-1)!]) {
		const way = new Set(pathTo(current).map((p) => p.key));
		const { placed, rows } = placePoints(theses, openPoints(theses, current, 26), way);
		expect(rows).toBeLessThanOrEqual(26);
		expect(placed.reduce((n, d) => n + 1 + d.folded + (d.rest?.n ?? 0), 0)).toBe(all.length);
		for (const p of pathTo(current)) expect(placed.some((d) => d.point === p)).toBe(true);
	}
});

test('the same reason given several times is read once, and so are two claims confirmed to say the same', () => {
	const g = graph('T a b c o p a2 T2', [['a', 'T', 'PROPOSED'], ['b', 'T'], ['a', 'T'], ['a2', 'T'], ['a b', 'T'], ['c', 'T2']], [['o', 'arg0'], ['p', 'arg3']]);
	const twice = (s: string, status: Status = 'VALIDATED') => ({ id: `${s}2`, source: `${s}2`, target: s, type: 'DUPLICATE_OF', status });
	// Only the arguments that differ in nothing: with another reason beside it, it is another argument.
	expect(read(g)).toBe('T(a !o b a2 !p a* b*) T2(c)');
	const { theses } = readDebate({ ...g, edges: [...g.edges, twice('a'), twice('T')] }, ['T2']);
	expect(line(theses)).toBe('T(a !o !p b a* b* c)');
	const [a] = theses[0].children;
	expect([a.argument!.id, a.pending, a.argument!.again.map((x) => x.id)]).toEqual(['arg2', false, ['arg0', 'arg3']]);
	expect([a.wordings, theses[0].wordings].map((ws) => ws.map((w) => w.text))).toEqual([['a2'], ['T2']]);
	// Nobody confirmed it yet: a point of its own.
	expect(read({ ...g, edges: [...g.edges, twice('a', 'PROPOSED')] })).toBe('T(a(a2*) !o b a2 !p a* b*) T2(c)');
	// Two claims said to repeat each other.
	expect(read({ ...graph('a b T', [['a b', 'T']]), edges: [...graph('a b T', [['a b', 'T']]).edges,
		{ id: '1', source: 'a', target: 'b', type: 'DUPLICATE_OF', status: 'VALIDATED' }, { id: '2', source: 'b', target: 'a', type: 'DUPLICATE_OF', status: 'VALIDATED' }] })).toMatch(/^T\(/);
});

// ---- The same in the page.

const THESIS = 'The city should build protected lanes';
const REASON = 'Protected lanes reduce cyclist injuries';
const SOURCE = 'The road safety agency counted injuries for ten years';
const OBJECTION = 'Lanes take space from the buses';

test('the arguments are read one point at a time', async ({ browser, request }) => {
	const [a, b] = [handle('sa'), handle('sb')];
	const debate = await newDebate(request, a);
	const st = async (text: string, kind = 'FACT') =>
		(await api<{ id: string }>(request, a, 'POST', `/debates/${debate.id}/statements`, { text, kind, language: 'en' })).id;
	const argue = async (scheme: string, premise: string, claim: string) =>
		(await api<{ id: string }>(request, a, 'POST', `/debates/${debate.id}/inferences`, { scheme, premise_ids: [premise], conclusion_id: claim })).id;
	const object = (who: string, from: string, to: string) =>
		api(request, who, 'POST', '/conflicts', { debate_id: debate.id, kind: 'REBUT', source_statement_id: from, target_statement_id: to, rationale: 'Both cannot be had' });

	const thesis = await st(THESIS, 'NORM');
	const reason = await st(REASON);
	await argue('practical_reasoning', reason, thesis);
	await argue('expert_opinion', await st(SOURCE), reason);
	await object(b, await st(OBJECTION), thesis);
	await st('Few people cycle here in winter');
	const refused = await argue('consequences', await st('Everyone likes bicycles'), thesis);
	await api(request, b, 'POST', `/inferences/${refused}/review`, { decision: 'REJECT', reason: 'Popularity proves nothing here' });

	// From the overview: the thesis, what is said for and against it, then the reading.
	const page = await pageAs(browser, a);
	const now = page.locator('.now');
	const tree = page.getByRole('tree');
	await page.goto(`/debates/${debate.id}?tab=overview`);
	const card = page.getByRole('listitem').filter({ has: page.getByRole('heading', { name: THESIS }) });
	await expect(card.getByRole('link', { name: REASON })).toBeVisible();
	await expect(card.getByRole('link', { name: OBJECTION })).toBeVisible();
	await card.getByRole('link', { name: 'Read step by step' }).click();
	await expect(now).toContainText(THESIS);
	await expect(page.getByText('1 of 5 points read')).toBeVisible();

	// Next goes through every point, then starts again.
	for (const [text, n] of [[REASON, 2], [SOURCE, 3], [OBJECTION, 4], ['Few people cycle', 5]] as const) {
		await page.getByRole('button', { name: 'Next', exact: true }).click();
		await expect(now).toContainText(text);
		await expect(page.getByText(`${n} of 5 points read`)).toBeVisible();
	}
	await page.getByRole('button', { name: 'Start again' }).click();
	await expect(page.getByText('1 of 5 points read')).toBeVisible();

	// Any point can be chosen, under the current one or in the tree; Back returns.
	await page.locator('.next', { hasText: OBJECTION }).click();
	await expect(page.locator('.way')).toContainText('objects');
	await tree.getByRole('treeitem', { name: new RegExp(SOURCE) }).click();
	await expect(now).toContainText(SOURCE);
	await expect(page.locator('.way button.claim-box')).toHaveCount(2); // the thesis and the reason
	await page.getByRole('button', { name: 'Back', exact: true }).click();
	await expect(now).toContainText(OBJECTION);

	// The tree with the keyboard: up to the thesis, right to its reason.
	await tree.getByRole('treeitem', { selected: true }).focus();
	await page.keyboard.press('Home');
	await page.keyboard.press('ArrowRight');
	await expect(tree.getByRole('treeitem', { name: new RegExp(REASON) })).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(now).toContainText(REASON);

	// What someone else adds shows up, and the reader stays there.
	await object(b, await st('The study only covered large avenues'), reason);
	await expect(page.locator('.next', { hasText: 'The study only covered' })).toBeVisible();
	await expect(now).toContainText(REASON);

	// The address, what was read and the colours chosen outlast the page.
	const colour = page.getByLabel('Change the colour: goal & values').first();
	const original = await now.evaluate((e) => getComputedStyle(e).backgroundColor);
	await colour.fill('#00ff80');
	await expect(now).toHaveCSS('background-color', 'rgb(0, 255, 128)');
	const progress = await page.getByText(/points read/).textContent();
	await page.reload();
	await expect(now).toContainText(REASON);
	await expect(now).toHaveCSS('background-color', 'rgb(0, 255, 128)');
	await expect(page.getByText(/points read/)).toHaveText(progress!);
	await page.getByRole('button', { name: 'Back to the original colours' }).click();
	await expect(now).toHaveCSS('background-color', original);

	// What the review refused is still there to read.
	await page.getByText('Set aside and withdrawn (1)').click();
	await expect(page.getByRole('link', { name: 'Everyone likes bicycles' })).toBeVisible();
	await expect(page.getByText('Popularity proves nothing here')).toBeVisible();
});

test('each point can have another type than its argument', async ({ browser, request }) => {
	const [a, b] = [handle('ta'), handle('tb')];
	const debate = await newDebate(request, a);
	const st = async (text: string, kind = 'FACT') =>
		(await api<{ id: string }>(request, a, 'POST', `/debates/${debate.id}/statements`, { text, kind, language: 'en' })).id;
	const argue = (scheme: string, premise_ids: string[], conclusion_id: string) =>
		api(request, a, 'POST', `/debates/${debate.id}/inferences`, { scheme, premise_ids, conclusion_id });
	const thesis = await st('The centre should be closed to cars', 'NORM');
	const air = await st('Less traffic makes the air cleaner');
	const traffic = await st('Closing the centre removes most of its traffic');
	await argue('practical_reasoning', [air, traffic], thesis);
	await argue('causal_reasoning', [traffic], air);
	const open = async (who: string | null, point: string) => {
		const page = await pageAs(browser, who);
		await page.goto(`/debates/${debate.id}?tab=arguments&point=${point}`);
		await expect(page.locator('.now')).toBeVisible();
		return page;
	};
	const TYPE = 'Change the type of this point, for everyone';

	// Someone else than the author changes one point of the argument…
	const author = await open(a, thesis);
	await expect(author.getByLabel(TYPE)).toHaveCount(0); // both points are of the type of the argument
	const reader = await open(b, traffic);
	const before = await reader.locator('.now').evaluate((e) => getComputedStyle(e).backgroundColor);
	await expect(reader.getByLabel(TYPE)).toHaveValue('practical_reasoning');
	await reader.getByLabel(TYPE).selectOption({ label: 'consequences' });
	await expect(reader.getByRole('treeitem', { name: 'supports · consequences : Closing the centre' })).toBeVisible();
	await expect(reader.locator('.now')).not.toHaveCSS('background-color', before);
	await expect(reader.getByRole('treeitem', { name: 'supports · goal & values : Less traffic' })).toBeVisible();

	// …and everyone sees it, wherever the argument is drawn. Without a name, it is only read.
	await expect(author.getByLabel(TYPE)).toHaveValue('consequences');
	const visitor = await open(null, traffic);
	await expect(visitor.locator('.now')).toContainText('consequences');
	await expect(visitor.getByLabel(TYPE)).toHaveCount(0);
	await visitor.goto(`/debates/${debate.id}?tab=review`);
	await expect(visitor.getByRole('link', { name: 'consequences Closing the centre' })).toHaveCount(1);

	// The same point in another argument has a type of its own there.
	await author.locator('.next', { hasText: 'Less traffic' }).click();
	await expect(author.locator('.own').getByLabel(TYPE)).toHaveValue('causal_reasoning');
	await author.locator('.own').getByLabel(TYPE).selectOption({ label: 'sign' });
	await expect(author.locator('.scheme')).toHaveText('sign');
	await author.locator('.next', { hasText: 'Closing the centre' }).click();
	await expect(author.locator('.now').getByLabel(TYPE)).toHaveValue('consequences');

	// Given the type of the argument, a point follows it again.
	await author.locator('.now').getByLabel(TYPE).selectOption({ label: 'goal & values' });
	await author.locator('.way button.claim-box').click();
	await expect(author.locator('.next')).toHaveCount(2);
	await expect(author.getByLabel(TYPE)).toHaveCount(0);
});

test('a reason that two people give is shown once, and each can take theirs back', async ({ browser, request }) => {
	const [a, b] = [handle('ra'), handle('rb')];
	const debate = await newDebate(request, a);
	const st = async (text: string, kind = 'FACT') =>
		(await api<{ id: string }>(request, a, 'POST', `/debates/${debate.id}/statements`, { text, kind, language: 'en' })).id;
	const [thesis, reason] = [await st(THESIS, 'NORM'), await st(REASON)];
	for (const who of [a, b]) {
		await api(request, who, 'POST', `/debates/${debate.id}/inferences`, { scheme: 'consequences', premise_ids: [reason], conclusion_id: thesis });
	}
	const page = await pageAs(browser, b);
	await page.goto(`/debates/${debate.id}?tab=arguments`);
	const reasons = page.locator('.next', { hasText: REASON });
	await expect(reasons).toHaveCount(1);
	await expect(page.locator('.group .head')).toContainText('given 2 times');
	await reasons.click();
	await expect(page.locator('.facts')).toContainText(/given 2 times/i);
	await page.locator('.facts').getByRole('button', { name: 'Withdraw' }).click();
	await page.locator('.task').getByRole('button', { name: /withdraw/i }).last().click();
	await expect(reasons).toHaveCount(1); // the other person still gives it
	await expect(page.locator('.group .head')).not.toContainText('given');
});
