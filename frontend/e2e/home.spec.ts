import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('a text written on the home page becomes a graph and goes on in the closest debate', async ({ browser, request }) => {
	const me = handle('home');
	const debate = await newDebate(request, me, { title: `Péage ${Date.now().toString(36)}` });
	await api(request, me, 'POST', `/debates/${debate.id}/statements`, { text: 'Le trafic pollue l’air.', kind: 'FACT', language: 'fr' });
	await api(request, me, 'POST', `/debates/${debate.id}/statements`, { text: 'Il faut fermer le centre-ville aux voitures.', kind: 'NORM', language: 'fr' });

	const page = await pageAs(browser, me, 'fr');
	await page.goto('/');
	await page.getByRole('button', { name: 'Essayer avec votre texte' }).click();
	const text = 'Il faut fermer le centre-ville aux voitures car le trafic pollue l’air.';
	await page.getByLabel('Votre texte').fill(text);
	await page.getByRole('button', { name: 'Voir le graphe' }).click();
	await expect(page.locator('.workshop mark')).toHaveText(['Il faut fermer le centre-ville aux voitures', 'le trafic pollue l’air']);

	const known = page.getByText('Déjà dans le débat').first();
	await expect(known).toBeVisible();
	await page.getByRole('button', { name: '2. Relier' }).click();
	await expect(page.getByText('appuie', { exact: true }).first()).toBeVisible();
	await expect(known).toBeHidden();

	await page.getByRole('button', { name: 'Écrire dans ce débat' }).click();
	await expect(page).toHaveURL(new RegExp(debate.id));
	await expect(page.locator('#contrib-text')).toHaveValue(text);
});

test('a text no debate talks about starts one', async ({ browser }) => {
	const page = await pageAs(browser, handle('home'), 'fr');
	await page.goto('/');
	await page.getByRole('button', { name: 'Essayer avec votre texte' }).click();
	const text = 'Les flamants dansent la polka car les cactus chantent faux.';
	await page.getByLabel('Votre texte').fill(text);
	await page.getByRole('button', { name: 'Voir le graphe' }).click();
	await expect(page.getByText('Aucun débat public n’en parle encore.')).toBeVisible();
	await page.locator('.workshop').getByRole('button', { name: 'Lancer un débat' }).click();
	await expect(page.locator('#t')).toBeFocused();
	await page.locator('#t').fill('Polka');
	await page.locator('#q').fill('Que valent les flamants ?');
	await page.getByRole('button', { name: 'Créer', exact: true }).click();
	await expect(page.locator('#contrib-text')).toHaveValue(text);
});

test('light and dark: the system decides until the button is pressed', async ({ browser }) => {
	const page = await pageAs(browser, null, 'fr');
	await page.emulateMedia({ colorScheme: 'dark' });
	await page.goto('/');
	const html = page.locator('html');
	await expect(html).toHaveAttribute('data-theme', 'dark');
	await page.getByRole('button', { name: 'Mode clair' }).click();
	await expect(html).toHaveAttribute('data-theme', 'light');
	await page.reload();
	await expect(html).toHaveAttribute('data-theme', 'light');
	await expect(page.getByRole('button', { name: 'Mode sombre' })).toBeVisible();
});
