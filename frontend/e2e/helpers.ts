import { execFile } from 'node:child_process';
import { chmodSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect, type APIRequestContext, type Browser, type Page } from '@playwright/test';

export const ADMIN = process.env.E2E_ADMIN ?? 'e2eadmin';

/** A handle unique to this run (dev auth creates the account on first use). */
export function handle(prefix: string): string {
	return `${prefix}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`.slice(0, 30);
}

/** A page acting as `who`, in `locale`, with first-visit hints dismissed. */
export async function pageAs(browser: Browser, who: string | null, locale: 'en' | 'fr' | 'es' | 'de' | 'it' | 'pt' = 'en'): Promise<Page> {
	const ctx = await browser.newContext();
	await ctx.addInitScript(([h, l]) => {
		// First load only: later reloads keep what the test changed.
		if (localStorage.getItem('e2e.seeded')) return;
		localStorage.setItem('e2e.seeded', '1');
		if (h) localStorage.setItem('elenchi.handle', h);
		localStorage.setItem('elenchi.locale', l as string);
	}, [who, locale] as const);
	return ctx.newPage();
}

/** Calls the API directly as `who`, for setting the scene quickly. */
export async function api<T = any>(request: APIRequestContext, who: string, method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
	const res = await request.fetch(`/api/v1${path}`, {
		method,
		headers: { 'X-Elenchi-User': who, 'Content-Type': 'application/json' },
		data: body === undefined ? undefined : JSON.stringify(body)
	});
	expect(res.ok(), `${method} ${path} → ${res.status()} ${await res.text()}`).toBeTruthy();
	return res.status() === 204 ? (undefined as T) : res.json();
}

export async function newDebate(request: APIRequestContext, who: string, extra: Record<string, unknown> = {}) {
	const title = `E2E ${Date.now().toString(36)} ${Math.random().toString(36).slice(2, 7)}`;
	const d = await api<{ id: string; title: string }>(request, who, 'POST', '/debates', {
		title, question: `${title} — should we?`, kind: 'DELIBERATION', language: 'en', ...extra
	});
	return d;
}

/** Runs the command that a page gives, with a program that stands for Claude Code. Gives what it prints. */
export async function runAgents(command: string, program: string) {
	const claude = join(mkdtempSync(join(tmpdir(), 'claude-')), 'claude');
	writeFileSync(claude, program);
	chmodSync(claude, 0o755);
	return (await promisify(execFile)('python3', [...command.split(' ').slice(1), '--claude', claude], { cwd: '..' })).stdout;
}

// Stands for Claude Code: it reads the instructions of each role, and answers like a model would.
export const CLAUDE = `#!/usr/bin/env python3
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
