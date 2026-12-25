import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

// The registry itself is out of these tests: only what the page does of its answers is.
const found = (title: string, retracted = false) => ({ retracted, source: { source_type: 'SCIENTIFIC_PUBLICATION', title, publisher: 'Transport',
	uri: 'https://doi.org/10.99999/e2e', published_at: '2021-03-01T00:00:00Z', citation: { doi: '10.99999/e2e', authors: ['Ana Diaz', 'Li Wei'], issued: '2021-03' } } });

test('a DOI fills in the source', async ({ browser, request }) => {
	const ana = handle('ana');
	const { id } = await newDebate(request, ana, { language: 'fr' });
	const claim = await api<{ id: string }>(request, ana, 'POST', `/debates/${id}/statements`, { text: `Les rues sont plus calmes ${ana}`, kind: 'FACT', language: 'fr' });
	const page = await pageAs(browser, ana, 'fr');
	await page.route('**/api/v1/analysis/source', async (route) => {
		const { uri } = route.request().postDataJSON() as { uri: string };
		if (uri.endsWith('unknown')) await route.fulfill({ status: 404, json: { code: 'doi_unknown', message: '' } });
		else await route.fulfill({ json: uri.endsWith('gone') ? found('Un remède', true) : found('Vitesse et bruit') });
	});
	await page.goto(`/statements/${claim.id}`);
	await page.getByRole('button', { name: '+ Ajouter une source' }).click();
	const address = page.getByRole('textbox', { name: 'URL ou DOI' });
	const title = page.getByRole('textbox', { name: 'Titre' });

	await address.fill('10.99999/unknown');
	await expect(page.getByText('Crossref ne connaît pas ce DOI.')).toBeVisible();
	await expect(title).toHaveValue('');
	await address.fill('10.99999/gone');
	await expect(page.getByText('Cette publication a été rétractée')).toBeVisible();
	await expect(title).toHaveValue('Un remède');
	// The title follows the DOI, unless the person wrote their own.
	await address.fill('doi:10.99999/e2e');
	await expect(title).toHaveValue('Vitesse et bruit');
	await expect(page.getByText('Cette publication a été rétractée')).toHaveCount(0);
	await page.getByRole('button', { name: 'Joindre', exact: true }).click();

	const source = page.locator('.source');
	await expect(source).toContainText('Vitesse et bruit Ana Diaz, Li Wei, Transport, 2021');
	await expect(source.getByRole('link', { name: 'lien' })).toHaveAttribute('href', 'https://doi.org/10.99999/e2e');

	await page.getByRole('button', { name: '+ Ajouter une source' }).click();
	await title.fill('Mon titre');
	await address.fill('10.99999/gone');
	await expect(page.getByText('Cette publication a été rétractée')).toBeVisible();
	await expect(title).toHaveValue('Mon titre');
});
