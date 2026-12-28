import { expect, test } from '@playwright/test';
import { handle, newDebate, pageAs, runAgents } from './helpers';

const CLOSE = 'Il faut fermer le centre aux voitures';
const AGAIN = 'Il faut fermer le centre aux voitures, sauf aux livreurs';
const KEEP = 'Il faut laisser le centre ouvert';

// Stands for Claude Code: a camp grants the objection that contradicts its answer and adds a limit, then words its answer again or not.
const claude = (again: boolean) => `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
debate, _, orders = asked.partition("</debate>")
claims = {text.strip(): id for id, text in re.findall(r"(c\\d+) \\[[^\\]]*\\]: (.*)", debate)}
at = lambda start: next((id for text, id in claims.items() if text.startswith(start)), None)
camp = re.search("You speak for the camp “(.*?)”", orders)
out = {"messages": []}
if "starts between several camps" in orders:
    out = {"note": "Que faire du centre ?", "directions": ["L’air"], "issues": [], "camps": [{"name": "Fermer", "text": "${CLOSE}"}, {"name": "Ouvert", "text": "${KEEP}"}]}
elif "ends now" in orders:
    assert ("Answers that do not hold" in debate) is ${again ? 'False' : 'True'}, debate
    out = {"conclusion": "Tout tient aux livreurs.", "unanswered": []}
elif not camp: out = {"note": "Allez plus loin.", "directions": [], "done": "granted by Fermer" in debate and (${again ? 'True' : 'False'} or "Le bruit" in debate)}
elif camp[1] == "Fermer" and not at("L’air"):
    assert '"answer"' not in orders
    out = {"messages": [{"action": "open", "text": "L’air du centre serait plus sain"}]}
elif camp[1] == "Ouvert" and not at("Les livreurs"):
    out = {"messages": [{"action": "object", "type": "contradiction", "target": at("${CLOSE}"), "text": "Les livreurs doivent pouvoir passer"}]}
elif camp[1] == "Fermer" and at("Les livreurs") and "granted by Fermer" not in debate:
    assert f"{at('Les livreurs')} contradicts your answer" in orders and '"answer": "<your answer from now on>" or null' in orders, orders
    out = {"messages": [{"action": "object", "type": "limit", "target": at("Les livreurs"), "text": "Leur passage ne vaut pas pour tous"}], "granted": [at("Les livreurs")], "answer": ${again ? `"${AGAIN}"` : 'None'}}
elif camp[1] == "Fermer" and "granted by Fermer" in debate and not at("Le bruit"):
    assert ("You granted it, so nothing" in debate) is ${again ? 'False' : 'True'}, debate
    out = {"messages": [{"action": "open", "text": "Le bruit du centre baisserait"}]}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

for (const again of [false, true])
	test(again ? 'an answer holds again once its camp words it again' : 'an answer falls when its own camp admits what contradicts it', async ({ browser, request }) => {
		const ana = handle('ana');
		const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
		const page = await pageAs(browser, ana, 'fr');
		await page.goto(`/debates/${d.id}?tab=overview`);
		const panel = page.getByRole('region', { name: 'Débat entre agents' });
		await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
		await panel.getByRole('button', { name: 'Préparer les agents' }).click();
		const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), claude(again));
		expect(said).toContain('accorde : Les livreurs doivent pouvoir passer');
		await page.reload();
		const card = page.getByRole('listitem').filter({ has: page.getByRole('heading', { name: again ? AGAIN : CLOSE }) });
		if (again) {
			expect(said).toContain(`reformule sa réponse : ${AGAIN}`);
			expect(said).not.toContain('Réponses qui ne tiennent pas');
			await expect(card).toContainText('L’air du centre serait plus sain');
			await expect(card).toContainText('tient pour l’instant');
			await expect(card).toContainText('admise, puis prise en compte dans la réponse reformulée');
			return;
		}
		expect(said).toContain('(ce camp l’admet)');
		await expect(card).toContainText('ne tient plus : son propre camp a admis une objection qui la contredit');
		await expect(card).toContainText('admise par le camp qui défend cette réponse');
		if (process.env.SHOT) await card.screenshot({ path: `${process.env.SHOT}-admitted.png` });
		await card.getByRole('link', { name: 'Ce qui la fait tenir' }).click();
		await expect(page.getByText('Son propre camp a admis une objection qui la contredit.')).toBeVisible();
	});
