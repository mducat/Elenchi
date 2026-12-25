import { expect, test, type APIRequestContext } from '@playwright/test';
import { drawMap } from '../src/lib/argumentMap';
import { inOrder, pathTo, readDebate } from '../src/lib/argumentTree';
import type { Graph } from '../src/lib/types';
import { api, handle, newDebate, pageAs } from './helpers';

// ---- Where the points go (no page involved).

/** Each point has `wide` points under it, down to `deep` levels. */
function debate(wide: number, deep: number): Graph {
	const nodes: Graph['nodes'] = [{ id: 'T', type: 'STATEMENT', label: 'T', kind: 'NORM' }];
	const edges: Graph['edges'] = [];
	const grow = (under: string, left: number) => {
		for (let i = 0; left && i < wide; i++) {
			const id = `${under}.${i}`;
			nodes.push({ id, type: 'STATEMENT', label: id, kind: 'FACT' });
			if (i % 3 === 2) edges.push({ id: `${id}!`, source: id, target: under, type: 'REBUT', status: 'VALIDATED' });
			else {
				nodes.push({ id: `arg${id}`, type: 'INFERENCE', label: 'consequences', status: 'VALIDATED' });
				edges.push({ id: `p${id}`, source: id, target: `arg${id}`, type: 'HAS_PREMISE' }, { id: `c${id}`, source: `arg${id}`, target: under, type: 'HAS_CONCLUSION' });
			}
			grow(id, left - 1);
		}
	};
	grow('T', deep);
	return { truncated: false, total_arguments: 0, withdrawn: [], nodes, edges };
}
const SIZE = { width: 300, gap: 78, room: 720, wide: 1400, linesOf: () => 3 };

test('a map shows or counts every point, and nothing covers anything else', () => {
	for (const [wide, deep] of [[2, 2], [4, 4], [9, 3], [70, 2]]) {
		const { theses } = readDebate(debate(wide, deep));
		const all = inOrder(theses);
		for (const current of [null, all[0], all[Math.floor(all.length / 2)], all.at(-1)!]) {
			const { items, dot, height, width } = drawMap(theses, { ...SIZE, current });
			expect(items.reduce((n, i) => n + 1 + i.folded, 0)).toBe(all.length);
			for (const p of current ? pathTo(current) : []) expect(items.find((i) => i.point === p)?.box).toBeTruthy();
			const areas = items.map((i) => ({ x: i.x, r: i.x + (i.box ? SIZE.width : dot), y: i.y - (i.box?.height ?? dot) / 2, b: i.y + (i.box?.height ?? dot) / 2 }));
			for (const [i, a] of areas.entries()) {
				expect(a.y >= 0 && a.b <= height && a.r <= width).toBe(true);
				expect(areas.slice(i + 1).some((b) => a.x < b.r && b.x < a.r && a.y < b.b && b.y < a.b)).toBe(false);
			}
		}
	}
});

test('a very large debate still gives a map that can be looked over', () => {
	const { theses } = readDebate(debate(14, 3));
	expect(inOrder(theses).length).toBeGreaterThan(2900);
	expect(drawMap(theses, SIZE).height).toBeLessThan(2 * SIZE.room);
});

// ---- The same in the page.

const THESIS = 'The city should build protected lanes';
const REASON = 'Protected lanes reduce injuries';

async function argued(request: APIRequestContext, me: string) {
	const debate = await newDebate(request, me);
	const st = async (text: string, kind = 'FACT') => (await api<{ id: string }>(request, me, 'POST', `/debates/${debate.id}/statements`, { text, kind, language: 'en' })).id;
	const argue = async (premise: string, claim: string) => (await api<{ id: string }>(request, me, 'POST', `/debates/${debate.id}/inferences`, { scheme: 'consequences', premise_ids: [premise], conclusion_id: claim })).id;
	const thesis = await st(THESIS, 'NORM');
	const reason = await st(REASON);
	const argument = await argue(reason, thesis);
	await argue(await st('The agency counted them for ten years'), reason);
	for (let i = 1; i <= 12; i++) await argue(await st(`Reason number ${i}`), thesis);
	return { id: debate.id, thesis, reason, argument };
}

