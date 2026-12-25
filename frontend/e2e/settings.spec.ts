import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('whoever opened a debate changes its rules, and others read them', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const d = await newDebate(request, ana);
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}`);
	await page.getByRole('button', { name: 'Plus : exporter, importer' }).click();
	await page.getByRole('menuitem', { name: 'Règles du débat' }).click();
	const save = page.getByRole('button', { name: 'Enregistrer' });
	await expect(save).toBeDisabled(); // nothing changed yet
	await page.getByRole('group', { name: 'Choisir ses thèmes' }).getByLabel('Toute personne connectée').check();
	await page.getByRole('group', { name: 'Pour que deux affirmations' }).getByLabel('Une deuxième personne doit toujours confirmer').check();
	for (const x of ['Des raisons', 'Des objections']) await page.getByLabel(x, { exact: true }).uncheck();
	await save.click();
	await expect(page.getByText('Enregistré.')).toBeVisible();
	await page.reload();
	await expect(page.getByRole('group', { name: 'Choisir ses thèmes' }).getByLabel('Toute personne connectée')).toBeChecked();
	await expect(page.getByLabel('Des raisons', { exact: true })).not.toBeChecked();
	await expect(page.getByLabel('Des réponses possibles à la question')).toBeChecked();

	const reader = await pageAs(browser, ben, 'fr');
	await reader.goto(`/debates/${d.id}/settings`);
	await expect(reader.getByRole('group', { name: 'Choisir ses thèmes' }).getByLabel('Toute personne connectée')).toBeChecked();
	await expect(reader.getByLabel('Des raisons', { exact: true })).toBeDisabled();
	await expect(reader.getByRole('button', { name: 'Enregistrer' })).toHaveCount(0);
	await reader.getByRole('link', { name: d.title }).click();
	await expect(reader.getByRole('button', { name: 'Choisir des thèmes' })).toBeVisible(); // the rules let ben do it now
});

test('somebody changes the application for themselves', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const d = await newDebate(request, ben);
	const claim = (text: string) => api<{ id: string }>(request, ben, 'POST', `/debates/${d.id}/statements`, { text, kind: 'FACT', language: 'en' });
	const thesis = await claim('The trams should be free');
	for (let i = 1; i <= 14; i++) {
		const reason = await claim(`Reason number ${i} of the list`);
		await api(request, ben, 'POST', `/debates/${d.id}/inferences`, { scheme: 'consequences', premise_ids: [reason.id], conclusion_id: thesis.id });
	}
	const page = await pageAs(browser, ana, 'fr');
	const list = `/debates/${d.id}?tab=arguments&point=${thesis.id}`;
	const reasons = page.locator('.group .next');
	await page.goto(list);
	await expect(reasons).toHaveCount(8);

	await page.goto('/');
	await page.getByRole('button', { name: ana }).click();
	await page.getByRole('menuitem', { name: 'Mes réglages' }).click();
	await page.getByLabel('Accepter d’office ce que j’écris').check();
	await page.getByLabel('Dans l’ordre où ils ont été écrits').check();
	await page.getByLabel('20', { exact: true }).check();
	await page.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(page.getByText('Enregistré.')).toBeVisible();

	await page.goto(list);
	await expect(reasons).toHaveCount(14);
	await expect(reasons.first()).toContainText('Reason number 1 of the list');
	await expect(page.getByText('Dans l’ordre où ils ont été écrits')).toBeVisible();
	await api(request, ana, 'POST', `/debates/${d.id}/statements`, { text: 'Buses run all night', kind: 'FACT', language: 'en' });
	await page.goto('/accepted');
	// Told twice on the page, once each part of it is loaded: here, the list.
	await expect(page.getByRole('link', { name: 'Buses run all night' })).toBeVisible();
	await page.goto('/settings');
	await expect(page.getByLabel('Accepter d’office ce que j’écris')).toBeChecked();

	const other = await pageAs(browser, ben, 'fr');
	await other.goto('/settings');
	await expect(other.getByLabel('Accepter d’office ce que j’écris')).not.toBeChecked();
});
