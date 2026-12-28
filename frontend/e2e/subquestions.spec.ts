import { expect, test } from '@playwright/test';
import { handle, newDebate, pageAs, runAgents } from './helpers';

// Stands for Claude Code in a debate between three camps, then in one of its sub-questions, where two of them agree.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
camp = re.search("You speak for the camp “(.*?)”", asked)
below = "The larger question that it was taken out of: “" in asked
OPENS = {"Taxer le stock": "Un impôt annuel suit les fortunes que le revenu ne montre pas", "Partager à la source": "Des salariés au capital reçoivent leur part avant tout impôt",
  "Laisser faire": "Un capital taxé chaque année s’en va", "Taxer le stock et Partager à la source": "Quelques pays suffisent s’ils taxent ce que les autres ne taxent pas"}
if "starts between several camps" in asked and below:
    assert "“Taxer le stock”, “Partager à la source”, “Laisser faire”" in asked and "How the larger debate was summed up:\\nTout tient à la fuite des capitaux." in asked
    out = {"note": "Qui doit s’entendre ?", "directions": ["Les départs"], "issues": ["Un pays seul peut taxer les départs"],
      "camps": [{"name": "Taxer le stock et Partager à la source", "text": "Oui, à quelques pays seulement"}, {"name": "Laisser faire", "text": "Non, les capitaux iraient ailleurs"}]}
elif "starts between several camps" in asked:
    out = {"note": "Que peut-on faire vraiment ?", "directions": ["Ce qui a été essayé"], "issues": ["Les grandes fortunes partent quand on les taxe"],
      "camps": [{"name": "Taxer le stock", "text": "Il faut un impôt annuel sur les grandes fortunes"}, {"name": "Partager à la source", "text": "Il faut donner du capital aux salariés"}, {"name": "Laisser faire", "text": "Il ne faut rien ajouter aux impôts actuels"}]}
elif "ends now" in asked and below: out = {"conclusion": "Un accord de quelques pays suffit à limiter les départs.", "larger": "La fuite n’est plus une objection de principe.", "questions": [{"question": "Une de trop ?"}]}
elif "ends now" in asked and "You already summed up" in asked:
    assert "Un accord de quelques pays suffit" in asked and "- Laisser faire: Laisser faire précise sa position" in asked
    out = {"conclusion": "La fuite des capitaux ne départage plus les camps.", "learned": ["Quelques pays suffisent."], "questions": []}
elif "ends now" in asked:
    out = {"conclusion": "Tout tient à la fuite des capitaux.", "questions": [{"question": "Un impôt sur les fortunes tient-il sans accord mondial ?", "why": "Personne n’a dit combien de pays il faudrait."}, {"question": "Faut-il taxer les successions ?"}]}
elif camp and "say what this changes for you" in asked: out = {"note": camp[1] + " précise sa position.", "stances": [{"issue": "p1", "holds": False, "reason": "Pas si quelques pays s’entendent"}]}
elif camp:
    new = [t for t in [OPENS[camp[1]]] + [OPENS[camp[1]] + ", partout"] * (not below) if t not in asked]
    out = {"messages": [{"action": "open", "text": t} for t in new[:1]]}
    about = {id: text for id, text in re.findall("(c[0-9]+) [[][^\\n]*[]]: (.*)", asked) if text in OPENS.values() and text != OPENS[camp[1]]}
    if not new and not below and "tour de " + camp[1] not in asked: out["messages"] = [{"action": "object", "target": min(about, key=lambda c: int(c[1:])), "text": "Cela compte moins, au tour de " + camp[1]}]
