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
	const [boxes, alone] = [debate.locator('article'), debate.locator('li')];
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
