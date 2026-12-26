import { execFile } from 'node:child_process';
import { chmodSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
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
           "disputed": [{"point": "Les commerces y perdent.", "why": "Personne n’a de chiffre."}], "unanswered": [air, shops, thesis[1]]}
elif "You are FOR" in asked and "chasse déjà" in asked and "Les jours sans vent" not in asked:
    wind = re.search(r"(c\\d+) \\[contre[^\\]]*\\]: Le vent chasse", asked)
    out = {"messages": [{"action": "advance", "target": wind[1], "text": "Les jours sans vent sont les plus pollués", "now": "L’air du centre serait plus sain les jours sans vent", "granted": "Le vent chasse une part de la pollution"}],
           "granted": re.findall(r"(c\\d+) \\[contre, never contested\\]: Les commerces", asked)}
elif "You are FOR" in asked: out = said("L’air du centre serait plus sain, " * 10) if "plus sain" not in asked else {"messages": [], "granted": re.findall(r"(c\\d+) \\[contre, never contested\\]: Les commerces", asked)}
elif "You are AGAINST" in asked: out = said("Les commerces perdraient des clients", {"action": "reply", "target": "q1", "text": "Le vent compte plus que les voitures"},
    {"action": "object", "target": (re.search(r"(c\\d+) \\[pour[^\\]]*\\]: L’air", asked) or ["", "c999"])[1], "text": "Le vent chasse déjà la pollution"},
    *({"action": "object", "target": thesis[1], "text": f"Objection {i}"} for i in range(3))) if "perdraient" not in asked and re.search("- La santé|- Les livraisons", asked) else {"messages": []}
else: out = {"note": "Parlez des livraisons.", "directions": ["Les livraisons"], "answer": "Il faut un péage urbain", "done": False}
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
	await expect(panel).toContainText('Tour 1 sur 24 : à l’agent modérateur de parler.');

	const claude = join(mkdtempSync(join(tmpdir(), 'claude-')), 'claude');
	writeFileSync(claude, CLAUDE);
	chmodSync(claude, 0o755);
	const args = command.split(' ').slice(1);
	const { stdout } = await promisify(execFile)('python3', [...args, '--claude', claude], { cwd: '..' });
	expect(stdout).toContain('Échange terminé');
	const log = readFileSync(stdout.match(/Journal : (.*)/)![1], 'utf8');
	expect(log).toContain('## Tour 14 sur 24 : Modérateur');
	expect(log).toContain('You are AGAINST'); // what it was asked, and what it answered
	expect(log).toContain('+ Les commerces perdraient des clients');
	expect(log).not.toContain(args.at(-1)); // the key

	await expect(panel).toContainText('Terminé après 14 tours : plus rien à ajouter.');
	expect(stdout).toContain('écarté (place gardée pour ce qui attend une réponse) Objection 0');
	await panel.getByText('notes précédentes du modérateur').click();
	await expect(panel.getByRole('list', { name: 'Directions à explorer' }).last()).toHaveText('Les livraisons');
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
		'Le vent compte plus que les voitures', 'Il faut un péage urbain', 'Le vent chasse déjà la pollution', 'Les jours sans vent sont les plus pollués']));
	const { concepts } = await api(request, ana, 'GET', `/debates/${d.id}/concepts`);
	expect(concepts.map((c: any) => [c.name, c.meanings.length])).toEqual([['Centre', 2]]);
	const objection = claims.find((c: any) => c.text.startsWith('Les commerces'));
	await page.goto(`/statements/${objection.id}`);
	await expect(page.getByText('proposé par Claude Sonnet (contre)')).toBeVisible();

	// The thesis that took a step, from its start to now, then face to face with the one it answered.
	await page.goto(`/debates/${d.id}?tab=arguments`);
	await page.getByRole('button', { name: /plus sain les jours sans vent.*2 étapes, aucune objection sans réponse/s }).click();
	const thread = page.getByRole('tabpanel');
	await expect(thread).toContainText('Au départ, elle disait');
	await expect(thread.locator('ins')).toHaveText('les jours sans vent');
	await expect(thread).toContainText('Accorde : Le vent chasse une part de la pollution');
	await expect(thread).toContainText('A reçu une réponse à l’étape 2');
	await thread.getByRole('button', { name: 'Suivre la thèse d’en face' }).click();
	await expect(thread.getByRole('heading', { level: 2 })).toHaveText('Le vent chasse déjà la pollution');
	await expect(thread).toContainText('Attend une réponse');
	await thread.getByRole('button', { name: 'Pas à pas' }).click();
	await expect(thread).not.toContainText('Attend une réponse');
	await page.goto(`/debates/${d.id}/graph`);
	await page.getByRole('button', { name: 'En fils' }).click();
	const lanes = page.getByRole('region', { name: 'Deux thèses face à face' });
	await expect(lanes.getByRole('link')).toHaveCount(5);
	await expect(lanes).toContainText('Étape 2, reformulée');

	await page.goto(`/debates/${d.id}`);
	await panel.getByText('Relancer trois agents').click();
	await panel.getByRole('button', { name: 'Préparer les agents' }).click();
	await panel.getByRole('button', { name: 'Arrêter les agents' }).click();
	await expect(panel).toContainText('Arrêté après 0 tour');
});
