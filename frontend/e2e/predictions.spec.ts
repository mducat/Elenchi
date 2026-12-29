import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { verdictOf } from '../src/lib/verdicts';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

const day = (days: number) => new Date(Date.now() + days * 864e5).toISOString().slice(0, 10);

test('the browser gives the verdicts of the server', () => {
	// Those of TestVerdicts, in predictions_test.go.
	const at = (low: number | undefined, high: number | undefined, margin: number, ...values: number[]) => verdictOf({ low, high }, margin, values);
	expect([at(100, undefined, 5, 120), at(100, undefined, 5, 80), at(100, undefined, 5, 95), at(100, undefined, 0, 100), at(undefined, 100, 0, 100.1)]).toEqual(['HELD', 'MISSED', 'TOO_CLOSE', 'HELD', 'MISSED']);
	expect([at(10, 20, 1, 15), at(10, 20, 1, 20.5), at(10, 20, 1, 25)]).toEqual(['HELD', 'TOO_CLOSE', 'MISSED']);
	expect([at(100, undefined, 5, 120, 80), at(100, undefined, 5, 120, 102), at(100, undefined, 5, 120, 130)]).toEqual(['AMBIGUOUS', 'AMBIGUOUS', 'HELD']);
});

test('two sides expect opposite figures, the measure is discussed, then sealed', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const debate = await newDebate(request, ana, { language: 'fr' });
	const page = await pageAs(browser, ana, 'fr');
	const broken: Error[] = [];
	page.on('pageerror', (e) => broken.push(e));
	await page.goto(`/debates/${debate.id}`);
	await page.locator('.tools .more').click();
	await page.getByRole('menuitem', { name: /Ce que chaque camp prédit/ }).click();
	await page.getByRole('button', { name: 'Écrire une prédiction' }).click();
	await page.getByLabel('Quel chiffre va-t-on regarder ?').fill('Logements rénovés en 2027');
	await page.getByLabel('Unité').fill('logements');
	await page.getByLabel('Quand pourra-t-on le lire ?').fill(day(300));
	await page.getByLabel('Qu’est-ce qui annulerait la prédiction ?').fill('L’aide est supprimée');
	await page.getByRole('button', { name: 'Ajouter la prédiction' }).click();
	const card = page.getByRole('region', { name: 'Logements rénovés en 2027' });
	await expect(card).toContainText('Ajoutez la page où lire le chiffre.');
	await card.getByRole('button', { name: 'Ajouter le chiffre d’un camp' }).click();
	await card.getByLabel('Camp', { exact: true }).fill('Aider');
	await card.getByLabel('Au moins').fill('150000');
	await card.getByLabel('Pourquoi ce chiffre ?').fill('Le reste à payer baisse');
	await card.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(card).toContainText(/Aider\s: au moins 150\s000\slogements/);

	const other = await pageAs(browser, ben, 'fr');
	await other.goto(`/debates/${debate.id}/predictions`);
	const his = other.getByRole('region', { name: 'Logements rénovés en 2027' });
	await his.getByRole('button', { name: 'Ajouter le chiffre d’un camp' }).click();
	await his.getByLabel('Camp', { exact: true }).fill('Obliger');
	await his.getByLabel('Au plus').fill('90000');
	await his.getByLabel('Pourquoi ce chiffre ?').fill('Sans obligation, rien ne bouge');
	await his.getByRole('button', { name: 'Enregistrer' }).click();
	await his.getByRole('button', { name: 'Faire une remarque' }).click();
	await his.getByLabel('Faire une remarque').fill('Les petits travaux comptent aussi');
	await his.getByRole('button', { name: 'Envoyer' }).click();
	await expect(his.getByRole('button', { name: 'Modifier', exact: true })).toHaveCount(0);

	// A figure tried shows who would be right.
	await card.getByRole('slider').fill('160000');
	const sides = card.getByRole('list', { name: 'Ce que chaque camp attend' }).getByRole('listitem');
	await expect(sides.filter({ hasText: 'Aider' })).toContainText('Aurait raison');
	await expect(sides.filter({ hasText: 'Obliger' })).toContainText('Aurait tort');

	await card.getByRole('button', { name: 'Répondre' }).click();
	await card.getByLabel('Votre réponse').fill('Non, seulement les rénovations complètes');
	await card.getByRole('button', { name: 'Envoyer' }).click();
	await card.getByRole('button', { name: 'Modifier', exact: true }).click();
	await page.getByLabel('Sur quelle page ?').fill('https://www.anah.gouv.fr/chiffres');
	await page.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(card).toContainText('certains camps doivent redonner leur chiffre');
	await his.getByRole('button', { name: 'Modifier ce chiffre' }).click();
	await his.getByRole('button', { name: 'Enregistrer' }).click();
	await card.getByRole('button', { name: 'Sceller la prédiction' }).click();
	await expect(his).toContainText('À vérifier le');
	await expect(his.getByRole('button')).toHaveCount(0); // nothing changes any more

	// Whoever runs the debate can have the page opened when the date comes.
	const opens = card.getByLabel('Ouvrir la page à cette date et me prévenir');
	await expect(opens).not.toBeChecked();
	await opens.check();
	const seen = page.waitForResponse('**/api/v1/**/predictions');
	await page.reload();
	await expect(opens).toBeChecked();
	const json = await (await seen).json();
	json.predictions[0].page = { read_at: new Date().toISOString(), url: 'https://www.anah.gouv.fr/chiffres', passage: 'En 2027, 84 000 logements ont été rénovés.' };
	await page.route('**/api/v1/**/predictions', (route) => route.fulfill({ json })); // as if the worker had opened it
	await page.reload();
	await expect(card).toContainText('84 000 logements ont été rénovés.');
	await expect(card).toContainText('Vérifiez que c’est le bon chiffre');
	await page.unrouteAll();
	await page.goto(`/debates/${debate.id}`);
	await expect(page.getByRole('link', { name: 'Logements rénovés en 2027' })).toBeVisible();
	expect(broken).toEqual([]);
});

