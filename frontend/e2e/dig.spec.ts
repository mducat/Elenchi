import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

// Stands for Claude Code. Each camp says what would change its mind, the moderator chooses three points, and one of them is looked up.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked, args = sys.stdin.read(), sys.argv
page = "https://www.example.org/trams"
if "WebSearch,WebFetch" in args:
    if "are apart on the facts below" not in asked: sys.exit(1)
    assert "- p1: “Les trams gratuits remplacent des trajets en voiture” In short: Un tram gratuit remplace-t-il la voiture ?" in asked and "p2" not in asked.split("Search online")[0], asked
    assert "A camp would change its mind if this was shown: “Presque personne n’a laissé sa voiture là où le tram est gratuit”" in asked, asked
    event = lambda kind, *parts, **more: print(json.dumps({"type": kind, "message": {"content": list(parts)}, **more}))
    event("assistant", {"type": "tool_use", "id": "1", "name": "WebFetch", "input": {"url": page}})
    event("user", {"type": "tool_result", "tool_use_id": "1", "content": "Un trajet sur dix."}, tool_use_result={"code": 200, "url": page})
    found = [{"claim": "p1", "fact": "Ce que devient la voiture", "verdict": "partly", "finding": "Un trajet sur dix vient de la voiture.", "url": page, "source": "Un office des trams"}]
    print(json.dumps({"type": "result", "subtype": "success", "is_error": False, "result": json.dumps({"checks": found}), "usage": {"output_tokens": 10}}))
    sys.exit()
camp = re.search("You speak for the camp “(.*?)”", asked)
FREE = camp and camp[1] == "Gratuité"
stance = lambda issue, holds, reason, proposes=None: {"proposes": proposes, "issue": issue, "holds": holds, "reason": reason}
if "starts between several camps" in asked:
    out = {"note": "Que change le prix ?", "directions": [], "issues": ["Les trams gratuits remplacent des trajets en voiture", "La ville doit payer les trams", "Un bon réseau compte plus que le prix"],
      "camps": [{"name": "Gratuité", "text": "Il faut des trams gratuits"}, {"name": "Tarif", "text": "Il faut garder un tarif"}]}
elif '"crux"' in asked:
    assert '"digs"' not in asked and "Points to dig" not in asked
    out = {"crux": {"shown": "Presque personne n’a laissé sa voiture là où le tram est gratuit", "then": "Il faut d’abord plus de lignes"} if FREE else
      {"shown": "Beaucoup de gens ont laissé leur voiture là où le tram est gratuit", "then": "Il faut essayer la gratuité"},
      "messages": [{"action": "open", "text": "Le prix arrête ceux qui hésitent" if FREE else "Sans recettes, la ville ferme des lignes", "points": ["p1"]}],
      "stances": [stance("p1", FREE, "Le prix décide" if FREE else "Les gens tiennent à leur voiture"), stance("p2", FREE, "C’est un service pour tous" if FREE else "Chacun paie ce qu’il prend"), stance("p3", True, "")]}
elif '"digs"' in asked:
    assert "What would change the mind of the camps:\\n- Gratuité would change its mind if: “Presque personne" in asked, asked
    assert '"prediction" below is about that point and nothing else' in " ".join(asked.split()) and asked.index("is about that point") < asked.index('In "prediction", you can name'), asked
    out = {"note": "Regardons d’abord la voiture.", "directions": [], "done": True, "issues": ["Le prix de l’électricité doublera d’ici 2035"],
      "digs": [{"point": "p1", "kind": "fact", "question": "Un tram gratuit remplace-t-il la voiture ?", "word": None, "camps": ["Gratuité", "Tarif", "Personne"]},
        {"point": "p2", "kind": "value", "question": "Qui paie les trams, la ville ou les voyageurs ?", "word": None, "camps": ["Tarif"]},
        {"point": "Le prix de l’électricité doublera d’ici 2035", "kind": "future", "question": "L’électricité coûtera-t-elle deux fois plus ?", "word": None, "camps": []},
        {"point": "p3", "kind": "word", "question": "Un de trop ?", "word": "réseau", "camps": []}],
      "left_out": [{"point": "p3", "why": "Les deux camps le pensent."}, {"point": "p1", "why": "Déjà choisi."}]}
