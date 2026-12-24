import { expect, test, type APIRequestContext, type Browser, type Page } from '@playwright/test';
import { ADMIN, api, handle, newDebate, pageAs } from './helpers';

const CLOSE = 'Il faut fermer le centre aux voitures';
const TEXT = 'La pollution dépasse les seuils, donc il faut fermer le centre aux voitures. Les bus sont assez nombreux.';
const post = (page: Page, n = 0) => page.locator('article.post').nth(n);
const review = (page: Page) => page.getByRole('region', { name: 'Ce que dit votre message' });
const row = (page: Page, text: string) => review(page).getByRole('listitem').filter({ hasText: text });
const publish = (page: Page) => review(page).getByRole('button', { name: 'Valider', exact: true }).click();
const field = (page: Page) => page.getByRole('textbox', { name: 'Modifier votre message' });
const reading = (page: Page) => page.getByRole('region', { name: 'Les arguments, pas à pas' });

/** The page of Ana, who has just written a post in a debate and published its claims. */
async function scene(browser: Browser, request: APIRequestContext, text: string) {
	const [ana, cleo] = [handle('ana'), handle('cleo')];
	const debate = await newDebate(request, cleo, { language: 'fr', answers: [CLOSE] });
	const page = await pageAs(browser, ana, 'fr');
	const there = `/debates/${debate.id}?tab=discussion`;
	await page.goto(there);
	await page.getByRole('button', { name: 'Donnez votre avis sur cette question…' }).click();
	await page.locator('#contrib-text').fill(text);
	await page.getByRole('button', { name: 'Publier', exact: true }).click();
	await publish(page);
	await expect(page.getByRole('status').filter({ hasText: 'C’est dans les arguments du débat' })).toBeVisible();
	const thesis = (await api<{ answers: { statement_id: string }[] }>(request, ana, 'GET', `/debates/${debate.id}/answers`)).answers[0].statement_id;
	return { ana, cleo, debate, page, there, thesis, claims: `/debates/${debate.id}?tab=arguments&point=${thesis}` };
}
async function edit(page: Page, text: string) {
	await post(page).getByRole('button', { name: 'Modifier', exact: true }).click();
	await field(page).fill(text);
	await page.getByRole('button', { name: 'Enregistrer' }).click();
}

test('an edited post changes in the debate only what changed in it', async ({ browser, request }) => {
	const s = await scene(browser, request, TEXT);
	await expect(post(s.page)).toContainText('3 affirmations');

	// A typo: nobody is asked anything. What others write meanwhile leaves the text alone.
	await post(s.page).getByRole('button', { name: 'Modifier', exact: true }).click();
	await expect(field(s.page)).toHaveValue(TEXT);
	await expect(field(s.page)).toBeFocused();
	await expect(s.page.getByRole('button', { name: 'Enregistrer' })).toBeDisabled();
	await field(s.page).fill(`Bonjour ! ${TEXT}`);
	await api(request, s.cleo, 'POST', `/debates/${s.debate.id}/contributions`, { text: 'Je lis vos messages ce soir.', language: 'fr' });
	await expect(s.page.getByText('Je lis vos messages ce soir.')).toBeVisible();
	await expect(field(s.page)).toHaveValue(`Bonjour ! ${TEXT}`);
	await s.page.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(s.page.getByRole('status').filter({ hasText: 'Rien ne change dans les arguments du débat' })).toBeVisible();
	const own = s.page.locator('article.post').filter({ hasText: 'La pollution' });
	await expect(own).toContainText('3 affirmations');
	await own.getByRole('button', { name: /^modifié/ }).click();
	await expect(own.getByRole('list', { name: 'Ce que disait ce message avant' }).getByRole('listitem')).toHaveText([new RegExp(TEXT)]);

	// Other words for one claim, one less, one more.
	await own.getByRole('button', { name: 'Modifier', exact: true }).click();
	await field(s.page).fill('La pollution dépasse largement les seuils, donc il faut fermer le centre aux voitures. Les rues seraient plus calmes.');
	await s.page.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(review(s.page)).toContainText('Ce qui change dans votre message');
	await expect(review(s.page).getByRole('listitem')).toHaveCount(3);
	await expect(row(s.page, 'La pollution dépasse largement')).toContainText('Remplace « La pollution dépasse les seuils ».');
	await expect(row(s.page, 'Les rues seraient')).toContainText(`appuie « ${CLOSE} »`); // on the side of the rest
	await expect(row(s.page, 'Les bus sont assez nombreux')).toContainText('Quitte le débat.');
	await row(s.page, 'Les bus sont assez nombreux').getByRole('button', { name: 'Garder dans le débat' }).click();
	await row(s.page, 'La pollution dépasse largement').getByRole('button', { name: 'C’est une autre affirmation' }).click();
	await expect(row(s.page, 'La pollution dépasse largement')).toContainText('Votre message ne dit plus « La pollution dépasse les seuils ».');
	await row(s.page, 'La pollution dépasse largement').getByRole('button', { name: 'C’est la même, mieux dite' }).click();
	await publish(s.page);
	await expect(own.getByRole('status')).toContainText('Le débat suit votre message modifié.');
	await expect(own).toContainText('3 affirmations');

	await s.page.goto(s.claims);
	for (const text of ['La pollution dépasse largement les seuils', 'Les rues seraient plus calmes', 'Les bus sont assez nombreux']) {
		await expect(reading(s.page).getByRole('button', { name: text })).toHaveCount(1);
	}
	await reading(s.page).getByRole('button', { name: 'La pollution dépasse largement les seuils' }).click();
	await s.page.getByRole('link', { name: /source/i }).first().click();
	await expect(s.page.getByText('Corrigée par son auteur en modifiant son message')).toBeVisible();
});

