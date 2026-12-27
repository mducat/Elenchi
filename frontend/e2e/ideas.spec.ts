import { expect, test, type APIRequestContext } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const any = <T>(list: T[]) => list[Math.floor(Math.random() * list.length)];
/** An expression that no other test uses. */
const adjectives = ['breton', 'normand', 'alsacien', 'savoyard', 'provençal', 'lorrain', 'picard', 'gascon', 'occitan', 'auvergnat'];
const expression = () => `${any(['phare', 'moulin', 'viaduc', 'lavoir', 'clocher', 'aqueduc', 'donjon', 'kiosque'])} ${any(adjectives)}`;

async function debate(request: APIRequestContext, who: string, question: string, claims: string[]) {
	const { id } = await newDebate(request, who, { title: question, question, language: 'fr' });
	for (const text of claims) await api(request, who, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' });
	return id;
}

test('an expression that comes back gets a page, which gathers what the debates say', async ({ browser, request }) => {
	const ana = handle('ana');
	const name = expression();
	const title = name[0].toUpperCase() + name.slice(1);
	const longer = `${name.split(' ')[0]} rustique`;
	const first = `Le ${name} attire des visiteurs de Suède.`;
	await debate(request, ana, `Faut-il garder le ${name} ?`, [first, `Un ${longer} et ${name} se visite mal.`, `Le ${longer} est froid.`]);
	await debate(request, ana, 'Que réparer cette année ?', [`Le ${name} coûte peu.`, `Le ${longer} tient debout.`]);

	const page = await pageAs(browser, ana, 'fr');
	await page.goto('/');
	await page.getByRole('link', { name: 'Idées', exact: true }).click();
	const all = page.getByRole('button', { name: /^Voir l/ });
	await expect(page.getByRole('heading', { name: 'Expressions qui reviennent, sans page' })).toBeVisible();
	if (await all.count()) await all.click();
	const row = page.getByRole('listitem').filter({ hasText: title });
	await expect(row).toContainText('2 débats');

	// Dismissed, then back.
	await row.getByRole('button', { name: 'Écarter' }).click();
	await expect(row).toContainText('Écartée, elle ne sera plus proposée.');
	await row.getByRole('button', { name: 'Annuler' }).click();
	await row.getByRole('button', { name: 'Ouvrir une page' }).click();
	await expect(row).toContainText('La page est ouverte.');
	await row.getByRole('link', { name: 'Ouvrir la page' }).click();

	await expect(page.getByRole('heading', { level: 1, name: title })).toBeVisible();
	await expect(page.getByText('dans 2 débats.')).toBeVisible();
	await expect(page.getByRole('button', { name: 'Suède' })).toBeVisible();
	await expect(page.getByText('Pas encore vérifié')).toBeVisible();
	await expect(page.getByText(first)).toBeVisible();

	// Completed by who reads it.
	await page.getByRole('button', { name: 'Compléter cette page' }).click();
	await page.getByLabel('Définition courte').fill('Un vieux bâtiment de la région.');
	await page.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(page.locator('.definition')).toHaveText('Un vieux bâtiment de la région.');
	await page.getByLabel('Ajouter un autre nom').fill('girafe volante');
	await page.getByRole('button', { name: 'Ajouter', exact: true }).click();
	await expect(page.getByRole('alert')).toContainText('Aucun débat que vous pouvez lire');
	await page.getByLabel('Ajouter un autre nom').fill(longer);
	await page.getByRole('button', { name: 'Ajouter', exact: true }).click();
	await expect(page.getByText(`Aussi appelé ${longer}.`)).toBeVisible();
	await page.getByRole('button', { name: `Retirer « ${longer} »` }).click();
	await expect(page.getByText(`Aussi appelé ${longer}.`)).toHaveCount(0);

	// The map has it, and it can be closed.
	const { ideas } = await api<{ ideas: { id: string; name: string }[] }>(request, ana, 'GET', '/ideas');
	expect(ideas.map((i) => i.name)).toContain(name);
	await page.getByRole('link', { name: 'Toutes les idées' }).click();
	await page.getByRole('group', { name: 'Carte des idées' }).getByRole('button', { name: title }).click();
	await expect(page.locator('.picked')).toContainText(title);
	await page.getByRole('link', { name: 'Ouvrir la page' }).click();
	await page.getByRole('button', { name: 'Compléter cette page' }).click();
	await page.getByRole('button', { name: 'Fermer cette page' }).click();
	await page.getByRole('button', { name: 'Fermer pour de bon' }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'Les idées' })).toBeVisible();
});

test('nobody else sees the idea of a private debate', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const name = expression().replace(/\S+$/, 'souterrain');
	const group = await api<{ id: string }>(request, ana, 'POST', '/groups', { name: handle('Groupe') });
	const mine = { language: 'fr', group_id: group.id, visibility: 'PRIVATE' };
	for (const text of [`Le ${name} est secret.`, `Un ${name} se cache bien.`]) {
		const { id } = await newDebate(request, ana, mine);
		await api(request, ana, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' });
	}
	const { id } = await api<{ id: string }>(request, ana, 'POST', '/ideas', { name });
	const page = await pageAs(browser, ben, 'fr');
	await page.goto(`/ideas/${id}`);
	await expect(page.getByRole('alert')).toBeVisible();
	await expect(page.locator('main')).not.toContainText(name);
	const seen = JSON.stringify(await api(request, ben, 'GET', '/ideas'));
	expect(seen).not.toContain(name);
	await api(request, ana, 'DELETE', `/ideas/${id}`);
});
