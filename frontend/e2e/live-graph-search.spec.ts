import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('changes by others appear live', async ({ browser, request }) => {
	const me = handle('obs');
	const other = handle('oth');
	const debate = await newDebate(request, other);
	const page = await pageAs(browser, me);
	await page.goto(`/debates/${debate.id}`);
	await expect(page.getByText('live', { exact: true })).toBeVisible();
	await expect(page.locator('p.summary')).toContainText('0 arguments');
	const a = await api<{ id: string }>(request, other, 'POST', `/debates/${debate.id}/statements`, { text: 'Cycling injuries fell where lanes were built', kind: 'FACT', language: 'en' });
	const b = await api<{ id: string }>(request, other, 'POST', `/debates/${debate.id}/statements`, { text: 'The city should build more lanes', kind: 'NORM', language: 'en' });
	await api(request, other, 'POST', `/debates/${debate.id}/inferences`, { scheme: 'practical_reasoning', premise_ids: [a.id], conclusion_id: b.id });
	// No reload: the page follows the debate's event stream.
	await expect(page.locator('p.summary')).toContainText('1 argument');
});

test('search finds debates and claims, with Ctrl+K from anywhere', async ({ browser, request }) => {
	const me = handle('srch');
	// Random letters: trigram search would also surface earlier runs' near-identical words.
	const word = Array.from({ length: 12 }, () => 'abcdefghijklmnopqrstuvwxyz'[Math.floor(Math.random() * 26)]).join('');
	const debate = await newDebate(request, me, { title: `About the ${word}` });
	await api(request, me, 'POST', `/debates/${debate.id}/statements`, { text: `The ${word} is the happiest animal`, kind: 'FACT', language: 'en' });

	const page = await pageAs(browser, me);
	await page.goto('/');
	const box = page.getByRole('searchbox', { name: 'Search' });
	await expect(box).toBeVisible();
	await page.keyboard.press('Control+k');
	await expect(box).toBeFocused();
	await page.keyboard.type(word);
	await page.keyboard.press('Enter');
	await expect(page).toHaveURL(new RegExp(`/search\\?q=${word}`));
	const debates = page.getByRole('region', { name: /debate/ });
	const claims = page.getByRole('region', { name: /claim/ });
	await expect(debates.getByRole('link').first()).toContainText(`About the ${word}`);
	await expect(claims.getByRole('link').first()).toContainText(`The ${word} is the happiest animal`);
	await expect(claims.getByRole('link', { name: `About the ${word}` })).toBeVisible();
	await expect(page.locator('mark', { hasText: word }).first()).toBeVisible();
});
