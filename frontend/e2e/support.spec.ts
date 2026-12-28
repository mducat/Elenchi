import { expect, test, type APIRequestContext } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const TOLL = 'Il faut instaurer un péage';
const FREE = 'Les bus doivent être gratuits';

/** Two answers. The first has two reasons and an objection that a reply answers; the second an objection that holds. */
async function scene(request: APIRequestContext) {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const debate = await newDebate(request, ana, { language: 'fr', answers: [TOLL, FREE] });
	const [toll, free] = (await api(request, ana, 'GET', `/debates/${debate.id}/answers`)).answers.map((a: { statement_id: string }) => a.statement_id);
	const link = async (answer: string, side: string, text: string) => {
		const made = await api(request, ana, 'POST', `/debates/${debate.id}/answers/${answer}/claims`, { side, text });
		await api(request, ben, 'POST', made.inference_id ? `/inferences/${made.inference_id}/review` : `/conflicts/${made.conflict_id}/review`, { decision: 'VALIDATE' });
		return made.statement_id as string;
	};
	await link(toll, 'FOR', 'Un péage réduit les bouchons');
	await link(toll, 'FOR', 'Un péage finance les transports');
	const cost = await link(toll, 'AGAINST', 'Un péage pèse sur les ménages modestes');
	const relief = await api<{ id: string }>(request, ana, 'POST', `/debates/${debate.id}/statements`, { text: 'Un tarif social les protège', kind: 'FACT', language: 'fr' });
	const reply = await api<{ id: string }>(request, ana, 'POST', '/conflicts', { debate_id: debate.id, kind: 'REBUT', source_statement_id: relief.id, target_statement_id: cost, rationale: 'Le tarif suit les revenus' });
	await api(request, ben, 'POST', `/conflicts/${reply.id}/review`, { decision: 'VALIDATE' });
	await link(free, 'AGAINST', 'La ville n’a pas de quoi les payer');
	return debate;
}

test('the point that an answer hangs on is shown, and refuting it makes the answer fall', async ({ browser, request }) => {
	const debate = await scene(request);
	const page = await pageAs(browser, null, 'fr');
	const broken: Error[] = [];
	page.on('pageerror', (e) => broken.push(e));
	await page.goto(`/debates/${debate.id}?tab=overview`);
	await page.locator('.theses > li').filter({ has: page.getByRole('heading', { name: TOLL }) }).getByRole('link', { name: 'Ce qui la fait tenir' }).click();

	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Ce qui fait tenir chaque réponse');
	const verdict = page.locator('.verdict');
	await expect(verdict).toContainText('Elle dépend d’un seul point');
	const point = (text: string) => page.locator('.claim').filter({ hasText: text });
	await expect(page.locator('.ringed')).toHaveCount(1);
	await expect(page.locator('.ringed')).toContainText('Un tarif social les protège');
	await expect(page.locator('.ringed strong')).toHaveText(/^Réplique\s:\stient$/);
	await expect(point('ménages modestes')).toContainText(/Objection\s:\stombe/);

	// The reply opens selected: refuting it brings the objection back, the reasons stay.
	const side = page.getByRole('region', { name: 'Point choisi' });
	await expect(side).toContainText('Un tarif social les protège');
	await side.getByRole('button', { name: 'Et si on le réfutait ?' }).click();
	await expect(verdict).toContainText('La réponse tombe, même si 2 de ses raisons tiennent encore.');
	await expect(point('ménages modestes')).toContainText(/Objection\s:\stient/);
	await expect(point('tarif social')).toContainText(/Réplique\s:\sréfuté/);
	await side.getByRole('button', { name: 'Annuler cette réfutation' }).click();
	await expect(verdict).toContainText('Elle dépend d’un seul point');

	// One of its two reasons changes nothing.
	await point('bouchons').click();
	await side.getByRole('button', { name: 'Et si on le réfutait ?' }).click();
	await expect(verdict).toContainText('Cela ne change pas le sort de la réponse.');

	// The other answer starts afresh, and says what would restore it.
	await page.getByRole('navigation', { name: 'Réponse à examiner' }).getByRole('link', { name: FREE }).click();
	await expect(verdict).toContainText('Il suffirait de réfuter le point encadré en orange pour qu’elle tienne.');
	await side.getByRole('button', { name: 'Et si on le réfutait ?' }).click();
	await expect(verdict).toContainText('La réponse se relève.');
	expect(broken).toEqual([]);
	await page.goBack();
	await expect(page.getByRole('heading', { name: debate.title })).toBeVisible();
});

test('an answer nobody spoke of has nothing to examine', async ({ browser, request }) => {
	const debate = await newDebate(request, handle('ana'), { answers: ['Drivers should pay a toll'] });
	const page = await pageAs(browser, null);
	await page.goto(`/debates/${debate.id}/support`);
	await expect(page.locator('.verdict')).toContainText('Nothing reviewed speaks for this answer or against it yet.');
	await expect(page.locator('.claim')).toHaveCount(0);
});
