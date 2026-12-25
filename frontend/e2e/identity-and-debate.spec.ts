import { expect, test } from '@playwright/test';
import { handle, pageAs } from './helpers';

test('choose a handle, open a debate and post to it', async ({ browser }) => {
	const me = handle('ana');
	const page = await pageAs(browser, null);
	await page.goto('/');
	await expect(page.getByRole('heading', { level: 1, name: 'Write the way you talk' })).toBeVisible();

	// Act as someone through the account menu.
	await page.getByRole('button', { name: /choose a handle/i }).click();
	await page.locator('#handle').fill(me);
	await page.getByRole('button', { name: 'Switch' }).click();
	await expect(page.locator('nav .who')).toContainText(me);

	// Open a debate.
	const title = `Bike lanes ${Date.now().toString(36)}`;
	await page.getByRole('button', { name: 'Start a debate', exact: true }).last().click();
	await page.locator('#t').fill(title);
	await page.locator('#q').fill('Should the city build protected bike lanes on the main avenues?');
	await page.getByLabel('Start by defining the concepts').uncheck();
	await page.getByRole('button', { name: 'Create', exact: true }).click();
	await expect(page).toHaveURL(/\/debates\/[0-9a-f-]{36}$/);
	await expect(page.getByRole('heading', { level: 1 })).toContainText('protected bike lanes');

	// Post a contribution.
	await page.getByRole('button', { name: 'Contribute', exact: true }).click();
	const text = 'Protected lanes cut cyclist injuries, so the city should build them.';
	await page.getByLabel('Your contribution').fill(text);
	await page.getByRole('button', { name: 'Post', exact: true }).click();
	await page.getByRole('tab', { name: /Discussion/ }).click();
	await expect(page.locator('article.post').filter({ hasText: text })).toBeVisible();
});

test('switch the interface language', async ({ browser }) => {
	const page = await pageAs(browser, null, 'en');
	await page.goto('/');
	await expect(page.getByRole('heading', { level: 1, name: 'Write the way you talk' })).toBeVisible();
	await page.getByRole('group', { name: /language/i }).getByRole('button', { name: 'FR' }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'Écrivez comme vous parlez' })).toBeVisible();
	await expect(page.locator('html')).toHaveAttribute('lang', 'fr');
	await page.reload();
	await expect(page.getByRole('heading', { level: 1, name: 'Écrivez comme vous parlez' })).toBeVisible();
});
