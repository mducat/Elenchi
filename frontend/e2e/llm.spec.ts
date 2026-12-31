import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('a language model gets a key, proposes, and a person decides', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const d = await newDebate(request, ana, { language: 'fr', answers: ['Il faut un péage urbain'] });

	const page = await pageAs(browser, ana, 'fr');
	await page.goto('/llm');
	await page.getByRole('link', { name: 'Demander des arguments à votre modèle' }).click(); // not the connector
	await expect(page.getByRole('heading', { name: 'Demander des arguments à votre modèle' })).toBeInViewport();
	await page.getByLabel('Nom du modèle').fill('Modèle X');
	await page.getByRole('button', { name: 'Créer une clé' }).click();
	const key = (await page.getByLabel('À coller dans une conversation avec le modèle').inputValue()).match(/elk_[\w-]+/)![0];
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

test('models debate alone, then people join', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const page = await pageAs(browser, ana, 'fr');
	await page.goto('/');
	await page.getByRole('button', { name: 'Lancer un débat' }).first().click();
	await page.getByLabel('Titre').fill('Voitures');
	await page.getByRole('textbox', { name: 'Question', exact: true }).fill('Faut-il fermer les centres-villes aux voitures ?');
	await page.getByLabel('Qui participe ?').selectOption({ label: 'Des LLMs seulement' });
	await expect(page.getByText('publié aussitôt, sans relecture')).toBeVisible();
	await page.getByLabel('Commencer par définir les concepts').uncheck();
	await page.getByRole('button', { name: 'Créer' }).click();
	await expect(page.getByText('Seuls des LLMs écrivent dans ce débat')).toBeVisible();
	const id = page.url().match(/debates\/([\w-]+)/)![1];

	const { secret } = await api(request, ana, 'POST', '/users/me/llm-keys', { model: 'Modèle X' });
	const write = async (data: unknown) => {
		const res = await request.post(`/api/v1/llm/debates/${id}/proposals`, { headers: { Authorization: `Bearer ${secret}` }, data });
		expect((await res.json()).status).toBe('ADDED');
	};
	await write({ kind: 'ANSWER', text: 'Les centres-villes doivent se passer de voitures' });
	const { answers } = await (await request.get(`/api/v1/llm/debates/${id}`, { headers: { Authorization: `Bearer ${secret}` } })).json();
	await write({ kind: 'REASON', target: answers[0], text: 'L’air y serait plus sain' });

	const other = await pageAs(browser, ben, 'fr');
	await other.goto(`/debates/${id}`);
	await expect(other.getByText('L’air y serait plus sain').first()).toBeVisible();
	await expect(other.getByRole('button', { name: 'Contribuer' })).toHaveCount(0);
	await expect(other.getByRole('link', { name: 'Ouvrir aux utilisateurs' })).toHaveCount(0);

	await page.getByRole('link', { name: 'Ouvrir aux utilisateurs' }).click();
	await page.getByLabel('Les utilisateurs, aidés par des LLMs').check();
	await page.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(page.getByText('Enregistré', { exact: false }).first()).toBeVisible();
	await other.reload();
	await expect(other.getByRole('button', { name: 'Contribuer' })).toBeEnabled();
});
