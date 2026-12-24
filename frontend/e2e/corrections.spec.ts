import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const THESIS = 'Il faut fermer le centre aux voitures';
const AIR = 'La pollution dépasse les seuils';
const BUSES = 'Les bus sont assez nombreux';
const DELIVERIES = 'Les livraisons deviendraient impossibles';

/** Cleo's thesis, with an argument of two reasons and an objection by Ana. */
async function scene(request: APIRequestContext) {
	const [ana, ben, cleo] = [handle('ana'), handle('ben'), handle('cleo')];
	const debate = await newDebate(request, cleo, { language: 'fr' });
	const say = async (who: string, text: string, kind = 'FACT') =>
		(await api<{ id: string }>(request, who, 'POST', `/debates/${debate.id}/statements`, { text, kind, language: 'fr' })).id;
	const thesis = await say(cleo, THESIS, 'NORM');
	const [air, buses, deliveries] = [await say(ana, AIR), await say(ana, BUSES), await say(ana, DELIVERIES)];
	const argument = (await api<{ id: string }>(request, ana, 'POST', `/debates/${debate.id}/inferences`, { scheme: 'practical_reasoning', premise_ids: [air, buses], conclusion_id: thesis })).id;
	const objection = (await api<{ id: string }>(request, ana, 'POST', '/conflicts', { debate_id: debate.id, kind: 'REBUT', source_statement_id: deliveries, target_statement_id: thesis, rationale: 'Les commerces du centre fermeraient' })).id;
	return { ana, ben, cleo, debate, thesis, air, buses, deliveries, argument, objection };
}
const card = (page: Page, text: string) => page.locator('.queue .card').filter({ hasText: text });
const facts = (page: Page) => page.locator('.facts');
const aside = (page: Page) => page.locator('details').filter({ hasText: 'Écartés et retirés' });

test('a refusal says why, and somebody else gives a second opinion', async ({ browser, request }) => {
	const s = await scene(request);
	const review = `/debates/${s.debate.id}?tab=review`;
	const ben = await pageAs(browser, s.ben, 'fr');
	await ben.goto(review);
	await expect(card(ben, DELIVERIES)).toContainText('Raison de l’objection : Les commerces du centre fermeraient');
	await card(ben, AIR).getByRole('button', { name: 'Mal formé' }).click();
	const why = ben.getByRole('textbox', { name: 'Qu’est-ce qui ne va pas ?' });
	await expect(why).toBeFocused();
	await why.fill('Non.'); // too short to help its author
	await ben.getByRole('button', { name: 'Refuser', exact: true }).click();
	await expect(card(ben, AIR)).toBeVisible();
	await why.fill('La pollution ne dit rien du nombre de bus');
	await ben.getByRole('button', { name: 'Refuser', exact: true }).click();
	await expect(card(ben, AIR)).toHaveCount(0);

	// Its author is told why, and answers.
	const ana = await pageAs(browser, s.ana, 'fr');
	await ana.goto('/');
	await ana.getByRole('button', { name: /Notifications/ }).click();
	const told = ana.getByRole('link', { name: new RegExp(`${s.ben} a refusé votre proposition`) });
	await expect(told).toContainText('La pollution ne dit rien du nombre de bus');
	await told.click();
	await expect(aside(ana)).toContainText(`Argument refusé pour « ${THESIS} »`);
	await expect(aside(ana)).toContainText(`Refus de ${s.ben}`);
	await aside(ana).getByRole('button', { name: 'Demander un autre avis' }).click();
	await aside(ana).getByRole('textbox').fill('Chaque raison répond à une crainte');
	await aside(ana).getByRole('button', { name: 'Demander un autre avis' }).click();
	await expect(aside(ana)).toHaveCount(0); // back among the arguments
	await expect(ana.locator('.next', { hasText: AIR })).toBeVisible();

	// Neither its author nor who refused it decides.
	await ana.goto(review);
	await expect(card(ana, AIR)).toContainText('C’est votre proposition');
	await ben.goto(review);
	await expect(card(ben, AIR)).toContainText('Vous l’avez refusée');
	await expect(card(ben, AIR).getByRole('button')).toHaveCount(0);
	const cleo = await pageAs(browser, s.cleo, 'fr');
	await cleo.goto(`/debates/${s.debate.id}/focus`);
	await cleo.getByRole('button', { name: 'Je ne sais pas' }).click(); // the objection comes first
	await expect(cleo.locator('.card')).toContainText('Réponse de l’auteur : Chaque raison répond à une crainte');
	await cleo.getByRole('button', { name: 'Non', exact: true }).click();
	await cleo.getByRole('textbox', { name: 'Qu’est-ce qui ne va pas ?' }).fill('Le lien entre les deux reste à dire');
	await cleo.getByRole('button', { name: 'Refuser', exact: true }).click();
	await expect(cleo.getByRole('heading', { name: 'Étape refusée' })).toBeVisible();

	// Refused twice, its words have to change first.
	await ana.goto(`/debates/${s.debate.id}?tab=arguments&aside=${s.argument}`);
	await expect(aside(ana)).toContainText('Deux personnes l’ont refusé');
	await expect(aside(ana).getByRole('button', { name: 'Demander un autre avis' })).toHaveCount(0);
	await aside(ana).getByRole('link', { name: BUSES }).click();
	await ana.getByRole('button', { name: 'Modifier' }).click();
	await ana.getByRole('textbox', { name: 'Reformuler cette affirmation' }).fill('Les bus peuvent transporter tout le monde');
	await ana.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(ana.getByRole('heading', { name: 'Les bus peuvent transporter tout le monde' })).toBeVisible();
	await ana.goto(`/debates/${s.debate.id}?tab=arguments&aside=${s.argument}`);
	await expect(aside(ana).getByRole('button', { name: 'Demander un autre avis' })).toBeVisible();
});

