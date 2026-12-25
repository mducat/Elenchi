import { expect, test, type Page } from '@playwright/test';
import { api, handle, pageAs } from './helpers';

const FREE = 'Être libre, c’est ne pas être contraint par autrui';
const RULED = 'Être libre, c’est obéir à des règles qu’on s’est données';
const card = (page: Page, name: string) => page.getByRole('article', { name });
const meaning = (page: Page, text: string) => page.locator('.meanings > li').filter({ has: page.getByRole('link', { name: text }) });

test('a debate first defines its concepts, then goes on to the arguments', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const page = await pageAs(browser, ana, 'fr');
	await page.goto('/');
	await page.getByRole('button', { name: 'Lancer un débat', exact: true }).first().click();
	await page.locator('#t').fill('La liberté');
	await page.locator('#q').fill('La liberté suppose-t-elle des lois ?');
	await expect(page.getByLabel('Commencer par définir les concepts')).toBeChecked();
	await page.getByRole('button', { name: 'Créer', exact: true }).click();

	// It opens on its concepts, with the words of the question to choose from. No argument yet.
	await expect(page).toHaveURL(/tab=concepts/);
	const id = page.url().match(/debates\/([\w-]+)/)![1];
	await expect(page.getByRole('heading', { name: 'Première étape : les concepts' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Contribuer' })).toHaveCount(0);
	await page.getByRole('button', { name: 'liberté', exact: true }).click();
	await expect(page.getByLabel('Concept', { exact: true })).toHaveValue('liberté');
	await page.getByLabel(/Ce qu’il veut dire/).fill(FREE);
	await page.getByRole('button', { name: 'Ajouter', exact: true }).click();
	await expect(meaning(page, FREE)).toBeVisible();

	// What it implies, and a competing definition by someone else, who also objects.
	await meaning(page, FREE).getByRole('button', { name: 'Ajouter une implication' }).click();
	await page.keyboard.type('Toute loi réduit la liberté');
	await page.keyboard.press('Enter');
	await expect(meaning(page, FREE).getByRole('listitem')).toContainText(['Toute loi réduit la liberté en attente de relecture']);
	const other = await pageAs(browser, ben, 'fr');
	await other.goto(`/debates/${id}?tab=concepts`);
	await card(other, 'liberté').getByRole('button', { name: 'Proposer une autre définition' }).click();
	await other.keyboard.type(RULED);
	await other.keyboard.press('Enter');
	await expect(meaning(other, RULED)).toBeVisible();
	await meaning(other, FREE).getByRole('button', { name: 'Contester' }).click();
	await other.keyboard.type('On peut être seul et esclave de ses envies');
	await other.keyboard.press('Enter');
	await expect(meaning(other, FREE)).toContainText('esclave de ses envies');

	// The arguments start; a word taken in two senses is pointed out.
	await other.getByRole('button', { name: 'Passer aux arguments' }).click();
	await expect(other.getByRole('button', { name: 'Contribuer' })).toBeVisible();
	await expect(other.getByRole('heading', { name: 'Première étape' })).toHaveCount(0);
	const say = (text: string) => api(request, ben, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' });
	const [a, b] = [await say('La liberté grandit avec les lois votées'), await say('Une loi enlève de la liberté')];
	await api(request, ben, 'POST', '/conflicts', { debate_id: id, kind: 'REBUT', source_statement_id: b.id, target_statement_id: a.id, rationale: 'La loi contraint' });
	await other.goto(`/debates/${id}?tab=concepts`);
	await card(other, 'liberté').getByText(/emploie.* ce mot/).click();
	await other.getByRole('combobox', { name: 'La liberté grandit avec les lois votées' }).selectOption({ label: RULED });
	await other.getByRole('combobox', { name: 'Une loi enlève de la liberté' }).selectOption({ label: FREE });
	await expect(other.getByText('ne prennent pas « liberté » dans le même sens')).toBeVisible();
});
