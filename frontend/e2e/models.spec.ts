import { expect, test } from '@playwright/test';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { createServer, type IncomingHttpHeaders, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { api, CLAUDE, handle, newDebate, pageAs } from './helpers';

type Asked = { path: string; headers: IncomingHttpHeaders; body: any }; // eslint-disable-line @typescript-eslint/no-explicit-any
/** Stands for a service of models. No test asks a real one. */
async function service(answer: (asked: Asked, n: number) => { code?: number; headers?: Record<string, string>; body: unknown }) {
	const all: Asked[] = [];
	const server: Server = createServer((req, res) => {
		let text = '';
		req.on('data', (d) => (text += d)).on('end', () => {
			const asked = { path: req.url!, headers: req.headers, body: text ? JSON.parse(text) : null };
			all.push(asked);
			const { code = 200, headers = {}, body } = answer(asked, all.length);
			res.writeHead(code, { 'Content-Type': 'application/json', ...headers }).end(JSON.stringify(body));
		});
	});
	await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));
	return { all, url: `http://127.0.0.1:${(server.address() as AddressInfo).port}`, close: () => server.close() };
}

// One question to a model that first reads the debate, then answers.
const ASK = `
import json, sys
sys.path.insert(0, "scripts")
import agents, models
models.SPENT = sys.argv[2]
debate = {"question": "Q", "language": "fr", "claims": [{"id": "a", "text": "Trains are quiet", "model": "M (modérateur)", "created_at": "2026-12-26T01:01:00Z"}], "answers": ["a"],
  **{k: [] for k in ("arguments", "concepts", "steps", "objections", "replies", "gaps", "former_questions", "proposed_wordings")}}
exchange = {"id": "x", "between_camps": False, "camps": [], "issues": [], "max_turns": 12, "turns": [], "next": {"number": 1, "role": "MODERATOR", "phase": "ARGUE", "last": False, "closing": False}}
agent = models.Api(json.loads(sys.argv[1]))
agent.runs("x")
out = {}
try:
    if "look" in sys.argv:
        found, opened, documents = agent.look_up("Look")
        out = {"said": found, "opened": opened, "documents": documents}
    else:
        out["said"] = agent.answer("Answer in JSON", agents.Reading(debate, exchange))
except agents.Stop as e:
    out |= {"stopped": str(e), "halted": isinstance(e, agents.Halted)}
sys.stderr.write("\\n=====" + json.dumps(out | {"used": [agent.new, agent.again, agent.written]}))
`;
const spent = () => join(mkdtempSync(join(tmpdir(), 'spent-')), 'spent.json');
/** Not spawnSync: the service answers from this process. */
async function ask(model: object, ...more: string[]) {
	const p = spawn('python3', ['-c', ASK, JSON.stringify({ name: 'Other', id: 'other-1', key: 'sk-secret', ...model }), ...(more.length ? more : [spent()])], { cwd: '..' });
	let said = '';
	p.stderr.on('data', (d) => (said += d));
	await new Promise((done) => p.on('close', done));
	expect(said).toContain('=====');
	return JSON.parse(said.split('=====')[1]);
}

