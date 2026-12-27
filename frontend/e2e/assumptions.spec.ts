import { expect, test } from '@playwright/test';
import { handle, newDebate, pageAs, runAgents } from './helpers';

const CLOSE = 'Il faut fermer le centre aux voitures';
const TOLL = 'Il faut un péage à l’entrée du centre';

// Stands for Claude Code in a debate between two camps: one takes something for granted, the other objects to it, then it is worded again.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
debate, _, orders = asked.partition("</debate>")
claims = {text.strip(): id for id, text in re.findall(r"(c\\d+) \\[[^\\]]*\\]: (.*)", debate)}
at = lambda start: next((id for text, id in claims.items() if text.startswith(start)), None)
camp = re.search("You speak for the camp “(.*?)”", orders)
waits = debate.partition("Waiting for you:")[2]
out = {"messages": []}
if "starts between several camps" in orders:
    out = {"note": "Que faire du centre ?", "directions": ["L’air"], "issues": [], "camps": [{"name": "Fermer", "text": "${CLOSE}"}, {"name": "Péage", "text": "${TOLL}"}]}
elif "ends now" in orders:
    first, second = at("${CLOSE}"), at("${TOLL}")
    assert f'"exclusions": for the pairs' in orders and f"{first}, {second}" in orders
    pair = lambda *two: {"answers": two, "exclusive": True, "why": "Un centre fermé n’a plus d’entrée à faire payer."}
    out = {"conclusion": "Tout tient à l’air.", "exclusions": [pair(first, second), pair(second, first), pair(first, first), pair(first, at("L’air"))]}
elif not camp: out = {"note": "Allez plus loin.", "directions": [], "done": True}
elif camp[1] == "Fermer" and not at("L’air"):
    assert 'say in "assumes"' in orders
    out = {"messages": [{"action": "open", "text": "L’air du centre serait plus sain", "assumes": "Les voitures causent l’essentiel de la pollution"}]}
elif camp[1] == "Péage" and not at("Le chauffage"):
    assert re.search(r"is taken for granted by c\\d+: c\\d+ \\[Fermer\\]: Les voitures causent", debate)
    out = {"messages": [{"action": "object", "target": at("Les voitures"), "text": "Le chauffage en cause davantage"}, {"action": "open", "text": "Un péage finance les bus", "assumes": "${TOLL}"}]}
elif camp[1] == "Fermer" and "Le chauffage" in waits and not at("Le chauffage est"):
    out = {"messages": [{"action": "advance", "target": at("Le chauffage"), "text": "Le chauffage est loin des rues", "now": "Les voitures causent l’essentiel de la pollution des rues"}]}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('what an agent takes for granted is told and can be refuted, and the moderator says which answers exclude each other', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE);
	expect(said).toContain('→ sous-entendu : Les voitures causent l’essentiel de la pollution');
	expect(said).toContain('+ Un péage finance les bus'); // without what it argues for, which it said that it takes for granted
	expect(said).not.toContain(`→ sous-entendu : ${TOLL}`);
	expect(said.match(/s’excluent : /g)).toHaveLength(1);

	await page.goto(`/debates/${d.id}/support`);
	const assumed = page.locator('.claim').filter({ hasText: 'pollution des rues' });
	await expect(assumed).toContainText(/Sous-entendu\s:\stient/);
	await assumed.click();
	await page.getByRole('button', { name: 'Et si on le réfutait ?' }).click();
	await expect(page.locator('.verdict')).toContainText('La réponse tombe');
	await expect(page.getByText('Ne peut pas aller avec')).toBeVisible();
	await expect(page.getByRole('main')).toContainText('Un centre fermé n’a plus d’entrée à faire payer.');
	await expect(page.getByRole('main')).toContainText('2 réponses tiennent en même temps, alors que certaines s’excluent d’après le modérateur.');

	await page.goto(`/debates/${d.id}?tab=arguments`);
	await page.getByRole('button', { name: 'En fils' }).click();
	await page.getByRole('button', { name: /L’air du centre serait plus sain/ }).click();
	await expect(page.getByRole('tabpanel')).toContainText(/sous-entend\s*Les voitures causent l’essentiel de la pollution/);
});
