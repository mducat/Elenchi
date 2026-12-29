import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const TOLL = 'Il faut un péage';
const FREE = 'Les bus doivent être gratuits';
const MINE = 'Il faut fermer deux rues aux voitures';
const WHY = 'Un péage réduit les bouchons';
const BUT = 'Un péage pèse sur les ménages modestes';

test('somebody takes a view on a phone, writes, and finds who answered them', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const d = await newDebate(request, ana, { language: 'fr', question: 'Comment avoir moins de voitures en ville ?', answers: [TOLL, FREE] });
	const page = await pageAs(browser, ana, 'fr');
	await page.setViewportSize({ width: 390, height: 844 });
	const broken: Error[] = [];
	page.on('pageerror', (e) => broken.push(e));
	const views = page.getByRole('group', { name: 'Les avis sur ce point' });
	const messages = page.getByRole('list', { name: 'Messages sur ce point' });
	const box = page.getByLabel('Votre message');

	// The debate opens on what one can choose between.
	await page.goto(`/debates/${d.id}`);
	await expect(page.getByRole('tab', { name: 'Point par point' })).toHaveAttribute('aria-selected', 'true');
	await expect(views.getByRole('button')).toContainText([TOLL, FREE]);
	await views.getByRole('button', { name: TOLL }).click();
	await expect(views.getByRole('button', { name: TOLL })).toHaveAttribute('aria-pressed', 'true');

	// A message is among the arguments at once, and its author can place it otherwise afterwards.
	await box.fill(WHY);
	await box.press('Enter');
	await expect(messages).toContainText(WHY);
	await expect(messages).toContainText(`Rangé : une raison pour «\u00a0${TOLL}\u00a0».`);
	const answers = async () => (await api(request, ana, 'GET', `/debates/${d.id}/points`)).points[0].views;
	expect((await answers())[0].for.map((c: any) => c.text)).toEqual([WHY]);
	await messages.getByRole('button', { name: 'Changer' }).click();
	await messages.getByRole('button', { name: 'une remarque' }).click();
	await expect(messages).toContainText('Rangé : une remarque.');
	expect((await answers())[0].for).toEqual([]);
	await messages.getByRole('button', { name: 'Changer' }).click();
	await messages.getByRole('button', { name: `une raison pour « ${TOLL} »` }).click();
	await expect(messages).toContainText('Rangé : une raison pour');

	// None of the views is theirs: they add one, and say what they propose.
	await page.getByRole('button', { name: 'Aucun n’est le mien : ajouter ma réponse' }).click();
	await page.getByLabel('Ce que je propose').fill(MINE);
	await page.getByLabel('Pourquoi (facultatif)').fill('Le bruit baisse tout de suite');
	await page.getByRole('button', { name: 'Ajouter', exact: true }).click();
	await expect(views.getByRole('button', { name: MINE })).toHaveAttribute('aria-pressed', 'true');
	await expect(views.getByRole('button', { name: MINE })).toContainText(ana);

	// Nothing is wider than the phone.
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

	// Somebody answers their sentence while they are away.
	await api(request, ana, 'PUT', `/debates/${d.id}/visit`, { read: true });
	const other = await pageAs(browser, ben, 'fr');
	await other.goto(`/debates/${d.id}`);
	const said = other.getByRole('listitem').filter({ hasText: WHY });
	await said.getByRole('button', { name: 'Oui, mais…' }).click();
	await expect(other.getByText(`Vous répondez à ${ana} : oui, mais…`)).toBeVisible();
	await other.getByLabel('Votre message').fill(BUT);
	await other.getByRole('button', { name: 'Envoyer' }).click();
	await expect(other.getByText('Rangé : une limite à cette phrase.')).toBeVisible();

	await page.reload();
	await expect(page.getByRole('heading', { name: 'Depuis votre dernière visite' })).toBeVisible();
	const reply = page.getByRole('article').filter({ hasText: 'On vous a répondu' });
	await expect(reply).toContainText(WHY);
	await expect(reply).toContainText(BUT);
	await reply.getByRole('button', { name: 'D’accord', exact: true }).click();
	await expect(reply.getByRole('button', { name: 'D’accord', exact: true })).toHaveAttribute('aria-pressed', 'true');
	await page.getByRole('button', { name: 'Reprendre', exact: true }).click();
	await expect(views.getByRole('button', { name: MINE })).toHaveAttribute('aria-pressed', 'true');

	// The same as a conversation reads.
	await page.getByRole('button', { name: 'Dans l’ordre' }).click();
	await expect(page.getByRole('listitem').last()).toContainText(BUT);
	await box.fill('Je relis tout ce soir');
	await box.press('Enter');
	await expect(page.getByRole('listitem').last()).toContainText('Je relis tout ce soir');

	await page.reload();
	await expect(page.getByRole('heading', { name: 'Depuis votre dernière visite' })).toHaveCount(0);
	expect(broken).toEqual([]);
});

test('without an account one can look at the views, and a debate without any opens on its overview', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', answers: [TOLL, FREE] });
	const page = await pageAs(browser, null, 'fr');
	await page.goto(`/debates/${d.id}`);
	await page.getByRole('button', { name: TOLL }).click();
	await expect(page.getByRole('button', { name: TOLL })).toHaveAttribute('aria-pressed', 'true');
	await expect(page.getByLabel('Votre message')).toHaveCount(0);
	await page.goto(`/debates/${(await newDebate(request, ana, { language: 'fr' })).id}`);
	await expect(page.getByRole('tab', { name: 'Vue d’ensemble' })).toHaveAttribute('aria-selected', 'true');
});

test('the count goes down with each view taken, and no point comes back', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const d = await newDebate(request, ana, { language: 'fr', answers: [TOLL, FREE] });
	const at = `/debates/${d.id}/points`;
	const [question] = (await api(request, ana, 'GET', at)).points;
	for (const why of [WHY, 'Il paie des trams', 'Il rend l’air plus propre', 'Il ne coûte rien à installer']) {
		await api(request, ana, 'POST', `${at}/${question.id}/posts`, { text: why, place: { view: question.views[0].key } });
		const said = (await api(request, ben, 'GET', at)).points[0].posts.at(-1).claim.id;
		await api(request, ben, 'POST', `${at}/${question.id}/posts`, { text: `Personne n’a montré que ceci est vrai : ${why}`, place: { answers: said } });
	}
	const page = await pageAs(browser, handle('lea'), 'fr');
	await page.goto(`/debates/${d.id}`);
	const point = page.getByRole('heading', { level: 2 });
	const met: (string | null)[] = [];
	for (let left = 5; left > 0; left--) {
		await expect(page.getByText(left > 1 ? `Reste ${left} points à trancher` : 'Reste 1 point à trancher', { exact: true })).toBeVisible();
		if (met.length) await expect(point).not.toHaveText(met.at(-1)!);
		const now = await point.textContent();
		expect(met).not.toContain(now);
		met.push(now);
		await page.getByRole('button', { name: 'Je ne sais pas' }).click();
		if (left > 1) await page.getByRole('button', { name: 'Point suivant' }).click();
	}
	await expect(page.getByText('Vous avez donné votre avis sur tous les points', { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Terminer' }).click();
	await expect(point).toHaveText('Vous avez donné votre avis sur tous les points');
	await page.getByText('5 points où vous avez donné votre avis').click();
	await page.getByRole('button', { name: 'Il paie des trams' }).click(); // one can still go back to each
	await expect(point).toHaveText('Il paie des trams');
	await expect(page.getByRole('button', { name: 'Je ne sais pas' })).toHaveAttribute('aria-pressed', 'true');
});