const SAID = JSON.stringify({ note: 'Fine' });
const WAYS = {
	chat: {
		calls: { choices: [{ message: { role: 'assistant', content: null, tool_calls: [{ id: 't1', type: 'function', function: { name: 'search', arguments: '{"words": "quiet"}' }, extra_content: { google: { thought_signature: 'sig' } } }] }, finish_reason: 'tool_calls' }], usage: { prompt_tokens: 100, completion_tokens: 5, prompt_tokens_details: { cached_tokens: 40 } } },
		says: { choices: [{ message: { role: 'assistant', content: [{ type: 'thinking', thinking: [] }, { type: 'text', text: SAID }] }, finish_reason: 'stop' }], usage: { prompt_tokens: 200, completion_tokens: 7 } },
		path: '/chat/completions', used: [260, 40, 12]
	},
	responses: {
		calls: { status: 'completed', output: [{ type: 'reasoning', id: 'r1', encrypted_content: 'sig' }, { type: 'function_call', call_id: 't1', name: 'search', arguments: '{"words": "quiet"}' }], usage: { input_tokens: 100, output_tokens: 5, input_tokens_details: { cached_tokens: 40 } } },
		says: { status: 'completed', output: [{ type: 'message', role: 'assistant', content: [{ type: 'output_text', text: SAID }] }], usage: { input_tokens: 200, output_tokens: 7 } },
		path: '/responses', used: [260, 40, 12]
	},
	messages: {
		calls: { stop_reason: 'tool_use', content: [{ type: 'thinking', thinking: '', signature: 'sig' }, { type: 'tool_use', id: 't1', name: 'search', input: { words: 'quiet' } }], usage: { input_tokens: 60, cache_creation_input_tokens: 0, cache_read_input_tokens: 40, output_tokens: 5 } },
		says: { stop_reason: 'end_turn', content: [{ type: 'text', text: SAID }], usage: { input_tokens: 200, output_tokens: 7 } },
		path: '/messages', used: [260, 40, 12]
	},
	ollama: {
		calls: { message: { role: 'assistant', content: '', thinking: 'sig', tool_calls: [{ function: { name: 'search', arguments: { words: 'quiet' } } }] }, done_reason: 'stop', prompt_eval_count: 100, eval_count: 5 },
		says: { message: { role: 'assistant', content: SAID }, done_reason: 'stop', prompt_eval_count: 200, eval_count: 7 },
		path: '/api/chat', used: [300, 0, 12]
	}
};

for (const [way, { calls, says, path, used }] of Object.entries(WAYS)) {
	test(`an agent speaks with another model, which reads the debate (${way})`, async () => {
		const s = await service((_, n) => ({ body: n === 1 ? calls : says }));
		try {
			expect(await ask({ way, url: s.url })).toEqual({ said: { note: 'Fine' }, used });
			expect(s.all.map((a) => a.path)).toEqual([path, path]);
			const [first, second] = s.all;
			expect(first.headers[way === 'messages' ? 'x-api-key' : 'authorization']).toContain('sk-secret');
			expect(first.body.model).toBe('other-1');
			expect(first.body.tools).toHaveLength(2);
			expect(JSON.stringify(first.body)).not.toContain('Trains are quiet');
			// What the tool gave is there, after what the model said, as it said it.
			expect(JSON.stringify(second.body)).toContain('Trains are quiet');
			expect(JSON.stringify(second.body)).toContain('"sig"');
		} finally {
			s.close();
		}
	});
}

test('the limit of a model stops an exchange, across the times it is started, until somebody asks again', async () => {
	const s = await service(() => ({ body: WAYS.chat.says }));
	const file = spent();
	const model = { way: 'chat', url: s.url, limit: 400 };
	try {
		expect((await ask(model, file)).said).toEqual({ note: 'Fine' });
		expect((await ask(model, file)).said).toEqual({ note: 'Fine' });
		const stopped = await ask(model, file);
		expect(stopped).toMatchObject({ halted: true, stopped: 'La limite de 400 jetons que vous avez fixée est atteinte. Reprendre en autorise autant.' });
		expect(s.all).toHaveLength(2);
		expect((await ask(model, file)).said).toEqual({ note: 'Fine' });
	} finally {
		s.close();
	}
});

