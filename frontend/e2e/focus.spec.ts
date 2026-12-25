import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('focus mode: one card, one action, and what it changed', async ({ browser, request }) => {
	const [a, b, c] = [handle('fa'), handle('fb'), handle('fc')];
	const debate = await newDebate(request, a);
	const st = (who: string, text: string, kind: string) => api<{ id: string }>(request, who, 'POST', `/debates/${debate.id}/statements`, { text, kind, language: 'en' });
	const p = await st(a, 'Protected lanes reduce cyclist injuries', 'FACT');
	const claim = await st(a, 'The city should build protected lanes', 'NORM');
	const o = await st(b, 'The data comes from one very different city', 'FACT');
	const inf = await api<{ id: string }>(request, a, 'POST', `/debates/${debate.id}/inferences`, { scheme: 'practical_reasoning', premise_ids: [p.id], conclusion_id: claim.id });
	await api(request, b, 'POST', `/inferences/${inf.id}/review`, { decision: 'VALIDATE' });
	await api(request, b, 'POST', '/conflicts', { debate_id: debate.id, kind: 'UNDERCUT', source_statement_id: o.id, target_inference_id: inf.id, rationale: 'Too narrow a sample to generalise' });

	const page = await pageAs(browser, c);
	await page.goto(`/debates/${debate.id}`);
	await page.getByRole('link', { name: 'Help move it forward' }).click();
	await expect(page).toHaveURL(new RegExp(`/debates/${debate.id}/focus$`));

	const left = async () => Number((await page.locator('.left').textContent())?.match(/\d+/)?.[0]);
	const start = await left();

	// The proposed objection on the main claim's argument comes first.
	await expect(page.getByRole('heading', { name: 'Is this a fair objection?' })).toBeVisible();
	await page.getByRole('button', { name: 'Fair', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Objection accepted' })).toBeVisible();
	await expect(page.locator('.impact')).toContainText('“The city should build protected lanes” now falls');
	await page.getByRole('button', { name: /Next|Finish/ }).click();
	await expect.poll(left).toBe(start - 1);

	// Skipping also counts down, one card at a time.
	const kind = await page.locator('section.card').getAttribute('class');
	await page.keyboard.press('ArrowRight');
	await expect.poll(left).toBe(start - 2);
	expect(kind).toBeTruthy();

	// Work through the rest: an answer becomes a post in the discussion, a source shows its effect.
	let answered = false, sourced = false;
	for (let i = 0; i < 8 && (await page.locator('section.card:not(.end)').count()); i++) {
		const card = page.locator('section.card');
		const k = (await card.getAttribute('class')) ?? '';
		if (k.includes('k-question') && !answered) {
			await page.getByPlaceholder('Your answer, in a sentence').fill('A second study in our own city found the same effect.');
			await page.getByRole('button', { name: 'Answer', exact: true }).click();
			await expect(page.getByRole('heading', { name: 'Weak spot covered' })).toBeVisible();
			await expect(page.getByRole('link', { name: /See it in the discussion/ })).toBeVisible();
			answered = true;
		} else if (k.includes('k-source') && !sourced) {
			await page.getByPlaceholder('Title of the source').fill('City injury study 2024');
			await page.getByRole('button', { name: 'Add', exact: true }).click();
			await expect(page.locator('.impact')).toContainText('No source yet');
			await expect(page.locator('.impact')).toContainText('Supported by its sources');
			sourced = true;
		} else {
			await page.keyboard.press('ArrowRight');
			continue;
		}
		await page.getByRole('button', { name: /Next|Finish/ }).click();
	}
	expect(answered && sourced).toBeTruthy();
	await expect(page.locator('.score')).toHaveText('3 contributions');

	// The recap links to the answer, posted in the discussion with its context.
	await page.locator('.recap a', { hasText: 'See it in the discussion' }).first().click();
	const post = page.locator('article.post.flash');
	await expect(post).toContainText('A second study in our own city found the same effect.');
	await expect(post.locator('a.to')).toContainText('— on “The city should build protected lanes”');
});
