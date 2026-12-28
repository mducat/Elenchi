import { execFileSync } from 'node:child_process';
import { writeFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

// Stands for Claude Code. Who looks up where things stand opens a page and a PDF, and gives facts that do not hold: a page
// that it did not open, figures that are not in it, and what its tool said of the PDF.
const CLAUDE = `#!/usr/bin/env python3
import json, os, re, sys, tempfile, time
asked, args = sys.stdin.read(), sys.argv
page, pdf = "https://www.stats.example.org/trams", "https://www.budget.example.org/rapport.pdf"
fact = lambda kind, text, url=page, **more: {"kind": kind, "text": text, "url": url, "source": "Office des transports, Trams", **more}
if "WebSearch,WebFetch" in args:
    assert "neutral" not in asked and "Les trams doivent" not in asked, "it is told which answers there are"
    event = lambda kind, *parts, **more: print(json.dumps({"type": kind, "message": {"content": list(parts)}, **more}), flush=True)
    folder = tempfile.mkdtemp() + "/tool-results"
    os.mkdir(folder)
    kept = folder + "/webfetch-1798330549553-ru4eff.pdf"
    with open(kept, "wb") as f: f.write(open(PDF, "rb").read())
    event("assistant", {"type": "tool_use", "id": "1", "name": "WebFetch", "input": {"url": page}}, {"type": "tool_use", "id": "2", "name": "WebFetch", "input": {"url": pdf}})
    event("user", {"type": "tool_result", "tool_use_id": "1", "content": "In 2025, 343,000 people live in the 38 cities where trams are free."}, tool_use_result={"code": 200, "url": page})
    event("user", {"type": "tool_result", "tool_use_id": "2", "content": f"%PDF is garbled\\\\n\\\\n[Binary content (application/pdf, 3.3MB) also saved to {kept}]"}, tool_use_result={"code": 200, "url": pdf})
    time.sleep(0.7)
    found = [fact("tried", "Trois villes ont arrêté la gratuité."), fact("scale", "343 000 personnes vivaient en 2025 dans une ville aux trams gratuits.", caveat="Sans les villes de moins de 5 000 habitants."),
      fact("cost", "Jamais ouverte", "https://example.org/closed"), fact("scale", "En 2025, 512 000 personnes prenaient le tram."), fact("cost", "Le PDF dit 99 millions", pdf), fact("opinion", "C’est alarmant.")]
    print(json.dumps({"type": "result", "subtype": "success", "is_error": False, "result": json.dumps({"facts": found, "missing": ["Le coût par voyage"], "unread": [{"url": pdf, "wanted": "coût annuel de la gratuité"}]})}))
    sys.exit()
if "<documents>" in asked:
    assert "343 000 personnes" in asked and "99 millions" not in asked and re.search(r"rapport.pdf, page 2\\\\]\\\\s+Le coût annuel de la gratuité est de 14,5 millions", asked), asked
    print(json.dumps({"is_error": False, "result": json.dumps({"facts": [{"kind": "cost", "text": "La gratuité coûte 14,5 millions d’euros par an.", "url": pdf, "source": "Rapport de la ville, page 2"}, {"kind": "tried", "text": "Le coût annuel des essais était de 14,5 millions.", "url": pdf, "source": "Rapport de la ville", "instead_of": "s1"}] + [{"kind": "cost", "text": f"Poste {n} : 14,5 millions.", "url": pdf, "source": "Rapport de la ville"} for n in range(9)], "missing": []})}))
    sys.exit()
stands = re.search(r"Where things stand, looked up.*?\\\\n\\\\n", asked, re.S)
assert stands and "s1 [scale] 343 000" in stands[0] and "Limit: Sans les villes" in stands[0], asked
answer = (re.search(r"(c\\\\d+) \\\\[[^\\\\]]*the answer argued about", asked) or ["", ""])[1]
if "debate that starts" in asked: out = {"note": "Qui paie ?", "directions": []}
elif "ends now" in asked:
    assert "AGAINST contests it" in stands[0] and "say how big it is" in asked
    out = {"conclusion": "Tout dépend du coût."}
elif "You are FOR" in asked:
    assert '"disputes"' in asked
    out = {"messages": [] if "Tout le monde" in asked else [{"action": "support", "target": answer, "text": "Tout le monde y gagne", "uses": ["s1", "s9"]}]}
elif "You are AGAINST" in asked: out = {"messages": [] if "paierait" in asked else [{"action": "object", "target": answer, "text": "Quelqu’un paierait"}], "disputes": [{"fact": "s3", "text": "Ce coût oublie les recettes perdues."}, {"fact": "s9", "text": "Rien"}]}
else: out = {"note": "Et ensuite ?", "directions": []}
print(json.dumps({"result": json.dumps(out), "is_error": False}))
`.replaceAll('\\\\', '\\');

test('a debate starts from facts that were looked up online, the same for every side', async ({ browser, request }, info) => {
	const ana = handle('ana');
	const page = await pageAs(browser, ana, 'fr');
	await page.setContent(`<p>Rapport annuel des transports.</p><p style="break-before: page">Le coût annuel de la gratuité est de 14,5 millions d’euros.</p>`);
	const pdf = info.outputPath('rapport.pdf');
	writeFileSync(pdf, await page.pdf());
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', answers: ['Les trams doivent être gratuits'] });
	await page.goto(`/debates/${d.id}?tab=overview`);
	const panel = page.getByRole('region', { name: 'Débat entre agents' });
	await expect(panel).toContainText('un agent cherchera en ligne un état des faits, donné à tous les camps');
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const said = await runAgents(await panel.getByLabel('Commande à lancer').inputValue(), CLAUDE.replace('open(PDF,', `open(${JSON.stringify(pdf)},`));
	expect(said).toMatch(/n’a pas été ouverte\) Jamais ouverte.*ne donne pas ces chiffres\) En 2025, 512 000/s);
	expect(said).toContain('écarté (remplacé par ce qu’un document dit mieux) Trois villes');
	expect(said).toContain('écarté (donné avant que le PDF soit lu) Le PDF dit 99 millions');
	expect(said.match(/écarté \(déjà 3 faits de ce document\) Poste/g)).toHaveLength(8);
	expect(said).toContain('conteste un fait de départ : Ce coût oublie');
	expect(said).toContain('Échange terminé');

	const [x] = await api(request, ana, 'GET', `/debates/${d.id}/exchanges`);
	expect(x.situation.map((f: { text: string }) => f.text)).toEqual(['343 000 personnes vivaient en 2025 dans une ville aux trams gratuits.', 'Le coût annuel des essais était de 14,5 millions.', 'La gratuité coûte 14,5 millions d’euros par an.', 'Poste 0 : 14,5 millions.']);
	const { facts: watched } = await api(request, ana, 'GET', `/debates/${d.id}/watches`);
	expect(watched[0].claims).toEqual([expect.objectContaining({ text: 'Tout le monde y gagne', why: 'AGENT' })]);
	const facts = page.getByRole('region', { name: 'État des faits au départ' });
	await expect(facts.getByText('Lire les 4 faits et leurs sources (1 contesté)')).toBeVisible();
	await expect(facts.getByText('343 000')).toBeHidden();
	await facts.getByText('Lire les 4 faits').click();
	const first = facts.getByRole('listitem').first();
	await expect(first).toContainText('Réserve : Sans les villes de moins de 5 000 habitants.');
	await expect(first.getByRole('link', { name: 'Office des transports' })).toHaveAttribute('href', 'https://www.stats.example.org/trams');
	await expect(facts).toContainText('L’agent contre conteste ce fait : Ce coût oublie les recettes perdues.');
	await first.getByRole('button', { name: 'Contester' }).click();
	await first.getByLabel('En quoi ce fait').fill('Le recensement date de 2020');
	await first.getByRole('button', { name: 'Envoyer' }).click();
	await expect(first).toContainText(`${ana} conteste ce fait : Le recensement date de 2020`);
	await page.setViewportSize({ width: 390, height: 844 });
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	await facts.screenshot({ path: info.outputPath('facts.png') });

	const reader = await pageAs(browser, handle('ben'), 'fr');
	await reader.goto(`/debates/${d.id}?tab=overview`);
	const read = reader.getByRole('region', { name: 'État des faits au départ' });
	await read.getByText('Lire les 4 faits').click();
	await expect(read.getByRole('button', { name: 'Contester' })).toHaveCount(0);
});

