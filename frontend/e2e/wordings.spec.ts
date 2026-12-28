import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const VAGUE = 'Une démocratie peut restreindre la liberté des vivants lorsque c’est nécessaire';
const CLEAR = 'Une démocratie peut restreindre la liberté des vivants quand rien d’autre n’évite un dommage grave';

test('the question of a debate gets clearer, and its former words stay', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const question = 'Faut-il sacrifier la liberté des vivants ?';
	const d = await newDebate(request, ana, { question, language: 'fr', answers: [VAGUE] });
	const [answer] = (await api(request, ana, 'GET', `/debates/${d.id}/answers`)).answers;
	await api(request, ben, 'POST', `/debates/${d.id}/answers/${answer.statement_id}/claims`, { side: 'AGAINST', text: 'Personne ne sait ce qui est nécessaire' });

	// Ben cannot change it: he proposes.
	const reader = await pageAs(browser, ben, 'fr');
	await reader.goto(`/debates/${d.id}?tab=overview`);
	await reader.getByRole('button', { name: 'Proposer une question plus claire' }).click();
	const form = reader.getByRole('form', { name: 'La question, plus claire' });
	await expect(form.getByRole('button', { name: 'Proposer' })).toBeDisabled(); // the same words
	await form.getByRole('textbox', { name: 'La question, plus claire' }).fill('Faut-il restreindre la liberté des vivants ?');
	await form.getByLabel('Qu’est-ce qui n’était pas clair').fill('Sacrifier veut dire deux choses');
	await form.getByRole('button', { name: 'Proposer' }).click();
	await expect(reader.getByText('Proposition envoyée.')).toBeVisible();

	// Ana takes it up, after a change of her own.
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const proposed = page.getByRole('region', { name: 'Formulations plus claires proposées' });
	await expect(proposed).toContainText('Sacrifier veut dire deux choses');
	await proposed.getByRole('button', { name: 'Modifier' }).click();
	await proposed.getByRole('textbox', { name: 'La question, plus claire' }).fill('Peut-on restreindre la liberté des vivants ?');
	await proposed.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText(/Peut-on restreindre/);
	await expect(proposed).toHaveCount(0);
	await page.getByText('Question précisée le').click();
	await expect(page.getByText(question)).toBeVisible();
	await expect(page.getByText('1 objection pendant ce temps')).toBeVisible();

	// Then an answer: what was said about it tells the words it was about.
	await page.getByRole('button', { name: 'Préciser cette réponse' }).click();
	await page.getByRole('textbox', { name: 'La réponse, plus claire' }).fill(CLEAR);
	await page.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(page.getByRole('heading', { name: CLEAR })).toBeVisible();
	await page.getByRole('link', { name: 'Personne ne sait ce qui est nécessaire' }).first().click();
	await expect(page.getByText(`Écrit quand l’affirmation au-dessus disait : « ${VAGUE} »`)).toBeVisible();
	await page.getByText('Écrit avant que la question soit précisée').click();
	await expect(page.locator('details.why')).toContainText(question);
});
