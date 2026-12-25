import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('a language model gets a key, proposes, and a person decides', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const d = await newDebate(request, ana, { language: 'fr', answers: ['Il faut un péage urbain'] });

	const page = await pageAs(browser, ana, 'fr');
	await page.goto('/llm');
	await page.getByLabel('Nom du modèle').fill('Modèle X');
	await page.getByRole('button', { name: 'Créer une clé' }).click();
	const key = (await page.getByLabel('Texte à donner au modèle').inputValue()).match(/elk_[\w-]+/)![0];
	await expect(page.getByRole('listitem').filter({ hasText: 'Modèle X' })).toContainText('jamais utilisée');

	const asModel = async (method: string, path: string, data?: unknown) => {
		const res = await request.fetch(`/api/v1/llm${path}`, { method, headers: { Authorization: `Bearer ${key}` }, data });
		expect(res.ok(), await res.text()).toBeTruthy();
		return res.json();
	};
	const { gaps } = await asModel('GET', `/debates/${d.id}`);
	const propose = (kind: string, text: string) =>
		asModel('POST', `/debates/${d.id}/proposals`, { kind, target: gaps.find((g: any) => g.kind === kind).target, text, note: 'À vérifier' });
	await propose('REASON', 'Le péage finance les transports en commun');
	await propose('OBJECTION', 'Le péage pénalise les plus modestes');

	const other = await pageAs(browser, ben, 'fr');
	await other.goto(`/debates/${d.id}?tab=review`);
	const panel = other.getByRole('region', { name: 'Proposé par des LLMs' });
	const reason = panel.getByRole('article', { name: 'Le péage finance les transports en commun' });
	await expect(reason).toContainText('Une raison en faveur de');
	await expect(reason).toContainText(`Proposé par Modèle X, avec la clé de ${ana}`);
	await panel.getByRole('article', { name: 'Le péage pénalise' }).getByRole('button', { name: 'Écarter' }).click();
	await expect(panel.getByRole('article')).toHaveCount(1);
	await expect(reason.getByLabel('Formulation à publier')).toHaveCount(0); // only for who wants to change it
	await reason.getByRole('button', { name: 'Reformuler avant d’ajouter' }).click();
	await reason.getByLabel('Formulation à publier').fill('Un péage finance les bus');
	await reason.getByRole('button', { name: 'Ajouter au débat' }).click();
	await expect(other.getByText('Affirmation proposée par Modèle X')).toBeVisible(); // to those who review it

	await page.goto(`/debates/${d.id}?tab=review`);
	await expect(page.getByRole('article', { name: 'Le péage pénalise' })).toBeVisible(); // dismissed by ben only
	const point = (await api(request, ana, 'GET', `/debates/${d.id}/statements`)).find((s: any) => s.text === 'Un péage finance les bus');
	await page.goto(`/statements/${point.id}`);
	await expect(page.getByText('proposé par Modèle X')).toBeVisible();

	await page.goto('/llm');
	await page.getByRole('button', { name: 'Révoquer' }).click();
	await expect(page.getByText('Aucune clé pour l’instant.')).toBeVisible();
	expect((await request.get('/api/v1/llm/debates', { headers: { Authorization: `Bearer ${key}` } })).status()).toBe(401);
});
