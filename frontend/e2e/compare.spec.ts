import { expect, test, type APIRequestContext } from '@playwright/test';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

// Stands for Claude Code: a first reading that is too sure of itself, then a second one that is not.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
if "<debates>" in asked:
    at = lambda side, words: re.search(rf"- ({side}\\d+)[^\\n]*{words}", asked)[1]
    out = {"points": [{"first": at("a", "un péage dure"), "second": at("b", "un péage tient"), "relation": "same", "difference": None},
                      {"first": at("a", "Le péage chasse"), "second": at("b", "Le péage attire"), "relation": "opposite", "difference": None},
                      {"first": at("a", "un péage dure"), "second": at("b", "Il faut un péage"), "relation": "close", "difference": None},
                      {"first": at("a", "Il faut un péage"), "second": at("b", "Il faut un péage"), "relation": "same", "difference": None},
                      {"first": "a99", "second": "b1", "relation": "same", "difference": None}],
           "cases": [{"name": "Le péage de Londres", "first": [at("a", "un péage dure")], "second": [at("b", "un péage tient")]},
                     {"name": "Le tramway de Nantes", "first": [], "second": [at("b", "Il faut un tramway")]}], "measures": [{"name": "Rendre l’argent du péage", "first": [at("a", "Il faut un péage")], "second": [at("b", "Il faut un péage")], "relation": "same"}]}
else:
    pairs = re.findall(r"^(\\d+)\\.(.*)\\n +First: (.*)", asked, re.M)
    verdict = lambda first: "opposite" if "chasse" in first else "close" if "Il faut" in first else "same"
    out = {"pairs": [{"n": int(n), "verdict": verdict(first), "difference": "Un seul parle des livraisons." if "Il faut" in first else None} for n, _, first in pairs]}
print(json.dumps({"result": json.dumps(out), "is_error": False, "usage": {"output_tokens": 10}}))
`;

/** A debate between two camps that is over: the second granted what the first says. */
async function held(request: APIRequestContext, who: string, question: string, claim: string, issue: string, answers: [string, string]) {
	const d = await newDebate(request, who, { question, language: 'fr', participants: 'MODELS' });
	const { secret } = await api(request, who, 'POST', `/debates/${d.id}/exchanges`, { model: 'Claude Opus', max_turns: 6, camps: true });
	const asModel = async (path: string, data: object) => {
		const res = await request.post(`/api/v1/llm${path}`, { headers: { Authorization: `Bearer ${secret}` }, data });
		expect(res.ok(), await res.text()).toBeTruthy();
		return res.json();
	};
	let x = await asModel('/exchange/turns', { number: 1, issues: [issue], camps: ['Péage', 'Tramway'].map((name, i) => ({ name, text: answers[i] })) });
	const { issues: [{ id }], camps } = x;
	await asModel(`/debates/${d.id}/proposals`, { kind: 'REASON', target: camps[0].answer.id, text: claim });
	await asModel('/exchange/turns', { number: 2, stances: [{ issue: id, holds: true }] });
	const { claims } = await (await request.get(`/api/v1/llm/debates/${d.id}`, { headers: { Authorization: `Bearer ${secret}` } })).json();
	x = await asModel('/exchange/turns', { number: 3, granted: [claims.find((c: { text: string }) => c.text === claim).id], stances: [{ issue: id, holds: false }] });
	while (x.next) x = await asModel('/exchange/turns', { number: x.next.number });
	return d;
}

test('two debates on one question side by side: what both have, what is unsure, and what one has alone', async ({ browser, request }) => {
	const ana = handle('ana');
	const question = `Comment désengorger ${handle('Bourg')} ?`;
	const first = await held(request, ana, question, 'À Londres, un péage dure depuis longtemps', 'Le péage chasse les clients', ['Il faut un péage', 'Il faut des bus']);
	const second = await held(request, ana, question, 'Depuis des années, un péage tient à Londres', 'Le péage attire les clients', ['Il faut un péage, livraisons comprises', 'Il faut un tramway']);

	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${second.id}`);
	await page.getByRole('region', { name: 'Comparer avec un autre débat' }).getByRole('link', { name: question }).click();
	await expect(page).toHaveURL(`/debates/${second.id}/compare/${first.id}`);
	const start = page.getByRole('region', { name: 'Trouver ce qui revient' });
	await expect(start).toContainText(/environ \d+\s000 jetons/); // told before anything is spent
	await expect(page.getByText('À Londres, un péage dure depuis longtemps')).toBeVisible(); // what each has can be read without it
	await start.getByRole('button', { name: 'Préparer la comparaison' }).click();
	const command = await start.getByLabel('Commande à lancer').inputValue();
	expect(await runAgents(command, CLAUDE)).toContain('Comparaison terminée : 3 rapprochements sûrs, 3 à vérifier');

	const both = page.getByRole('region', { name: 'Ce qui revient dans les deux' });
	const agreed = both.getByRole('listitem').filter({ hasText: 'accordé par' }).first();
	await expect(agreed).toContainText('À Londres, un péage dure depuis longtemps'); // the oldest debate first, in its own words
	await expect(agreed).toContainText('Depuis des années, un péage tient à Londres');
	await expect(both).toContainText('Dit à l’envers');
	await expect(both).toContainText('Le péage de Londres');
	await expect(both).not.toContainText('Il faut un péage');
	await expect(page.getByText(/Les deux débats ont été écrits par Claude Opus/)).toBeVisible();
	const only = page.getByRole('region', { name: 'Dans un seul débat' });
	await expect(only.getByRole('region', { name: 'Débat 2' })).toContainText('Le tramway de Nantes');
	await expect(only.getByRole('region', { name: 'Débat 1' })).toContainText('Il faut des bus');

	const other = await pageAs(browser, handle('ben'), 'fr');
	await other.goto(page.url());
	const unsure = (p: typeof page) => p.getByRole('region', { name: 'Proche, à vérifier' });
	await expect(unsure(other)).toContainText('Un seul parle des livraisons.');
	await expect(other.getByRole('button', { name: 'C’est bien la même chose' })).toHaveCount(0); // for who started it
	await expect(unsure(page).getByRole('listitem').filter({ hasText: 'Rendre l’argent du péage' })).toContainText('Un seul parle des livraisons.');
	const twice = unsure(page).getByRole('listitem').filter({ hasText: 'un péage dure' }); // it has another match, which is sure
	await twice.getByRole('button', { name: 'Ce n’est pas la même chose' }).click();
	await expect(twice).toHaveCount(0);
	await expect(agreed).toContainText('À Londres, un péage dure depuis longtemps');
	await unsure(page).getByRole('listitem').filter({ hasText: 'Défendu par Péage' }).filter({ hasNotText: 'Rendre' }).getByRole('button', { name: 'C’est bien la même chose' }).click();
	await expect(both).toContainText('Il faut un péage, livraisons comprises');
	await expect(unsure(page).getByRole('listitem')).toHaveCount(1);
	await agreed.getByRole('button', { name: 'Ce n’est pas la même chose' }).click();
	await expect(both.getByRole('heading', { name: 'Accords', exact: true })).toHaveCount(0);
	await expect(only.getByRole('region', { name: 'Débat 1' })).toContainText('À Londres, un péage dure depuis longtemps');
});
