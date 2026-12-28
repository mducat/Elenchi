import { expect, test } from '@playwright/test';
import { handle, newDebate, pageAs, runAgents } from './helpers';

const NURSES = 'Il faut des infirmiers, pour que chaque médecin suive bien plus de patients';
const AGAIN = 'Il faut des infirmiers, pour que chaque médecin suive environ 5 % de patients de plus';
const RULE = 'Il faut encadrer l’installation des médecins';

// Stands for Claude Code: a camp grants in a step that its gain is small, then is asked whether its answer still says what it holds.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
debate, _, orders = asked.partition("</debate>")
claims = {text.strip(): id for id, text in re.findall(r"(c\\d+) \\[[^\\]]*\\]: (.*)", debate)}
at = lambda start: next((id for text, id in claims.items() if text.startswith(start)), None)
camp = re.search("You speak for the camp “(.*?)”", orders)
out = {"messages": []}
if "starts between several camps" in orders:
    out = {"note": "Comment soigner ?", "directions": ["Le temps"], "issues": [], "camps": [{"name": "Équipes", "text": "${NURSES}"}, {"name": "Règle", "text": "${RULE}"}]}
elif "ends now" in orders:
    never = debate.partition("Never answered")[2]
    assert "Une étude trouve" not in never and "Ces 6,87" in never, never
    out = {"conclusion": "Le gain est petit.", "unanswered": [at("Ces 6,87")]}
elif not camp: out = {"note": "Allez plus loin.", "directions": [], "done": "${AGAIN}" in debate}
elif camp[1] == "Équipes" and not at("Un infirmier"):
    assert "answer_for" not in orders
    out = {"messages": [{"action": "open", "text": "Un infirmier fait gagner la moitié du temps"}]}
elif camp[1] == "Règle" and not at("Le gain mesuré"):
    out = {"messages": [{"action": "object", "type": "contradiction", "target": at("Un infirmier"), "text": "Le gain mesuré est bien plus petit"}]}
elif camp[1] == "Équipes" and not at("Une étude"):
    out = {"messages": [{"action": "advance", "target": at("Le gain mesuré"), "type": "limit", "text": "Ce gain compte quand même", "granted": "Le gain est petit", "now": "Un infirmier fait suivre un peu plus de patients"},
                        {"action": "support", "target": at("Un infirmier"), "text": "Une étude trouve 6,87 % de patients en plus"}]}
elif camp[1] == "Règle" and at("Une étude") and not at("Ces 6,87"):
    out = {"messages": [{"action": "object", "type": "limit", "target": at("Un infirmier"), "text": "Ces 6,87 % de patients viennent de volontaires"}]}
elif camp[1] == "Équipes" and "${AGAIN}" not in debate:
    assert "What you granted" in orders and "(you granted: Le gain est petit)" in orders and "“${NURSES}”" in orders, orders
    out = {"messages": [], "answer": "${AGAIN}", "answer_for": re.search(r"- (c\\d+): Un infirmier", orders)[1]}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('a camp words its answer again to agree with what it granted, and a figure that another took up is not left unanswered', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE);
	expect(said).toContain(`reformule sa réponse : ${AGAIN}`);
	await page.reload();
	await expect(page.getByRole('heading', { name: AGAIN })).toBeVisible();
});
