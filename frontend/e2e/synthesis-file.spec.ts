import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('a concluded synthesis is saved as a page that needs nothing else', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const { id } = await newDebate(request, ana, { question: 'Faut-il fermer <b>le centre</b> aux voitures ?', language: 'fr', answers: ['Il faut fermer le centre'] });
	const base = `/debates/${id}`;
	const claim = async (who: string, text: string) => (await api<{ id: string }>(request, who, 'POST', `${base}/statements`, { text, kind: 'FACT', language: 'fr' })).id;
	const answer = (await api<{ answers: { statement_id: string }[] }>(request, ana, 'GET', `${base}/answers`)).answers[0].statement_id;
	const [air, wind, survey] = [await claim(ana, 'L’air du centre est mauvais'), await claim(ben, 'Le vent disperse les fumées'), await claim(ana, 'Les capteurs mesurent l’air sous le vent')];
	const reason = await api<{ id: string }>(request, ana, 'POST', `${base}/inferences`, { scheme: 'consequences', premise_ids: [air], conclusion_id: answer });
	await api(request, ben, 'POST', `/inferences/${reason.id}/review`, { decision: 'VALIDATE' });
	const objection = await api<{ id: string }>(request, ben, 'POST', '/conflicts', { debate_id: id, kind: 'REBUT', source_statement_id: wind, target_statement_id: air, rationale: 'Il souffle souvent' });
	await api(request, ana, 'POST', `/conflicts/${objection.id}/review`, { decision: 'VALIDATE' });
	const reply = await api<{ id: string }>(request, ana, 'POST', '/conflicts', { debate_id: id, kind: 'REBUT', source_statement_id: survey, target_statement_id: wind, rationale: 'La mesure en tient compte' });
	await api(request, ben, 'POST', `/conflicts/${reply.id}/review`, { decision: 'VALIDATE' });
	await api(request, ana, 'POST', `/statements/${air}/sources`, { role: 'SUPPORTS', source: { source_type: 'INSTITUTIONAL_DOCUMENT', title: 'Relevés de la ville', uri: 'https://example.org/air' } });

	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`${base}/synthesis`);
	await expect(page.getByRole('button', { name: 'Conclure le débat' })).toBeVisible();
	const save = page.getByRole('button', { name: 'Enregistrer en page web' });
	await expect(save).toHaveCount(0); // a draft still changes
	await page.getByRole('button', { name: 'Conclure le débat' }).click();
	await page.getByRole('button', { name: 'Conclure', exact: true }).click();
	const saving = page.waitForEvent('download');
	await save.click();
	const file = await (await saving).path();

	const html = await readFile(file, 'utf8');
	for (const inside of [ana, ben, '<script', '/statements/', '/debates/', '/users/', '<b>', 'localhost']) expect(html).not.toContain(inside);

	const url = new URL('/saved.html', page.url()).href;
	const asked: string[] = [];
	const reader = await (await browser.newContext({ colorScheme: 'dark' })).newPage();
	reader.on('request', (r) => asked.push(r.url()));
	await reader.route('**/saved.html', (r) => r.fulfill({ contentType: 'text/html', body: html }));
	await reader.goto(url);
	await expect(reader.getByRole('heading', { level: 1 })).toHaveText(/Faut-il fermer <b>le centre<\/b> aux voitures\s\?/);
	await expect(reader.getByText(/^Synthèse du \d/)).toBeVisible();
	// The whole exchange is there, which the application shows on demand.
	await expect(reader.locator('.exchange').first()).toContainText('Le vent disperse les fumées');
	await expect(reader.locator('.exchange .exchange')).toContainText('Les capteurs mesurent l’air sous le vent');
	await expect(reader.getByRole('button')).toHaveCount(0);
	await expect(reader.getByRole('link', { name: 'Relevés de la ville' })).toHaveAttribute('href', 'https://example.org/air');
	expect(await reader.locator('main').evaluate((el) => getComputedStyle(el).backgroundColor)).toBe('rgb(34, 37, 43)');
	expect(asked).toEqual([url]);
});
