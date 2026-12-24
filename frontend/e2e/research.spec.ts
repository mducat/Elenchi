import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('a research is started on a question, ended by somebody else, and taken up again', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const { id } = await newDebate(request, ana, { language: 'fr' });
	const [full, tram] = await Promise.all(['Les bus sont pleins le matin', 'Il faut un tramway'].map((text) =>
		api<{ id: string }>(request, ana, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' })));
	await api(request, ana, 'POST', `/debates/${id}/inferences`, { scheme: 'causal_reasoning', premise_ids: [full.id], conclusion_id: tram.id });

	const [a, b] = [await pageAs(browser, ana, 'fr'), await pageAs(browser, ben, 'fr')];
	await Promise.all([a, b].map((p) => p.goto(`/debates/${id}?tab=questions`)));
	const prompt = await a.locator('.prompt').first().innerText();
	const [mine, theirs] = [a, b].map((p) => p.locator('.questions li').filter({ hasText: prompt }));
	await mine.getByRole('button', { name: 'Répondre' }).click();
	await mine.getByRole('button', { name: 'Créer une tâche de recherche' }).click();
	await expect(mine.getByLabel('Que faut-il chercher ?')).toBeFocused();
	await mine.getByLabel('Que faut-il chercher ?').fill('Les comptages de voyageurs');
	await mine.getByLabel('La recherche sera terminée quand…').fill('les chiffres de 2025 sont cités');
	await mine.getByRole('button', { name: 'Créer la tâche' }).click();
	await expect(mine).toContainText('Terminée quand : les chiffres de 2025 sont cités');

	// Somebody else sees it at once, and says what they found.
	await expect(theirs).toContainText('Recherche en cours : Les comptages de voyageurs');
	await theirs.getByRole('button', { name: 'Terminer la recherche' }).click();
	await theirs.getByLabel('Qu’avez-vous trouvé ?').fill('Le réseau compte 12 000 voyageurs par jour.');
	await theirs.getByRole('button', { name: 'Terminer la recherche' }).click();
	await expect(mine).toContainText('Recherche terminée : Les comptages de voyageurs');
	await expect(mine).toContainText(`${ben} · à l’instant`);
	await expect(mine).toContainText('Le réseau compte 12 000 voyageurs par jour.');
	const { items } = await api(request, ana, 'GET', '/notifications');
	expect(items[0]).toMatchObject({ type: 'RESEARCH_ENDED', actor_handle: ben, text: 'Les comptages de voyageurs' });

	// It is not all they were after: it goes on, with what was found, until it is given up.
	await mine.getByRole('button', { name: 'Reprendre la recherche' }).click();
	await expect(theirs).toContainText('Recherche reprise : Les comptages de voyageurs');
	await expect(theirs).toContainText('Le réseau compte 12 000 voyageurs par jour.');
	await mine.getByRole('button', { name: 'Abandonner la recherche' }).click();
	await mine.getByLabel('Pourquoi abandonner cette recherche ?').fill('Rien sur 2025 avant l’été.');
	await mine.getByRole('button', { name: 'Abandonner la recherche' }).click();
	await expect(theirs).toContainText('Recherche abandonnée : Les comptages de voyageurs');
	await expect(theirs).toContainText('Rien sur 2025 avant l’été.');
});
