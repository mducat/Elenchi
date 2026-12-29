import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

const trial = JSON.parse(readFileSync('../backend/internal/calc/testdata/cases.json', 'utf8'));
const camp = trial.versions.find((v: { name: string }) => v.name === 'nombre v0');

test('a visitor follows a figure to its source, criticises it, and its author answers', async ({ browser, request }) => {
	const [ana, ben, zoe] = [handle('ana'), handle('ben'), handle('zoe')];
	const debate = await newDebate(request, ana, { language: 'fr' });
	await api(request, ana, 'POST', `/debates/${debate.id}/calculation`, trial.model);
	await api(request, ben, 'POST', `/debates/${debate.id}/calculation/versions`, { name: 'Nombre', answer: camp.answer, changes: camp.changes });

	const page = await pageAs(browser, zoe, 'fr');
	const broken: Error[] = [];
	page.on('pageerror', (e) => broken.push(e));
	await page.goto(`/debates/${debate.id}`);
	await page.getByRole('link', { name: 'L’inspecter ou le critiquer' }).click();
	const versions = page.getByRole('group', { name: 'Versions du calcul' });
	await expect(versions.getByRole('button', { name: /Calcul commun/ })).toContainText('4,98 millions');
	await versions.getByRole('button', { name: /Nombre/ }).click();
	await expect(versions.getByRole('button', { name: /Nombre/ })).toContainText('2,56 millions');

	// From a formula down to a value, its range and its page.
	await page.getByText('Tout le calcul, ligne par ligne').click();
	const point = page.getByRole('region', { name: 'Comment c’est calculé' });
	await page.getByRole('table').getByRole('button', { name: 'Patients par médecin traitant', exact: true }).click();
	await expect(point).toContainText('Modifié par cette version');
	await point.locator('.formula').getByRole('button', { name: 'Patients suivis en plus par un médecin qui a un assistant' }).first().click();
	await expect(point.getByRole('link', { name: 'Ouvrir la page' })).toHaveAttribute('href', /caducee/);
	await point.getByRole('slider').fill('0.05');
	await expect(point.locator('.effect').first()).toContainText('2,56 millions →');
	await point.getByText('Critiquer ce point').click();
	await point.getByLabel('Pourquoi ?').fill('L’étude ne suit que des volontaires');
	await point.getByRole('button', { name: 'Envoyer la critique' }).click();
	await expect(point.getByRole('heading', { name: `${zoe} conteste ce point` })).toBeVisible();
	await expect(versions.getByRole('button', { name: /Nombre/ })).toContainText('2,56 millions'); // nothing changed yet

	const author = await pageAs(browser, ben, 'fr');
	await author.goto(`/debates/${debate.id}`); // where the results are read first
	await expect(author.getByText('1 critique attend une réponse. Ces résultats n’en tiennent pas compte.')).toBeVisible();
	await author.goto(`/debates/${debate.id}/calculation?version=${(await api(request, ben, 'GET', `/debates/${debate.id}/calculation`)).versions[0].id}`);
	await author.getByRole('button', { name: 'Répondre' }).click();
	await author.getByRole('button', { name: 'Envoyer la réponse' }).click();
	await expect(author.getByText('Acceptée', { exact: true })).toBeVisible();
	await expect(versions.getByRole('button', { name: /Nombre/ })).not.toContainText('2,56 millions'); // the visitor sees it change
	await page.getByRole('button', { name: 'Avant les critiques' }).click();
	await expect(versions.getByRole('button', { name: /Nombre/ })).toContainText('2,56 millions');
	expect(broken).toEqual([]);
});

test('somebody writes a calculation, then another one a version of it', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const debate = await newDebate(request, ana);
	const page = await pageAs(browser, ana);
	await page.goto(`/debates/${debate.id}/calculation`);
	await page.getByText('Write the shared calculation').click();
	const json = page.getByLabel('The calculation, in JSON');
	const example = await json.inputValue();
	await json.fill(example.replace('new_requests - homes_built', 'new_requests - homes'));
	await expect(page.getByRole('status')).toHaveText('Nothing here is called “homes”.');
	await json.fill(example);
	await expect(page.getByRole('status')).toContainText('It works: 1,500 households');
	await page.getByRole('button', { name: 'Give it to the debate' }).click();
	await expect(page.getByRole('group', { name: 'Versions of the calculation' })).toContainText('1,500 households');

	const other = await pageAs(browser, ben);
	await other.goto(`/debates/${debate.id}/calculation`);
	await other.getByRole('button', { name: 'Propose my version' }).click();
	const point = other.getByRole('region', { name: 'How it is worked out' });
	await point.getByRole('button', { name: /Homes built/ }).first().click();
	await point.getByRole('slider').fill('450');
	await point.getByText('Change this point').click();
	await point.getByLabel('Why?').fill('Two more building sites a year');
	await point.getByRole('button', { name: 'Keep in my version' }).click();
	await other.getByLabel('Name of your version').fill('Build more');
	await other.getByLabel('The answer that it gives to the question').fill('Build a hundred homes more a year');
	await other.getByRole('button', { name: 'Publish my version' }).click();
	const versions = other.getByRole('group', { name: 'Versions of the calculation' });
	await expect(versions.getByRole('button', { name: /Build more/ })).toContainText('500 households');
	await expect(versions.getByRole('button', { name: /Build more/ })).toHaveAttribute('aria-pressed', 'true');
});

