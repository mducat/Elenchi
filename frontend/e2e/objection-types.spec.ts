import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

test('whoever objects says what it does, its target sees a mere nuance in it, and somebody else decides', async ({ browser, request }) => {
	const [ana, ben, cam] = [handle('ana'), handle('ben'), handle('cam')];
	const d = await newDebate(request, ana, { language: 'fr' });
	const claim = (who: string, text: string) => api<{ id: string }>(request, who, 'POST', `/debates/${d.id}/statements`, { text, kind: 'FACT', language: 'fr' });
	const [answer, reason, ring] = [await claim(ana, 'Il faut fermer le centre aux voitures'), await claim(ana, 'L’air du centre serait plus sain'), await claim(ben, 'Pas près du périphérique')];
	const made = await api<{ id: string }>(request, ana, 'POST', `/debates/${d.id}/inferences`, { scheme: 'practical_reasoning', premise_ids: [reason.id], conclusion_id: answer.id });
	await api(request, ben, 'POST', `/inferences/${made.id}/review`, { decision: 'VALIDATE' });
	const objection = await api<{ id: string }>(request, ben, 'POST', '/conflicts', { debate_id: d.id, kind: 'REBUT', source_statement_id: ring.id, target_statement_id: reason.id, rationale: 'La circulation y reste forte' });
	await api(request, cam, 'POST', `/conflicts/${objection.id}/review`, { decision: 'VALIDATE' });

	const at = async (who: string) => {
		const page = await pageAs(browser, who, 'fr');
		await page.goto(`/debates/${d.id}?tab=arguments&point=${ring.id}`);
		return { page, reading: page.getByRole('region', { name: 'Pas à pas' }).or(page.locator('section.reading')).first() };
	};
	const b = await at(ben);
	await expect(b.reading).not.toContainText('Contradiction'); // nobody said it: nothing is guessed
	await b.reading.getByRole('button', { name: 'Dire ce que fait mon objection' }).click();
	await b.reading.getByRole('radio', { name: /^Doute/ }).check();
	await b.reading.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(b.reading).toContainText('S’il tient, le point visé tombe.');

	const a = await at(ana);
	await a.reading.getByRole('button', { name: 'Y voir une simple nuance' }).click();
	await a.reading.getByLabel(/Quelle limite reconnaissez-vous/).fill('L’air reste mauvais au bord du périphérique');
	await a.reading.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(a.reading).toContainText('Personne n’a encore tranché.');
	await expect(a.reading.getByRole('button', { name: 'Y voir une simple nuance' })).toHaveCount(0);

	const c = await at(cam);
	await c.reading.getByRole('button', { name: 'Trancher' }).click();
	await c.reading.getByRole('radio', { name: /^Nuance/ }).check();
	await c.reading.getByLabel(/Pourquoi/).fill('Le reste du centre y gagne quand même');
	await c.reading.getByRole('button', { name: 'Enregistrer' }).click();
	await expect(c.reading).toContainText('Le point visé tient, avec cette limite.');
	await expect(c.reading).toContainText('Le reste du centre y gagne quand même');
	if (process.env.SHOT) await c.page.screenshot({ path: `${process.env.SHOT}-people.png`, fullPage: true });
	const standing = await api<{ statuses: Record<string, string> }>(request, ana, 'GET', `/debates/${d.id}/standing`);
	expect(standing.statuses[reason.id]).toBe('ACCEPTED');
});

const CLOSE = 'Il faut fermer le centre aux voitures';
const TOLL = 'Il faut un péage à l’entrée du centre';

// Stands for Claude Code in a debate between two camps: one objects with a limit and with a contradiction, the other only sees a limit in the latter.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
debate, _, orders = asked.partition("</debate>")
claims = {text.strip(): id for id, text in re.findall(r"(c\\d+) \\[[^\\]]*\\]: (.*)", debate)}
at = lambda start: next((id for text, id in claims.items() if text.startswith(start)), None)
camp = re.search("You speak for the camp “(.*?)”", orders)
out = {"messages": []}
if "starts between several camps" in orders:
    out = {"note": "Que faire du centre ?", "directions": ["L’air"], "issues": [], "camps": [{"name": "Fermer", "text": "${CLOSE}"}, {"name": "Péage", "text": "${TOLL}"}]}
elif "To decide:" in debate:
    assert '"types"' in orders and "Fermer only sees this limit in it: Les livreurs" in debate
    out = {"note": "Un point est tranché.", "conclusion": "Tout tient à l’air.", "directions": [], "types": [{"objection": at("Les livreurs"), "type": "limit", "why": "Fermer reste possible avec une dérogation."}, {"objection": at("Un détour"), "type": "doubt", "why": "Personne ne l’a demandé ici."}]}
elif "ends now" in orders: out = {"conclusion": "Tout tient à l’air."}
elif not camp: out = {"note": "Allez plus loin.", "directions": []}
elif camp[1] == "Fermer" and not at("L’air"):
    out = {"messages": [{"action": "open", "text": "L’air du centre serait plus sain"}]}
elif camp[1] == "Péage" and not at("Les livreurs"):
    assert '"type" tells what your text does' in orders
    out = {"messages": [{"action": "object", "type": "limit", "target": at("L’air"), "text": "Un détour pollue les quartiers voisins"},
        {"action": "object", "type": "contradiction", "target": at("${CLOSE}"), "text": "Les livreurs ne passeraient plus"}]}
elif camp[1] == "Fermer" and "To decide" not in debate and at("Les livreurs") and "a limit to" in debate and "its type was decided" not in debate:
    assert '"limits"' in orders
    out = {"messages": [], "limits": [{"objection": at("Les livreurs"), "limit": "Les livreurs doivent garder un accès le matin."}, {"objection": at("Un détour"), "limit": "C’est déjà une limite reconnue."}]}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('agents say the type of their objections, and the moderator decides those that are disputed', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE);
	expect(said).toContain('+ [nuance] Un détour pollue');
	expect(said).toContain('+ [contradiction] Les livreurs');
	expect(said.match(/n’y voit qu’une nuance/g)).toHaveLength(1);
	expect(said.match(/tranche \(nuance\)/g)).toHaveLength(1);
	expect(said).not.toContain('tranche (doute)');

	await page.goto(`/debates/${d.id}/support`);
	const detour = page.locator('.claim').filter({ hasText: 'Un détour pollue' });
	await expect(detour).toContainText(/Objection\s\(nuance\)\s:\stient/);
	await expect(detour).toContainText('compte comme une limite');
	await expect(page.getByRole('main')).toContainText('2 limites sont à garder en tête.');
	const air = page.locator('.claim').filter({ hasText: 'L’air du centre' });
	await expect(air).toContainText(/Raison\s:\stient/);
	await air.click();
	await expect(page.getByRole('region', { name: 'Point choisi' })).toContainText(/Il tient, avec cette limite\s:\s*Un détour pollue/);
	if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-support.png`, fullPage: true });

	await page.goto(`/debates/${d.id}?tab=overview`);
	await expect(page.getByRole('main')).toContainText('Limites à garder en tête');
	if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-overview.png`, fullPage: true });
	await page.goto(`/debates/${d.id}?tab=arguments`);
	await page.getByRole('button', { name: 'Pas à pas' }).click().catch(() => {});
	if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-steps.png`, fullPage: true });
	await page.goto(`/debates/${d.id}/synthesis`);
	await expect(page.getByRole('main')).toContainText(/Nuance|nuance/);
	if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-synthesis.png`, fullPage: true });
});
