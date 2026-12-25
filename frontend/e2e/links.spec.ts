import { expect, test, type APIRequestContext } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

/** A debate on one answer, with a reason for it that Ben reviewed. The words are those of this run. */
async function argued(request: APIRequestContext, ana: string, ben: string, question: string, answer: string, reason: string) {
	const { id } = await newDebate(request, ana, { question, language: 'fr', answers: [answer] });
	const claim = (await api<{ id: string }>(request, ana, 'POST', `/debates/${id}/statements`, { text: reason, kind: 'FACT', language: 'fr' })).id;
	const thesis = (await api<{ answers: { statement_id: string }[] }>(request, ana, 'GET', `/debates/${id}/answers`)).answers[0].statement_id;
	const argument = await api<{ id: string }>(request, ana, 'POST', `/debates/${id}/inferences`, { scheme: 'consequences', premise_ids: [claim], conclusion_id: thesis });
	await api(request, ben, 'POST', `/inferences/${argument.id}/review`, { decision: 'VALIDATE' });
	return { id, claim, thesis, question };
}

test('a claim leads to the other debates that discuss it, and so does the synthesis', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const place = handle('Bourg');
	const past = await argued(request, ana, ben, `Faut-il fermer ${place} aux voitures ?`, `Il faut fermer ${place} aux voitures`, `La pollution de ${place} dépasse les seuils`);
	const now = await argued(request, ana, ben, `Faut-il un tramway à ${place} ?`, `Il faut un tramway à ${place}`, `L’air de ${place} est mauvais`);
	const { snapshot_hash } = await api<{ snapshot_hash: string }>(request, ana, 'GET', `/debates/${past.id}/synthesis`);
	await api(request, ana, 'POST', `/debates/${past.id}/conclusions`, { snapshot_hash });

	// Ben sees that the same thing was discussed before, in other words.
	const page = await pageAs(browser, ben, 'fr');
	await page.goto(`/debates/${now.id}?tab=arguments&point=${now.claim}`);
	await page.getByRole('button', { name: 'Relier à un autre débat' }).click();
	const search = page.getByRole('searchbox', { name: 'Chercher la même affirmation dans un autre débat' });
	await expect(search).toHaveValue(`L’air de ${place} est mauvais`);
	await search.fill(`zzzz qqqq`);
	await expect(page.getByText('Aucune affirmation proche dans un autre débat.')).toBeVisible();
	await search.fill(`pollution de ${place}`);
	await page.getByRole('button', { name: 'C’est la même', description: `La pollution de ${place} dépasse les seuils` }).click();
	const also = page.getByRole('group', { name: 'Aussi discutée ailleurs' });
	await expect(also).toContainText('conclu le');
	await expect(also).toContainText(`avancée sans être discutée. Sous ces mots : « La pollution de ${place} dépasse les seuils »`);

	// The overview and the synthesis say it too; the synthesis from the claim itself.
	await page.getByRole('tab', { name: 'Vue d’ensemble' }).click();
	await expect(page.getByRole('heading', { name: 'Dans d’autres débats' })).toBeVisible();
	await page.goto(`/debates/${now.id}/synthesis`);
	await page.getByRole('link', { name: `Aussi discutée dans : ${past.question}` }).first().click();
	const section = page.locator('#also');
	await expect(section).toBeInViewport();
	await section.getByRole('link', { name: past.question }).click();
	await expect(page.getByRole('heading', { level: 1 })).toContainText(`fermer ${place}`);
	// The concluded debate leads back, without changing its synthesis of that day.
	await expect(page.locator('#also')).toContainText('ils ne font pas partie de la synthèse du');
	await expect(page.locator('#also').getByRole('link', { name: now.question })).toHaveAttribute('href', `/debates/${now.id}`);

	// It is undone by who did it, from the claim.
	await page.goto(`/debates/${now.id}?tab=arguments&point=${now.claim}`);
	await also.getByRole('button', { name: 'Ce n’est pas la même' }).click();
	await expect(also).toHaveCount(0);
});

test('whoever opens a debate is told that the question was asked before', async ({ browser, request }) => {
	const ana = handle('ana');
	const thing = handle('Pont');
	const { id } = await newDebate(request, ana, { question: `Faut-il démolir le ${thing} ?`, language: 'fr' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto('/');
	await page.getByRole('button', { name: 'Lancer un débat' }).click();
	await page.getByLabel('Question', { exact: true }).fill(`Faut-il démolir ce ${thing} ?`);
	await expect(page.getByText('Une question proche a déjà été posée :')).toBeVisible();
	await expect(page.getByRole('status').getByRole('link', { name: `Faut-il démolir le ${thing} ?` })).toHaveAttribute('href', `/debates/${id}`);
});
