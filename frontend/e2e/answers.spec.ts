import { expect, test, type Page } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const CLOSE = 'Il faut fermer le centre aux voitures';
const TOLL = 'Il faut instaurer un péage';
const answers = (page: Page) => page.locator('.theses h3');
const card = (page: Page, answer: string) => page.locator('.theses > li').filter({ has: page.getByRole('heading', { name: answer }) });

test('a debate starts from the answers its question names', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const page = await pageAs(browser, ana, 'fr');
	await page.goto('/');
	await page.getByRole('button', { name: 'Lancer un débat', exact: true }).last().click();
	await page.locator('#t').fill(`Centre-ville ${Date.now().toString(36)}`);
	await page.locator('#q').fill('Faut-il fermer le centre aux voitures ou instaurer un péage ?');
	const fields = page.getByRole('group', { name: 'Réponses possibles' }).getByRole('textbox');
	await expect(fields).toHaveCount(2);
	await expect(fields.nth(0)).toHaveValue(CLOSE);
	await expect(fields.nth(1)).toHaveValue(TOLL);
	await fields.nth(1).press('Enter');
	await expect(fields.nth(2)).toBeFocused();
	await fields.nth(2).fill('Il ne faut rien changer');
	await page.getByLabel('Commencer par définir les concepts').uncheck();
	await page.getByRole('button', { name: 'Créer', exact: true }).click();

	await page.getByRole('tab', { name: 'Vue d’ensemble' }).click();
	await expect(answers(page)).toHaveText([CLOSE, TOLL, 'Il ne faut rien changer']);
	await expect(card(page, CLOSE)).toContainText('sans argument pour l’instant');

	// A reason and an objection, written where they belong.
	await card(page, CLOSE).getByRole('button', { name: 'Ajouter une raison' }).click();
	await page.keyboard.type('Le trafic pollue l’air du centre');
	await page.keyboard.press('Enter');
	await expect(card(page, CLOSE).getByRole('link', { name: 'Le trafic pollue l’air du centre en attente de relecture' })).toBeVisible();
	await card(page, TOLL).getByRole('button', { name: 'Ajouter une objection' }).click();
	await card(page, TOLL).getByLabel('Qu’est-ce qui s’y oppose ?').fill('Un péage pèse sur les ménages modestes');
	await card(page, TOLL).getByRole('button', { name: 'Ajouter', exact: true }).click();
	await expect(card(page, TOLL).getByRole('link', { name: /ménages modestes en attente de relecture/ })).toBeVisible();

	// Someone else's review makes the reason count.
	const debate = page.url().match(/debates\/([0-9a-f-]{36})/)![1];
	const read = await api(request, ben, 'GET', `/debates/${debate}/answers`);
	await api(request, ben, 'POST', `/inferences/${read.answers[0].reasons[0].id}/review`, { decision: 'VALIDATE' });
	await expect(card(page, CLOSE)).toContainText('tient pour l’instant');

	await card(page, 'Il ne faut rien changer').getByRole('button', { name: 'Retirer cette réponse' }).click();
	await expect(answers(page)).toHaveText([CLOSE, TOLL]);
	await expect(card(page, CLOSE).getByRole('button', { name: 'Retirer cette réponse' })).toBeVisible();
	const other = await pageAs(browser, ben, 'fr');
	await other.goto(page.url());
	await expect(answers(other)).toHaveText([CLOSE, TOLL]);
	await expect(other.getByRole('button', { name: 'Retirer cette réponse' })).toHaveCount(0);
});

