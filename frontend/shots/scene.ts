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

/** A debate about what freedom is: two definitions, what each implies and an objection. Past its first step, two claims take the word in different senses. */
async function words(request: APIRequestContext, arguing: boolean) {
	const { id } = await api(request, 'lea', 'POST', '/debates', { title: 'La liberté et la loi', question: 'La liberté suppose-t-elle des lois ?', kind: 'DELIBERATION', language: 'fr', defining: true, answers: ['La liberté suppose des lois'] });
	const at = `/debates/${id}/concepts`;
	const { id: freedom, statement_id: alone } = await api(request, 'lea', 'POST', at, { name: 'liberté', meaning: 'Être libre, c’est ne pas être contraint par autrui' });
	const { statement_id: ruled } = await api(request, 'hugo', 'POST', `${at}/${freedom}/meanings`, { text: 'Être libre, c’est obéir à des règles qu’on s’est données' });
	await api(request, 'amina', 'POST', at, { name: 'loi' });
	const say = (who: string, meaning: string, as: string, text: string) => api(request, who, 'POST', `${at}/${freedom}/meanings/${meaning}/claims`, { as, text });
	await say('lea', alone, 'IMPLICATION', 'Toute loi réduit la liberté de quelqu’un');
	await say('lea', alone, 'IMPLICATION', 'Un ermite est plus libre qu’un citoyen');
	await say('hugo', alone, 'AGAINST', 'On peut être seul et rester esclave de ses envies');
	await say('hugo', ruled, 'IMPLICATION', 'Voter la loi fait partie de la liberté');
	if (!arguing) return id as string;
	await api(request, 'lea', 'POST', `/debates/${id}/arguing`);
	const thesis: string = (await api(request, 'lea', 'GET', `/debates/${id}/answers`)).answers[0].statement_id;
	const con = await api(request, 'lea', 'POST', `/debates/${id}/statements`, { text: 'Une loi enlève toujours un peu de liberté', kind: 'FACT', language: 'fr' });
	await api(request, 'lea', 'POST', '/conflicts', { debate_id: id, kind: 'REBUT', source_statement_id: con.id, target_statement_id: thesis, rationale: 'La loi contraint' });
	await api(request, 'lea', 'PUT', `${at}/${freedom}/uses/${con.id}`, { meaning_id: alone });
	await api(request, 'lea', 'PUT', `${at}/${freedom}/uses/${thesis}`, { meaning_id: ruled });
	return id as string;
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

	const { model, versions } = JSON.parse(readFileSync(join(import.meta.dirname, '..', '..', 'backend', 'internal', 'calc', 'testdata', 'cases.json'), 'utf8'));
	await api(request, 'lea', 'POST', `/debates/${posts}/calculation`, model);
	for (const [who, name, from] of [['hugo', 'Plus de médecins', 'nombre v2'], ['amina', 'Mieux répartir', 'repartition v2']]) {
		const { answer, reading, changes } = versions.find((v: { name: string }) => v.name === from);
		await api(request, who, 'POST', `/debates/${posts}/calculation/versions`, { name, answer, reading, changes });
	}

	const due = `${new Date().getFullYear() + 2}-06-30`;
	const predict = async (body: Record<string, unknown>, forecasts: [who: string, forecast: Record<string, unknown>][]) => {
		const all = (await api(request, 'lea', 'POST', `/debates/${tram.id}/predictions`, body)).predictions;
		const path = `/debates/${tram.id}/predictions/${all[all.length - 1].id}`;
		for (const [who, f] of forecasts) await api(request, who, 'POST', `${path}/forecasts`, f);
		return path;
	};
	const sealed = await predict({ past: false, measure: 'Voitures par jour au centre-ville', unit: 'voitures', margin: 500, start: '24 000', due, url: 'https://exemple.fr/comptages', void_if: 'Le centre devient piéton entre-temps' }, [
		['lea', { side: 'Pour le tramway', high: 19000, why: 'Une partie des automobilistes prendra le tramway' }], ['hugo', { side: 'Contre le tramway', low: 21000, why: 'Ce sont surtout les usagers du bus qui changeront' }]]);
	await api(request, 'lea', 'POST', `${sealed}/seal`);
	const open = await predict({ past: false, measure: 'Coût total de la ligne', unit: 'millions d’euros', margin: 5, due, void_if: 'Le tracé change' }, [['hugo', { side: 'Contre le tramway', low: 180, why: 'Les autres villes ont dépassé leur budget d’un tiers' }]]);
	await api(request, 'amina', 'POST', `${open}/objections`, { text: 'Avec ou sans les rames ? Ce chiffre change du simple au double' });
	const past = await predict({ past: true, measure: 'Ménages ayant signé un prêt « Green Deal » fin 2013', unit: 'ménages', margin: 0, due: '2014-01-31', url: 'https://www.gov.uk/government/collections/green-deal-and-energy-company-obligation-eco-statistics', void_if: 'Le prêt est supprimé avant' }, [
		['lea', { side: 'Le ministre', low: 10000, why: 'Le prêt se rembourse tout seul avec les économies', said_on: '2013-03-14', said_url: 'https://leftfootforward.org/2014/02/the-coalition-falls-way-short-of-green-deal-sign-up-target/' }]]);
	await api(request, 'lea', 'POST', `${past}/seal`);
	await api(request, 'lea', 'POST', `${past}/result`, { outcome: 'READ', readings: [{ label: 'prêts signés ou en cours', value: 1612 }, { label: 'travaux finis', value: 626 }], url: 'https://www.building.co.uk/news/just-626-green-deals-completed-in-schemes-first-year/5065941.article' });
	await api(request, 'lea', 'POST', `${past}/settlement`, {});

	const { secret } = await api(request, 'lea', 'POST', '/users/me/llm-keys', { model: 'Modèle X' });
	const headers = { Authorization: `Bearer ${secret}` };
	const { gaps } = await (await request.get(`/api/v1/llm/debates/${tram.id}`, { headers })).json();
	const gap = gaps.find((g: { kind: string }) => g.kind === 'REASON') ?? gaps[0];
	await request.post(`/api/v1/llm/debates/${tram.id}/proposals`, { headers, data: { kind: gap.kind, target: gap.target, text: 'Une ligne de tramway transporte trois fois plus de voyageurs qu’une ligne de bus', note: 'À vérifier' } });

	const done = await short(request, 'La cantine végétarienne', 'Faut-il un menu végétarien par semaine à la cantine ?', 'Il faut un menu végétarien par semaine à la cantine',
		'Un repas sans viande coûte moins cher à préparer', 'Une partie des enfants ne mange pas les légumes');
	const { snapshot_hash } = await api(request, 'lea', 'GET', `/debates/${done.id}/synthesis`);
	await api(request, 'lea', 'POST', `/debates/${done.id}/conclusions`, { snapshot_hash });

	const [freedom, senses] = [await words(request, false), await words(request, true)];

	const group = await api(request, 'lea', 'POST', '/groups', { name: 'Conseil de quartier', description: 'Les débats du quartier' });
	await api(request, 'hugo', 'POST', '/groups/join', { code: group.invite_code });
	await api(request, 'lea', 'POST', '/debates', { title: 'Les horaires du parc', question: 'Faut-il ouvrir le parc la nuit ?', kind: 'DELIBERATION', language: 'fr', group_id: group.id, visibility: 'PRIVATE' });

	const [action] = await api(request, ADMIN, 'GET', '/moderation/actions?appeals=false');
	const scene: Scene = { posts, heated, tram: tram.id, freedom, senses, concluded: done.id, thesis: tram.thesis, group: group.id, invite: group.invite_code, action: action.id };
	mkdirSync(OUT, { recursive: true });
	writeFileSync(SCENE, JSON.stringify(scene, null, '\t'));
});
