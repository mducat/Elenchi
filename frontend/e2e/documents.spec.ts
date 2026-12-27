import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const FILES = '../backend/internal/documents/testdata/';

test('the members of a group add documents to a private debate, quote them and delete them', async ({ browser, request }) => {
	const [ana, ben, zoe] = [handle('ana'), handle('ben'), handle('zoe')];
	const group = await api(request, ana, 'POST', '/groups', { name: `Board ${Date.now().toString(36)}` });
	await api(request, ben, 'POST', '/groups/join', { code: group.invite_code });
	const debate = await newDebate(request, ana, { group_id: group.id, visibility: 'PRIVATE' });
	const claim = await api(request, ana, 'POST', `/debates/${debate.id}/statements`, { text: 'Nobody stays on the board for more than two terms', kind: 'FACT', language: 'en' });

	const page = await pageAs(browser, ana);
	const errors: string[] = [];
	page.on('pageerror', (e) => errors.push(e.message));
	await page.goto(`/debates/${debate.id}?tab=documents`);
	await expect(page.getByText('no document is sent to Claude')).toBeVisible();
	const add = async (file: string) => {
		const chooser = page.waitForEvent('filechooser');
		await page.getByRole('button', { name: 'Add a document' }).click();
		await (await chooser).setFiles(FILES + file);
	};
	await add('scan.pdf');
	await expect(page.getByRole('alert')).toContainText('No text was found');
	await add('statutes.pdf');
	await expect(page.getByText('statutes.pdf was added.')).toBeVisible();
	await add('meetings.xlsx');
	await expect(page.getByText('meetings.xlsx was added.')).toBeVisible();

	// The words that are quoted have to be there.
	await page.goto(`/statements/${claim.id}`);
	await page.getByRole('link', { name: 'Quote a document' }).click();
	await page.getByRole('link', { name: 'statutes.pdf' }).click();
	const passage = page.locator('.passage', { hasText: 'Ils sont rééligibles une fois.' });
	await passage.getByRole('button', { name: /Quote paragraph/ }).click();
	const words = page.getByLabel('The words to quote');
	await expect(words).toHaveValue('Ils sont rééligibles une fois.');
	await words.fill('rééligibles deux fois');
	await page.getByRole('button', { name: 'Quote for this claim' }).click();
	await expect(page.getByRole('alert')).toContainText('does not say that');
	await words.fill('rééligibles une fois');
	await page.getByRole('button', { name: 'Quote for this claim' }).click();
	await expect(passage.locator('mark')).toHaveText('rééligibles une fois');
	await expect(passage).toContainText('Nobody stays on the board');

	// Cells, chosen in the table.
	await page.goto(`/debates/${debate.id}?tab=documents`);
	await page.getByRole('link', { name: 'meetings.xlsx' }).click();
	await page.getByRole('button', { name: 'Quote cells' }).click();
	await page.locator('[data-cell=B2]').click();
	await page.locator('[data-cell=A1]').click();
	await expect(page.getByLabel(/The cells to quote/)).toHaveValue('B2:A1');
	await page.getByLabel('For which claim?').selectOption(claim.id);
	await page.getByRole('button', { name: 'Quote for this claim' }).click();
	await expect(page.locator('td.quoted')).toHaveCount(4);

	// A search, and the file itself.
	await page.getByLabel('Find in the document').fill('zzzz');
	await page.getByRole('button', { name: 'Find' }).click();
	await expect(page.getByText('Nothing in the document has these words.')).toBeVisible();
	const file = page.waitForEvent('download');
	await page.getByRole('button', { name: 'Download the file' }).click();
	expect((await file).suggestedFilename()).toBe('meetings.xlsx');

	// Another member reads the quotes, and is led to their place. Somebody else sees none.
	const other = await pageAs(browser, ben);
	await other.goto(`/statements/${claim.id}`);
	await other.getByRole('link', { name: /statutes\.pdf, page 2, paragraph/ }).click();
	await expect(other.locator('.passage.here')).toContainText('rééligibles');
	await other.goto(`/debates/${debate.id}?tab=documents`);
	await expect(other.getByRole('link', { name: 'statutes.pdf' })).toBeVisible();
	await expect(other.getByRole('button', { name: /^Delete/ })).toHaveCount(0);
	const outside = await pageAs(browser, zoe);
	await outside.goto(`/debates/${debate.id}/documents/x`);
	await expect(outside.getByRole('alert')).toBeVisible();
	const open = await newDebate(request, zoe);
	await outside.goto(`/debates/${open.id}`);
	await expect(outside.getByRole('tab', { name: 'Overview' })).toBeVisible();
	await expect(outside.getByRole('tab', { name: 'Documents' })).toHaveCount(0);

	// Once deleted, nothing of it is left but that it was quoted.
	await page.goto(`/debates/${debate.id}?tab=documents`);
	await page.getByRole('button', { name: 'Delete statutes.pdf' }).click();
	await page.getByRole('button', { name: 'Delete it for good' }).click();
	await expect(page.getByRole('link', { name: 'statutes.pdf' })).toHaveCount(0);
	await other.goto(`/statements/${claim.id}`);
	await expect(other.getByText('The document that this claim quoted was deleted.')).toBeVisible();
	await expect(other.getByText('rééligibles')).toHaveCount(0);
	expect(errors).toEqual([]);
});
