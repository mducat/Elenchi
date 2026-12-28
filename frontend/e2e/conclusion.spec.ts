import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const CLOSE = 'Il faut fermer le centre aux voitures';
const AIR = 'La pollution dépasse les seuils';
const SHOPS = 'Les commerces du centre fermeraient';
const BUSES = 'Les bus sont assez nombreux';

/** Ana's debate on one answer: an argument that Ben reviewed, and Ben's objection that nobody did. */
async function scene(request: APIRequestContext) {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const { id, title } = await newDebate(request, ana, { language: 'fr', answers: [CLOSE] });
	const say = async (who: string, text: string) =>
		(await api<{ id: string }>(request, who, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' })).id;
	const thesis = (await api<{ answers: { statement_id: string }[] }>(request, ana, 'GET', `/debates/${id}/answers`)).answers[0].statement_id;
	const [air, shops] = [await say(ana, AIR), await say(ben, SHOPS)];
	const argument = await api<{ id: string }>(request, ana, 'POST', `/debates/${id}/inferences`, { scheme: 'consequences', premise_ids: [air], conclusion_id: thesis });
	await api(request, ben, 'POST', `/inferences/${argument.id}/review`, { decision: 'VALIDATE' });
	const objection = await api<{ id: string }>(request, ben, 'POST', '/conflicts', { debate_id: id, kind: 'REBUT', source_statement_id: shops, target_statement_id: thesis, rationale: 'Leurs clients viennent en voiture' });
	return { ana, ben, id, title, base: `/debates/${id}`, say, thesis, air, objection: objection.id };
}
const part = (page: Page, name: string) => page.locator('article section').filter({ has: page.getByRole('heading', { name, exact: true }) });
/** What the article says it is: a draft, or the synthesis of a day. */
const kind = (page: Page) => page.locator('article .kicker');
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const link = (page: Page, name: string) => page.getByRole('link', { name, exact: true });

test('a debate is concluded on its synthesis, then only read, and reopened when something is new', async ({ browser, request }) => {
	const s = await scene(request);
	const ben = await pageAs(browser, s.ben, 'fr');
	await ben.goto(`${s.base}?tab=discussion&write=1`);
	await ben.locator('#contrib-text').fill('Je n’ai pas fini ma phrase');

	// The draft says where the debate is, and what is better done before concluding.
	const ana = await pageAs(browser, s.ana, 'fr');
	await ana.goto(`${s.base}?tab=overview`);
	await link(ana, 'Lire la synthèse provisoire').click();
	await expect(part(ana, 'La réponse proposée')).toContainText(`${CLOSE}. Tient, mais 1 objection n’a pas été relue.`);
	await expect(part(ana, 'Ce qui est admis')).toContainText(AIR);
	await expect(part(ana, 'Ce qui reste disputé')).toContainText('Rien.');
	await expect(part(ana, 'Ce qui manque')).toContainText('1 affirmation pas encore relue');
	await button(ana, 'Conclure le débat').click();
	await expect(ana.getByText('1 proposition attend une relecture : elle ne compte pas.')).toBeVisible();

	// Somebody reviews it meanwhile: the draft follows, and the debate is concluded on what is read.
	await api(request, s.ana, 'POST', `/conflicts/${s.objection}/review`, { decision: 'VALIDATE' });
	await expect(part(ana, 'La réponse proposée')).toContainText('Ne tient pas : 1 objection est restée sans réponse.');
	await expect(part(ana, 'L’objection sans réponse')).toContainText(SHOPS);
	await expect(part(ana, 'Ce qui est admis')).not.toContainText(SHOPS);
	await expect(ana.getByText('attend une relecture')).toHaveCount(0);
	await button(ana, 'Conclure').click();
	await expect(kind(ana)).toHaveText(/^Synthèse du \d/);
	await expect(ana.getByText(`Débat conclu par ${s.ana}.`)).toBeVisible();
	await expect(button(ana, 'Rouvrir le débat')).toBeVisible();

	// Ben sees it without reloading: nothing else to write with is left, on any tab.
	await expect(link(ben, 'Lire la synthèse')).toBeVisible();
	await expect(ben.getByText('Ce débat est conclu : on n’y ajoute plus rien.')).toBeVisible();
	await expect(ben.locator('#contrib-text')).toHaveValue('Je n’ai pas fini ma phrase'); // to be kept
	const writing = /^(Contribuer|Publier|Répondre|Donnez votre avis|Proposer|Relier|Ajouter|Retirer|Reformuler|Contester|Bien formé|Mal formé|Pertinent|Terminer|Reconnaître|Lancer une recherche|Construire)/;
	for (const tab of ['Vue d’ensemble', 'Arguments', 'Discussion', 'Questions ouvertes', 'À relire', 'Analyse']) {
		await ben.getByRole('tab', { name: tab }).click();
		await expect(ben.getByRole('tab', { name: tab })).toHaveAttribute('aria-selected', 'true');
		await expect(ben.getByRole('button', { name: writing })).toHaveCount(0);
	}
	await ben.goto(`/statements/${s.air}`);
	await expect(ben.getByText('Ce débat est conclu : rouvrez-le pour y ajouter quelque chose.')).toBeVisible();
	await expect(ben.getByRole('button', { name: writing })).toHaveCount(0);
	await expect(button(ben, 'J’accepte')).toBeEnabled(); // what one makes of it stays one's own

	// The people who took part are told; the list of debates leads to the synthesis.
	await ben.goto('/');
	await expect(ben.getByRole('region', { name: 'Débats conclus' }).getByRole('link', { name: new RegExp(`^${s.title}`) })).toHaveAttribute('href', `${s.base}/synthesis`);
	await ben.getByRole('button', { name: /Notifications/ }).click();
	await ben.getByRole('link', { name: new RegExp(`${s.ana} a conclu un débat`) }).click();
	await expect(kind(ben)).toHaveText(/^Synthèse du \d/);

	// Something new: anybody who takes part reopens it, and says what.
	await ben.goto(`${s.base}?tab=discussion`);
	await link(ben, 'Rouvrir le débat').click();
	const why = ben.getByRole('textbox', { name: 'Qu’y a-t-il de nouveau ?' });
	await expect(why).toBeFocused();
	await why.fill('Rien'); // too short to help the others
	await button(ben, 'Rouvrir le débat').click();
	await expect(why).toBeVisible();
	await why.fill('La ville a compté les bus');
	await button(ben, 'Rouvrir le débat').click();
	await expect(ben.getByLabel('Votre message')).toBeEnabled();

	// The debate goes on; the synthesis of that day keeps its words and its date.
	await api(request, s.ana, 'POST', `/statements/${s.air}/revisions`, { text: 'La pollution dépasse les seuils européens', reason: 'plus précis' });
	const guest = await pageAs(browser, null, 'fr');
	await guest.goto(`${s.base}/synthesis`);
	await expect(kind(guest)).toHaveText('Synthèse provisoire');
	await expect(part(guest, 'Ce qui est admis')).toContainText('La pollution dépasse les seuils européens.');
	await expect(guest.getByText(`puis rouvert par ${s.ben} : « La ville a compté les bus »`)).toBeVisible();
	await link(guest, 'Lire la synthèse de ce jour-là').click();
	await expect(kind(guest)).toHaveText(/^Synthèse du \d/);
	await expect(part(guest, 'Ce qui est admis')).toContainText(`${AIR}.`);
	await expect(guest.getByRole('button', { name: /Conclure|Rouvrir/ })).toHaveCount(0);
	await link(guest, 'Lire la dernière synthèse').click();
	await expect(kind(guest)).toHaveText('Synthèse provisoire');
});

test('a synthesis tells an exchange in short, then in full', async ({ browser, request }) => {
	const s = await scene(request);
	await api(request, s.ana, 'POST', `/conflicts/${s.objection}/review`, { decision: 'VALIDATE' });
	const buses = await s.say(s.ana, BUSES);
	const statements = await api<{ id: string; text: string }[]>(request, s.ana, 'GET', `/debates/${s.id}/statements`);
	const shops = statements.find((x) => x.text === SHOPS)!.id;
	const reply = await api<{ id: string }>(request, s.ana, 'POST', '/conflicts', { debate_id: s.id, kind: 'REBUT', source_statement_id: buses, target_statement_id: shops, rationale: 'Leurs clients peuvent venir en bus' });
	await api(request, s.ben, 'POST', `/conflicts/${reply.id}/review`, { decision: 'VALIDATE' });
	await api(request, s.ben, 'POST', `/statements/${buses}/sources`, { role: 'SUPPORTS', source: { source_type: 'INSTITUTIONAL_DOCUMENT', title: 'Le plan des bus', uri: 'https://example.org/bus' } });

	const page = await pageAs(browser, null, 'fr');
	await page.goto(`${s.base}/synthesis`);
	await expect(part(page, 'La réponse proposée')).toContainText('Tient : les objections ont reçu une réponse.');
	const disputed = part(page, 'Ce qui reste disputé');
	await expect(disputed).toContainText(`Contre ${SHOPS}.`);
	await expect(disputed).toContainText(BUSES);
	await expect(disputed.getByRole('link', { name: '1' })).toHaveAttribute('href', '#s-1');
	await expect(part(page, 'Sources').getByRole('link', { name: 'Le plan des bus' })).toHaveAttribute('href', 'https://example.org/bus');

	// The questions left open are folded, under the claim they are about.
	const missing = part(page, 'Ce qui manque');
	await missing.locator('summary').filter({ hasText: 'sans réponse' }).click();
	await expect(missing.locator('details[open] li').first()).toBeVisible();
});