test('the author of a post changes sides', async ({ browser, request }) => {
	const s = await scene(browser, request, 'Oui, les rues seraient plus calmes.');
	await edit(s.page, 'Les rues seraient plus calmes. Les livraisons deviendraient impossibles.');
	await expect(review(s.page).getByRole('listitem')).toHaveCount(1);
	await review(s.page).getByRole('button', { name: 'la conteste' }).click();
	await expect(row(s.page, 'Les rues seraient plus calmes')).toContainText(`conteste « ${CLOSE} »`);
	await row(s.page, 'Les rues seraient plus calmes').getByRole('button', { name: 'Corriger' }).click();
	await review(s.page).getByLabel('Son rôle').selectOption('appuie');
	await review(s.page).getByRole('button', { name: 'OK', exact: true }).click();
	await expect(review(s.page)).toContainText('Les deux, selon les affirmations ci-dessous.');
	await review(s.page).getByRole('button', { name: 'la conteste' }).click();
	await publish(s.page);
	await s.page.getByRole('status').getByRole('link', { name: 'Voir' }).click();
	await expect(reading(s.page).getByRole('button', { name: /^objecte Les rues seraient plus calmes/ })).toBeVisible();
	await expect(reading(s.page).getByRole('button', { name: /^objecte Les livraisons deviendraient impossibles/ })).toBeVisible();
	await expect(reading(s.page).getByRole('button', { name: /Les rues seraient plus calmes/ })).toHaveCount(1);
});

test('a post is withdrawn with what it brought, and put back', async ({ browser, request }) => {
	const s = await scene(browser, request, TEXT);
	const other = await pageAs(browser, s.cleo, 'fr');
	await other.goto(s.there);
	await expect(other.getByRole('tab', { name: /Arguments/ })).toContainText('2');
	await expect(post(other).getByRole('button', { name: 'Modifier', exact: true })).toHaveCount(0);

	await post(s.page).getByRole('button', { name: 'Retirer', exact: true }).click();
	await expect(s.page.getByText('sauf ce qui sert ailleurs')).toBeVisible();
	await s.page.getByRole('button', { name: 'Retirer le message' }).click();
	await expect(post(s.page).getByRole('status')).toHaveText('Retiré du débat.');
	// The others see it leave, and can read what it said.
	await expect(post(other)).toContainText('[Retiré par son auteur]');
	await expect(post(other)).not.toContainText('La pollution');
	await expect(post(other).getByRole('button', { name: 'Répondre' })).toHaveCount(0);
	await expect(other.getByRole('tab', { name: /Arguments/ })).not.toContainText('2');
	await post(other).getByRole('button', { name: /^retiré/ }).click();
	await expect(post(other).getByRole('list', { name: 'Ce que disait ce message avant' })).toContainText(TEXT);

	await post(s.page).getByRole('button', { name: 'Remettre' }).click();
	await expect(post(other)).toContainText('3 affirmations');
	await expect(other.getByRole('tab', { name: /Arguments/ })).toContainText('2');
});

test('a moderator reads what a post said when it was reported', async ({ browser, request }) => {
	const [rude, reporter] = [handle('rude'), handle('rep')];
	const debate = await newDebate(request, rude, { language: 'fr' });
	const insult = `Vous êtes tous idiots ${Date.now().toString(36)}`;
	const { contribution_id: id } = await api<{ contribution_id: string }>(request, rude, 'POST', `/debates/${debate.id}/contributions`, { text: insult, language: 'fr' });
	await api(request, reporter, 'POST', '/reports', { target_type: 'contribution', target_id: id, reason: 'HARASSMENT' });
	await api(request, rude, 'PUT', `/contributions/${id}`, { text: 'Je ne suis pas d’accord.' });
	const page = await pageAs(browser, ADMIN, 'fr');
	await page.goto('/moderation');
	await expect(page.locator('article.item').filter({ hasText: insult })).toContainText('modifié depuis : voici ce qu’il disait lors du signalement');
});
