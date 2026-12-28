import { expect, test, type APIRequestContext } from '@playwright/test';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

// Stands for Claude Code. The camp that proposes first forgets what the other one loses, and the last agent is too sure, forgets an
// objection, and says that its proposal is the only one to do something: the agent that reads it again corrects this.
const CLAUDE = `#!/usr/bin/env python3
import json, sys
asked, args = sys.stdin.read(), sys.argv
if "WebSearch,WebFetch" in args:
    assert "would change its mind on" in asked and "- 1.2," not in asked and "- 2.2," not in asked  # a value is not looked up
    page = "https://www.example.org/bilan"
    event = lambda kind, *parts, **more: print(json.dumps({"type": kind, "message": {"content": list(parts)}, **more}))
    event("assistant", {"type": "tool_use", "id": "1", "name": "WebFetch", "input": {"url": page}})
    event("user", {"type": "tool_result", "tool_use_id": "1", "content": "Moins 18 %."}, tool_use_result={"code": 200, "url": page})
    found = [{"fact": "1.1", "verdict": "refuted", "finding": "Le trafic y a baissé de 18 %, et la baisse a duré dix ans.", "url": page, "source": "Bilan de la ville"},
             {"fact": "2.1", "verdict": "shown", "finding": "Rien de tel", "url": "https://example.org/jamais-ouverte"}]
    assert "where things stand today" in asked and "- Tramway: Il faut une ligne de tramway" in asked
    stands = [{"text": "42 000 voitures entrent chaque jour au centre, en 2026.", "url": page, "source": "Comptage de la ville"}, {"text": "Un milliard par an", "url": "https://example.org/jamais-ouverte"}]
    print(json.dumps({"type": "result", "subtype": "success", "is_error": False, "result": json.dumps({"findings": found, "situation": stands}), "usage": {"output_tokens": 10}}))
    sys.exit()
if "Say what would make it change its mind" in asked:
    pivots = [{"point": "Un péage fait baisser le trafic pour longtemps", "kind": "fact", "change": "Une ville où le trafic est revenu à son niveau en moins de cinq ans"},
                      {"point": "Celui qui roule doit payer", "kind": "value", "change": "Mettre la liberté de circuler avant l’air qu’on respire"}]
    out = {"sides": [{"side": side, "pivots": pivots} for side in ("Péage", "the camp “Tramway”") if side in asked.split("whoever defends it best")[1]]}
elif "You leave it now" in asked:
    out = {"title": "Un péage à l’heure de pointe, qui paie les bus", "text": "On fait payer l’entrée en ville aux heures où elle est bouchée [s1], et tout ce qui est gagné va aux bus.",
           "measures": ["2 € pour entrer entre 7 h et 9 h, les jours ouvrés", "Toute la recette finance des bus, publiée chaque année", "Gratuit pour les soignants et les habitants sans bus à moins de 500 m"],
           "conditions": ["Les nouveaux bus roulent six mois avant le péage"], "losses": {"péage": "Le péage permanent, à toute heure"}, "fails_if": "Le trafic de 8 h n’a pas baissé de 10 % au bout de deux ans"}
    if "could not be taken" in asked:
        assert '"losses" has to say what is given up by: Tramway' in asked
        out["losses"]["Tramway"] = "La ligne nouvelle, repoussée de dix ans"
elif "Try to refuse each" in asked:
    assert "Proposal 1: Un péage" in asked and "Proposal 2: Une ligne" in asked
    out = {"judgements": [{"proposal": 1, "verdict": "accept", "text": None}, {"proposal": 2, "verdict": "refuse", "text": "Une ligne coûte 480 millions et n’ouvre qu’en 2035. Il faudrait un seuil de 12 %.",
           "new": [{"what": "12 %", "is": "asked"}]}]}
elif "You check a recommendation" in asked:
    draft = json.loads(asked.split("<recommendation>")[1].split("</recommendation>")[0])
    assert "la seule issue" in draft["text"] and "Measure 1: 2 €" in asked and "- s1: 42 000 voitures" in asked.split("<recommendation>")[0] and "The debate, written by" not in asked
    assert "in nothing that was read before the sides judged the proposals: 480 millions." in asked and "(from memory, without a source: 480 millions" in asked
    draft["text"] = draft["text"].replace("C’est la seule issue qui agit avant dix ans.", "Il agit dès la première année.")
    out = {"mistakes": ["Une autre proposition agit aussi avant dix ans."], "recommendation": draft}
else:
    assert "Tramway: condition. Que le tarif" in asked
    by_value = "CHOIX" in asked
    out = {"text": "Mettez en place un péage à l’heure de pointe, et donnez-en toute la recette aux bus : 42 000 voitures entrent chaque jour [s1, s9]. C’est la seule issue qui agit avant dix ans. Une ligne coûte 480 millions. Elle reste faible pour ceux qui commencent tôt et n’ont pas de bus.",
           "proposal": None if by_value else 1, "choices": [{"value": "agir vite", "proposal": 1, "why": "Le péage agit dès la première année."}, {"value": "ne faire payer personne", "proposal": 2, "why": "La ligne est gratuite pour qui roule."}] if by_value else None,
           "confidence": "high" if by_value else "medium", "because": "La baisse durable du trafic a été montrée, mais dans une seule ville.",
           "changes": ["Une ville comparable où les commerces du centre ont fermé après un péage"], "practical": True, "plan": {"start": "42 000 voitures entrent chaque jour au centre [s1].", "goals": [{"goal": "36 000 voitures par jour fin 2029", "start": "42 000 en 2026 [s1]"}],
             "steps": [{"when": "Janvier 2028", "who": "la ville", "what": "Elle ouvre les nouvelles lignes de bus" + ", et une de plus vers un quartier éloigné" * 9 + ", avant le péage."}], "cost": {"estimate": "Entre 3 et 5 millions d’euros par an, payés par la ville", "basis": "Une supposition : 20 bus à 200 000 € par an."},
             "reach": "Six mille voitures de moins : le péage en écarte la moitié, les bus le reste.", "amounts": [{"amount": "2 € à l’entrée", "why": "Un choix, à relever si le trafic ne baisse pas."}],
             "priorities": ["Les bus, car sans eux le péage punit"]},
           "facts": [{"finding": "s2", "text": "Il soutient le péage, pas la ligne."}], "left_out": [{"proposal": 1, "measure": 3, "text": "Les habitants sans bus attendent la première année."}],
           "objections": [{"proposal": 1, "side": "Péage", "holds": "no", "text": "Personne ne l’a dit"}, {"proposal": 2, "side": "Tramway", "holds": "yes", "text": "Trop cher"}, {"proposal": 2, "side": "Péage", "holds": "yes", "text": "Trop cher"}]}
    if "could not be taken" in asked:
        assert '"objections" has to say whether these hold: the one of Tramway to proposal 1' in asked
        out["plan"]["cost"]["basis"] += " Sans les travaux."
        out["objections"].append({"proposal": 1, "side": "the camp “Tramway”", "holds": "yes", "text": "Il faut choisir un tarif"})
print(json.dumps({"result": json.dumps(out), "is_error": False, "usage": {"output_tokens": 10}}))
`;

