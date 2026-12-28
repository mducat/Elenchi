import { expect, test } from '@playwright/test';
import { handle, newDebate, pageAs, runAgents } from './helpers';

const CLOSE = 'Il faut fermer le centre aux voitures';
const TOLL = 'Il faut un péage à l’entrée du centre';
const KEEP = 'Il faut laisser le centre ouvert';

// Stands for Claude Code: one camp objects to the answer of another, a third one grants the objection, and whoever it is made to says nothing of it.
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
    out = {"note": "Que faire du centre ?", "directions": ["L’air"], "issues": [], "camps": [{"name": "Fermer", "text": "${CLOSE}"}, {"name": "Péage", "text": "${TOLL}"}, {"name": "Ouvert", "text": "${KEEP}"}]}
elif "ends now" in orders:
    assert "Answers that do not hold" in debate and "this side never replied to it" in debate
    out = {"conclusion": "Tout tient aux livreurs.", "unanswered": [at("Les livreurs")]}
elif not camp: out = {"note": "Allez plus loin.", "directions": [], "done": "granted by Ouvert" in debate and "L’air" in debate and "Le bruit" in debate}
elif camp[1] == "Fermer" and not at("L’air"):
    out = {"messages": [{"action": "open", "text": "L’air du centre serait plus sain"}]}
elif camp[1] == "Fermer" and at("Les livreurs"):
    assert "granted by Ouvert" in debate
    assert f"Your answer does not hold as things stand, because of {at('Les livreurs')}:" in debate, debate
    assert "Les livreurs" in waits.split("\\n")[1], waits
    out = {"messages": [{"action": "open", "text": "Le bruit du centre baisserait"}]}
elif camp[1] == "Péage":
    assert "Your answer does not hold" not in debate
    if not at("Les livreurs"):
        out = {"messages": [{"action": "object", "type": "contradiction", "target": at("${CLOSE}"), "text": "Les livreurs ne passeraient plus"}]}
elif camp[1] == "Ouvert" and "granted by Ouvert" not in debate:
    out = {"messages": [], "granted": [at("Les livreurs")]}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('a camp is told of the objection that brings its answer down, even granted by another, and so are the readers', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE);
	expect(said).toContain('+ Le bruit du centre baisserait');
	expect(said).toContain('Réponses qui ne tiennent pas, en l’état du débat');
	expect(said).toContain(`– «\u00a0${CLOSE}\u00a0», à cause de «\u00a0Les livreurs ne passeraient plus\u00a0» (ce camp n’y a pas répliqué)`);
	expect(said).not.toContain('Resté sans réponse');
	await page.reload();
	await expect(panel).toContainText('Réponses qui ne tiennent pas');
	if (process.env.SHOT) await panel.screenshot({ path: `${process.env.SHOT}-falls.png` });
});
