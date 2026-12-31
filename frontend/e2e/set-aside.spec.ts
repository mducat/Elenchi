import { expect, test, type Page } from '@playwright/test';
import { ADMIN, handle, newDebate, pageAs } from './helpers';

test('a moderator archives a debate that is over, brings it back, then deletes and restores it', async ({ browser, request }) => {
	const ana = handle('ana');
	const debate = await newDebate(request, ana, { language: 'fr' });
	const other = await newDebate(request, ana, { language: 'fr' });
	const path = `/debates/${debate.id}`;
	const listed = (p: Page) => p.locator('.debates li', { hasText: debate.title });

	// Whoever opened it does not have the buttons, and follows what happens.
	const reader = await pageAs(browser, ana, 'fr');
	await reader.goto(`${path}?tab=overview`);
	await reader.getByRole('button', { name: 'Plus' }).click();
	await expect(reader.getByRole('menuitem', { name: /Règles/ })).toBeVisible();
	await expect(reader.getByRole('menuitem', { name: /Supprimer le débat/ })).toHaveCount(0);

	const page = await pageAs(browser, ADMIN, 'fr');
	await page.goto(`${path}?tab=overview`);
	await page.getByRole('button', { name: 'Plus' }).click();
	await page.getByRole('menuitem', { name: /Archiver le débat/ }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel(/Motif/).fill('Le débat est fini');
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/archiver.png` });
	await dialog.getByRole('button', { name: 'Archiver le débat' }).click();
	await expect(dialog).toHaveCount(0);
	await expect(page.getByText(/Archivé le/)).toBeVisible();
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/archive.png` });

	await expect(reader.getByText(/Archivé le/)).toBeVisible(); // without reloading
	await expect(reader.getByRole('button', { name: 'Remettre dans les listes' })).toHaveCount(0);
	await expect(reader.getByRole('button', { name: 'Contribuer' })).toHaveCount(0);
	const home = await pageAs(browser, null, 'fr');
	await home.goto('/');
	await expect(home.locator('.debates li', { hasText: other.title })).toBeVisible();
	await expect(listed(home)).toHaveCount(0);

	await page.getByRole('button', { name: 'Remettre dans les listes' }).click();
	await expect(page.getByText(/Archivé le/)).toHaveCount(0);
	await home.reload();
	await expect(listed(home)).toBeVisible();

	await page.getByRole('button', { name: 'Plus' }).click();
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/menu.png` });
	await page.getByRole('menuitem', { name: /Supprimer le débat/ }).click();
	await dialog.getByLabel(/Motif/).fill('C’était un essai');
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/supprimer.png` });
	await dialog.getByRole('button', { name: 'Supprimer le débat' }).click();

	const item = page.locator('article.item').filter({ hasText: debate.title });
	await expect(item).toContainText('C’était un essai');
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/moderation.png` });
	await expect(reader.getByText('Introuvable.')).toBeVisible();
	await expect(reader.getByRole('heading', { level: 1 })).toHaveCount(0);
	await home.goto(path);
	await expect(home.getByText('Introuvable.')).toBeVisible();

	await item.getByRole('button', { name: 'Rétablir le débat' }).click();
	await expect(item).toHaveCount(0);
	await home.reload();
	await expect(home.getByRole('heading', { level: 1 })).toContainText(debate.title);
});
