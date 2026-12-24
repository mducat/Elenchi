import { expect, test, type Page } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const CLOSE = 'Il faut fermer le centre aux voitures';
const post = (page: Page, text: string) => page.locator('article.post').filter({ hasText: text });
const review = (page: Page) => page.getByRole('region', { name: 'Ce que dit votre message' });
const side = (page: Page) => review(page).getByRole('group', { name: 'Votre message' }).locator('[aria-pressed="true"]');
const added = (page: Page) => page.getByRole('status').filter({ hasText: 'C’est dans les arguments du débat' });

async function write(page: Page, text: string) {
	await page.locator('#contrib-text').fill(text);
	await page.getByRole('button', { name: 'Publier', exact: true }).click();
}

test('a post is answered, and what it says is checked in one click', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const debate = await newDebate(request, ana, { language: 'fr', answers: [CLOSE] });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${debate.id}?tab=discussion`);
	await page.getByRole('button', { name: 'Donnez votre avis sur cette question…' }).click();
	await write(page, `${CLOSE}, parce que la pollution dépasse les seuils.`);
	await expect(review(page)).toContainText('Votre message le dit lui-même.');
	await expect(side(page)).toHaveText('l’appuie');
	await expect(review(page).getByRole('listitem')).toHaveCount(1);
	await review(page).getByRole('button', { name: 'Valider', exact: true }).click();
	await expect(added(page)).toBeVisible();
	await expect(post(page, 'la pollution dépasse')).toContainText('2 affirmations');

	// The reply is about what the post argues for, and stands under it.
	const other = await pageAs(browser, ben, 'fr');
	await other.goto(`/debates/${debate.id}?tab=discussion`);
	await post(other, 'la pollution dépasse').getByRole('button', { name: 'Répondre', exact: true }).last().click();
	await write(other, 'Non, les livraisons deviendraient impossibles. Les camions sont trop gros.');
	await expect(review(other)).toContainText(`À propos de : ${CLOSE}`);
	await expect(side(other)).toHaveText('la conteste');
	await expect(other.getByRole('group', { name: '1 réponse' })).toContainText('les livraisons deviendraient impossibles');

	// Only what is wrong is touched.
	const rows = review(other).getByRole('listitem');
	await rows.nth(1).getByRole('button', { name: 'Corriger' }).click();
	await expect(rows.nth(1).getByRole('textbox')).toBeFocused();
	await rows.nth(1).getByRole('textbox').fill('Les camions ne passeraient plus');
	await rows.nth(1).getByLabel('Son rôle').selectOption('appuie');
	await rows.nth(1).getByLabel('Ce qu’elle appuie ou conteste').selectOption('Les livraisons deviendraient impossibles');
	await rows.nth(1).getByRole('button', { name: 'OK', exact: true }).click();
	await expect(rows.nth(1)).toContainText('appuie « Les livraisons deviendraient impossibles »');
	// Others write meanwhile: the corrections stay.
	await api(request, ana, 'POST', `/debates/${debate.id}/contributions`, { text: 'Je lis vos réponses ce soir.', language: 'fr' });
	await expect(post(other, 'Je lis vos réponses ce soir.')).toBeVisible();
	await expect(rows.nth(1)).toContainText('Les camions ne passeraient plus');
	await review(other).getByRole('button', { name: 'Valider', exact: true }).click();
	await added(other).getByRole('link', { name: 'Voir' }).click();
	const reading = other.getByRole('region', { name: 'Les arguments, pas à pas' });
	await reading.getByRole('button', { name: /objecte Les livraisons deviendraient impossibles/i }).click();
	await expect(reading).toContainText('Les camions ne passeraient plus');

	// Its author hears about the reply, and finds it.
	await page.reload();
	await page.getByRole('button', { name: /Notifications/ }).click();
	await page.getByRole('link', { name: new RegExp(`${ben} vous a répondu`) }).click();
	await expect(post(page, 'les livraisons deviendraient impossibles')).toBeInViewport();
});

test('a claim is answered where it is read', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const debate = await newDebate(request, ana, { language: 'fr', answers: [CLOSE] });
	const claim = await api<{ id: string }>(request, ana, 'POST', `/debates/${debate.id}/statements`, { text: 'Les bus suffisent à transporter tout le monde', kind: 'FACT', language: 'fr' });
	const page = await pageAs(browser, ben, 'fr');
	await page.goto(`/debates/${debate.id}?tab=arguments&point=${claim.id}`);
	const reading = page.getByRole('region', { name: 'Les arguments, pas à pas' });
	await reading.getByRole('button', { name: 'Répondre', exact: true }).click();
	await expect(page.locator('#contrib-text')).toBeFocused();
	await write(page, 'Beaucoup de gens attendent le suivant tous les matins.');

	// No word tells on which side it is: it is asked once.
	await review(page).getByRole('button', { name: 'Valider', exact: true }).click();
	await expect(review(page).getByRole('alert')).toHaveText('Dites d’abord si votre message appuie ou conteste cette affirmation.');
	await review(page).getByRole('button', { name: 'la conteste' }).click();
	await expect(review(page).getByRole('alert')).toHaveCount(0);
	await expect(review(page).getByRole('button', { name: 'Valider', exact: true })).not.toHaveAttribute('aria-busy');
	await review(page).getByRole('button', { name: 'Valider', exact: true }).click();
	await expect(reading).toContainText('objecte Beaucoup de gens attendent le suivant tous les matins');
});

test('a breakdown waits for its author', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const debate = await newDebate(request, ana, { language: 'fr', answers: [CLOSE] });
	const sent = await api<{ contribution_id: string }>(request, ana, 'POST', `/debates/${debate.id}/contributions`, { text: 'Oui, parce que la pollution dépasse les seuils.', language: 'fr', extraction_consent: true });
	await expect(async () => {
		const feed = await api(request, ana, 'GET', `/debates/${debate.id}/feed`);
		expect(feed.items[0].pending).toBe(1);
	}).toPass();
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${debate.id}?tab=discussion`);
	await page.getByRole('button', { name: 'Valider le découpage (1)' }).click();
	await expect(review(page)).toContainText('La pollution dépasse les seuils');
	await review(page).getByRole('button', { name: 'Plus tard' }).click();
	await expect(review(page)).toHaveCount(0);
	await page.goto(`/debates/${debate.id}?tab=discussion#c-${sent.contribution_id}`);
	await page.reload();
	await expect(review(page)).toBeVisible(); // a link from a notification opens it

	const other = await pageAs(browser, ben, 'fr');
	await other.goto(`/debates/${debate.id}?tab=discussion`);
	await expect(post(other, 'la pollution dépasse')).toBeVisible();
	await expect(other.getByRole('button', { name: /Valider le découpage/ })).toHaveCount(0);
});
