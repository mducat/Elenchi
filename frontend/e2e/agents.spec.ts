import { spawn, spawnSync } from 'node:child_process';
import { chmodSync, cpSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

// Stands for Claude Code: it reads the instructions of each role, and answers like a model would.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
thesis = re.search(r"(c\\d+) \\[[^\\]]*the answer argued about", asked)
said = lambda text, *more: {"messages": [{"action": "open", "text": text}, {"action": "support", "target": "c999", "text": "Nowhere"}, *more]}
if "is too long" in asked: out = {"texts": ["L’air du centre serait plus sain"]}
elif "debate that starts" in asked: out = {"answer": "Il faut fermer le centre aux voitures", "note": "Qui perd, qui gagne ?", "directions": ["La santé", "Les commerces"]}
elif "what its words mean" in asked:
    known = re.search(r"(c\\d+) \\[[^\\]]*a definition of", asked)
    out = {"messages": [{"action": "define", "concept": "Centre", "text": "Un centre est un lieu où l’on se rencontre" if not known else "Un centre est un lieu où l’on travaille"}]
           + ([{"action": "object", "target": known[1], "text": "On se rencontre aussi en banlieue"}] if known else [])}
elif "ends now" in asked:
    c = {t: i for i, t in re.findall(r"(c\\d+) \\[[^\\]]*\\]: (.*)", asked)}
    air, shops = c["Les jours sans vent sont les plus pollués"], c["Les commerces perdraient des clients"]
    out = {"conclusion": "Tout dépend des commerces.", "agreed": [{"text": "Le centre compte pour tous.", "by": [air, shops]}, {"text": "La voiture est finie.", "by": [air]}],
           "disputed": [{"point": "Les commerces y perdent.", "why": "Personne n’a de chiffre."}], "feasible": ["Le péage, selon les deux."], "unanswered": [air, shops, thesis[1]]}
elif "You are FOR" in asked and "chasse déjà" in asked and "Les jours sans vent" not in asked:
    wind = re.search(r"(c\\d+) \\[contre[^\\]]*\\]: Le vent chasse", asked)
    out = {"messages": [{"action": "advance", "target": wind[1], "text": "Les jours sans vent sont les plus pollués", "now": "L’air du centre serait plus sain les jours sans vent", "granted": "Le vent chasse une part de la pollution"}],
           "granted": re.findall(r"(c\\d+) \\[contre, never contested\\]: Les commerces", asked)}
elif "You are FOR" in asked: out = said("L’air du centre serait plus sain, " * 10) if "plus sain" not in asked else {"messages": [], "granted": re.findall(r"(c\\d+) \\[contre, never contested\\]: Les commerces", asked)}
elif "You are AGAINST" in asked: out = said("Les commerces perdraient des clients", {"action": "reply", "target": "q1", "text": "Le vent compte plus que les voitures"},
    {"action": "object", "target": (re.search(r"(c\\d+) \\[pour[^\\]]*\\]: L’air", asked) or ["", "c999"])[1], "text": "Le vent chasse déjà la pollution"},
    *({"action": "object", "target": thesis[1], "text": f"Objection {i}", "gives": "case" if i == 2 else None} for i in range(3))) if "perdraient" not in asked and re.search("- La santé|- Les livraisons", asked) else {"messages": []}
else: out = {"note": "Parlez des livraisons.", "directions": ["Les livraisons"], "asks": [{"to": "AGAINST", "about": None, "text": "Dites qui livrera les commerces"}, {"to": "Personne", "text": "Rien"}], "answer": "Il faut un péage urbain", "done": False}
print(json.dumps({"result": "Voici :\\n" + json.dumps(out), "is_error": False, "usage": {"output_tokens": 10}}))
`;

test('three agents debate in turn, then stop', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', defining: true });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await expect(panel).toContainText('le modérateur en formulera une');
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const command = await panel.getByLabel('Commande à lancer').inputValue();
	await expect(panel).toContainText('Tour 1 sur 24 : à l’agent modérateur de parler.');

	const args = command.split(' ').slice(1);
	const stdout = await runAgents(command, CLAUDE);
	expect(stdout).toContain('Échange terminé');
	const log = readFileSync(stdout.match(/Journal : (.*)/)![1], 'utf8');
	expect(log).toContain('## Tour 14 sur 24 : Modérateur');
	expect(log).toContain('You are AGAINST'); // what it was asked, and what it answered
	expect(log).toContain('+ Les commerces perdraient des clients');
	expect(log).not.toContain(args.at(-1)); // the key

	expect(stdout).toContain('+ Objection 2'); // its first real case has room
	await expect(panel).toContainText('Terminé après 14 tours : plus rien à ajouter.');
	expect(stdout).toContain('écarté (un texte de trop) Objection 0');
	await panel.getByText('notes précédentes du modérateur').click();
	await expect(panel.getByRole('list', { name: 'Directions à explorer' }).last()).toHaveText('Les livraisons');
	await expect(panel.getByRole('list', { name: 'Demandes du modérateur' }).last()).toHaveText('Demandé à l’agent contre : Dites qui livrera les commerces');
	expect(log).toContain('Asked of you:\n- a1: Dites qui livrera les commerces');
	await expect(panel).toContainText(/Demandé par le modérateur, sans réponse\s*Contre\s:\sDites qui livrera les commerces/);
	await expect(panel).toContainText(/Ce qui est jugé le plus faisable\s*Le péage, selon les deux\./);
	await expect(panel).toContainText('Bilan du modérateur');
	await expect(panel).toContainText('Tout dépend des commerces.');
	await expect(panel).toContainText('Le centre compte pour tous.');
	await expect(panel.getByRole('list', { name: 'Points accordés' })).toHaveText('L’agent pour accorde : Les commerces perdraient des clients');
	await expect(panel).toContainText('Les jours sans vent sont les plus pollués (pour)');
	await expect(panel).not.toContainText('Les commerces perdraient des clients (contre)'); // granted is answered
	await expect(panel).not.toContainText('La voiture est finie.'); // one side only said it
	const claims = await api(request, ana, 'GET', `/debates/${d.id}/statements`);
	expect(new Set(claims.map((c: any) => c.text))).toEqual(new Set(['Il faut fermer le centre aux voitures', 'L’air du centre serait plus sain les jours sans vent', 'Les commerces perdraient des clients',
		'Un centre est un lieu où l’on se rencontre', 'Un centre est un lieu où l’on travaille', 'On se rencontre aussi en banlieue',
		'Le vent compte plus que les voitures', 'Il faut un péage urbain', 'Objection 2', 'Le vent chasse déjà la pollution', 'Les jours sans vent sont les plus pollués']));
	const { concepts } = await api(request, ana, 'GET', `/debates/${d.id}/concepts`);
	expect(concepts.map((c: any) => [c.name, c.meanings.length])).toEqual([['Centre', 2]]);
	const objection = claims.find((c: any) => c.text.startsWith('Les commerces'));
	await page.goto(`/statements/${objection.id}`);
	await expect(page.getByText('proposé par Claude Sonnet (contre)')).toBeVisible();

	// The thesis that took a step, from its start to now, then face to face with the one it answered.
	await page.goto(`/debates/${d.id}?tab=arguments`);
	await page.getByRole('button', { name: /plus sain les jours sans vent.*1 échange$/s }).click();
	const thread = page.getByRole('tabpanel');
	await expect(thread.getByRole('listitem').first()).toContainText(/Au départ\s*pour tour \d+\s*L’air du centre serait plus sain/);
	const round = thread.getByRole('listitem').nth(1);
	await expect(round).toContainText(/Échange 1\s*contre objection à la thèse, tour \d+/);
	await expect(round).toContainText(/pour réponse\s*Accordé\s:\sLe vent chasse une part de la pollution/);
	await expect(round.locator('ins')).toHaveText('les jours sans vent');
	await expect(round).toContainText('La thèse change');
	await expect(thread.getByRole('listitem')).toHaveCount(2);
	await thread.getByRole('button', { name: 'Tous les fils' }).click();
	await expect(thread.getByRole('button', { name: /plus sain les jours sans vent/ })).toBeFocused();
	await thread.getByRole('button', { name: 'Pas à pas' }).click();
	await expect(thread).not.toContainText('Les thèses, fil par fil');
	await page.goto(`/debates/${d.id}/graph`);
	await page.getByRole('button', { name: 'En fils' }).click();
	const lanes = page.getByRole('region', { name: 'Deux thèses face à face' });
	await expect(lanes.getByRole('link')).toHaveCount(5);
	await expect(lanes).toContainText('Échange 1, thèse reformulée');

	await page.goto(`/debates/${d.id}?tab=overview`);
	await panel.getByText('Relancer des agents').click();
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	await panel.getByRole('button', { name: 'Arrêter les agents' }).click();
	await expect(panel).toContainText('Arrêté après 0 tour');
});

test('a person speaks for a side, and the agents wait for them', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Qui parle').selectOption({ label: 'Moi pour, face à un agent' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	await expect(panel).toContainText('Vous tenez ce côté : Pour.');
	const over = runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE);

	const turn = page.getByRole('region', { name: 'C’est à vous de parler' });
	await expect(turn).toContainText('Il faut fermer le centre aux voitures', { timeout: 20_000 });
	await expect(panel).toContainText('Tour 2 sur 24 : à vous de parler.');
	await page.getByRole('tab', { name: 'Arguments' }).click();
	await page.getByRole('button', { name: 'Répondre', exact: true }).click(); // it is told on the other tabs too
	await expect(turn.getByRole('button', { name: 'Passer mon tour' })).toBeVisible();
	await turn.getByLabel('Votre thèse').fill('L’air du centre serait plus sain');
	await page.reload(); // the draft stays
	await expect(turn.getByLabel('Votre thèse')).toHaveValue('L’air du centre serait plus sain');
	await turn.getByRole('button', { name: 'Ajouter une thèse' }).click();
	await turn.getByLabel('Votre thèse').last().fill('Il faut fermer le centre aux voitures');
	await turn.getByRole('button', { name: 'Publier et passer la main' }).click();
	await expect(turn.getByRole('listitem').last()).toContainText('Rien n’a été publié, à cause de ce texte.');
	await turn.getByLabel('Votre thèse').last().fill('');
	await turn.getByRole('button', { name: 'Publier et passer la main' }).click();

	// What the agent says against it, answered in part, then an agent speaks for this side.
	const against = turn.getByRole('list', { name: '1 objection à laquelle répondre' });
	await expect(against).toContainText('Contre : Le vent chasse déjà la pollution', { timeout: 20_000 });
	await expect(turn.getByRole('list', { name: 'Ce que disent les autres' })).toContainText('Les commerces perdraient des clients');
	await against.getByLabel('Votre réponse').fill('Les jours sans vent sont les plus pollués');
	await against.getByLabel('Elle a en partie raison').check();
	await against.getByLabel('Ce que vous lui accordez').fill('Le vent chasse une part de la pollution');
	await against.getByLabel('Votre thèse, reformulée').fill('L’air du centre serait plus sain les jours sans vent');
	await turn.getByRole('button', { name: 'Publier, puis rendre ce côté à un agent' }).click();
	const said = await over;
	expect(said).toMatch(/Tour 2 sur 24 : une personne, Pour\s+\(elle répond sur la page/);
	expect(said).toContain('Échange terminé');
	await expect(panel).toContainText(/Terminé après \d+ tours/);
	await expect(panel.getByRole('list', { name: 'Points accordés' })).toHaveText('L’agent pour accorde : Les commerces perdraient des clients');

	// It is told from what agents wrote.
	await page.getByRole('tab', { name: 'Arguments' }).click();
	await page.getByRole('button', { name: /plus sain les jours sans vent/ }).click();
	const thread = page.getByRole('tabpanel');
	await expect(thread.getByRole('listitem').first()).toContainText('pour (une personne)');
	await expect(thread.getByRole('listitem').nth(1)).toContainText(/contre objection à la thèse.*pour \(une personne\) réponse/s);
});

test('a person answers two objections to one thesis, and a check of what they said', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', answers: ['Il faut rendre les trams gratuits'] });
	const { exchange, secret } = await api(request, ana, 'POST', `/debates/${d.id}/exchanges`, { model: 'Model X', max_turns: 12, defend: 'FOR' });
	const agent = async (path: string, data: unknown) => {
		const res = await request.post(`/api/v1/llm${path}`, { headers: { Authorization: `Bearer ${secret}` }, data });
		expect(res.ok(), await res.text()).toBeTruthy();
		return res.json();
	};
	await agent('/exchange/turns', { number: 1 });
	await api(request, ana, 'POST', `/debates/${d.id}/exchanges/${exchange.id}/turn`, { number: 2, messages: [{ kind: 'REASON', target: exchange.answer.id, text: 'Tallinn l’a fait en 1990' }] });
	const read = await (await request.get(`/api/v1/llm/debates/${d.id}`, { headers: { Authorization: `Bearer ${secret}` } })).json();
	const mine = read.claims.find((c: { text: string }) => c.text.startsWith('Tallinn')).id;
	for (const text of ['Tallinn est une petite ville', 'Les voitures n’ont pas disparu']) await agent(`/debates/${d.id}/proposals`, { kind: 'OBJECTION', target: mine, text });
	await agent('/exchange/checks', { before: 3, checks: [{ claim: mine, fact: 'C’était en 1990', verdict: 'CONTRADICTED', finding: 'Ils le sont depuis 2013.', url: 'https://www.tallinn.ee/trams' }] });
	await agent('/exchange/turns', { number: 3 });

	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const turn = page.getByRole('region', { name: 'C’est à vous de parler' });
	const checks = turn.getByRole('list', { name: 'Contredit par une vérification en ligne' });
	await expect(checks).toContainText('Ils le sont depuis 2013.');
	await checks.getByLabel('Cette vérification').selectOption('est juste');
	await checks.getByLabel('Ce qui reste de votre argument sans ce fait').fill('La mesure tient depuis dix ans');
	const against = turn.getByRole('list', { name: '2 objections auxquelles répondre' }).getByRole('listitem');
	for (const i of [0, 1]) {
		await against.nth(i).getByLabel('Votre réponse').fill(`Réponse numéro ${i + 1}`);
		await against.nth(i).getByLabel('Elle a en partie raison').check();
	}
	await against.nth(0).getByLabel('Votre thèse, reformulée').fill('Tallinn l’a fait en 2013');
	await expect(against.nth(1).getByLabel('Votre thèse, reformulée')).toHaveValue('Tallinn l’a fait en 2013'); // it is one thesis
	await turn.getByRole('button', { name: 'Publier et passer la main' }).click();
	await expect(turn).toBeHidden();
	await expect(page.getByText('La mesure tient depuis dix ans')).toBeVisible();
	const theses = await api(request, ana, 'GET', `/debates/${d.id}/theses`);
	expect(theses.map((x: { text: string }) => x.text)).toContain('Tallinn l’a fait en 2013');
});

// The same for several camps: each opens with a thesis, then answers what it can and moves once.
const CAMPS = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
claims = {text: (id, about) for id, about, text in re.findall(r"(c\\d+) \\[([^\\]]*)\\]: (.*)", asked)}
at = lambda text: next((id for t, (id, _) in claims.items() if t.startswith(text)), "c999")
stance = lambda issue, holds, reason=None: {"issue": issue, "holds": holds, "reason": reason}
camp = re.search("You speak for the camp “(.*?)”", asked)
OPENS = {"Dualistes": ("Aucune description du cerveau ne dit ce que cela fait de voir du rouge", [stance("p1", True), stance("p2", False)]),
  "Matérialistes": ("Une lésion du cerveau change la personne", [stance("p1", False, "Ce qui échappe aujourd’hui s’expliquera"), stance("p2", False)]),
  "Fonctionnalistes": ("Deux systèmes qui font la même chose pensent la même chose", [stance("p1", False), stance("p2", True)]),
  "Panpsychistes": ("Rien ne naît de ce qui n’en contient aucune trace", [stance("p1", True), stance("p2", False), stance("p3", False)])}
if "starts between several camps" in asked: out = {"note": "Que manque-t-il à une description complète du cerveau ?", "directions": ["La douleur", "Les machines"],
  "camps": [{"name": "Dualistes", "text": "L’esprit est une réalité distincte du corps"}, {"name": "Matérialistes", "text": "L’esprit n’est que l’activité du cerveau"},
    {"name": "Fonctionnalistes", "text": "L’esprit est ce que fait un système, quelle que soit sa matière"}],
  "issues": ["Ce qu’on ressent échappe à toute description physique", "Un esprit peut exister sans neurones", "Une lésion du cerveau change l’esprit"]}
elif "ends now" in asked: out = {"conclusion": "Tout tient à ce qu’on ressent.", "disputed": [{"point": "Ce qu’on ressent échappe à la physique.", "why": "Personne ne sait le mesurer."}],
  "issues": [{"text": "Rien n’existe sans quelqu’un pour le ressentir", "claims": [at("Aucun langage")]}, "Un esprit peut exister sans neurones"] if '"issues": the points at stake that are missing' in asked else None}
elif camp and OPENS[camp[1]][0] not in asked and "aucun langage ne dit" not in asked.lower() or camp and camp[1] == "Panpsychistes" and OPENS[camp[1]][0] not in asked:
    out = {"messages": [{"action": "open", "text": OPENS[camp[1]][0], "points": ["p1", "p9"]}], "stances": OPENS[camp[1]][1]}
elif camp and camp[1] == "Dualistes" and at("Décrire une tempête") != "c999" and at("La tempête") == "c999":
    out = {"messages": [{"action": "advance", "target": at("Décrire une tempête"), "text": "La tempête s’explique par ses gouttes, la sensation par rien de connu",
      "now": "Aucun langage ne dit ce que cela fait de voir du rouge, même celui qui décrit tout le cerveau", "granted": "Décrire une chose n’est pas la faire vivre"}],
      "stances": [stance("p3", True, "Le corps agit sur l’esprit sans être l’esprit"), stance("p1", True, "Du moins pour les couleurs")]}
elif camp and camp[1] == "Matérialistes" and at("Décrire une tempête") == "c999":
    out = {"messages": [{"action": "object", "target": at("Aucune description"), "text": "Décrire une tempête ne mouille personne, et elle reste physique", "points": []}], "stances": [stance("p3", True)]}
elif camp and camp[1] == "Matérialistes" and "p2: Un esprit peut exister sans neurones [" in asked and "un cœur artificiel" not in asked:
    out = {"messages": [], "granted": [at("Deux systèmes")], "settled": [at("Aucun langage")], "stances": [stance("p2", True, "Rien n’impose les neurones, un cœur artificiel fait bien circuler le sang")]}
elif camp and camp[1] == "Dualistes" and "What you granted:" in asked:
    out = {"messages": [], "stances": [stance("p1", True, "Seulement pour ce qu’on ressent, pas pour ce qu’on fait")]}
elif camp and camp[1] == "Fonctionnalistes" and "granted by Matérialistes" in asked and "granted by Fonctionnalistes" not in asked:
    out = {"messages": [], "granted": [at("Aucun langage")]}
elif camp: out = {"messages": []}
elif '"digs"' in asked: out = {"note": "Allez au fond.", "directions": []}
else: out = {"note": "Les matérialistes doivent une réponse.", "directions": ["La douleur"], "done": True,
  "issues": [{"text": "Décrire une chose suffit à l’expliquer", "claims": [at("Décrire une tempête"), at("Aucune description"), at("L’esprit n’est"), "c999"]}],
  "camp": {"name": "Panpsychistes", "text": "La matière porte déjà une forme d’expérience", "why": "Personne ne pense que ce qu’on ressent échappe à la physique sans réalité séparée du corps."} if "Panpsychistes" not in asked else None}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('several camps debate, and one more joins', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const command = await panel.getByLabel('Commande à lancer').inputValue();
	await expect(panel).toContainText('Tour 1 sur 40');
	const said = await runAgents(command, CAMPS);
	expect(said).toContain('camp : Fonctionnalistes');
	expect(said).toMatch(/Tour 14 .*Tour 15 .*Tour 16 .*Tout tient à ce qu’on ressent/s); // closed by the moderator: last words, then the summary
	expect(said).toContain('propose un camp de plus : Panpsychistes');
	expect(said).toContain('défend désormais : Un esprit peut exister sans neurones');
	await expect(panel).toContainText('Camps : Dualistes, Matérialistes, Fonctionnalistes.');

	// Two camps at a time, then all of them, now and as they were.
	await panel.getByRole('link', { name: 'Voir les camps' }).click();
	const pairs = page.getByRole('group', { name: 'Deux camps à la fois' });
	await pairs.getByRole('button', { name: 'Dualistes et Matérialistes' }).click();
	const pair = page.getByRole('region', { name: 'Dualistes et Matérialistes' });
	await expect(pair).toContainText('Une lésion du cerveau change l’esprit');
	await expect(pair).toContainText('Dualistes défendent');
	const table = page.getByRole('table');
	const row = table.getByRole('row', { name: /sans neurones/ });
	expect(said).toContain('point en jeu : Décrire une chose suffit à l’expliquer (1 texte déjà là)');
	expect(said).toContain('point en jeu : Rien n’existe sans quelqu’un pour le ressentir (1 texte déjà là)');
	await expect(table.locator('tbody tr')).toHaveCount(5);

	// A disagreement that only the summary put in the table, with what was already said about it.
	const late = 'Rien n’existe sans quelqu’un pour le ressentir';
	await expect(table.getByRole('row', { name: late })).toContainText(/(Point ajouté au bilan\s*){3}/);
	await table.getByRole('button', { name: late }).click();
	await expect(table.getByRole('region', { name: 'Dualistes' })).toContainText('Aucun langage ne dit ce que cela fait');
	await table.getByRole('button', { name: late }).click();
	await expect(row).toContainText(/Conteste.*Défend.*a changé d’avis au tour 10.*Défend/s);
	await expect(table.getByRole('row', { name: /Points concédés/ })).toHaveText(/Points concédés\s*1\s*3\s*1/);
	await page.getByRole('slider').fill('4');
	await expect(row).toContainText(/Conteste.*Conteste.*Défend/s);
	await expect(table.getByRole('row', { name: /Points concédés/ })).toHaveText(/Points concédés\s*0\s*0\s*0/);
	await page.getByRole('slider').fill('100');

	// A point, opened: what each camp says about it.
	await table.getByRole('button', { name: 'Ce qu’on ressent échappe à toute description physique' }).click();
	const dualists = table.getByRole('region', { name: 'Dualistes' });
	await expect(dualists).toContainText(/Dualistes Défend\s*Seulement pour ce qu’on ressent, pas pour ce qu’on fait/);
	await expect(dualists.getByRole('list', { name: 'Ce que ce camp disait avant' })).toContainText('Au tour 2, défendait');
	await expect(dualists).toContainText('Aucun langage ne dit ce que cela fait');
	await dualists.getByText('1 objection reçue, 1 point accordé').click();
	await expect(dualists).toContainText(/Matérialistes Décrire une tempête ne mouille personne.*Accordé\s:\s+Décrire une chose n’est pas la faire vivre/s);
	await expect(table.getByRole('region', { name: 'Matérialistes' }).getByRole('link', { name: 'Lire le fil complet' })).toHaveCount(1); // its objection was not said to bear on it
	await dualists.getByRole('link', { name: 'Lire le fil complet' }).click();
	await expect(page.getByRole('heading', { level: 2, name: /Aucun langage ne dit/ })).toBeVisible();
	await page.goBack();
	await page.getByRole('button', { name: 'Les camps' }).click();
	const given = page.getByRole('region', { name: 'Ce que chaque camp a concédé' });
	await expect(given.getByRole('listitem').first()).toContainText('Dualistes point accordé : Décrire une chose n’est pas la faire vivre');
	await expect(given).toContainText('Matérialistes thèse d’un autre camp admise : Deux systèmes');
	await expect(given).toContainText('Matérialistes thèse d’un autre camp admise : Aucun langage ne dit'); // as a step worded it for them
	await pair.getByRole('link', { name: 'Lire leurs thèses face à face' }).click();
	await expect(page.getByRole('region', { name: 'Deux thèses face à face' })).toContainText('Dualistes');

	// The camp that nobody held joins, and the debate goes on with it.
	await page.goto(`/debates/${d.id}?tab=arguments`);
	const free = page.getByRole('region', { name: 'Une place est libre' });
	await expect(free).toContainText('Personne ne pense que ce qu’on ressent');
	await expect(free).toContainText('il reprendra pour 18 tours, où le nouveau camp parlera en premier');
	await free.getByRole('button', { name: 'Confier ce camp à un agent' }).click();
	const again = await page.getByLabel('Commande à lancer').inputValue();
	expect(again).not.toBe(command);
	expect(await runAgents(again, CAMPS)).toMatch(/Tour 17 sur 34 : Panpsychistes\s+\+ Rien ne naît de ce qui n’en contient aucune trace/); // it speaks first
	await page.reload();
	await expect(table.getByRole('columnheader')).toHaveText(['Point en jeu', 'Dualistes', 'Matérialistes', 'Fonctionnalistes', 'Panpsychistes']);
	await expect(pairs.getByRole('button')).toHaveCount(6);
	await expect(page.getByRole('button', { name: 'Ajouter ce camp' })).toHaveCount(0); // four at most
});

test('an API older than the site says so before agents are got ready, and the command stays', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
	const page = await pageAs(browser, ana, 'fr');
	await page.route('**/api/v1/**', async (route) => {
		if (route.request().url().endsWith('/events')) return route.continue();
		const response = await route.fetch();
		const { 'x-elenchi-build': _, ...headers } = response.headers();
		await route.fulfill({ response, headers });
	});
	await page.goto(`/debates/${d.id}?tab=overview`);
	const ready = page.getByRole('button', { name: 'Préparer les agents' });
	await expect(page.getByRole('alert')).toContainText('L’API est plus ancienne que le site');
	await expect(ready).toHaveCount(0);

	await page.unrouteAll({ behavior: 'ignoreErrors' });
	await page.reload();
	await ready.click();
	await expect(page.getByRole('alert')).toHaveCount(0);
	const command = page.getByLabel('Commande à lancer');
	const given = await command.inputValue();
	await page.goto(`/debates/${d.id}?tab=overview`); // a reload loses it, and says what to do
	await expect(page.getByText('Si elle est perdue, arrêtez les agents')).toBeVisible();
	await page.getByRole('button', { name: 'Arrêter les agents' }).click();
	await page.getByText('Relancer des agents').click();
	await ready.click();
	await expect(command).not.toHaveValue(given);
	const again = await command.inputValue();
	await page.getByText('Arguments', { exact: true }).first().click();
	await expect(command).toHaveCount(0);
	await page.getByText('Vue d’ensemble', { exact: true }).first().click();
	await expect(command).toHaveValue(again);
});

test('a connector that stays open runs the agents that the site starts', async ({ browser, request, baseURL }) => {
	const ana = handle('ana');
	const page = await pageAs(browser, ana, 'fr');
	const folder = mkdtempSync(join(tmpdir(), 'connector-')); // its key is kept next to the scripts
	cpSync('../scripts', join(folder, 'scripts'), { recursive: true });
	const claude = join(folder, 'claude');
	const answers = (program: string) => { writeFileSync(claude, program); chmodSync(claude, 0o755); };
	const open = () => {
		const p = spawn('python3', [join(folder, 'scripts/connector.py'), '--url', baseURL!, '--claude', claude, '--no-browser']);
		const said = { text: '' };
		p.stdout.on('data', (d) => (said.text += d));
		return { p, said };
	};
	let { p, said } = open();
	try {
		// Linked once, on the page that it gives. Its key is not in there.
		await expect.poll(() => said.text).toContain('/llm#');
		const key = JSON.parse(readFileSync(join(folder, 'logs/connector.json'), 'utf8')).key;
		const link = said.text.match(/http\S+/)![0];
		expect(link).not.toContain(key);
		await page.goto(link);
		await expect(page.getByText('Acceptez seulement si vous venez de l’ouvrir')).toBeVisible();
		await page.getByRole('button', { name: 'Relier', exact: true }).click();
		await expect(page.getByText('Connecteur relié.')).toBeVisible();
		await expect(page.getByRole('listitem').filter({ has: page.getByRole('button', { name: 'Délier' }) })).toContainText('ouvert');

		// Claude refuses: the exchange stops, says why, and waits.
		answers('#!/bin/sh\necho \'{"result": "Limite atteinte", "is_error": true}\'\n');
		const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', defining: true });
		await page.goto(`/debates/${d.id}?tab=overview`);
		const panel = page.getByRole('region', { name: 'Débat entre agents' });
		await panel.getByRole('button', { name: 'Lancer le débat' }).click();
		await expect(panel).toContainText('Raison donnée : Claude s’est arrêté : Limite atteinte', { timeout: 20_000 });
		await expect(panel.getByLabel('Commande à lancer')).toHaveCount(0);

		// Asked again, it goes on to the end.
		answers(CLAUDE);
		await panel.getByRole('button', { name: /Reprendre sur/ }).click();
		await expect(panel).toContainText('Terminé après 14 tours', { timeout: 60_000 });

		// A person speaks for a side: the connector is free meanwhile, and its agents come back by themselves.
		const held = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
		await page.goto(`/debates/${held.id}?tab=overview`);
		await panel.getByLabel('Qui parle').selectOption({ label: 'Moi pour, face à un agent' });
		await panel.getByRole('button', { name: 'Lancer le débat' }).click();
		await expect(panel).toContainText('pendant qu’une personne écrit', { timeout: 20_000 });
		await expect.poll(() => said.text).toContain('C’est à une personne d’écrire');
		await page.getByRole('region', { name: 'C’est à vous de parler' }).getByRole('button', { name: 'Rendre ce côté à un agent' }).click();
		await expect(panel).toContainText(/Terminé après \d+ tours/, { timeout: 60_000 });

		// Closed: the page says so, and gives the command instead.
		p.kill();
		await expect(panel).toContainText('Pour lancer les agents d’un clic', { timeout: 30_000 });
	} finally {
		p.kill();
	}
});

// Near the end, no point is opened any more: only what the moderator asked is still published.
const READ = `
import json, sys
sys.path.insert(0, "scripts")
import agents
at = lambda n: f"2026-12-26T01:{n:02d}:00Z"
claim = lambda id, who, n: {"id": id, "text": f"Text of {id}", "model": f"M ({who})", "created_at": at(n)}
turn = lambda n, role, camp=None, asks=[]: {"number": n, "role": role, "camp": camp, "written": 1, "directions": [], "granted": [], "asks": asks, "created_at": at(n)}
debate = {"question": "Q", "language": "fr", "claims": [claim("a", "modérateur", 1), claim("b", "modérateur", 1), claim("t", "A", 2), claim("u", "B", 3)], "answers": ["a", "b"],
  "arguments": [{"id": "1", "premises": ["t"], "conclusion": "a"}, {"id": "2", "premises": ["u"], "conclusion": "b"}],
  **{k: [] for k in ("concepts", "steps", "objections", "replies", "gaps", "former_questions", "proposed_wordings")}}
camps = [{"number": n, "name": name, "text": "", "answer": {"id": id}, "joined": True, "after_turn": 1, "reopens": False} for n, name, id in ((1, "A", "a"), (2, "B", "b"))]
`;
const ASKED = `${READ}
THESES = [("a", "For the answer", None), ("t", "For the thesis", None)]
def published(*asks, texts=THESES):
    exchange = {"between_camps": True, "camps": camps, "issues": [], "max_turns": 12, "next": {"number": 10, "role": "CAMP", "camp": "A", "phase": "ARGUE", "last": False, "closing": False},
      "turns": [turn(1, "MODERATOR"), turn(2, "CAMP", "A"), turn(3, "CAMP", "B"), turn(9, "MODERATOR", asks=[{"to": "A", "text": "Do", **about} for about in asks])]}
    reading = agents.Reading(debate, exchange)
    return [m["text"] for m in agents.chosen([{"action": "support", "target": reading.ids[on], "text": text, "gives": gives} for on, text, gives in texts], reading)]
said = [published(), published({"claim": {"id": "a"}}), published({"claim": {"id": "t"}}), published({}), published({"claim": {"id": "u"}}),
  published({"claim": {"id": "t"}}, texts=THESES[:1]),
  published({}, texts=[*THESES, ("t", "An obstacle", "obstacle"), ("t", "A case", "case")])]
sys.stderr.write(json.dumps(said))
`;

test('what the moderator asks of a camp has its place when there is none left', () => {
	const { stderr } = spawnSync('python3', ['-c', ASKED], { cwd: '..', encoding: 'utf8' });
	expect(JSON.parse(stderr)).toEqual([[], ['For the answer'], ['For the thesis'], ['For the answer'], ['For the answer'], ['For the answer'], ['An obstacle', 'A case', 'For the answer']]); // the first case and obstacle have their own place
});

// What was asked and not done: told again to the side while it has a turn, its last word too, then to the readers.
const LEFT = `${READ}
exchange = {"id": "x", "between_camps": True, "camps": camps, "issues": [], "max_turns": 10, "turns": [turn(1, "MODERATOR"), turn(2, "CAMP", "A"), turn(3, "CAMP", "B"),
  turn(6, "MODERATOR", asks=[{"to": "A", "text": "Give a real case"}, {"to": "B", "text": "Answer this", "claim": {"id": "t"}}])]}
def at_turn(n, did=None, **how):
    exchange["next"] = {"number": n, "role": "CAMP", "camp": "A", "phase": "ARGUE", "last": False, "closing": False, **how}
    return agents.Reading(debate, exchange, did=did)
moderator, said = {"role": "MODERATOR", "camp": None}, {}
said["before the last words"], said["earlier"] = (agents.instructions(at_turn(n, **moderator), False) for n in (6, 4))
now = at_turn(7, closing=True)
said["last word"], said["its instructions"] = now.brief()[0], agents.instructions(now, False)
new = [{"action": "support", "target": now.ids["t"], "text": "Anything new"}, {"action": "support", "target": now.ids["t"], "text": "It worked in a town", "asked": "a1"}]
said["kept"] = [(m["text"], m["asked"]) for m in agents.chosen(new, now)]
exchange["turns"].append(turn(7, "CAMP", "A"))
debate["claims"].append(claim("v", "A", 7))
debate["arguments"].append({"id": "3", "premises": ["v"], "conclusion": "t"})
did = {now.asking("a1"): False}
said["again"], said["done"] = at_turn(9, did).brief()[0], at_turn(9, {now.asking("a1"): True}).brief()[0]
end = at_turn(9, did, last=True, **moderator)
said["to sum up"], said["how"] = end.brief()[0], agents.instructions(end, False)
said["unjudged"] = agents.summary({"conclusion": "So."}, end)
said["judged"] = agents.summary({"conclusion": "So.", "requests": [{"id": "a1", "met": False}, {"id": "a2", "met": "partly"}]}, end)
sys.stderr.write(json.dumps(said))
`;

test('what the moderator asked and nobody did is told again, then to the readers', () => {
	const { stderr } = spawnSync('python3', ['-c', LEFT], { cwd: '..', encoding: 'utf8' });
	const said = JSON.parse(stderr);
	expect(said['before the last words']).toContain('each camp only has its last word');
	expect(said.earlier).not.toContain('only has its last word');
	expect(said['last word']).toContain('Asked of you:\n- a1: Give a real case');
	expect(said['last word']).not.toContain('Answer this');
	expect(said['its instructions']).toContain('"asked": "<id of what was asked of you');
	expect(said.kept).toEqual([['It worked in a town', 'a1']]);
	expect(said.again).toContain('Asked of you, and not done yet:\n- a1: Give a real case'); // it wrote something new since, about something else
	expect(said.done).not.toContain('Asked of you');
	expect(said['to sum up']).toContain('- a1: Give a real case [A, turn 6: not done]');
	expect(said.how).toContain('"requests": [{"id": "<id, like a1>", "met": true, false or "partly"}]');
	expect(said.unjudged).toMatch(/Demandé par le modérateur, sans réponse\n– A\s:\sGive a real case\n– B\s:\sAnswer this$/);
	expect(said.judged).toMatch(/Demandé par le modérateur, avec une réponse qu’il juge incomplète\n– B\s:\sAnswer this\n\nDemandé par le modérateur, sans réponse\n– A\s:\sGive a real case$/);
});

// An agent has the reasons of the others and the page of a fact once: in its next turns, it reads what counts for them.
const AGAIN = `${READ}
stance = lambda camp, n, reason: {"camp": camp, "holds": camp == "A", "reason": reason, "turn": n}
fact = lambda verdict, finding: {"claim": {"id": "t", "text": "Text of t"}, "fact": finding, "verdict": verdict, "finding": f"{finding}, in full.", "url": "https://example.org", "answers": []}
exchange = {"id": "x", "between_camps": True, "camps": camps, "issues": [{"id": "i", "text": "A point", "turn": 1, "claims": [], "stances": [stance("A", 2, "Because A"), stance("B", 3, "Because B")]}],
  "checks": [fact("PARTLY", "Half of it"), fact("NOT_FOUND", "Nothing")], "max_turns": 20, "turns": [turn(1, "MODERATOR"), turn(2, "CAMP", "A"), turn(3, "CAMP", "B")],
  "next": {"number": 4, "role": "CAMP", "camp": "A", "phase": "ARGUE", "last": False, "closing": False}}
debate["claims"][2]["former"] = "Old words of t"
first = agents.Reading(debate, exchange)
said = [first.brief()[0]]
exchange["turns"] += [turn(4, "CAMP", "A"), turn(5, "CAMP", "B")]
said.append(agents.Reading(debate, exchange, told=first.tells).brief()[0])
sys.stderr.write(json.dumps(said))
`;

test('an agent does not read again in full what it already had', () => {
	const { stderr } = spawnSync('python3', ['-c', AGAIN], { cwd: '..', encoding: 'utf8' });
	const [first, later] = JSON.parse(stderr);
	expect(first).toContain('p1: A point [A: hold (Because A); B: contest (Because B)]');
	expect(later).toContain('p1: A point [A: hold (Because A); B: contest]');
	expect(first).toContain('partly. Half of it, in full. (https://example.org)');
	expect(later).toMatch(/partly\. Half of it, in full\.\n/); // its limits stay
	expect(first).toContain('not found. Nothing, in full. (https://example.org)');
	expect(later).toMatch(/“Nothing” not found\.\n?/);
	expect(later).not.toContain('example.org');
	expect(later).toContain('reworded]: Text of t');
	expect(later).not.toContain('Old words of t');
});

// What a debate reads of its sub-question: a case checked there comes with what was found of it, whatever its words are now.
const BELOW = `${READ}
case = "A road tax cut deaths by 22 %"
check = {"claim": {"id": "z", "text": "A road tax cut deaths by 22 % in one city"}, "said": case, "fact": "Deaths fell by 22 %", "verdict": "PARTLY",
  "finding": "The source warns that simple comparisons mislead.", "answers": [{"side": "A", "accepts": True, "text": "I hold it for this city only."}]}
other = {"claim": {"id": "y", "text": "Nobody drives at night"}, "fact": "Traffic falls at night", "verdict": "CONFIRMED", "finding": "It does.", "answers": []}
sub = {"question": "Which measure works?", "camps": [], "summary": "Some do.\\n\\nWhat stays disputed\\n– The price.\\n\\nWhat this changes for the main debate\\n– A tax comes first.", "checks": [check, other], "granted": [{"text": check["claim"]["text"], "by": ["B"]}, {"text": "Speed kills", "by": ["A", "B"]}]}
exchange = {"between_camps": True, "camps": camps, "issues": [], "max_turns": 12, "turns": [turn(1, "MODERATOR"), turn(2, "CAMP", "A")], "sub_questions": [sub],
  "next": {"number": 3, "role": "CAMP", "camp": "B", "phase": "ARGUE", "last": False, "closing": False}}
first = agents.Reading(debate, exchange, below={"Which measure works?": {("A", "case"): case}})
sys.stderr.write("\\n".join(first._around(exchange["next"])) + "\\n=====\\n")
later = agents.Reading(debate, exchange, below=first.below, told=first.tells)
sys.stderr.write("\\n".join(later._around(exchange["next"])) + "\\n=====\\n" + later.read(["u1"]))
`;

test('a fact checked in a sub-question comes back with its limits', () => {
	const { stderr } = spawnSync('python3', ['-c', BELOW], { cwd: '..', encoding: 'utf8' });
	const found = 'partly. The source warns that simple comparisons mislead. A agreed: I hold it for this city only.';
	const [first, later, asked] = stderr.split('\n=====\n');
	expect(first).toContain(`- Speed kills (by A, B)\n- A road tax cut deaths by 22 % in one city (by B) [checked online: ${found}]\n`);
	expect(first).toContain('There, real cases given:\n- A: A road tax cut deaths by 22 % [checked online: partly, see above]\n'); // told once
	expect(first).toContain('Facts checked online there, besides:\n- “Traffic falls at night” confirmed. It does.');

	// In its next turns, a side has what the sub-question came to, and can ask for the rest.
	expect(later).toContain(`Some do.\n\nWhat this changes for the main debate\n– A tax comes first.\nGranted there:\n- Speed kills (by A, B)\n- A road tax cut deaths by 22 % in one city (by B) [checked online: ${found}]\n`);
	expect(later).not.toMatch(/The price|Traffic falls|real cases given/);
	expect(asked).toContain('What stays disputed\n– The price.');
	expect(asked).toContain('Traffic falls at night');
});
