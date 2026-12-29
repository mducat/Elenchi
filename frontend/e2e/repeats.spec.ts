import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

test('two claims that say the same become one point, and can be separated', async ({ browser, request }) => {
	const [ana, ben, cleo] = [handle('ana'), handle('ben'), handle('cleo')];
	const { id } = await newDebate(request, ana, { language: 'fr', answers: ['Il faut fermer le centre-ville'] });
	const thesis = (await api<{ answers: { statement_id: string }[] }>(request, ana, 'GET', `/debates/${id}/answers`)).answers[0].statement_id;
	const say = async (who: string, debate: string, text: string) =>
		(await api<{ id: string }>(request, who, 'POST', `/debates/${debate}/statements`, { text, kind: 'FACT', language: 'fr' })).id;
	const reason = async (who: string, text: string) => {
		const claim = await say(who, id, text);
		await api(request, who, 'POST', `/debates/${id}/inferences`, { scheme: 'consequences', premise_ids: [claim], conclusion_id: thesis });
		return claim;
	};
	const calm = await reason(ana, 'Les rues seront plus calmes le soir');
	const quiet = await reason(ben, 'On entendra moins de bruit dans les rues');
	// The same claim of another debate, linked to both by hand.
	const other = await newDebate(request, cleo, { language: 'fr', question: `Faut-il un tramway à ${handle('Bourg')} ?` });
	const noise = await say(cleo, other.id, 'Le bruit diminuera');
	for (const claim of [calm, quiet]) await api(request, cleo, 'PUT', `/statements/${claim}/links/${noise}`);

	// Cleo finds the other wording among the claims of the debate. Somebody else has to agree.
	const page = await pageAs(browser, cleo, 'fr');
	await page.goto(`/debates/${id}?tab=arguments&point=${quiet}`);
	await page.getByRole('button', { name: 'Signaler un doublon' }).click();
	const search = page.getByRole('searchbox', { name: 'Quelle affirmation de ce débat dit la même chose ?' });
	const choice = page.getByRole('button', { name: 'Dit la même chose', description: 'Les rues seront plus calmes le soir' });
	await expect(choice).toBeVisible(); // they share a word
	await search.fill('zzzz');
	await expect(page.getByText('Aucune autre affirmation du débat ne contient ces mots.')).toBeVisible();
	await search.fill('calme');
	await choice.click();
	await expect(page.getByText('C’est proposé : quelqu’un d’autre dira si c’est bien la même chose.')).toBeVisible();
	await page.getByRole('tab', { name: 'À relire' }).click();
	await expect(page.getByRole('heading', { name: 'Doublons en attente de relecture' })).toBeVisible();
	await expect(page.getByText('C’est votre proposition : quelqu’un d’autre la relira. Retirer')).toBeVisible();

	// Ana agrees: one point, with the words of the other. The other debate is named once.
	const second = await pageAs(browser, ana, 'fr');
	await second.goto(`/debates/${id}?tab=review`);
	await second.getByRole('button', { name: 'Même chose', exact: true }).click();
	await expect(second.getByRole('heading', { name: 'Doublons en attente de relecture' })).toHaveCount(0);
	await second.goto(`/debates/${id}?tab=arguments&point=${quiet}`);
	const current = second.locator('.claim-box.now');
	await expect(current).toContainText('Les rues seront plus calmes le soir');
	await expect(second.getByText('Dit aussi avec d’autres mots :')).toContainText('On entendra moins de bruit dans les rues');
	await expect(second.getByRole('group', { name: 'Aussi discutée ailleurs' }).getByRole('listitem')).toHaveCount(1);

	// Ben, who made the claim that was replaced, is told, and takes it apart.
	const third = await pageAs(browser, ben, 'fr');
	await third.goto('/');
	await third.getByRole('button', { name: /^Notifications/ }).click();
	await third.getByRole('link', { name: 'a confirmé que votre affirmation dit la même chose qu’une autre' }).click();
	await expect(third.locator('.claim-box.now')).toContainText('Les rues seront plus calmes le soir');
	await third.getByRole('button', { name: 'Séparer' }).click();
	await expect(third.getByText('Dit aussi avec d’autres mots :')).toHaveCount(0);
	await expect(third.getByText('Ce sont de nouveau deux affirmations.')).toBeVisible();
	await third.locator('.way').getByRole('button', { name: 'Il faut fermer le centre-ville' }).click();
	await expect(third.getByRole('button', { name: 'On entendra moins de bruit dans les rues' })).toBeVisible();
});

test('the duplicates that the rules find are confirmed in one go', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const { id } = await newDebate(request, ana, { language: 'fr' });
	for (const text of ['Le péage urbain réduit la circulation', 'Les voitures sont interdites dans le centre-ville', 'Un péage urbain fait baisser le trafic', 'Le centre-ville est fermé aux automobiles'])
		await api(request, ana, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' });
	const page = await pageAs(browser, ben, 'fr');
	await page.goto(`/debates/${id}?tab=review`);
	const likely = page.getByRole('region', { name: 'Doublons probables' });
	await expect(likely.getByRole('article')).toHaveCount(2);
	await likely.getByRole('article', { name: 'Un péage urbain fait baisser le trafic' }).getByRole('button', { name: 'Même chose', exact: true }).click();
	await expect(likely.getByRole('article')).toHaveCount(1);
	await likely.getByRole('button', { name: 'Pas la même chose' }).click();
	await expect(likely).toHaveCount(0);
	const { edges } = await api<{ edges: { type: string; status: string }[] }>(request, ben, 'GET', `/debates/${id}/graph`);
	expect(edges).toEqual([expect.objectContaining({ type: 'DUPLICATE_OF', status: 'VALIDATED' })]);
});

test('the rules find duplicates in English, not in German', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const page = await pageAs(browser, ben, 'en');
	for (const [language, found] of [['en', 1], ['de', 0]] as const) {
		const { id } = await newDebate(request, ana, { language });
		for (const text of ['Cars pollute the city', 'The city is polluted by cars', 'Cars do not pollute the city'])
			await api(request, ana, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language });
		await page.goto(`/debates/${id}?tab=review`);
		await expect(page.getByRole('tab', { name: 'To review' })).toHaveAttribute('aria-selected', 'true');
		await expect(page.getByRole('region', { name: 'Likely duplicates' }).getByRole('article')).toHaveCount(found);
	}
});
