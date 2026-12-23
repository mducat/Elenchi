import { expect, test } from '@playwright/test';
import { ADMIN, api, handle, newDebate, pageAs } from './helpers';

test('what would change a conclusion, from the graph to the analysis tab', async ({ browser, request }) => {
	const a = handle('wia');
	const b = handle('wib');
	const debate = await newDebate(request, a);
	const p = await api<{ id: string }>(request, a, 'POST', `/debates/${debate.id}/statements`, { text: 'Lanes reduce injuries', kind: 'FACT', language: 'en' });
	const c = await api<{ id: string }>(request, a, 'POST', `/debates/${debate.id}/statements`, { text: 'The city should build lanes', kind: 'NORM', language: 'en' });
	const o = await api<{ id: string }>(request, b, 'POST', `/debates/${debate.id}/statements`, { text: 'The data comes from one city only', kind: 'FACT', language: 'en' });
	const inf = await api<{ id: string }>(request, a, 'POST', `/debates/${debate.id}/inferences`, { scheme: 'practical_reasoning', premise_ids: [p.id], conclusion_id: c.id });
	await api(request, b, 'POST', `/inferences/${inf.id}/review`, { decision: 'VALIDATE' });
	const k = await api<{ id: string }>(request, b, 'POST', '/conflicts', { debate_id: debate.id, kind: 'UNDERCUT', source_statement_id: o.id, target_inference_id: inf.id, rationale: 'Too narrow a sample to generalise' });
	await api(request, a, 'POST', `/conflicts/${k.id}/review`, { decision: 'VALIDATE' });

	const page = await pageAs(browser, b);
	await page.goto(`/debates/${debate.id}?tab=analysis&whatif=${c.id}`);
	await expect(page.getByRole('tab', { name: 'What would change it?' })).toHaveAttribute('aria-selected', 'true');
	const first = page.locator('.set').first();
	await expect(first).toContainText('The objection “The data comes from one city only” against “The city should build lanes” is refuted or withdrawn.');
	await expect(first).toContainText('accepted');
});

test('discover, profiles and moderation signals', async ({ browser, request }) => {
	const a = handle('pra');
	const debate = await newDebate(request, a);
	const s = await api<{ id: string }>(request, a, 'POST', `/debates/${debate.id}/statements`, { text: 'Cycling grew 20% after the lanes opened', kind: 'FACT', language: 'en' });
	await api(request, a, 'POST', `/statements/${s.id}/sources`, { source: { source_type: 'STATISTICAL_AGENCY', title: `City count ${a}`, hierarchy_level: 2 }, role: 'SUPPORTS' });
	await api(request, a, 'POST', `/debates/${debate.id}/contributions`, { text: 'Cycling grew after the lanes opened.', language: 'en' });

	const page = await pageAs(browser, null);
	await page.goto('/discover?kind=INDEPENDENT_SOURCE&order=recent');
	const card = page.locator('.item').filter({ hasText: `City count ${a}` });
	await expect(card).toContainText('first source of this claim');
	await card.getByRole('link', { name: a }).click();
	await expect(page).toHaveURL(new RegExp(`/users/${a}$`));
	await expect(page.getByRole('heading', { level: 1 })).toContainText(a);
	await expect(page.getByRole('row', { name: /Sources/ })).toContainText('1 of 1');
	await expect(page.getByText('Cycling grew after the lanes opened.')).toBeVisible();

	const mod = await pageAs(browser, ADMIN);
	await mod.goto('/moderation?tab=signals');
	await expect(mod.getByText(/Patterns that may deserve a look/)).toBeVisible();
});
