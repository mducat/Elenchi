import { expect, test, type APIRequestContext } from '@playwright/test';
import { spawnSync } from 'node:child_process';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

const TOLL = 'Il faut instaurer un péage';
const FREE = 'Les bus doivent être gratuits';
const JAMS = 'Un péage réduit les bouchons';
const POOR = 'Un péage pèse sur les ménages modestes';
const MORE = 'Des bus gratuits attirent des automobilistes';

async function scene(request: APIRequestContext) {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const debate = await newDebate(request, ana, { language: 'fr', answers: [TOLL, FREE] });
	const [toll, free] = (await api(request, ana, 'GET', `/debates/${debate.id}/answers`)).answers.map((a: { statement_id: string }) => a.statement_id);
	for (const [answer, side, text] of [[toll, 'FOR', JAMS], [toll, 'AGAINST', POOR], [free, 'FOR', MORE]]) {
		const made = await api(request, ana, 'POST', `/debates/${debate.id}/answers/${answer}/claims`, { side, text });
		await api(request, ben, 'POST', made.inference_id ? `/inferences/${made.inference_id}/review` : `/conflicts/${made.conflict_id}/review`, { decision: 'VALIDATE' });
	}
	return { debate, ana };
}

test('a reader finds the answer that follows from their choices, and can change them', async ({ browser, request }) => {
	const { debate, ana } = await scene(request);
	const reader = handle('lea');
	const page = await pageAs(browser, reader, 'fr');
	const broken: Error[] = [];
	page.on('pageerror', (e) => broken.push(e));
	await page.goto(`/debates/${debate.id}?tab=overview`);
	await page.getByRole('link', { name: 'Et moi, où j’en suis ?' }).click();
	const title = page.getByRole('heading', { level: 1 });
	const say = (name: string) => page.getByRole('button', { name, exact: true }).click();

	// It starts with the answer they lean towards.
	await page.getByRole('radio', { name: TOLL }).check();
	await say('Commencer');
	await expect(page.locator('.point')).toHaveText(JAMS);
	await expect(page.locator('.count')).toHaveText('Question 1, 10 au plus');
	await expect(page.getByText(ana)).toHaveCount(0);
	await say('D’accord');
	await expect(page.locator('.point')).toHaveText(MORE);
	await say('Question précédente');
	await expect(page.locator('.point')).toHaveText(JAMS);
	await say('Retour');
	await expect(page.getByRole('radio', { name: TOLL })).toBeChecked();
	await say('Commencer');
	await say('D’accord');
	await say('Pas d’accord');

	// Agreeing with an objection asks what it does, and fells nothing by itself.
	await expect(page.locator('.point')).toHaveText(POOR);
	await say('D’accord');
	await expect(title).toHaveText('Est-ce que cela change votre avis ?');
	await say('Non, c’est une limite, les deux vont ensemble');
	await expect(title).toHaveText(TOLL);
	await expect(page.getByText('C’est aussi vers là que vous penchiez au départ.')).toBeVisible();
	const answer = (text: string) => page.locator('.answer').filter({ hasText: text });
	await expect(answer(TOLL)).toContainText('Découle de vos choix, avec des limites');
	await expect(answer(FREE)).toContainText('Aucune raison que vous acceptez');
	await expect(page.locator('.mine')).toHaveCount(3);
	await expect(page.locator('.mine').first()).toContainText(ana);

	// It is kept, and any answer can change.
	await page.reload();
	await expect(title).toHaveText(TOLL);
	await page.locator('.mine').filter({ hasText: MORE }).getByRole('button', { name: 'D’accord', exact: true }).click();
	await expect(title).toHaveText('2 réponses découlent de vos choix');
	await page.locator('ul.card').getByRole('button', { name: 'Revoir ce choix' }).click();
	await say('Oui, j’écarte cette réponse');
	await expect(title).toHaveText(FREE);
	await expect(answer(TOLL)).toContainText('Vous l’avez écartée');
	expect(broken).toEqual([]);

	// Nobody else reads it, and it can be erased.
	const other = await pageAs(browser, ana, 'fr');
	await other.goto(`/debates/${debate.id}/own-view`);
	await expect(other.getByRole('button', { name: 'Commencer' })).toBeVisible();
	await say('Effacer mes réponses');
	await expect(page.getByRole('button', { name: 'Commencer' })).toBeVisible();
	await page.reload();
	await expect(page.getByRole('radio', { name: 'Je ne sais pas encore' })).toBeChecked();
});

test('a guest is told to sign in, and a debate without arguments has nothing to ask', async ({ browser, request }) => {
	const debate = await newDebate(request, handle('ana'), { answers: ['Drivers should pay a toll'] });
	const guest = await pageAs(browser, null);
	await guest.goto(`/debates/${debate.id}/own-view`);
	await expect(guest.getByText('Sign in to answer')).toBeVisible();
	await expect(guest.getByRole('button', { name: 'Start' })).toHaveCount(0);
	const page = await pageAs(browser, handle('lea'));
	await page.goto(`/debates/${debate.id}/own-view`);
	await expect(page.getByText('there is no question to ask')).toBeVisible();
});

