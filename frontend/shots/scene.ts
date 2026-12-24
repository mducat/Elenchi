import { test, type APIRequestContext } from '@playwright/test';
import { execFile } from 'node:child_process';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { ADMIN, api } from '../e2e/helpers';
import { OUT, SCENE, type Scene } from './common';

const run = promisify(execFile);
const API = process.env.ELENCHI_API ?? 'http://localhost:8080';

/** Runs one of the scripts that write a whole debate, and gives the id of that debate. */
async function seed(script: string, ...args: string[]): Promise<string> {
	const file = join(import.meta.dirname, '..', '..', 'scripts', script);
	const { stdout } = await run(process.env.PYTHON ?? 'python3', [file, '--base', API, '--lang', 'fr', ...args], { env: { ...process.env, PYTHONIOENCODING: 'utf-8' } });
	return stdout.match(/^debate (\S+)/m)![1];
}

/** A short debate: an answer, a reason for it and an objection, all reviewed. */
async function short(request: APIRequestContext, title: string, question: string, answer: string, reason: string, objection: string) {
	const { id } = await api(request, 'lea', 'POST', '/debates', { title, question, kind: 'DELIBERATION', language: 'fr', answers: [answer] });
	const say = async (who: string, text: string): Promise<string> =>
		(await api(request, who, 'POST', `/debates/${id}/statements`, { text, kind: 'FACT', language: 'fr' })).id;
	const thesis: string = (await api(request, 'lea', 'GET', `/debates/${id}/answers`)).answers[0].statement_id;
	const [pro, con] = [await say('lea', reason), await say('hugo', objection)];
	const argument = await api(request, 'lea', 'POST', `/debates/${id}/inferences`, { scheme: 'consequences', premise_ids: [pro], conclusion_id: thesis });
	await api(request, 'hugo', 'POST', `/inferences/${argument.id}/review`, { decision: 'VALIDATE' });
	const conflict = await api(request, 'hugo', 'POST', '/conflicts', { debate_id: id, kind: 'REBUT', source_statement_id: con, target_statement_id: thesis, rationale: 'L’argent manquerait ailleurs' });
	await api(request, 'lea', 'POST', `/conflicts/${conflict.id}/review`, { decision: 'VALIDATE' });
	return { id: id as string, say, thesis, pro, con };
}

test('the scene', async ({ request }) => {
	// Written once per database: the next pictures show the same debates.
	try {
		const known: Scene = JSON.parse(readFileSync(SCENE, 'utf8'));
		if ((await request.get(`/api/v1/debates/${known.concluded}`)).ok()) return;
	} catch { /* none yet */ }

	const [posts, heated] = await Promise.all([seed('seed_natural_debate.py'), seed('seed_heated_debate.py', '--admin', ADMIN)]);

	const tram = await short(request, 'Une ligne de tramway', 'Faut-il construire une ligne de tramway ?', 'Il faut construire une ligne de tramway',
		'Les bus du centre sont pleins aux heures de pointe', 'Un tramway coûte vingt millions d’euros par kilomètre');
	const green = await tram.say('lea', 'Un tramway pollue moins que les bus');
	for (const c of [tram.thesis, tram.pro, green]) await api(request, 'hugo', 'PUT', `/statements/${c}/acceptance`);
	const { id: named } = await api(request, 'hugo', 'POST', '/users/me/claim-sets', { debate_id: tram.id, name: 'La ville respirable', claims: [tram.thesis, tram.pro, green] });
	await api(request, 'hugo', 'PUT', `/users/me/claim-sets/${named}`, { shown: true });
	for (const c of [tram.pro, tram.con, tram.thesis]) await api(request, 'lea', 'PUT', `/statements/${c}/acceptance`);

	const { secret } = await api(request, 'lea', 'POST', '/users/me/llm-keys', { model: 'Modèle X' });
	const headers = { Authorization: `Bearer ${secret}` };
	const { gaps } = await (await request.get(`/api/v1/llm/debates/${tram.id}`, { headers })).json();
	const gap = gaps.find((g: { kind: string }) => g.kind === 'REASON') ?? gaps[0];
	await request.post(`/api/v1/llm/debates/${tram.id}/proposals`, { headers, data: { kind: gap.kind, target: gap.target, text: 'Une ligne de tramway transporte trois fois plus de voyageurs qu’une ligne de bus', note: 'À vérifier' } });

	const done = await short(request, 'La cantine végétarienne', 'Faut-il un menu végétarien par semaine à la cantine ?', 'Il faut un menu végétarien par semaine à la cantine',
		'Un repas sans viande coûte moins cher à préparer', 'Une partie des enfants ne mange pas les légumes');
	const { snapshot_hash } = await api(request, 'lea', 'GET', `/debates/${done.id}/synthesis`);
	await api(request, 'lea', 'POST', `/debates/${done.id}/conclusions`, { snapshot_hash });

	const group = await api(request, 'lea', 'POST', '/groups', { name: 'Conseil de quartier', description: 'Les débats du quartier' });
	await api(request, 'hugo', 'POST', '/groups/join', { code: group.invite_code });
	await api(request, 'lea', 'POST', '/debates', { title: 'Les horaires du parc', question: 'Faut-il ouvrir le parc la nuit ?', kind: 'DELIBERATION', language: 'fr', group_id: group.id, visibility: 'PRIVATE' });

	const [action] = await api(request, ADMIN, 'GET', '/moderation/actions?appeals=false');
	const scene: Scene = { posts, heated, tram: tram.id, concluded: done.id, thesis: tram.thesis, group: group.id, invite: group.invite_code, action: action.id };
	mkdirSync(OUT, { recursive: true });
	writeFileSync(SCENE, JSON.stringify(scene, null, '\t'));
});