test('a claim is reworded while others read it', async ({ browser, request }) => {
	const s = await scene(request);
	await api(request, s.ben, 'POST', `/inferences/${s.argument}/review`, { decision: 'VALIDATE' });
	const reading = `/debates/${s.debate.id}?tab=arguments&point=${s.air}`;
	const ben = await pageAs(browser, s.ben, 'fr');
	await ben.goto(reading);
	await expect(ben.locator('.now')).toContainText(AIR);
	await expect(facts(ben).getByRole('button', { name: /Modifier|Retirer/ })).toHaveCount(0); // not theirs
	await facts(ben).getByRole('button', { name: 'Répondre' }).click();
	await ben.locator('#contrib-text').fill('Un mot que je n’ai pas fini d’écr');

	const ana = await pageAs(browser, s.ana, 'fr');
	await ana.goto(reading);
	await facts(ana).getByRole('button', { name: 'Modifier' }).click();
	const words = ana.getByRole('textbox', { name: 'Reformuler cette affirmation' });
	await expect(words).toHaveValue(AIR);
	await expect(ana.getByRole('button', { name: 'Enregistrer' })).toBeDisabled();
	await words.fill('La pollution dépasse les seuils chaque hiver');
	await ana.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(ana.getByRole('status').filter({ hasText: 'Reformulé.' })).toBeVisible();
	await expect(ana.locator('.now')).toContainText('chaque hiver');
	await expect(facts(ana)).toContainText('reformulé depuis sa relecture', { ignoreCase: true });

	// Who was answering it stays there, with what they wrote.
	await expect(ben.locator('.now')).toContainText('chaque hiver');
	await expect(ben.locator('#contrib-text')).toHaveValue('Un mot que je n’ai pas fini d’écr');

	// It still counts, and can be checked again.
	await ben.goto(`/debates/${s.debate.id}?tab=review`);
	await expect(ben.getByRole('heading', { name: 'À revérifier' })).toBeVisible();
	await card(ben, 'chaque hiver').getByRole('button', { name: 'Bien formé' }).click();
	await expect(ben.getByRole('heading', { name: 'À revérifier' })).toHaveCount(0);
	await ana.reload();
	await expect(facts(ana)).toBeVisible();
	await expect(facts(ana)).not.toContainText('reformulé', { ignoreCase: true });

	// A link made before still opens it.
	await ben.goto(reading);
	await expect(ben.locator('.now')).toContainText('chaque hiver');
	await ben.getByRole('link', { name: 'Sources et historique' }).click();
	await expect(ben.locator('.versions li')).toHaveText([new RegExp(`v1 ${AIR} `), /v2 .*chaque hiver .*Reformulation/]);
	await expect(ben.getByRole('button', { name: 'Modifier' })).toHaveCount(0);
});