test('a model that fails says why, without its key, and its key goes nowhere else', async () => {
	const other = await service(() => ({ body: WAYS.chat.says }));
	const wrong = await service(() => ({ code: 401, body: { error: { message: 'Incorrect API key: sk-secret' } } }));
	const moved = await service(() => ({ code: 302, headers: { Location: `${other.url}/chat/completions` }, body: {} }));
	const busy = await service((_, n) => (n === 1 ? { code: 429, headers: { 'Retry-After': '0' }, body: { error: { message: 'Slow down' } } } : { body: WAYS.chat.says }));
	const broke = await service(() => ({ code: 429, body: { error: { message: 'You have no credit', code: 'insufficient_quota' } } }));
	const cut = await service(() => ({ body: { ...WAYS.chat.says, usage: { prompt_tokens: 3, completion_tokens: 5 } } }));
	const at = (s: { url: string }) => ask({ way: 'chat', url: s.url });
	try {
		expect(await at(wrong)).toMatchObject({ halted: true, stopped: 'Other s’est arrêté : erreur 401, Incorrect API key: (clé)' });
		expect(await at(moved)).toMatchObject({ halted: true });
		expect(other.all).toHaveLength(0);
		expect((await at(busy)).said).toEqual({ note: 'Fine' });
		expect((await at(broke)).stopped).toContain('You have no credit');
		expect(broke.all).toHaveLength(1);
		expect((await at(cut)).stopped).toContain('il n’a lu que 3 jetons du débat');
		expect(await ask({ way: 'chat', url: busy.url }, spent(), 'look')).toMatchObject({ halted: false, stopped: 'ce modèle ne cherche pas en ligne' });
	} finally {
		for (const s of [other, wrong, moved, busy, broke, cut]) s.close();
	}
});

test('the API of Anthropic looks facts up, and only what its tool opened counts', async () => {
	const fetched = (id: string, url: string, source: object) => [
		{ type: 'server_tool_use', id, name: 'web_fetch', input: { url } },
		{ type: 'web_fetch_tool_result', tool_use_id: id, content: { type: 'web_fetch_result', url, content: { type: 'document', source } } }
	];
	const s = await service((_, n) => ({
		body: n === 1
			? { stop_reason: 'pause_turn', content: [{ type: 'server_tool_use', id: 's0', name: 'web_search', input: { query: 'q' } }, { type: 'web_search_tool_result', tool_use_id: 's0', content: [] }, ...fetched('s1', 'https://example.org/a', { type: 'text', data: 'It fell by 22 %' })], usage: { input_tokens: 50, output_tokens: 1 } }
			: { stop_reason: 'end_turn', content: [...fetched('s2', 'https://example.org/b.pdf', { type: 'base64', data: Buffer.from('not a pdf').toString('base64') }),
				{ type: 'server_tool_use', id: 's3', name: 'web_fetch', input: { url: 'https://example.org/c' } }, { type: 'web_fetch_tool_result', tool_use_id: 's3', content: { type: 'web_fetch_tool_result_error', error_code: 'url_not_accessible' } },
				{ type: 'text', text: '{"checks": []}' }], usage: { input_tokens: 90, output_tokens: 2 } }
	}));
	try {
		const { said, opened, documents } = await ask({ way: 'messages', url: s.url }, spent(), 'look');
		expect(said).toEqual({ checks: [] });
		expect(Object.values(opened)).toEqual(['\nIt fell by 22 %']);
		expect(documents).toEqual({});
		expect(s.all[0].body.tools.map((t: { name: string }) => t.name)).toEqual(['web_search', 'web_fetch']);
		expect(s.all[1].body.messages.at(-1).role).toBe('assistant'); // it goes on where it paused
	} finally {
		s.close();
	}
});