test('a figure known already shows who had been right', async ({ browser, request }) => {
	const [ana, zoe] = [handle('ana'), handle('zoe')];
	const debate = await newDebate(request, ana);
	const page = await pageAs(browser, ana);
	await page.goto(`/debates/${debate.id}/predictions`);
	await page.getByRole('button', { name: 'Write a prediction' }).click();
	await page.getByLabel('Which figure will we look at?').fill('Loans signed in 2013');
	await page.getByLabel('This figure is known already').check();
	await page.getByLabel('When did it become known?').fill('2014-01-31');
	await page.getByLabel('On which page?').fill('https://www.gov.uk/statistics');
	await page.getByLabel('What would cancel the prediction?').fill('The loan is stopped');
	await page.getByRole('button', { name: 'Add the prediction' }).click();
	const card = page.getByRole('region', { name: 'Loans signed in 2013' });
	await card.getByRole('button', { name: 'Add the figure of a side' }).click();
	await card.getByLabel('Who had said so?').fill('The minister');
	await card.getByLabel('At least').fill('10000');
	await card.getByLabel('Why this figure?').fill('It pays for itself');
	await card.getByLabel('Published on').fill('2013-03-14');
	await card.getByLabel('Page where it was published').fill('https://www.gov.uk/speech');
	await card.getByRole('button', { name: 'Save' }).click();
	await card.getByRole('button', { name: 'Seal the prediction' }).click();
	await card.getByRole('button', { name: 'Give the result' }).click();
	await card.getByLabel('Figure read').fill('1612');
	await card.getByRole('button', { name: 'Add another way to count' }).click();
	await card.getByLabel('What is counted').first().fill('signed');
	await card.getByLabel('Figure read').nth(1).fill('626');
	await card.getByLabel('What is counted').nth(1).fill('finished');
	await card.getByRole('button', { name: 'Save' }).click();
	await expect(card.getByRole('list', { name: 'What each side expects' })).toContainText('Was wrong');

	const visitor = await pageAs(browser, zoe);
	await visitor.goto(`/debates/${debate.id}/predictions`);
	await visitor.getByRole('button', { name: 'Contest the result' }).click();
	await visitor.getByLabel('Contest the result').fill('That page counts flats twice');
	await visitor.getByRole('button', { name: 'Submit' }).click();
	await expect(card).toContainText('That page counts flats twice');
	await expect(card.getByRole('button', { name: 'Confirm the result' })).toHaveCount(0); // the others have some days to contest

	// Alone, there is nobody to wait for.
	const mine = await newDebate(request, ana);
	const path = `/debates/${mine.id}/predictions`;
	const { predictions: [{ id }] } = await api(request, ana, 'POST', path, { past: true, measure: 'Loans signed', unit: 'loans', margin: 0, due: '2014-01-31', url: 'https://www.gov.uk/statistics', void_if: 'It stops' });
	await api(request, ana, 'POST', `${path}/${id}/forecasts`, { side: 'The minister', low: 10000, why: 'It pays for itself', said_on: '2013-03-14', said_url: 'https://www.gov.uk/speech' });
	await api(request, ana, 'POST', `${path}/${id}/seal`);
	await api(request, ana, 'POST', `${path}/${id}/result`, { outcome: 'READ', readings: [{ value: 626 }], url: 'https://www.gov.uk/statistics' });
	await page.goto(path);
	const own = page.getByRole('region', { name: 'Loans signed' });
	await own.getByRole('button', { name: 'Confirm the result' }).click();
	await own.getByRole('button', { name: 'Confirm the result' }).click();
	await own.getByRole('button', { name: 'Explain the mistake' }).click();
	await own.getByLabel('Explain the mistake').fill('Nobody had tried it on households');
	await own.getByRole('button', { name: 'Submit' }).click();
	await expect(own).toContainText('Said afterwards');
	await expect(own).toContainText('Over');
});

