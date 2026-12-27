import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

// The worker opens the pages again: no such site answers, so that nothing depends on the web here. What it makes of a page
// that does is in the tests of internal/recheck and page_watches_test.go.
test('a fact that changed shows what rests on it, and somebody decides', async ({ browser, request }, info) => {
	const ana = handle('ana');
	const answer = 'Les trams doivent être gratuits';
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', answers: [answer] });
	const { secret } = await api(request, ana, 'POST', `/debates/${d.id}/exchanges`, { model: 'Claude', max_turns: 6 });
	const model = async (path: string, body: unknown) => {
		const res = await request.post(`/api/v1${path}`, { headers: { Authorization: `Bearer ${secret}` }, data: body as object });
		expect(res.ok(), `${path} → ${res.status()} ${await res.text()}`).toBeTruthy();
	};
	const [{ id: about }] = await api(request, ana, 'GET', `/debates/${d.id}/statements`);
	await model('/llm/exchange/situation', { missing: [], facts: [
		{ kind: 'SCALE', text: 'En 2025, 38 villes avaient des trams gratuits.', url: 'https://trams.example.org/compte', source: 'Office des transports' },
		{ kind: 'COST', text: 'La gratuité coûte 14,5 millions par an. Un nouveau budget sera voté le 3 mars 2031.', url: 'https://budget.example.org/', source: 'Ville' }
	] });
	await model('/llm/exchange/turns', { number: 1 });
	await model(`/llm/debates/${d.id}/proposals`, { kind: 'REASON', target: about, text: 'Les 38 villes qui l’ont fait transportent plus de monde', assumes: 'Transporter plus de monde est utile' });
	await model(`/llm/debates/${d.id}/proposals`, { kind: 'REASON', target: about, text: 'Les billets coûtent cher à vendre' });

	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}`);
	await page.getByRole('link', { name: 'Ces faits sont-ils encore à jour ?' }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Ce débat est-il encore à jour ?');
	await expect(page.getByText('Ce débat s’appuie sur 2 faits trouvés en ligne.')).toBeVisible();
	await page.getByRole('button', { name: 'Rouvrir les pages' }).click();
	const trams = page.locator('details').filter({ hasText: '38 villes avaient' });
	await expect(trams).toContainText('Impossible à vérifier');
	await expect(page.getByText('Aucun changement à regarder.')).toBeVisible(); // a site that is silent today is no news
	await page.getByRole('button', { name: 'Rouvrir les pages' }).click();
	await expect(page.getByRole('alert')).toContainText('il y a moins d’une heure');

	await trams.locator('summary').click();
	await expect(trams).toContainText('Le site n’a pas répondu.');
	await expect(trams).toContainText('1 point s’en sert');
	await trams.getByRole('button', { name: 'Et si ce fait était faux ?' }).click();
	await expect(trams.getByRole('listitem').filter({ hasText: answer })).toContainText('Tiendrait encore, avec une raison de moins.');
	await page.locator('details').filter({ hasText: '14,5 millions' }).locator('summary').click();
	await expect(page.getByText('Peut changer le 3 mars 2031.')).toBeVisible();

	await trams.getByRole('button', { name: 'J’ai vérifié moi-même' }).click();
	await trams.getByLabel('Le fait est faux').check();
	await trams.getByLabel('Ce que vous avez trouvé').fill('Elles ne sont que 12.');
	await trams.getByLabel('Adresse de la page').fill('https://trams.example.org/nouveau');
	await trams.getByRole('button', { name: 'Enregistrer' }).click();
	const changed = page.getByRole('article');
	await expect(changed).toContainText(/Contredit.*38 villes.*Elles ne sont que 12\..*avec une raison de moins/s);
	await page.screenshot({ path: info.outputPath('facts.png'), fullPage: true });
	await page.setViewportSize({ width: 390, height: 844 });
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	await page.screenshot({ path: info.outputPath('facts-phone.png'), fullPage: true });

	const reader = await pageAs(browser, handle('ben'), 'fr');
	await reader.goto(`/debates/${d.id}`);
	await expect(reader.getByText('1 fait cité ici a changé depuis.')).toBeVisible();
	await reader.goto(`/debates/${d.id}/facts`);
	await expect(reader.getByRole('article')).toContainText('Contredit');
	await expect(reader.getByRole('button', { name: /Cela tient encore|Rouvrir les pages|J’ai vérifié/ })).toHaveCount(0);

	await changed.getByLabel('Pourquoi (facultatif)').fill('Le chiffre était trop haut');
	await changed.getByRole('button', { name: 'Cela ne tient plus' }).click();
	await expect(changed).toHaveCount(0);
	await reader.goto(`/debates/${d.id}`);
	await expect(reader.getByRole('complementary', { name: 'Ce débat est-il encore à jour ?' })).toContainText(/cela ne tient plus\. Le chiffre était trop haut/);

	const monthly = page.getByLabel('Rouvrir les pages chaque mois et me prévenir');
	await monthly.check();
	await expect.poll(async () => (await api(request, ana, 'GET', `/debates/${d.id}/watches`)).followed_by).toBe(ana);
	await page.reload();
	await expect(monthly).toBeChecked();
});