test('somebody downloads the connector, adds a model that is paid by use and has it debate', async ({ browser, request, baseURL }) => {
	test.setTimeout(120_000);
	const s = await service(({ path, body }) => {
		if (path === '/v1/models') return { body: { data: [{ id: 'other-1' }, { id: 'other-2' }] } };
		const prompt = body.messages.map((m: { content: string }) => m.content).join('\n');
		const said = JSON.parse(spawnSync('python3', ['-c', CLAUDE], { input: prompt, encoding: 'utf8' }).stdout).result;
		return { body: { choices: [{ message: { role: 'assistant', content: said }, finish_reason: 'stop' }], usage: { prompt_tokens: prompt.length >> 2, completion_tokens: 20 } } };
	});
	const ana = handle('ana');
	const page = await pageAs(browser, ana, 'fr');
	const folder = mkdtempSync(join(tmpdir(), 'downloaded-'));
	await page.goto('/llm');
	const [file] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Télécharger le connecteur' }).click()]);
	await file.saveAs(join(folder, 'c.zip'));
	execFileSync('unzip', ['-q', 'c.zip'], { cwd: folder });
	const home = join(folder, 'elenchi-connecteur');
	expect(statSync(join(home, 'connecteur.sh')).mode & 0o111).toBeTruthy();
	expect(readFileSync(join(home, 'scripts/agents.py'))).toEqual(readFileSync('../scripts/agents.py'));
	expect(readFileSync(join(home, 'Connecteur.cmd'), 'utf8')).toContain(`--url "${baseURL}" %*\r\n`);

	// Another service, its address, its key, a part of a name, then a limit.
	const add = spawn('sh', ['connecteur.sh', '--models'], { cwd: home });
	add.stdin.end(['a', '7', `${s.url}/v1`, 'sk-secret', 'er-2', '1', '900 000', '', ''].join('\n'));
	await new Promise((done) => add.on('close', done));
	const kept = join(home, 'logs/models.json');
	expect(JSON.parse(readFileSync(kept, 'utf8'))).toEqual({ models: [{ name: 'other-2', way: 'chat', url: `${s.url}/v1`, id: 'other-2', key: 'sk-secret', limit: 900_000 }] });
	expect(statSync(kept).mode & 0o077).toBe(0);

	const p = spawn('sh', ['connecteur.sh', '--no-browser', '--claude', 'no-such-program'], { cwd: home });
	let said = '';
	p.stdout.on('data', (d) => (said += d));
	try {
		await expect.poll(() => said).toContain('/llm#');
		await page.goto(said.match(/http\S+\/llm#\S+/)![0]);
		await page.getByRole('button', { name: 'Relier', exact: true }).click();
		await expect(page.getByText('Modèles : other-2 (facturé à l’usage)')).toBeVisible();

		const d = await newDebate(request, ana, { language: 'fr', participants: 'MODELS', defining: true });
		await page.goto(`/debates/${d.id}`);
		const panel = page.getByRole('region', { name: 'Débat entre agents' });
		await expect(panel.getByLabel('Modèle').locator('option')).toHaveText(['other-2']); // no Claude Code there
		await expect(panel).toContainText(/facturé à l’usage par son fournisseur.*vers 900.000 jetons.*Il ne cherche pas en ligne/);
		await expect(panel).not.toContainText('vérifiés en ligne');
		await panel.getByRole('button', { name: 'Lancer le débat' }).click();
		await expect(panel).toContainText('Terminé après 14 tours', { timeout: 90_000 });
		await expect(panel).toContainText('other-2');
		expect(said).not.toContain('sk-secret');

		// Another model never speaks in the name of one that is not there.
		const missing = await newDebate(request, ana, { language: 'fr', participants: 'MODELS' });
		const { exchange } = await api(request, ana, 'POST', `/debates/${missing.id}/exchanges`, { model: 'other-9', max_turns: 12 });
		await api(request, ana, 'POST', `/debates/${missing.id}/exchanges/${exchange.id}/run`);
		await page.goto(`/debates/${missing.id}`);
		await expect(panel).toContainText('Le modèle « other-9 » n’est pas sur cet ordinateur.', { timeout: 20_000 });

		writeFileSync(kept, '{"models": []}');
		await page.goto('/llm');
		await expect(page.getByText('Modèles : Aucun modèle')).toBeVisible({ timeout: 20_000 });
	} finally {
		p.kill();
		s.close();
	}
});