test('the map writes the main points out, and opens the others one at a time', async ({ browser, request }) => {
	const me = handle('map');
	const debate = await argued(request, me);
	const page = await pageAs(browser, me);
	await page.goto(`/debates/${debate.id}/graph`);
	const map = page.getByRole('tree');
	const point = (text: string) => map.getByRole('treeitem', { name: text });
	const card = page.getByRole('complementary', { name: 'Selected point' });
	await expect(map.getByRole('treeitem')).toHaveCount(15);
	await expect(point(THESIS).locator('.text')).toBeVisible();
	await expect(point(REASON).locator('.text')).toBeVisible();
	await expect(point('Reason number 7')).toHaveClass(/dot/);

	// A dot is read by pointing at it, and written out once chosen.
	await point('Reason number 7').hover();
	await expect(map.locator('.bubble')).toContainText('Reason number 7');
	await point('Reason number 7').click();
	await expect(card).toContainText('Reason number 7');
	await expect(point('Reason number 7').locator('.text')).toBeVisible();
	await expect(page).toHaveURL(/select=/);
	await page.reload();
	await expect(card).toContainText('Reason number 7');
	// Chosen again, it gives way to what it supports; Escape shows the whole debate.
	await point('Reason number 7').click();
	await expect(card.locator('.full')).toHaveText(THESIS);
	await page.keyboard.press('Escape');
	await expect(card).toHaveCount(0);

	// With the keyboard alone.
	await point(THESIS).focus();
	await page.keyboard.press('ArrowRight');
	await expect(point(REASON)).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(card.locator('.full')).toHaveText(REASON);
	await expect(point(REASON)).toBeFocused();
	await page.keyboard.press('Escape');

	// Looking for some points only.
	await page.keyboard.press('/');
	await page.keyboard.type('number 1');
	await expect(page.getByRole('status')).toHaveText('4 matches');
	await expect(point('Reason number 12').locator('.text')).toBeVisible();
	await page.keyboard.press('Escape');
	await page.getByRole('button', { name: 'Objections that hold' }).click();
	await expect(page.getByRole('status')).toHaveText('no match');
});

test('a link to an argument opens its reason, where the reasoning can be challenged', async ({ browser, request }) => {
	const me = handle('mal');
	const debate = await argued(request, me);
	const page = await pageAs(browser, me);
	await page.goto(`/debates/${debate.id}/graph?select=${debate.argument}`);
	const card = page.getByRole('complementary', { name: 'Selected point' });
	await expect(card.locator('.full')).toHaveText(REASON);
	await card.getByRole('button', { name: 'Challenge this reasoning' }).click();
	const menu = page.getByRole('dialog', { name: 'Add to the debate' });
	await menu.getByRole('menuitem', { name: 'Challenge this reasoning' }).click();
	await menu.locator('textarea').first().fill('Injuries fell everywhere that year');
	await menu.getByLabel(/^Why/).fill('The lanes may have nothing to do with it');
	await menu.getByRole('button', { name: 'Add', exact: true }).click();
	// The map is drawn again, on what was just added.
	await expect(card.locator('.full')).toHaveText('Injuries fell everywhere that year');
	await expect(page.getByRole('treeitem', { name: 'Injuries fell everywhere that year' })).toBeVisible();
});

test('what others add is shown where it lands, without losing the place of the reader', async ({ browser, request }) => {
	const [me, other] = [handle('mli'), handle('mlo')];
	const debate = await argued(request, me);
	const page = await pageAs(browser, me);
	await page.goto(`/debates/${debate.id}/graph?select=${debate.reason}`);
	const point = (text: string) => page.getByRole('treeitem', { name: text });
	await expect(page.locator('aside .full')).toHaveText(REASON);

	const added = await api<{ id: string }>(request, other, 'POST', `/debates/${debate.id}/statements`, { text: 'Fewer people cycle there now', kind: 'FACT', language: 'en' });
	await api(request, other, 'POST', '/conflicts', { debate_id: debate.id, kind: 'REBUT', source_statement_id: added.id, target_statement_id: debate.reason, rationale: 'Fewer cyclists, fewer injuries' });
	const update = page.getByRole('button', { name: 'Update', exact: true });
	await expect(update).toBeVisible();
	const before = await point(REASON).boundingBox();
	await update.click();
	await expect(point('Fewer people cycle there now')).toHaveClass(/added/);
	await expect(point('Reason number 3')).not.toHaveClass(/added|changed/);
	await expect(page.locator('.map .added')).toHaveCount(0); // said once, then over
	const after = await point(REASON).boundingBox();
	expect(Math.abs(after!.x - before!.x) + Math.abs(after!.y - before!.y)).toBeLessThan(60);
});

test('the points glide to their new place, unless the reader wants no motion', async ({ browser, request }) => {
	const me = handle('mgl');
	const debate = await argued(request, me);
	for (const reducedMotion of ['no-preference', 'reduce'] as const) {
		const page = await pageAs(browser, me);
		await page.emulateMedia({ reducedMotion });
		await page.goto(`/debates/${debate.id}/graph`);
		const dot = page.getByRole('treeitem', { name: 'Reason number 7' });
		await expect(dot).toHaveClass(/dot/);
		await page.evaluate(() => {
			const animate = Element.prototype.animate;
			(window as any).glides = 0;
			Element.prototype.animate = function (...args) {
				if (this.closest('.map')) (window as any).glides++;
				return animate.apply(this, args);
			};
		});
		await dot.click();
		await expect(dot).toHaveClass(/box/);
		const glides = await page.evaluate(() => (window as any).glides);
		if (reducedMotion === 'reduce') expect(glides).toBe(0);
		else expect(glides).toBeGreaterThan(5);
	}
});