test('claims are linked to the answers they speak for or against', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const [close, toll] = ['The centre should be closed to cars', 'Drivers should pay a toll'];
	const debate = await newDebate(request, ana, { answers: [close, toll] });
	const state = async (text: string, kind = 'FACT') =>
		(await api<{ id: string }>(request, ana, 'POST', `/debates/${debate.id}/statements`, { text, kind, language: 'en' })).id;
	const air = await state('Car traffic pollutes the air');
	await api(request, ana, 'POST', `/debates/${debate.id}/inferences`, { scheme: 'expert_opinion', premise_ids: [await state('The air agency measured it')], conclusion_id: air });
	await state('The city should do nothing', 'NORM');

	// A visitor reads them, and comes back to the overview.
	const visitor = await pageAs(browser, null);
	await visitor.goto(`/debates/${debate.id}?tab=overview`);
	const left = visitor.getByRole('region', { name: 'Not linked to an answer yet' });
	await expect(left).toContainText('Car traffic pollutes the air + 1 linked claim');
	await expect(left.getByRole('button')).toHaveCount(0);
	await left.getByRole('link', { name: 'Car traffic pollutes the air' }).click();
	await expect(visitor.getByRole('tab', { selected: true })).toContainText('Arguments');
	await visitor.goBack();
	await expect(visitor.getByRole('tab', { selected: true })).toContainText('Overview');

	const page = await pageAs(browser, ben);
	await page.goto(`/debates/${debate.id}?tab=overview`);
	const unlinked = page.getByRole('region', { name: 'Not linked to an answer yet' });
	await unlinked.getByRole('group', { name: close }).getByRole('button', { name: 'For' }).click();
	await expect(card(page, close).getByRole('link', { name: 'Car traffic pollutes the air awaiting review' })).toBeVisible();
	await expect(unlinked.getByRole('link', { name: 'The city should do nothing' })).toBeFocused(); // the next claim opened
	await unlinked.getByRole('button', { name: 'This is an answer to the question' }).click();
	await expect(answers(page)).toHaveText([close, toll, 'The city should do nothing']);
	await expect(unlinked).toHaveCount(0);
});

test('a debate without answers proposes its first ones', async ({ browser, request }) => {
	const debate = await newDebate(request, handle('ana'), { question: 'Should we close the centre to cars?' });
	const page = await pageAs(browser, handle('ben'));
	await page.goto(`/debates/${debate.id}?tab=overview`);
	await expect(page.getByLabel('Answer 1', { exact: true })).toHaveValue('We should close the centre to cars');
	await page.getByRole('button', { name: 'Save this answer' }).click();
	await expect(answers(page)).toHaveText(['We should close the centre to cars']);
	await page.getByRole('button', { name: 'Suggest another answer' }).click();
	await page.getByLabel('An answer to the question').fill('We should close the centre to cars');
	await page.keyboard.press('Enter');
	await expect(page.getByRole('alert')).toHaveText('This claim is already a possible answer.');
	await expect(page.getByRole('button', { name: 'Add', exact: true })).not.toHaveAttribute('aria-busy');
	await page.getByLabel('An answer to the question').fill('Drivers should pay a toll');
	await page.keyboard.press('Enter');
	await expect(answers(page)).toHaveText(['We should close the centre to cars', 'Drivers should pay a toll']);
});

test('a post says which answer it is about', async ({ browser, request }) => {
	const ana = handle('ana');
	const debate = await newDebate(request, ana, { language: 'fr', answers: [CLOSE, TOLL] });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${debate.id}?tab=overview`);
	await page.getByRole('button', { name: 'Contribuer', exact: true }).click();
	await page.locator('#contrib-text').fill('Les commerces perdraient des clients.');
	await page.getByRole('button', { name: 'Publier', exact: true }).click();
	const review = page.getByRole('region', { name: 'Ce que dit votre message' });
	await review.getByRole('group', { name: 'Sur quoi porte votre message ?' }).getByRole('button', { name: CLOSE }).click();
	await review.getByRole('button', { name: 'la conteste' }).click();
	await review.getByRole('button', { name: 'Valider', exact: true }).click();
	await expect(page.getByRole('status').filter({ hasText: 'C’est dans les arguments du débat' })).toBeVisible();
	await page.getByRole('tab', { name: /Vue d’ensemble/ }).click();
	await expect(card(page, CLOSE).getByRole('link', { name: /perdraient des clients/ })).toBeVisible();
});