/** A debate between two camps that is over. */
async function held(request: APIRequestContext, who: string, title: string) {
	const d = await newDebate(request, who, { title, question: `${title} : comment désengorger le centre ?`, language: 'fr', participants: 'MODELS' });
	const { secret } = await api(request, who, 'POST', `/debates/${d.id}/exchanges`, { model: 'Claude Opus', max_turns: 6, camps: true });
	const end = async (data: object) => {
		const res = await request.post('/api/v1/llm/exchange/turns', { headers: { Authorization: `Bearer ${secret}` }, data });
		expect(res.ok(), await res.text()).toBeTruthy();
		return res.json();
	};
	let x = await end({ number: 1, issues: ['Le péage chasse les clients'], camps: [{ name: 'Péage', text: 'Il faut un péage urbain' }, { name: 'Tramway', text: 'Il faut une ligne de tramway' }] });
	while (x.next) x = await end({ number: x.next.number, note: 'Chacun garde sa position.' });
	return d;
}

test('agents look for a way out of their debate, with a person for one camp', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await held(request, ana, handle('Bourg'));
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const start = page.getByRole('region', { name: 'Chercher une issue' });
	await expect(start).toContainText(/8 tours au plus, environ 140\s000 à 220\s000 jetons/); // told before anything is spent
	await start.getByLabel('Qui parle').selectOption('Moi pour ce côté : Tramway');
	await start.getByRole('button', { name: 'Préparer la recherche' }).click();
	const going = page.getByRole('region', { name: 'Les agents cherchent une issue' });
	const said = runAgents(await going.getByLabel('Commande à lancer').inputValue(), CLAUDE);

	const turn = page.getByRole('region', { name: 'C’est à vous d’écrire' });
	await turn.getByLabel('Ce que vous tenez').fill('Un tramway change la ville pour cinquante ans');
	await turn.getByLabel('Ce qui vous ferait changer d’avis').fill('Une ligne récente presque vide au bout de cinq ans');
	await page.reload(); // what they wrote stays
	await expect(turn.getByLabel('Ce que vous tenez')).toHaveValue('Un tramway change la ville pour cinquante ans');
	await turn.getByRole('button', { name: 'Publier et passer la main' }).click();

	await turn.getByLabel('En quelques mots').fill('Une ligne de tramway, sans péage');
	await turn.getByLabel('La réponse qu’elle donne').fill('On construit une ligne, et on ne fait payer personne.');
	await turn.getByLabel('Ce qui est fait').fill('- Une ligne ouverte en 2035\n- Aucun péage d’ici là');
	await turn.getByLabel('Ce qu’y perd ce côté : Péage').fill('Tout péage pendant dix ans');
	await turn.getByLabel('Ce qu’y perd ce côté : Tramway').fill('La deuxième ligne');
	await turn.getByLabel('À quoi verrait-on').fill('Moins de 20 000 voyageurs par jour en 2037');
	await turn.getByRole('button', { name: 'Publier et passer la main' }).click();

	await page.getByRole('tab', { name: 'Discussion' }).click(); // it is told from the other tabs too
	await page.getByRole('button', { name: 'Répondre', exact: true }).click();
	const judge = turn.getByRole('listitem').filter({ has: page.getByLabel('Votre réponse') });
	await judge.first().getByLabel('Votre réponse').selectOption('Oui, à une condition');
	await judge.first().getByLabel('Quelle condition ?').fill('Que le tarif soit nul pour les bas revenus.');
	await judge.last().getByLabel('Votre réponse').selectOption('Je peux vivre avec');
	await turn.getByRole('button', { name: 'Publier et passer la main' }).click();
	expect(await said).toMatch(/écarté \(la page citée n’a pas été ouverte\) Rien de tel.*démenti : Le trafic.*réponse à reprendre.*corrigé : Une autre.*Recommandation écrite/s);

	// The conclusion comes first, with what is still held against it, for anybody.
	const reader = await pageAs(browser, handle('ben'), 'fr');
	await reader.goto(`/debates/${d.id}?tab=overview`);
	const found = reader.getByRole('region', { name: 'Ce que des agents recommandent' });
	await expect(reader.getByRole('tabpanel').getByRole('heading', { level: 2 }).first()).toHaveText('Ce que des agents recommandent');
	await expect(found).toContainText('pas une vérité');
	await expect(found).toContainText('Mettez en place un péage à l’heure de pointe');
	await expect(found).toContainText('Il agit dès la première année.');
	await expect(found).not.toContainText('la seule issue');
	await expect(found).toContainText('Confiance moyenne.');
	await expect(found).toContainText('36 000 voitures par jour fin 2029');
	await expect(found).toContainText('Aujourd’hui : 42 000 en 2026[1]');
	await expect(found).toContainText(/Janvier 2028, la ville : Elle ouvre les nouvelles lignes de bus, .* éloigné, avant le péage\./);
	await expect(found).toContainText('Comment il l’a calculé : Une supposition');
	await expect(found).toContainText('le péage en écarte la moitié');
	await expect(found).toContainText('Un choix, à relever si le trafic ne baisse pas.');
	await expect(found.getByRole('link', { name: 'Page 1 : Comptage de la ville' }).first()).toHaveAttribute('href', 'https://www.example.org/bilan');
	await expect(found).not.toContainText('[s');
	await expect(found).toContainText('Ce que cela change : Il soutient le péage, pas la ligne.');
	await expect(found).toContainText('Pas repris tel quel : Les habitants sans bus attendent la première année.');
	await expect(found).toContainText('Tramway (une personne) accepte à une condition. Que le tarif soit nul pour les bas revenus.');
	await expect(found).toContainText('Tramway : La ligne nouvelle, repoussée de dix ans');
	await found.getByText('Comment les agents y sont arrivés').click();
	await expect(found).toContainText('Démenti par une page. Le trafic y a baissé de 18 %, et la baisse a duré dix ans. Bilan de la ville');
	await expect(found).toContainText('Péage refuse. Une ligne coûte 480 millions');
	await expect(found).toContainText('Donné de mémoire, sans source : 480 millions');
	await expect(reader.getByRole('region', { name: 'Chercher une issue' })).toHaveCount(0);

	const before = await found.boundingBox();
	const summary = await reader.getByRole('region', { name: 'Débat entre agents' }).boundingBox();
	expect(before!.y).toBeLessThan(summary!.y);
});