else: out = {"note": "Continuez.", "directions": [], "done": True, "opens": None, "not_opened": "Aucune réponse ne changerait assez ce débat."}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('a debate between agents opens a sub-question, then takes it up in its summary', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', question: 'Comment limiter la concentration des richesses ?' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const subs = page.getByRole('region', { name: 'Sous-questions' });
	const command = await panel.getByLabel('Commande à lancer').inputValue();
	await expect(subs).toContainText('Le modérateur en proposera avec son bilan');
	expect(await runAgents(command, CLAUDE)).toContain('propose une sous-question : Faut-il taxer les successions ?');

	// It is said whatever part of the debate is read.
	await page.getByRole('tab', { name: 'Arguments' }).click();
	await expect(page.getByText('Le modérateur propose 2 sous-questions à débattre.')).toBeVisible();
	await page.getByRole('button', { name: 'Voir et choisir' }).click();
	await expect(subs.getByRole('heading', { name: 'Sous-questions' })).toBeInViewport();

	await expect(subs).toContainText('Le modérateur n’a pas ouvert de sous-question pendant ce débat. Sa raison : Aucune réponse ne changerait assez ce débat.');

	// The moderator proposes two: one is put aside, the other opened with the camps.
	await expect(subs.getByRole('article')).toHaveCount(2);
	await subs.getByRole('article', { name: 'Faut-il taxer les successions ?' }).getByRole('button', { name: 'Écarter' }).click();
	await expect(subs.getByRole('article')).toHaveCount(1);
	const card = subs.getByRole('article', { name: 'Un impôt sur les fortunes tient-il sans accord mondial ?' });
	await expect(card).toContainText('Personne n’a dit combien de pays il faudrait.');
	await card.getByRole('button', { name: 'Préparer' }).click();
	await expect(card).toContainText(/Environ 250.000 à 350.000 jetons/);
	const open = card.getByRole('button', { name: 'Ouvrir la sous-question' });
	await card.getByLabel('Laisser faire').uncheck();
	await card.getByLabel('Taxer le stock').uncheck();
	await expect(open).toBeDisabled();
	await card.getByLabel('Laisser faire').check();
	await card.getByLabel('Taxer le stock').check();
	await open.click();
	const below = await card.getByLabel('Commande à lancer').inputValue();
	await expect(card).toContainText('En cours · tour 1 sur 16');
	const said = await runAgents(below, CLAUDE);
	expect(said).toContain('camp : Taxer le stock et Partager à la source');
	expect(said).not.toContain('propose une sous-question');
	await expect(card).toContainText(/Terminée · \d+ tours/); // without a reload
	await expect(card).toContainText('Un accord de quelques pays suffit à limiter les départs.');
	await expect(card).toContainText('Non, les capitaux iraient ailleurs');

	// Its page leads back, and it opens none.
	await card.getByRole('link', { name: 'Un impôt sur les fortunes tient-il sans accord mondial ?' }).click();
	await expect(page.getByRole('tab', { name: 'Point par point' })).toHaveAttribute('aria-selected', 'true'); // the other debate is there
	await page.getByRole('tab', { name: 'Vue d’ensemble' }).click();
	await expect(panel).toContainText(/Ce que cela change pour le débat principal\s*La fuite n’est plus une objection de principe\./);
	await expect(subs).toHaveCount(0);
	await page.getByRole('link', { name: `← Retour à « ${d.title} »` }).click();

	// The main summary takes it up when asked: a word of each camp, then the moderator.
	await expect(page.getByRole('tab', { name: 'Point par point' })).toHaveAttribute('aria-selected', 'true'); // the other debate is there
	await page.getByRole('tab', { name: 'Vue d’ensemble' }).click();
	await expect(page.getByText('Le bilan principal n’en tient pas encore compte.')).toBeVisible();
	await expect(panel).toContainText('Tout tient à la fuite des capitaux.');
	await expect(subs).toContainText(/4 tours\s: chaque camp dit .* Environ 65.000 jetons/);
	await subs.getByRole('button', { name: 'Mettre à jour le bilan principal' }).click();
	await expect(panel).toContainText('Les sous-questions sont prises en compte');
	await expect(panel).toContainText('Tout tient à la fuite des capitaux.'); // meanwhile
	expect(await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE)).toContain('Échange terminé');
	await expect(panel).toContainText('Bilan du modérateur, à jour des sous-questions');
	await expect(panel).toContainText(/La fuite des capitaux ne départage plus les camps\.\s*Ce que les sous-questions ont établi\s*Quelques pays suffisent\./);
	await expect(panel.getByText('Laisser faire précise sa position.')).toBeVisible();
	await panel.getByText('notes précédentes du modérateur').click();
	await expect(panel).toContainText('Bilan d’avant les sous-questions');
	await expect(card).toContainText('prise en compte dans le bilan principal');
	await expect(subs.getByRole('button', { name: 'Mettre à jour le bilan principal' })).toHaveCount(0);
});

