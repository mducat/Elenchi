import { execFile } from 'node:child_process';
import { chmodSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

// Stands for Claude Code: it reads the instructions of each role, and answers like a model would.
const CLAUDE = `#!/usr/bin/env python3
import json, re, sys
asked = sys.stdin.read()
thesis = re.search(r"(c\\d+) \\[[^\\]]*the answer argued about", asked)
said = lambda action, text: {"messages": [{"action": action, "target": thesis[1], "text": text}, {"action": "support", "target": "c999", "text": "Nowhere"}]}
if '"answer":' in asked: out = {"answer": "Il faut fermer le centre aux voitures", "note": "Qui perd, qui gagne ?"}
elif "what its words mean" in asked:
    known = re.search(r"(c\\d+) \\[[^\\]]*a definition of", asked)
    out = {"messages": [{"action": "define", "concept": "Centre", "text": "Un centre est un lieu où l’on se rencontre" if not known else "Un centre est un lieu où l’on travaille"}]
           + ([{"action": "object", "target": known[1], "text": "On se rencontre aussi en banlieue"}] if known else [])}
elif "sum it up" in asked: out = {"note": "Tout dépend des commerces."}
elif "You are FOR" in asked: out = said("support", "L’air du centre serait plus sain") if "plus sain" not in asked else {"messages": []}
elif "You are AGAINST" in asked: out = said("object", "Les commerces perdraient des clients") if "perdraient" not in asked else {"messages": []}
else: out = {"note": "Parlez des livraisons.", "done": False}
print(json.dumps({"result": "Voici :\\n" + json.dumps(out), "is_error": False, "usage": {"output_tokens": 10}}))
`;

test('three agents debate in turn, then stop', async ({ browser, request }) => {
	const ana = handle('ana');
	const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', defining: true });
	const page = await pageAs(browser, ana, 'fr');
	await page.goto(`/debates/${d.id}`);
	const panel = page.getByRole('region', { name: 'Débat à trois agents' });
	await expect(panel).toContainText('le modérateur en formulera une');
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	const command = await panel.getByLabel('Commande à lancer').inputValue();
	await expect(panel).toContainText('Tour 1 sur 12 : à l’agent modérateur de parler.');

	const claude = join(mkdtempSync(join(tmpdir(), 'claude-')), 'claude');
	writeFileSync(claude, CLAUDE);
	chmodSync(claude, 0o755);
	const args = command.split(' ').slice(1);
	const { stdout } = await promisify(execFile)('python3', [...args, '--claude', claude], { cwd: '..' });
	expect(stdout).toContain('Échange terminé');

	await expect(panel).toContainText('Terminé après 9 tours : plus rien à ajouter.');
	await expect(panel).toContainText('Bilan du modérateur');
	await expect(panel).toContainText('Tout dépend des commerces.');
	const claims = await api(request, ana, 'GET', `/debates/${d.id}/statements`);
	expect(new Set(claims.map((c: any) => c.text))).toEqual(new Set(['Il faut fermer le centre aux voitures', 'L’air du centre serait plus sain', 'Les commerces perdraient des clients',
		'Un centre est un lieu où l’on se rencontre', 'Un centre est un lieu où l’on travaille', 'On se rencontre aussi en banlieue']));
	const { concepts } = await api(request, ana, 'GET', `/debates/${d.id}/concepts`);
	expect(concepts.map((c: any) => [c.name, c.meanings.length])).toEqual([['Centre', 2]]);
	const objection = claims.find((c: any) => c.text.startsWith('Les commerces'));
	await page.goto(`/statements/${objection.id}`);
	await expect(page.getByText('proposé par Claude Sonnet (contre)')).toBeVisible();

	await page.goto(`/debates/${d.id}`);
	await panel.getByText('Relancer trois agents').click();
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	await panel.getByRole('button', { name: 'Arrêter les agents' }).click();
	await expect(panel).toContainText('Arrêté après 0 tour');
});