test('what one said is withdrawn, and put back', async ({ browser, request }) => {
	const s = await scene(request);
	const page = await pageAs(browser, s.ana, 'fr');
	const open = (point: string) => page.goto(`/debates/${s.debate.id}?tab=arguments&point=${point}`);

	// The argument alone: its reasons stay, linked to nothing.
	await open(s.air);
	await facts(page).getByRole('button', { name: 'Retirer' }).click();
	await expect(page.getByText(`Ses 2 affirmations restent dans le débat, mais n’appuient plus « ${THESIS} ».`)).toBeVisible();
	await page.getByRole('button', { name: 'Retirer seulement l’argument' }).click();
	await expect(page.locator('.now')).toContainText(THESIS);
	await expect(page.locator('.next', { hasText: AIR })).toHaveCount(0);
	await expect(page.getByRole('treeitem', { name: new RegExp(AIR) })).toBeVisible();
	await page.locator('.told').getByRole('button', { name: 'Remettre' }).click();
	await expect(page.locator('.now')).toContainText(AIR);
	await expect(aside(page)).toHaveCount(0);

	// A claim leaves with its objection, and comes back with it from the list.
	await open(s.deliveries);
	await expect(page.locator('.left')).toContainText('Raison de l’objection : Les commerces du centre fermeraient');
	await facts(page).getByRole('button', { name: 'Retirer' }).click();
	await page.getByRole('button', { name: 'Retirer l’affirmation' }).click();
	await expect(page.locator('.told')).toContainText('Retiré du débat.');
	await expect(page.getByRole('treeitem', { name: new RegExp(DELIVERIES) })).toHaveCount(0);
	await aside(page).locator('summary').click();
	await expect(aside(page)).toContainText('Affirmation retirée par son auteur');

	// Others see it there, and what a link to it means.
	const ben = await pageAs(browser, s.ben, 'fr');
	await ben.goto(`/debates/${s.debate.id}?tab=arguments&point=${s.deliveries}`);
	await expect(ben.locator('.told')).toContainText('Ce point n’est plus parmi les arguments');
	await aside(ben).locator('summary').click();
	await expect(aside(ben)).toContainText(DELIVERIES);
	await expect(aside(ben).getByRole('button')).toHaveCount(0);
	await aside(ben).getByRole('link', { name: DELIVERIES }).click();
	await expect(ben.getByRole('note')).toContainText('elle ne compte plus dans le débat');
	await expect(ben.getByRole('link', { name: 'Répondre' })).toHaveCount(0);

	await aside(page).getByRole('button', { name: 'Remettre' }).click();
	await expect(page.locator('.next', { hasText: DELIVERIES })).toBeVisible();
	await expect(aside(page)).toHaveCount(0);
});

test('a claim that others rest on stays', async ({ browser, request }) => {
	const s = await scene(request);
	const page = await pageAs(browser, s.cleo, 'fr');
	await page.goto(`/debates/${s.debate.id}?tab=arguments&point=${s.thesis}`);
	await facts(page).getByRole('button', { name: 'Retirer' }).click();
	await expect(page.getByRole('button', { name: /Retirer seulement/ })).toHaveCount(0);
	await page.getByRole('button', { name: 'Retirer l’affirmation' }).click();
	await expect(page.locator('.task').getByRole('alert')).toContainText('D’autres font aussi cette affirmation ou s’appuient dessus');
	await page.getByRole('button', { name: 'Annuler' }).click();
	await expect(page.locator('.now')).toContainText(THESIS);
});