elif "ends now" in asked:
    assert '"outcomes"' in asked and "Looked up online, the claim is partly. Un trajet sur dix" in asked, asked
    assert "  In the end, Gratuité proposes: “La ville paie, avec l’impôt de tous.”\\n  In the end, Tarif proposes: “Chaque voyageur paie un petit prix.”" in asked, asked
    out = {"together": [{"text": "Rendre le tram gratuit aux plus pauvres.", "camps": ["Gratuité", "Tarif"], "apart": "Jusqu’à quel revenu."}, {"text": "Construire un métro.", "camps": ["Tarif", "Personne"], "apart": None}],
      "untouched": ["Le travail des conducteurs."], "conclusion": "Les trams gratuits remplacent peu de voitures.", "outcomes": [{"point": "p1", "outcome": "settled", "text": "Un trajet sur dix vient de la voiture. Les camps ne disent plus que c’est tout ou rien.", "missing": "Il faudrait compter avant et après."},
      {"point": "p2", "outcome": "choice", "text": "Il faut choisir entre un service payé par tous et un prix pour chacun.", "missing": None}, {"point": "p3", "outcome": "settled", "text": "Pas creusé.", "missing": None}]}
elif camp and "You said that you would change your mind if this was shown" in asked:
    assert "Write 3 messages at" in " ".join(asked.split()) and "On p1, a fact" in asked and "On p2, what each puts first" in asked, asked
    text = "Un trajet sur dix, c’est déjà une rue plus calme" if FREE else "Neuf trajets sur dix ne viennent pas de la voiture"
    out = {"messages": [{"action": "open", "text": text, "points": ["p1"]}] if text not in asked else [], "stances": ([] if text in asked else [stance("p2", True, "", "La ville paie, avec l’impôt de tous.")] if FREE else
      [stance("p1", True, "Un peu, là où les lignes sont bonnes"), stance("p2", False, "Chacun paie ce qu’il prend", "Chaque voyageur paie un petit prix.")])}
    assert text in asked or "On p1 and p2 and p4" not in asked and "for p1 and p2 and p4, say in" in " ".join(asked.split()) and '"proposes": "<sentence>"' in asked, asked