// Stands for Claude Code in a debate between two camps. It gets some things wrong at first: a formula, a target and a
// source. One camp never takes up what was corrected for everybody. It puts the fields of a change in others of its own, as the real one did, and never manages to write one correction.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
trial = json.load(open(${JSON.stringify(resolve('../backend/internal/calc/testdata/cases.json'))}, encoding="utf-8"))
if "WebSearch,WebFetch" in sys.argv: # it opened one page, and says that it opened another
    event = lambda kind, *parts, **more: print(json.dumps({"type": kind, "message": {"content": list(parts)}} | more))
    heavy = [next(v for v in trial["model"]["values"] if v["id"] == i) for i in re.findall(r"^- (\\w+): “.*By itself", asked, re.M)]
    page = "https://example.org/medecins"
    if heavy:
        event("assistant", {"type": "tool_use", "id": "1", "name": "WebFetch", "input": {"url": page}})
        event("user", {"type": "tool_result", "tool_use_id": "1", "content": f"En 2025 : {heavy[0]['value']}."}, tool_use_result={"code": 200, "url": page})
    found = [{"id": v["id"], "verdict": "found", "value": v["value"], "low": v["low"], "high": v["high"], "finding": f"Un office en compte {v['value']} en 2025.", "how": None, "url": u, "source": "Un office"} for v, u in zip(heavy, [page, "https://example.org/jamais-ouverte"])]
    print(json.dumps({"type": "result", "subtype": "success", "is_error": False, "result": json.dumps({"values": found, "checks": [], "facts": []})}))
    sys.exit()
model, versions = trial["model"], {v["name"]: v for v in trial["versions"]}
again = "could not be taken" in asked
fewer = {"op": "set", "part": "line", "id": "arrivees", "formula": "0.9 * (" + next(l["formula"] for l in model["lines"] if l["id"] == "arrivees") + ")"}
camp = re.search("You speak for the camp “(.*?)”", asked)
if "First decide whether" in asked:
    lines = [dict(l) for l in model["lines"]]
    if not again: lines[0]["formula"] = "nowhere + 1"
    out = {"suits": True, **model, "lines": lines}
elif "Say what your answer changes in it" in asked:
    v = versions["nombre v2" if camp[1] == "Nombre" else "repartition v2"]
    out = {"answer": v["answer"], "changes": v["changes"], "left_out": ["Le coût"]}
elif "Take these corrections up" in asked:
    mine = re.search(r'set line arrivees: ({.*?})', asked)
    out = {"changes": [{"op": "set", "part": "line", "id": "arrivees", "formula": "0.9 * (" + json.loads(mine[1])["formula"] + ")"}] if camp[1] == "Nombre" else [], "keeps": []}
elif "badly written" in asked: out = {"changes": None}
elif "Readers see your answer beside its result" in asked: out = {"answer": f"Ce que {camp[1]} propose encore", "reading": f"Le camp {camp[1]} y voit un effet, qui dépend des départs."}
elif "Criticise what the others wrote" in asked and camp[1] == "Nombre":
    out = {"critiques": [{"of": "Répartition", "kind": "value", "target": "part_reportee" if again else "part_inconnue", "text": "Personne n’a mesuré cette part.", "changes": [{"op": "set", "part": "value", "id": "part_reportee", "value": 0.3}], "fact": None},
      {"of": "all", "kind": "omission", "target": None, "text": "Les médecins salariés n’y sont pas.", "changes": []},
      {"of": "all", "kind": "calculation", "target": "arrivees", "text": "Un sur dix repart aussitôt.", "changes": [fewer]}][:1 if again else 3]}
elif "Criticise what the others wrote" in asked: out = {"critiques": []}
elif "wait for your reply" in asked and camp: out = {"replies": [{"critique": "k1", "verdict": "partly", "text": "Elle est incertaine, mais pas si basse.", "changes": [{"op": "set", "what": "value", "id": "part_reportee", "to": {"kind": "assumed", "value": 0.4, "low": 0.2, "high": 0.6}}] + ([] if again else [{"op": "add", "part": "value", "id": "renfort", "name": "Équipes en renfort", "unit": "", "kind": "decision", "value": 200}])}]}
elif "wait for your reply" in asked: out = {"replies": [{"critique": "k1", "verdict": "accept", "text": "Il faut les ajouter.", "changes": [{"op": "set", "part": "value", "id": "salaries", "value": 1}]}, {"critique": "k2", "verdict": "accept", "text": "Il faut les retirer.", "changes": [fewer]}][:1 if again else 2]}
elif "starts between several camps" in asked: out = {"note": "Qui soignera ?", "directions": ["Les délais"], "issues": ["Il manque des médecins partout"],
  "camps": [{"name": "Nombre", "text": "Il faut former plus de médecins"}, {"name": "Répartition", "text": "Il faut répartir les médecins"}]}