// Stands for Claude Code in a debate between two camps. The moderator first names a figure whose date is over, then a good one.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
camp = re.search("You speak for the camp “(.*?)”", asked)
turn = len(re.findall("Raison ", asked))
named = {"measure": "Logements rénovés en France en 2030", "unit": "logements", "start": None, "due": "2031-06-30", "fact": "s9", "margin": 1000, "void_if": "On les compte autrement"}
if "First decide whether" in asked: out = {"suits": False, "why": "Trop de chiffres manquent."}
elif "starts between several camps" in asked: out = {"note": "Qui paiera ?", "directions": ["Le prix"], "issues": ["Les travaux coûtent trop"],
  "camps": [{"name": "Aider", "text": "Il faut aider plus"}, {"name": "Obliger", "text": "Il faut obliger à rénover"}]}
elif "ends now" in asked: out = {"conclusion": "Tout tient au prix."}
elif camp:
    out = {"messages": [{"action": "open", "text": f"Raison {turn} du camp {camp[1]}"}]}
    if '"forecast"' in asked: out["forecast"] = {"low": 150000, "high": None, "why": "Le reste à payer baisse."} if camp[1] == "Aider" else {"low": None, "high": 90000, "why": "Sans obligation, peu de gens rénovent."}
else: out = {"note": "Allez plus loin.", "directions": [], "prediction": named if turn > 7 else named | {"due": "2020-01-01"}, "done": False}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('the agents of a debate name a figure and say what they expect of it', async ({ browser, request }) => {
	const ana = handle('ana');
	const debate = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${debate.id}`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE);
	expect(said).toContain('Échange terminé');
	expect(said).toContain('prédiction : Logements rénovés en France en 2030, le 2031-06-30 (page à trouver)');
	expect(said.match(/s’attend à/g)).toHaveLength(2); // each says it once
	const log = readFileSync(said.match(/Journal : (.*)/)![1], 'utf8');
	expect(log).toContain('One figure will show later who saw right: “Logements rénovés en France en 2030” (logements)');

	await page.goto(`/debates/${debate.id}/predictions`);
	const card = page.getByRole('region', { name: 'Logements rénovés en France en 2030' });
	await expect(card).toContainText(/Aider\s: au moins 150\s000/);
	await expect(card).toContainText(/Obliger\s: au plus 90\s000/);
	await expect(card).toContainText('Ajoutez la page où lire le chiffre.'); // a person does, then seals it
	await expect(card.getByRole('button', { name: 'Sceller la prédiction' })).toHaveCount(0);
});
