import { expect, test, type Locator, type Page } from '@playwright/test';
import { ADMIN, api, handle, newDebate, pageAs } from './helpers';

/** Holds the answers to `url` until the returned function is called. */
async function hold(page: Page, url: string): Promise<() => void> {
	let release = () => {};
	const held = new Promise<void>((done) => (release = done));
	await page.route(url, async (route) => {
		await held;
		await route.continue();
	});
	return release;
}
const loading = (within: Page | Locator) => within.getByRole('status').filter({ hasText: 'Chargement' });

test('the dictionary shows a graph-shaped placeholder until its graph is placed', async ({ browser }) => {
	for (const [path, url] of [['/dictionary', '**/vocabulary/graph*'], ['/dictionary/origin?of=voiture', '**/vocabulary/origin*']]) {
		const page = await pageAs(browser, null, 'fr');
		const release = await hold(page, url);
		await page.goto(path);
		const box = await loading(page).last().boundingBox();
		expect(box!.height).toBeGreaterThan(300); // it fills the area of the graph
		expect(box!.width).toBeGreaterThan(300);
		release();
		await expect(loading(page)).toHaveCount(0);
		await expect(page.locator('.graph')).toHaveCSS('opacity', '1');
		await page.close();
	}
});

test('the home page shows that a text is being analysed', async ({ browser }) => {
	const page = await pageAs(browser, null, 'fr');
	const workshop = page.getByRole('region', { name: 'Étapes de l’analyse' });
	let release = await hold(page, '**/analysis/preview');
	await page.goto('/');
	await expect(loading(workshop)).toBeVisible();
	release();
	await expect(workshop.locator('mark').first()).toBeVisible();
	await expect(loading(workshop)).toHaveCount(0);

	// Your own text replaces the example at once, not when its analysis arrives.
	release = await hold(page, '**/analysis/preview');
	const text = 'Il faut planter des arbres car ils donnent de l’ombre.';
	await page.getByRole('button', { name: 'Essayer avec votre texte' }).click();
	await page.getByLabel('Votre texte').fill(text);
	await page.getByRole('button', { name: 'Voir le graphe' }).click();
	await expect(workshop.getByText(text)).toBeVisible();
	await expect(loading(workshop)).toBeVisible();
	release();
	await expect(workshop.locator('mark').first()).toBeVisible();
});

test('nothing is said to be empty before the answer', async ({ browser, request }) => {
	const me = handle('load');
	const debate = await newDebate(request, me, { language: 'fr' });
	await api(request, me, 'POST', `/debates/${debate.id}/vocabulary`, { label: 'tramounet', relation: 'BROADER', target: 'vehicule' });
	const page = await pageAs(browser, me, 'fr');
	const release = await hold(page, '**/debates/*/{vocabulary,deductions}');
	await page.goto(`/debates/${debate.id}?tab=analysis`);
	await expect(loading(page)).toHaveCount(2);
	await expect(page.getByText('Aucun mot ajouté')).toHaveCount(0);
	release();
	await expect(page.getByRole('listitem').filter({ hasText: 'tramounet' })).toBeVisible();
	await expect(loading(page)).toHaveCount(0);
});

test('a moderator is not turned away before being recognised', async ({ browser }) => {
	const page = await pageAs(browser, ADMIN, 'fr');
	const release = await hold(page, '**/auth/session');
	await page.goto('/moderation');
	await expect(loading(page)).toBeVisible();
	await expect(page.getByText('réservée aux modérateurs')).toHaveCount(0);
	release();
	await expect(page.getByRole('tab', { name: 'Signalements' })).toBeVisible();
});
