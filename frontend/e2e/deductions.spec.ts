import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('what follows from a debate is proposed, reworded and published', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const d = await newDebate(request, ana, { language: 'fr' });
	for (const text of ['Le péage urbain réduit le trafic routier', 'Le trafic routier est la principale source de NO2']) {
		await api(request, ana, 'POST', `/debates/${d.id}/statements`, { text, kind: 'FACT', language: 'fr' });
	}

	const page = await pageAs(browser, ben, 'fr');
	await page.goto(`/debates/${d.id}?tab=analysis`);
	const panel = page.getByRole('region', { name: 'Ce qui découle du débat' });
	const item = panel.getByRole('article').filter({ hasText: /péage urbain.*NO2/ }).first();
	await expect(item).toContainText('probable');
	await expect(item.getByRole('link', { name: 'Le péage urbain réduit le trafic routier' })).toBeVisible();

	await item.getByLabel('Formulation à publier').fill('Un péage urbain fait baisser le NO2');
	await item.getByRole('button', { name: 'Ajouter au débat' }).click();
	await panel.getByRole('status').getByRole('link').click();
	await expect(page.getByText('Un péage urbain fait baisser le NO2').first()).toBeVisible();
	await expect(page.getByText('Le trafic routier est la principale source de NO2').first()).toBeVisible();
});
