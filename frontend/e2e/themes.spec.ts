import { expect, test, type Page } from '@playwright/test';
import { handle, newDebate, pageAs } from './helpers';

const themes = (page: Page) => page.getByRole('navigation', { name: 'Thèmes' });
const card = (page: Page, question: string) => page.locator('.debates li', { hasText: question });

test('a debate is filed under themes, by which others find it', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const other = await newDebate(request, ben, { themes: ['HEALTH'], language: 'fr' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto('/');
	await page.getByRole('button', { name: 'Lancer un débat' }).click();
	const question = `Faut-il isoler les écoles ${handle('q')} ?`;
	await page.getByLabel('Titre').fill('Écoles');
	await page.locator('#q').fill(question);
	for (const x of ['Éducation', 'Environnement et énergie', 'Politique et institutions']) await page.getByLabel(x, { exact: true }).check();
	await expect(page.getByLabel('Santé', { exact: true })).toBeDisabled(); // three at most
	await page.getByRole('button', { name: 'Créer' }).click();

	// Its page names them; whoever opened it can change them.
	await expect(page.getByRole('link', { name: 'Environnement et énergie' })).toBeVisible();
	await page.getByRole('button', { name: 'Changer les thèmes' }).click();
	await page.getByLabel('Politique et institutions', { exact: true }).uncheck();
	await page.getByRole('button', { name: 'Enregistrer', exact: true }).click();
	await expect(page.getByRole('link', { name: 'Politique et institutions' })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Changer les thèmes' })).toBeFocused();
	const debate = page.url();

	const reader = await pageAs(browser, ben, 'fr');
	await reader.goto(debate);
	await expect(reader.getByRole('link', { name: 'Éducation' })).toBeVisible();
	await expect(reader.getByRole('button', { name: 'Changer les thèmes' })).toHaveCount(0);
	await reader.getByRole('link', { name: 'Éducation' }).click();
	await expect(themes(reader).getByRole('link', { name: 'Éducation' })).toHaveAttribute('aria-current', 'true');
	await expect(card(reader, question)).toContainText('Éducation · Environnement et énergie');
	await expect(reader.getByRole('heading', { name: 'Questions ouvertes' })).toBeInViewport();
	await expect(card(reader, other.title)).toHaveCount(0);

	await themes(reader).getByRole('link', { name: 'Santé' }).click();
	await expect(card(reader, other.title)).toBeVisible();
	await expect(card(reader, question)).toHaveCount(0);
	await reader.goBack();
	await expect(card(reader, question)).toBeVisible();
	await themes(reader).getByRole('link', { name: 'Tous' }).click();
	await expect(card(reader, question)).toBeVisible();
	await expect(card(reader, other.title)).toBeVisible();
});

test('the list of debates goes on after the first ones', async ({ browser, request }) => {
	const ana = handle('ana');
	const first = await newDebate(request, ana, { themes: ['WORLD'], language: 'fr' });
	const second = await newDebate(request, ana, { themes: ['WORLD'], language: 'fr' });
	const page = await pageAs(browser, ana, 'fr');
	await page.route('**/api/v1/debates?*', (r) => r.continue({ url: `${r.request().url()}&limit=1` })); // rather than many debates
	await page.goto('/?theme=WORLD');
	await expect(page.locator('.debates li')).toHaveCount(1);
	await expect(card(page, second.title)).toBeVisible();
	await page.getByRole('button', { name: 'Afficher d’autres débats' }).click();
	await expect(card(page, first.title)).toBeVisible();
	await expect(card(page, second.title)).toBeVisible();
});
