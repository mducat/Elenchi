import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const THESIS = 'Il faut un tramway';
const FULL = 'Les bus sont pleins le matin';
const SLOW = 'Les bus roulent au pas';
const COST = 'Un tramway coûte cher';

test('what one accepts is gathered on a page of one’s own, and said again once reworded', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const { id, title } = await newDebate(request, ana, { language: 'fr' });
	const [thesis, full, slow, cost] = await Promise.all([THESIS, FULL, SLOW, COST].map((text) =>
		api<{ id: string }>(request, ana, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' })));
	await api(request, ana, 'POST', `/debates/${id}/inferences`, { scheme: 'consequences', premise_ids: [full.id, slow.id], conclusion_id: thesis.id });
	await api(request, ana, 'POST', '/conflicts', { debate_id: id, kind: 'REBUT', source_statement_id: cost.id, target_statement_id: thesis.id, rationale: 'La ville est endettée' });

	const page = await pageAs(browser, ben, 'fr');
	await page.goto('/accepted');
	await expect(page.getByText('Vous n’avez encore rien accepté.')).toBeVisible();

	// An argument is accepted with its claims.
	await page.goto(`/debates/${id}?tab=arguments&point=${thesis.id}`);
	const claim = page.getByRole('button', { name: 'J’accepte', exact: true });
	const argument = page.getByRole('button', { name: 'J’accepte l’argument' });
	await expect(claim).toHaveAttribute('aria-pressed', 'false');
	await argument.click();
	await expect(argument).toHaveAttribute('aria-pressed', 'true');
	await expect(claim).toHaveAttribute('aria-pressed', 'true');
	await page.getByRole('button', { name: FULL }).last().click();
	await expect(page.locator('.now')).toContainText(FULL);
	await expect(claim).toHaveAttribute('aria-pressed', 'true');

	// Without one of them, it is not accepted any more. That can be undone.
	await claim.click();
	await expect(page.getByText('Vous n’acceptez plus non plus l’argument qui s’en sert.')).toBeVisible();
	await expect(claim).toHaveAttribute('aria-pressed', 'false');
	await page.getByRole('button', { name: 'Annuler' }).click();
	await expect(claim).toHaveAttribute('aria-pressed', 'true');

	// An objection too, on its own.
	await page.goto(`/debates/${id}?tab=arguments&point=${cost.id}`);
	await expect(claim).toHaveAttribute('aria-pressed', 'false');
	await claim.click();
	await page.getByRole('link', { name: 'Voir ce que j’accepte' }).click();
	const debate = page.locator('section').filter({ hasText: title });
	const [boxes, alone] = [debate.locator('article'), debate.locator('li.card')];
	await expect(boxes).toHaveCount(1);
	for (const text of [THESIS, FULL, SLOW]) await expect(boxes).toContainText(text);
	await expect(alone).toHaveCount(1);
	await expect(alone).toContainText(COST);

	// Its author says something else: it is not what was accepted.
	await api(request, ana, 'POST', `/statements/${cost.id}/revisions`, { text: 'Un tramway coûte trente millions', reason: 'plus précis' });
	await page.reload();
	await expect(alone).toContainText('Un tramway coûte trente millions');
	await expect(alone).toContainText(COST);
	await alone.getByRole('button', { name: 'J’accepte toujours' }).click();
	await expect(alone).not.toContainText(COST);
	await alone.getByRole('button', { name: 'Ne plus accepter' }).click();
	await expect(alone).toHaveCount(0);

	// Nobody else sees any of it.
	const other = await pageAs(browser, ana, 'fr');
	await other.goto('/accepted');
	await expect(other.getByText('Vous n’avez encore rien accepté.')).toBeVisible();
	await other.goto(`/debates/${id}?tab=arguments&point=${thesis.id}`);
	await expect(other.getByRole('button', { name: 'J’accepte l’argument' })).toHaveAttribute('aria-pressed', 'false');
});

test('what one accepts is read as a whole: oppositions are settled, coherent groups are named', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const { id, title } = await newDebate(request, ana, { language: 'fr' });
	const [thesis, full, cost] = await Promise.all([THESIS, FULL, COST].map((text) =>
		api<{ id: string }>(request, ana, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' })));
	const argument = await api(request, ana, 'POST', `/debates/${id}/inferences`, { scheme: 'consequences', premise_ids: [full.id], conclusion_id: thesis.id });
	await api(request, ana, 'POST', '/conflicts', { debate_id: id, kind: 'REBUT', source_statement_id: cost.id, target_statement_id: thesis.id, rationale: 'La ville est endettée' });
	await api(request, ben, 'PUT', `/inferences/${argument.id}/acceptance`);
	await api(request, ben, 'PUT', `/statements/${cost.id}/acceptance`);

	const page = await pageAs(browser, ben, 'fr');
	await page.goto('/accepted');
	const debate = page.locator('section').filter({ hasText: title });
	const groups = debate.locator('.group');
	await expect(debate.getByText('Une opposition à trancher')).toBeVisible();
	await expect(debate.locator('.opposition')).toContainText(COST);
	await expect(groups).toHaveCount(2);
	const buses = groups.filter({ hasText: FULL });
	await buses.getByRole('button', { name: 'Nommer ce groupe' }).click();
	await debate.getByLabel('Nom du groupe').fill('La ville sans voiture');
	await debate.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(buses.getByRole('heading', { name: 'La ville sans voiture' })).toBeVisible();

	// Both hold for them: one group, which keeps its name and says what came in.
	await debate.getByRole('button', { name: 'Les deux tiennent ensemble' }).click();
	await expect(groups).toHaveCount(1);
	await expect(groups).toContainText('La ville sans voiture');
	await expect(groups).toContainText('Ajouté depuis que vous l’avez nommé');
	await groups.getByRole('button', { name: 'Le nom convient toujours' }).click();
	await expect(groups).not.toContainText('Ajouté depuis');

	// Looked at again, it is settled the other way.
	await debate.getByRole('button', { name: 'Revoir' }).click();
	await expect(groups).toHaveCount(2);
	await debate.getByRole('button', { name: 'Ne plus accepter la première' }).click();
	await expect(groups).toHaveCount(1);
	await expect(groups).toContainText('N’y est plus');
	await expect(debate.locator('.opposition')).toHaveCount(0);
});

test('a named group is shown to others only when its author says so, and compared with what they accept', async ({ browser, request }) => {
	const [ana, ben, eve] = [handle('ana'), handle('ben'), handle('eve')];
	const { id, title } = await newDebate(request, ana, { language: 'fr' });
	const [full, slow, cost, green] = await Promise.all([FULL, SLOW, COST, 'Un tramway pollue peu'].map((text) =>
		api<{ id: string }>(request, ana, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' })));
	await api(request, ana, 'POST', '/conflicts', { debate_id: id, kind: 'REBUT', source_statement_id: cost.id, target_statement_id: slow.id, rationale: 'La ville est endettée' });
	for (const c of [full, slow, green]) await api(request, ben, 'PUT', `/statements/${c.id}/acceptance`);
	for (const c of [full, cost]) await api(request, eve, 'PUT', `/statements/${c.id}/acceptance`);
	await api(request, ben, 'POST', '/users/me/claim-sets', { debate_id: id, name: 'La ville sans voiture', claims: [full.id, slow.id, green.id] });

	const reader = await pageAs(browser, eve, 'fr');
	await reader.goto(`/debates/${id}/positions`);
	await expect(reader.getByText('Personne d’autre ne montre de groupe dans ce débat')).toBeVisible();

	const author = await pageAs(browser, ben, 'fr');
	await author.goto('/accepted');
	const mine = author.locator('section').filter({ hasText: title });
	await mine.getByRole('button', { name: 'Montrer aux autres' }).click();
	await expect(mine.locator('.confirm')).toContainText(ben);
	await mine.getByRole('button', { name: 'Montrer ce groupe' }).click();
	await expect(mine.getByText('Visible des autres, avec votre pseudo.')).toBeVisible();

	await reader.goto('/accepted');
	await reader.getByRole('link', { name: 'Comparer avec le groupe d’une autre personne' }).click();
	const card = reader.locator('article').filter({ hasText: 'La ville sans voiture' });
	await expect(card).toContainText(ben);
	const under = (label: string) => card.locator(`h3:has-text("${label}") + ul > li`);
	await expect(under('Vous l’acceptez aussi')).toHaveText([FULL]);
	await expect(under('S’oppose à ce que vous acceptez')).toContainText([SLOW]);
	await expect(under('S’oppose à ce que vous acceptez')).toContainText([COST]);
	await expect(under('Vous ne l’avez pas accepté')).toHaveText(['Un tramway pollue peu']);
	await expect(card.getByRole('button', { name: 'Signaler' })).toBeVisible();

	await mine.getByRole('button', { name: 'Ne plus montrer' }).click();
	await expect(mine.getByRole('button', { name: 'Montrer aux autres' })).toBeVisible();
	await reader.reload();
	await expect(reader.getByText('Personne d’autre ne montre de groupe dans ce débat')).toBeVisible();
});
