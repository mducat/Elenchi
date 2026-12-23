import { expect, test } from '@playwright/test';
import { ADMIN, api, handle, newDebate, pageAs } from './helpers';

test('a reported contribution can be hidden by a moderator', async ({ browser, request }) => {
	const author = handle('rude');
	const reporter = handle('rep');
	const debate = await newDebate(request, author);
	const insult = `You are all idiots ${Date.now().toString(36)}`;
	const c = await api<{ contribution_id: string }>(request, author, 'POST', `/debates/${debate.id}/contributions`, { text: insult, language: 'en' });
	await api(request, reporter, 'POST', '/reports', { target_type: 'contribution', target_id: c.contribution_id, reason: 'HARASSMENT' });

	const page = await pageAs(browser, ADMIN);
	await page.goto('/moderation');
	const item = page.locator('article.item').filter({ hasText: insult });
	await expect(item).toBeVisible();
	await item.getByLabel('Action').selectOption('HIDE');
	await item.getByLabel('Reason').fill('Insults another participant');
	await item.getByRole('button', { name: 'Apply' }).click();
	await expect(item).toHaveCount(0);

	// Readers no longer see the text.
	const reader = await pageAs(browser, null);
	await reader.goto(`/debates/${debate.id}`);
	await reader.getByRole('tab', { name: /Discussion/ }).click();
	await expect(reader.getByText(insult)).toHaveCount(0);
});
