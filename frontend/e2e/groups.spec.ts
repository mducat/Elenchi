import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('a private debate is invisible to outsiders until they join the group', async ({ browser, request }) => {
	const owner = handle('own');
	const guest = handle('gst');
	const group = await api<{ id: string; invite_code: string }>(request, owner, 'POST', '/groups', { name: `Class ${Date.now().toString(36)}` });
	const debate = await newDebate(request, owner, { group_id: group.id, visibility: 'PRIVATE' });

	const page = await pageAs(browser, guest);
	await page.goto(`/debates/${debate.id}`);
	await expect(page.locator('.error')).toBeVisible();
	await expect(page.getByText(debate.title)).toHaveCount(0);

	// Search does not reveal it either.
	await page.goto(`/search?q=${encodeURIComponent(debate.title)}`);
	await expect(page.getByRole('region').or(page.getByText(/Nothing matches/)).first()).toBeVisible();
	await expect(page.locator(`a[href="/debates/${debate.id}"]`)).toHaveCount(0);

	// Join with the invitation code, then the debate opens.
	await page.goto('/groups');
	await page.getByLabel(/code/i).fill(group.invite_code);
	await page.getByRole('button', { name: 'Join', exact: true }).click();
	await expect(page).toHaveURL(new RegExp(`/groups/${group.id}`));
	await page.goto(`/debates/${debate.id}`);
	await expect(page.getByRole('heading', { level: 1 })).toContainText('should we?');
});