elif camp: out = {"messages": []}
elif "The debate only goes into what is under" in asked: out = {"note": "Tout est dit.", "directions": [], "done": True}
else: out = {}  # no calculation
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('a debate between camps goes into the few points that can move one of them', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', question: 'Faut-il des trams gratuits ?' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE);
	expect(said).toContain('changerait d’avis si : Presque personne n’a laissé sa voiture');
	expect(said).toMatch(/Tour 4 .*à creuser \(un fait\) : Un tram gratuit remplace-t-il la voiture \? \(peut faire bouger Gratuité, Tarif\).*Recherche en ligne sur les points à creuser, avant le tour 5/s);
	expect(said).toContain('confirmé en partie : Un tram gratuit remplace-t-il la voiture ?');
	expect(said).toContain('écarté (point à creuser incompréhensible, ou de trop) Un de trop ?');
	expect(said).toMatch(/Tour 9 sur 40 : Modérateur.*réduit : Un trajet sur dix.*Échange terminé/s); // it could not close it at the turn that chose, and what still misses something is not settled
	expect(said).toMatch(/\n\nLà où les propositions des camps se rejoignent\n– Rendre le tram gratuit aux plus pauvres\. \(Gratuité, Tarif\) Reste à trancher entre eux : Jusqu’à quel revenu\.\n\nCe dont le débat n’a presque pas parlé\n– Le travail des conducteurs\./);
	expect(said).toContain('écarté (rapprochement que deux camps n’ont pas écrit) Construire un métro.');

	const [x] = await api(request, ana, 'GET', `/debates/${d.id}/exchanges`);
	expect(x.issues.map((i: any) => [i.kind, i.verdict, i.outcome, i.left_out])).toEqual([['FACT', 'PARTLY', 'NARROWED', undefined], ['VALUE', undefined, 'CHOICE', undefined],
		[undefined, undefined, undefined, 'Les deux camps le pensent.'], ['FUTURE', undefined, undefined, undefined]]);

	await panel.getByRole('link', { name: 'Voir les camps' }).click();
	const minds = page.getByRole('region', { name: 'Ce qui ferait changer d’avis chaque camp' });
	await expect(minds.getByRole('listitem').first()).toHaveText(/Gratuité\s*Si ceci était montré\s:\s*Presque personne n’a laissé sa voiture là où le tram est gratuit\s*Ce camp dirait alors\s:\s*Il faut d’abord plus de lignes/);
	const dug = page.getByRole('region', { name: 'Les 3 points creusés' });
	const fact = dug.getByRole('group').first();
	await expect(fact).toContainText(/Un fait\s*peut faire bouger\s*Gratuité\s*Tarif\s*Un tram gratuit remplace-t-il la voiture\s\?\s*Le désaccord s’est réduit/);
	await expect(fact).toContainText('Confirmé en partie. Un trajet sur dix vient de la voiture.');
	await expect(fact.getByRole('link', { name: 'Un office des trams' })).toHaveAttribute('href', 'https://www.example.org/trams');
	await expect(fact).toContainText(/Ce qui manque\s*Il faudrait compter avant et après\./);
	await expect(fact.getByRole('listitem').first()).toHaveText(/Gratuité\s*Défend\. N’a pas bougé\.\s*Le prix décide/);
	await expect(fact.getByRole('listitem').last()).toHaveText(/Tarif\s*Défend\. A changé d’avis\.\s*Un peu, là où les lignes sont bonnes/);
	const value = dug.getByRole('group').nth(1); // what each would do, and not only yes or no
	await expect(value.getByText('Qui paie les trams, la ville ou les voyageurs')).toBeVisible();
	await expect(value.getByText('Aucun fait ne peut trancher.')).toBeHidden();
	await value.getByText('Qui paie les trams, la ville ou les voyageurs').click();
	await expect(value.getByText('Aucun fait ne peut trancher.')).toBeVisible();
	await expect(value.getByRole('listitem').first()).toHaveText(/Gratuité\s*Ce qu’il propose\s*La ville paie, avec l’impôt de tous\.\s*Défend\. Ce qu’il met en premier\s:\s*C’est un service pour tous/);
	await expect(value.getByRole('listitem').last()).toContainText('Chaque voyageur paie un petit prix.');
	await expect(page.getByRole('region', { name: 'Laissés de côté' }).getByRole('listitem')).toHaveText(/Un bon réseau compte plus que le prix\s*Les deux camps le pensent\./);
	await page.setViewportSize({ width: 390, height: 844 });
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);

	// The debate then opens on these points: a view says what its camp proposes, not only no.
	await page.goto(`/debates/${d.id}`);
	const views = page.getByRole('group', { name: 'Les avis sur ce point' }).getByRole('button');
	await expect(page.getByRole('heading', { name: 'Qui paie les trams, la ville ou les voyageurs' })).toBeVisible();
	await page.getByText('2 phrases sur lesquelles les camps se rejoignent').click(); // both camps say yes to the fact, though nobody has proved it
	await page.getByRole('button', { name: 'Un tram gratuit remplace-t-il la voiture ?' }).click();
	await expect(page.getByText('Tous les camps sont d’accord avec cette phrase. Cela ne prouve pas qu’elle est vraie.')).toBeVisible();
	await page.getByRole('button', { name: 'Qui paie les trams, la ville ou les voyageurs' }).click();
	await expect(views.first()).toHaveText(/Gratuité\s*La ville paie, avec l’impôt de tous\.\s*D’accord avec la phrase\s*C’est un service pour tous/);
	await expect(views.last()).toHaveText(/Tarif\s*Chaque voyageur paie un petit prix\.\s*Pas d’accord avec la phrase\s*Chacun paie ce qu’il prend/);
	await expect(page.getByText('La phrase sur laquelle les camps se prononcent :')).toBeVisible(); // a yes to the question can be a no to it
	await views.last().click();
	await expect(views.last()).toHaveAttribute('aria-pressed', 'true');

	await page.getByRole('button', { name: 'Terminer' }).click();
	await expect(page.getByRole('heading', { name: 'Vous avez donné votre avis sur tous les points' })).toBeVisible();
	await expect(page.getByRole('link', { name: 'Et moi, où j’en suis ?' })).toBeVisible();
	await page.reload();
	await expect(page.getByRole('heading', { name: 'Vous avez donné votre avis sur tous les points' })).toBeVisible();
	await expect(page.getByRole('link', { name: /ouvrez-le aux utilisateurs/ })).toBeVisible();
	await expect(page.getByLabel('Votre message')).toHaveCount(0);
});