elif "ends now" in asked: out = {"conclusion": "Tout tient aux départs."}
elif camp and f"Raison du camp {camp[1]}" not in asked: out = {"messages": [{"action": "open", "text": f"Raison du camp {camp[1]}"}]}
elif camp: out = {"messages": []}
else: out = {"note": "Rien de plus.", "directions": [], "done": True}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('the agents of a debate write its calculation, criticise it and reply', async ({ browser, request }) => {
	const ana = handle('ana');
	const debate = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${debate.id}`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await expect(panel).toContainText('les camps écriront aussi un calcul');
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE);
	expect(said).toContain('Échange terminé');
	expect(said).toContain('à reprendre'); // the formula, then the target
	expect(said).toMatch(/un agent sans camp cherche.*ce qui pèse le plus, cherché en ligne.*Nombre, ce que sa réponse y change.*Répartition, ce que sa réponse y change.*Tour 4 .*ses critiques.*ses réponses aux critiques.*Nombre, ce qu’il reprend des corrections communes.*Répartition, ce qu’il reprend.*ce qui reste de sa réponse.*Tour \d+/s);
	expect(said).toContain('“renfort” is a decision'.replace(/[“”]/g, '"')); // a reply brings no new measure
	expect(said).not.toContain('this is not what comes next');
	const log = readFileSync(said.match(/Journal : (.*)/)![1], 'utf8');
	expect(log).toMatch(/The debate has a calculation\. Its outcome: .* in 2036, at most 1\./); // the camps read it in their next turn
	expect(log).toContain('starting values come from a page');
	expect(log).toMatch(/What it concludes: Le camp Nombre y voit un effet/); // whoever sums up reads it

	const c = await api(request, ana, 'GET', `/debates/${debate.id}/calculation`);
	expect(c.versions.map((v: any) => v.name)).toEqual(['Nombre', 'Répartition']);
	expect(c.versions[0]).toMatchObject({ answer: 'Ce que Nombre propose encore', reading: 'Le camp Nombre y voit un effet, qui dépend des départs.' });
	expect(c.versions[0].first_answer).toBeTruthy();
	const looked = c.shared.values.filter((v: any) => v.kind === 'sourced' || v.sought); // no other fact was found in this debate
	expect(looked).toHaveLength(3);
	expect(looked.filter((v: any) => v.kind === 'sourced')).toMatchObject([{ url: 'https://example.org/medecins' }]);
	expect(said).toContain('écarté (la page citée n’a pas été ouverte)');
	expect(log).toContain('looked up online without finding it');
	expect(c.critiques.map((k: any) => [k.speaker, k.target ?? null, k.reply.verdict])).toEqual([['Nombre', null, 'ACCEPT'], ['Nombre', 'arrivees', 'ACCEPT'], ['Nombre', 'part_reportee', 'PARTLY']]);
	expect(c.critiques.map((k: any) => !!k.reply.not_applied)).toEqual([true, false, false]);
	expect(c.versions.map((v: any) => v.behind)).toEqual([[], [{ id: 'arrivees' }]]); // nobody criticised either on this
	expect(log).toContain('but not in the version of Répartition: its result still rests on the former calculation');
	await expect(page.getByText('« Répartition » n’a pas repris une correction faite pour tous')).toBeVisible();
	expect(log).toContain('WARNING: 1 critiques were accepted, but the corrections could not be made'); // whoever sums up reads it
	expect(c.versions[1].changes.at(-1)).toMatchObject({ id: 'part_reportee', value: 0.4, low: 0.2, high: 0.6 });
	await expect(page.getByText('Des critiques ont été acceptées, et ces résultats n’en tiennent pas compte.')).toBeVisible();
	await page.getByRole('link', { name: 'L’inspecter ou le critiquer' }).click();
	await expect(page.getByRole('group', { name: 'Versions du calcul' }).getByRole('button', { name: /Répartition/ })).toContainText(/millions.*Ne se compare pas aux autres/s);
	await expect(page.getByText('1 critique a été acceptée, mais sa correction n’a pas pu être faite.')).toBeVisible();
	await expect(page.getByText('Cherchée en ligne, sans trouver de page qui la donne.')).toHaveCount(2);
	await page.getByRole('button', { name: 'Faire la correction' }).click(); // whoever runs the debate answers it again
	await page.getByRole('radio', { name: 'Je refuse' }).check();
	await page.getByRole('textbox', { name: 'Pourquoi' }).fill('Ils sont comptés dans les installations');
	await page.getByRole('button', { name: 'Envoyer la réponse' }).click();
	await expect(page.getByText('1 critique a été acceptée, mais sa correction n’a pas pu être faite.')).toBeHidden();
});
