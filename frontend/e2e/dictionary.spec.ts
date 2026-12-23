import { expect, test, type Page } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const drawn = (page: Page, what: 'nodes' | 'edges', field: string): Promise<string[]> =>
	page.evaluate(([w, f]) => (document.querySelector('.graph') as any)?._cyreg?.cy?.[w]().map((x: any) => x.data(f)) ?? [], [what, field]);

// Returns nothing: Playwright would otherwise serialise the whole graph.
const emit = (page: Page, id: string, event: string) =>
	page.evaluate(([i, e]) => { (document.querySelector('.graph') as any)._cyreg.cy.$id(i).emit(e); }, [id, event]);

test('the dictionary is explored as a graph', async ({ browser }) => {
	const page = await pageAs(browser, null, 'fr');
	await page.goto('/');
	await page.getByRole('link', { name: 'Dictionnaire' }).click();
	await expect.poll(async () => (await drawn(page, 'nodes', 'id')).length).toBeGreaterThan(100);
	expect(await drawn(page, 'nodes', 'id')).toContain('voiture');

	// A click reads a notion, a double-click centres on it.
	await emit(page, 'voiture', 'tap');
	await expect(page.getByRole('heading', { name: 'voiture' })).toBeVisible();
	await emit(page, 'voiture', 'dbltap');
	await expect(page).toHaveURL(/focus=voiture/);
	await expect.poll(() => drawn(page, 'nodes', 'label')).toEqual(expect.arrayContaining(['voiture', 'véhicule', 'bagnole']));

	// Any synonym finds its notion, with or without accents.
	await page.getByRole('combobox', { name: 'Chercher un mot' }).fill('velo');
	await page.keyboard.press('Enter');
	await expect(page).toHaveURL(/focus=velo/);
	await expect(page.getByRole('heading', { name: 'vélo' })).toBeVisible();
	await page.goBack();
	await expect(page).toHaveURL(/focus=voiture/);

	// Hiding a kind of link takes it off the graph.
	await page.getByLabel('est une sorte de').uncheck();
	await expect.poll(() => drawn(page, 'edges', 'label')).not.toContain('est une sorte de');
	await page.getByRole('button', { name: 'Tout le dictionnaire' }).click();
	await expect(page).not.toHaveURL(/focus=/);
});

test('a debate shows its own words, and a new type of link needs no change', async ({ browser, request }) => {
	const me = handle('dic');
	const debate = await newDebate(request, me, { language: 'fr' });
	const word = await api<{ key: string }>(request, me, 'POST', `/debates/${debate.id}/vocabulary`, { label: 'tramounet', relation: 'BROADER', target: 'vehicule' });
	const page = await pageAs(browser, me, 'fr');
	await page.route('**/api/v1/vocabulary/graph*', async (route) => {
		const res = await route.fetch();
		const body = await res.json();
		body.edges.push({ source: word.key, target: 'ville', type: 'SOME_NEW_LINK', directed: true });
		await route.fulfill({ response: res, json: body });
	});
	await page.goto(`/dictionary?debate=${debate.id}&focus=${word.key}`);
	await expect(page.getByText(debate.title)).toBeVisible();
	await expect.poll(() => drawn(page, 'edges', 'label')).toEqual(expect.arrayContaining(['est une sorte de', 'some new link']));
	await expect(page.getByRole('listitem').filter({ hasText: /tramounet some new link ville/ })).toBeVisible();
	await expect(page.getByLabel('some new link')).toBeChecked();
});

test('a definition is followed down to the basic notions', async ({ browser }) => {
	const page = await pageAs(browser, null, 'fr');
	await page.goto('/dictionary?focus=voiture');
	await page.getByRole('link', { name: 'D’où vient cette notion' }).click();
	await expect(page.getByRole('heading', { name: /D’où vient « voiture »/ })).toBeVisible();
	await expect.poll(() => drawn(page, 'nodes', 'id')).toEqual(expect.arrayContaining(['voiture', 'vehicule', 'moteur']));

	// A word on the graph is read in place, then can become the new start.
	await page.getByRole('button', { name: 'véhicule', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'véhicule', exact: true })).toBeVisible();
	await expect(page).toHaveURL(/of=voiture/);
	await page.getByRole('button', { name: 'Partir de cette notion' }).click();
	await expect(page).toHaveURL(/of=vehicule/);

	const before = (await drawn(page, 'nodes', 'id')).length;
	await page.getByLabel('Distance').selectOption({ label: 'jusqu’au bout' });
	await expect.poll(async () => (await drawn(page, 'nodes', 'id')).length).toBeGreaterThan(before);
	await emit(page, '~chose', 'tap');
	await expect(page.getByText('elle se comprend sans définition')).toBeVisible();
});