test('when a value decides, each one leads to its own proposal, and a side can be given back', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await held(request, ana, `${handle('Ville')} CHOIX`);
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const start = page.getByRole('region', { name: 'Chercher une issue' });
	await start.getByRole('button', { name: 'Préparer la recherche' }).click();
	const going = page.getByRole('region', { name: 'Les agents cherchent une issue' });
	await expect(going.getByLabel('Commande à lancer')).toBeVisible();
	await going.getByRole('button', { name: 'Arrêter la recherche' }).click();
	await start.getByLabel('Qui parle').selectOption('Moi pour ce côté : Péage');
	await start.getByRole('button', { name: 'Préparer la recherche' }).click();
	const turn = page.getByRole('region', { name: 'C’est à vous d’écrire' });
	await expect(turn).toBeVisible();
	const { waiting } = await api(request, ana, 'GET', `/debates/${d.id}/resolutions`);
	await turn.getByRole('button', { name: 'Passer mon tour' }).click();
	await expect(turn).toHaveCount(0); // the agent of the other camp speaks
	await api(request, ana, 'DELETE', `/debates/${d.id}/resolutions/${waiting.id}/seat`);
	const command = await going.getByLabel('Commande à lancer').inputValue();
	const program = CLAUDE.replace('"Proposal 2: Une ligne" in asked', 'True').replace('assert "Tramway: condition. Que le tarif" in asked', 'pass');
	expect(await runAgents(command, program)).toMatch(/confiance ramenée à moyenne/);
	const found = page.getByRole('region', { name: 'Ce que des agents recommandent' });
	await expect(found).toContainText('Cela dépend de ce qui compte le plus pour vous');
	await expect(found).toContainText('Si vous tenez surtout à ceci : agir vite Choisissez « Un péage à l’heure de pointe, qui paie les bus ».');
	await expect(found).toContainText('Si vous tenez surtout à ceci : ne faire payer personne');
});