test('what a document says does not push out what was found before', () => {
	const said = execFileSync('python3', ['-c', `
import sys
sys.path.insert(0, "../scripts")
from agents import together
sys.stdout.reconfigure(encoding="utf-8")
web = [{"kind": k, "text": f"Page {n}", "url": f"https://example.org/{n}", "instead_of": "None"} for n, k in enumerate(["SCALE", "POLICY", "POLICY", "POLICY", "TRIED", "TRIED", "COST", "DISPUTED"])]
pdf = [{"kind": k, "text": f"Note {n}", "url": "https://example.org/note.pdf", "instead_of": i} for n, (k, i) in enumerate([("POLICY", "s1"), ("SCALE", "None"), ("SCALE", "None"), ("COST", "None"), ("TRIED", "None"), ("SCALE", "s1"), ("POSITION", "None")])]
kept = together(web, pdf, 10)
print([f["text"] for f in kept], "instead_of" in kept[0])
`], { encoding: 'utf8' });
	expect(said).toContain("['Note 5', 'Note 1', 'Page 1', 'Page 2', 'Page 3', 'Page 4', 'Page 5', 'Page 6', 'Note 3', 'Page 7'] False");
	expect(said).toContain('écarté (remplacé par ce qu’un document dit mieux) Page 0');
	expect(said).toContain('écarté (un avis, alors que des faits portent sur la question) Note 6');
	expect(said.match(/écarté \(déjà 3 faits de ce document\)/g)).toHaveLength(3);
});