// Agents that write one reason and one objection, said in plain words before the summary: a sentence with a figure of its own is
// left out when nobody mends it, and the one that says another thing is worded again by whoever compares them. The 2 of CO2 is no figure.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
at = lambda text: (re.search(r"- (n\\d+)(?: \\(.*?\\))?: " + text, asked) or [0, ""])[1]
if "say each again in the language" in asked: out = {"plain": {at("Les particules"): "L’air de la ville est mauvais", at("La désaffection"): "30 magasins fermeraient"}}
elif "sentences that you did not write" in asked:
    assert '"kind": "idea"' in asked and '"fault": "a figure that the text does not have: 30"' in asked
    out = {"wrong": {re.search(r'"id": "(n\\d+)"', asked)[1]: "Fermer le centre aux voitures baisserait le CO2 et la suie"}}
elif "ends now" in asked: out = {"conclusion": "Tout tient à l’air."}
elif "You are FOR" in asked: out = {"messages": [] if "Les particules" in asked else [{"action": "open", "text": "Les particules fines reculeraient sans trafic motorisé"}]}
elif "You are AGAINST" in asked: out = {"messages": [] if "La désaffection" in asked else [{"action": "open", "text": "La désaffection commerciale suivrait la piétonnisation"}]}
else: out = {"note": "Allez plus loin.", "directions": [], "done": "La désaffection" in asked}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('readers are asked in the plain words that agents wrote, with the text itself at hand', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', answers: [TOLL] });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE);
	expect(said).toContain('phrase écartée (un chiffre absent du texte) : 30 magasins fermeraient');
	expect(said).toContain('1 idée sur 2 en mots simples, dont 1 corrigée à la relecture, 1 sans phrase courte');

	await page.goto(`/debates/${d.id}/own-view`);
	await page.getByRole('button', { name: 'Commencer' }).click();
	await expect(page.locator('.point')).toHaveText('Fermer le centre aux voitures baisserait le CO2 et la suie');
	await expect(page.getByText(d.question)).toBeVisible(); // the sentences count on it
	await page.getByText('Le texte d’origine').click();
	await expect(page.getByText('Les particules fines reculeraient sans trafic motorisé')).toBeVisible();
	await page.getByRole('button', { name: 'D’accord', exact: true }).click();
	await expect(page.locator('.point')).toHaveText('La désaffection commerciale suivrait la piétonnisation');
	await expect(page.getByText('Le texte d’origine')).toHaveCount(0);
});

// Texts that their author knows by hearsay, and what a look online made of them.
const HEARSAY = `import sys, json; sys.path.insert(0, "scripts"); import plain
texts = ["À ma connaissance, la Norvège limite les cabinets sans crise", "À ma connaissance, la Suède a construit des bornes", "À ma connaissance, la ville a gagné des bus",
  "Un chèque aide les ménages, sans garantir que la hausse soit acceptée", "À ma connaissance, Gand a moins de voitures"]
claims = [{"id": f"i{n}", "text": t, "supports": {"id": "a", "text": "Oui"}} for n, t in enumerate(texts)]
check = lambda n, verdict: {"claim": {"id": f"i{n}", "text": texts[n]}, "fact": f"Fact {n}", "verdict": verdict, "finding": f"Finding {n}"}
kept, prompts = [], []
class Elenchi:
    def call(self, method, path, body=None):
        kept.extend(b["text"] for b in body or [])
        return 200, claims
class Agent:
    def answer(self, prompt, system):
        prompts.append(prompt)
        if len(prompts) > 1: return {"wrong": {"n3": "La ville semble avoir gagné des bus"}}
        return {"plain": {"n1": "La Norvège limite les cabinets sans crise", "n2": "La Suède a construit des bornes", "n3": "La ville a gagné des bus", "n4": "Un chèque aide les ménages", "n5": "Gand aurait moins de voitures"}}
plain.write(Elenchi(), Agent(), {"language": "fr", "question": "Faut-il le faire ?"}, [check(0, "NOT_FOUND"), check(1, "CONFIRMED"), check(2, "PARTLY")])
sys.stderr.write(json.dumps({"kept": kept, "prompts": prompts}))
`;

test('a sentence in plain words is never more certain than its text', () => {
	const { stdout, stderr } = spawnSync('python3', ['-c', HEARSAY], { cwd: '..', encoding: 'utf8' });
	const { kept, prompts } = JSON.parse(stderr);
	expect(kept).toEqual(['La Suède a construit des bornes', 'La ville semble avoir gagné des bus', 'Un chèque aide les ménages', 'Gand aurait moins de voitures']);
	expect(stdout).toContain('phrase écartée (plus sûre que le texte) : La Norvège limite les cabinets sans crise');
	for (const p of prompts) {
		expect(p).toContain('nobody could confirm as it is said:\n- Fact 0\n- Fact 2 (only a part was found: Finding 2)\n');
		expect(p).not.toContain('Fact 1');
	}
	expect(prompts[1].match(/"lost": "[^"]*"/g)).toEqual(['"lost": "À ma connaissance"', '"lost": "À ma connaissance"', '"lost": "sans garantir"']);
});
