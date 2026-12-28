import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const TOLL = 'Il faut instaurer un péage';
const FREE = 'Les bus doivent être gratuits';

test('somebody shows their side on their posts, changes it, and takes it back', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const debate = await newDebate(request, ana, { language: 'fr', answers: [TOLL, FREE] });
	const write = (who: string, text: string) => api(request, who, 'POST', `/debates/${debate.id}/contributions`, { text, language: 'fr' });
	await write(ben, 'Un péage réduit les bouchons.');
	await write(ana, 'Qui paierait ?');
	const there = `/debates/${debate.id}?tab=discussion`;
	const page = await pageAs(browser, ben, 'fr');
	const guest = await pageAs(browser, null, 'fr');
	await page.goto(there);
	await guest.goto(there);
	const mine = page.getByRole('region', { name: 'Votre camp dans ce débat' });
	const say = (name: string) => mine.getByRole('button', { name, exact: true }).click();
	const post = (text: string) => guest.locator('article.post').filter({ hasText: text });
	await expect(post('Un péage réduit')).toBeVisible();
	await expect(guest.locator('.camp')).toHaveCount(0);

	// They are told who will read it before they show it.
	await say('Afficher mon camp');
	await expect(mine.getByText('Tout le monde pourra le lire, même sans compte.')).toBeVisible();
	await expect(mine.getByRole('button', { name: 'Afficher ce camp' })).toBeDisabled();
	await mine.getByRole('radio', { name: TOLL }).check();
	await say('Afficher ce camp');
	await expect(mine).toContainText(`Votre camp affiché : Pour « ${TOLL} »`);
	await expect(post('Un péage réduit').locator('.camp')).toHaveText(`Camp affiché : Pour « ${TOLL} »`); // live, for a visitor
	await expect(post('Qui paierait').locator('.camp')).toHaveCount(0);
	await expect(guest.getByRole('region', { name: 'Votre camp dans ce débat' })).toHaveCount(0);

	// A post says the side that it was written under, once its author has another.
	await say('Changer');
	await expect(mine.getByRole('radio', { name: TOLL })).toBeChecked();
	await mine.getByRole('radio', { name: 'Je ne sais pas encore' }).check();
	await say('Afficher ce camp');
	await expect(mine).toContainText('Je ne sais pas encore');
	await expect(post('Un péage réduit').locator('.camp')).toHaveText('Camp affiché : Ne sait pas encore');
	await write(ben, 'Finalement, j’hésite.');
	await say('Changer');
	await mine.getByRole('radio', { name: FREE }).check();
	await say('Afficher ce camp');
	await expect(post('Finalement').locator('.camp')).toContainText('À l’écriture de ce message : Ne sait pas encore');

	await say('Ne plus l’afficher');
	await expect(mine).toContainText('Vos lecteurs ne savent pas quel camp vous défendez ici.');
	await expect(guest.locator('.camp')).toHaveCount(0);
});

test('with one possible answer, one can be against it', async ({ browser, request }) => {
	const ana = handle('ana');
	const debate = await newDebate(request, ana, { language: 'en', answers: ['Drivers should pay a toll'] });
	await api(request, ana, 'POST', `/debates/${debate.id}/contributions`, { text: 'Tolls are unfair.', language: 'en' });
	const page = await pageAs(browser, ana);
	await page.goto(`/debates/${debate.id}?tab=discussion`);
	const mine = page.getByRole('region', { name: 'Your side in this debate' });
	await mine.getByRole('button', { name: 'Show my side' }).click();
	await mine.getByRole('radio', { name: 'Against “Drivers should pay a toll”' }).check();
	await mine.getByRole('button', { name: 'Show this side' }).click();
	await expect(page.locator('article.post .camp')).toContainText('Against “Drivers should pay a toll”');
});