// Two camps, whose moderator opens a sub-question at its third turn, once it chose what to go into.
const OPENS = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
camp = re.search("You speak for the camp “(.*?)”", asked)
below = "The larger question that it was taken out of: “" in asked
if below: assert "Outline of the larger debate:\\n- o" in asked and "Un impôt annuel suit les fortunes" in asked, asked
if "What the sub-questions came to:" in asked:
    for told in ("Quelques pays suffisent.\\n\\nCe que cela change pour le débat principal\\n– La fuite pèse moins.", "Granted there:\\n- Un impôt annuel suit les fortunes ici (by Laisser faire)", "There, real cases given:\\n- Taxer: Un impôt annuel suit les fortunes ici"):
        assert told in asked, asked
if "starts between several camps" in asked:
    out = {"note": "Que peut-on faire ?", "directions": [], "issues": ["Les fortunes partent"], "camps": [{"name": "Taxer", "text": "Quelques pays suffisent" if below else "Il faut un impôt annuel"}, {"name": "Laisser faire", "text": "Il faut le monde entier" if below else "Il ne faut rien ajouter"}]}
elif "ends now" in asked and below: out = {"conclusion": "Quelques pays suffisent.", "larger": "La fuite pèse moins."}
elif "ends now" in asked:
    assert "What the sub-questions came to:" in asked and '"learned"' in asked
    out = {"conclusion": "La fuite ne départage plus les camps.", "learned": ["Un accord de quelques pays limite les départs."]}
elif camp:
    text = "Un impôt annuel suit les fortunes" if camp[1] == "Taxer" else "Un capital taxé s’en va"
    new = [t for t in ([text + " ici"] if below else [text, text + " partout", text + " très vite"]) if t not in asked]
    out = {"messages": [{"action": "open", "text": t, "gives": "case"} for t in new[:1]]}
    theirs = re.search("(c[0-9]+) [[][^\\n]*Un impôt annuel suit les fortunes ici", asked)
    if below and theirs and camp[1] == "Laisser faire": out["granted"] = [theirs[1]]
elif '"opens"' in asked: out = {"note": "Tout tient aux départs.", "opens": {"question": "Combien de pays faut-il ?", "why": "Chaque camp en dépend."}}
else: out = {"note": "Continuez.", "directions": [], "done": True}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`;

test('the moderator opens a sub-question during the debate, which goes on with its answer', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', question: 'Comment limiter la concentration des richesses ?' });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}?tab=overview`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await panel.getByLabel('Forme du débat').selectOption({ label: 'Plusieurs camps, chacun avec sa réponse' });
	await expect(panel.getByLabel('Laisser le modérateur ouvrir une sous-question')).toBeChecked();
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const command = await panel.getByLabel('Commande à lancer').inputValue();

	// Claude reaches its limit in the sub-question: the debate waits for it.
	const limited = OPENS.replace('if "starts between', 'if below and camp: sys.exit("limit reached")\nif "starts between');
	await expect(runAgents(command, limited)).rejects.toThrow();
	await expect(page.getByText('Le modérateur a ouvert une sous-question, en cours.')).toBeVisible();
	await expect(panel).toContainText('Le débat attend la réponse d’une sous-question · tour 2 sur 16');
	await page.getByRole('link', { name: 'La suivre' }).click();
	await expect(panel).toContainText('elle avance avec les agents du débat principal');
	await page.getByRole('link', { name: `← Retour à « ${d.title} »` }).click();

	// The same command takes both up again, and the summary counts the answer without being asked to.
	const said = await runAgents(command, OPENS);
	expect(said).toContain('Une sous-question d’abord : Combien de pays faut-il ?');
	expect(said).toContain('Retour au débat principal');
	await expect(panel).toContainText('Ce que les sous-questions ont établi Un accord de quelques pays limite les départs.');
	const card = page.getByRole('region', { name: 'Sous-questions' }).getByRole('article', { name: 'Combien de pays faut-il ?' });
	await expect(card).toContainText('Ouverte par le modérateur pendant le débat');
	await expect(card).toContainText('Chaque camp en dépend.');
	await expect(card).toContainText('prise en compte dans le bilan principal');
	await expect(page.getByText('Le débat attend')).toHaveCount(0);
});
