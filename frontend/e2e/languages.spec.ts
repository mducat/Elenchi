import { expect, test, type Page } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const card = (page: Page, question: string) => page.locator('.debates li', { hasText: question });

test('debates are listed by language, the one of the site first', async ({ browser, request }) => {
	const ana = handle('ana');
	const english = await newDebate(request, ana, { themes: ['JUSTICE'] });
	const french = await newDebate(request, ana, { themes: ['JUSTICE'], language: 'fr' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto('/?theme=JUSTICE');
	await expect(card(page, french.title)).toBeVisible();
	await expect(card(page, english.title)).toHaveCount(0);

	// Another one, or all of them, without leaving the theme.
	const languages = page.getByLabel('Langue des débats', { exact: true });
	await expect(languages).toHaveValue('fr');
	await languages.selectOption('en');
	await expect(card(page, english.title)).toContainText('English');
	await expect(card(page, french.title)).toHaveCount(0);
	await expect(page).toHaveURL(/theme=JUSTICE&lang=en/);
	await languages.selectOption('Toutes les langues');
	await expect(card(page, english.title)).toBeVisible();
	await expect(card(page, french.title)).toBeVisible();
	await page.goBack();
	await expect(card(page, french.title)).toHaveCount(0);

	// The list follows the language of the site until another is chosen.
	await page.goto('/?theme=JUSTICE');
	await expect(card(page, french.title)).toBeVisible();
	await page.getByLabel('Langue de l’interface').selectOption('en');
	await expect(card(page, english.title)).toBeVisible();
	await expect(card(page, french.title)).toHaveCount(0);
});

test('the language of a debate is read from its question, and can be put right', async ({ browser, request }) => {
	const ana = handle('ana');
	const page = await pageAs(browser, ana, 'en');
	await page.goto('/');
	await page.getByRole('button', { name: 'Start a debate' }).click();
	const field = page.getByLabel('Language of the debate', { exact: true });
	await expect(field).toHaveValue('en');
	const question = `Faut-il éclairer les rues la nuit ${handle('q')} ?`;
	await page.locator('#q').fill(question);
	await expect(field).toHaveValue('fr');
	await field.selectOption('en'); // chosen by hand, it stays
	await page.locator('#q').fill(`${question} `);
	await expect(field).toHaveValue('en');
	await page.getByLabel('Title').fill('Éclairage');
	await page.getByLabel('Start by defining the concepts').uncheck();
	await page.getByRole('button', { name: 'Create', exact: true }).click();

	await page.getByRole('button', { name: 'Choose themes or the language' }).click();
	await page.getByLabel('Language of the debate', { exact: true }).selectOption('fr');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('link', { name: 'Français' })).toHaveAttribute('href', '/?lang=fr#list-h');
	const id = page.url().match(/debates\/([\w-]+)/)![1];
	expect((await api(request, ana, 'GET', `/debates/${id}`)).language).toBe('fr');

	// What is written there is in French, for somebody who reads the site in English too.
	await page.goto(`/debates/${id}?tab=discussion&write=1`);
	await expect(page.locator('#lang')).toHaveValue('fr');
});

test('the site speaks six languages, and keeps the one that is chosen', async ({ browser, request }) => {
	const ana = handle('ana');
	const page = await pageAs(browser, ana);
	const spanish = await newDebate(request, ana, { language: 'es', question: `¿Hay que cerrar el centro a los coches (${handle('es')})?` });
	await page.goto('/');
	const site = page.locator('header select');
	for (const [code, debates] of [['fr', 'Débats'], ['de', 'Debatten'], ['it', 'Dibattiti'], ['pt', 'Debates'], ['es', 'Debates']]) {
		await site.selectOption(code);
		await expect(page.locator('html')).toHaveAttribute('lang', code);
		await expect(page.locator('#main-links a').first()).toHaveText(debates);
	}
	await expect(card(page, spanish.question)).toBeVisible();

	// The question tells the language apart from its neighbours.
	await page.locator('button[aria-controls="new"]').click();
	const field = page.getByLabel('Idioma del debate', { exact: true });
	for (const [question, code] of [['¿Hay que prohibir los coches en el centro?', 'es'], ['É preciso proibir os carros no centro da cidade?', 'pt'], ['Bisogna vietare le auto nel centro della città?', 'it'],
		['Soll man Autos in der Innenstadt verbieten?', 'de'], ['Faut-il interdire les voitures dans le centre ?', 'fr'], ['Should cars be banned from the centre?', 'en']]) {
		await page.locator('#q').fill(question);
		await expect(field).toHaveValue(code);
	}

	// What the server writes follows.
	const read = await request.get(`/api/v1/debates/${spanish.id}/summary`, { headers: { 'Accept-Language': 'es' } });
	expect((await read.json()).headline[0].text).toBe('Todavía no se ha argumentado nada.');
});

test('the language of the browser is the first one, and a language that cannot be fetched changes nothing', async ({ browser }) => {
	const context = await browser.newContext({ locale: 'pt-BR' });
	const page = await context.newPage();
	await page.goto('/');
	await expect(page.locator('html')).toHaveAttribute('lang', 'pt');
	await context.setOffline(true);
	await page.locator('header select').selectOption('de');
	await expect(page.locator('header select')).toHaveValue('pt');
	await expect(page.locator('html')).toHaveAttribute('lang', 'pt');
	await context.close();
});

test('what the server refuses is said in the language of the site', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}`);
	const refuse = async (code: string, says: string | RegExp) => {
		await page.route('**/themes', (r) => r.fulfill({ status: 422, json: { code, message: 'something in English' } }));
		await page.getByRole('button', { name: 'Choisir des thèmes' }).click();
		await page.getByRole('button', { name: 'Enregistrer', exact: true }).click();
		await expect(page.getByRole('alert')).toHaveText(says);
		await page.getByRole('button', { name: 'Annuler' }).click();
		await page.unroute('**/themes');
	};
	await refuse('internal', 'Une erreur s’est produite sur le serveur. Réessayez dans un moment.');
	await refuse('a_code_of_tomorrow', /Cela n’a pas pu être fait\. .*something in English/);
});
