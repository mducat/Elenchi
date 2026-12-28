import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs, runAgents } from './helpers';

const FILES = '../backend/internal/documents/testdata/';

test('the members of a group add documents to a private debate, quote them and delete them', async ({ browser, request }) => {
	const [ana, ben, zoe] = [handle('ana'), handle('ben'), handle('zoe')];
	const group = await api(request, ana, 'POST', '/groups', { name: `Board ${Date.now().toString(36)}` });
	await api(request, ben, 'POST', '/groups/join', { code: group.invite_code });
	const debate = await newDebate(request, ana, { group_id: group.id, visibility: 'PRIVATE' });
	const claim = await api(request, ana, 'POST', `/debates/${debate.id}/statements`, { text: 'Nobody stays on the board for more than two terms', kind: 'FACT', language: 'en' });

	const page = await pageAs(browser, ana);
	const errors: string[] = [];
	page.on('pageerror', (e) => errors.push(e.message));
	await page.goto(`/debates/${debate.id}?tab=documents`);
	await expect(page.getByText('Only the documents marked')).toBeVisible();
	const add = async (file: string) => {
		const chooser = page.waitForEvent('filechooser');
		await page.getByRole('button', { name: 'Add a document' }).click();
		await (await chooser).setFiles(FILES + file);
	};
	const copy = async (address: string) => {
		await page.getByLabel('Or the address of a public page').fill(address);
		await page.getByRole('button', { name: 'Copy the page' }).click();
	};
	await copy('http://localhost:8080/readyz');
	await expect(page.getByRole('alert')).toContainText('Give the full address of a public page');
	await copy('localhost');
	await expect(page.getByRole('alert')).toContainText('No public page answers');
	await add('scan.pdf');
	await expect(page.getByRole('alert')).toContainText('No text was found');
	await add('statutes.pdf');
	await expect(page.getByText('statutes.pdf was added.')).toBeVisible();
	await add('meetings.xlsx');
	await expect(page.getByText('meetings.xlsx was added.')).toBeVisible();

	// The words that are quoted have to be there.
	await page.goto(`/statements/${claim.id}`);
	await page.getByRole('link', { name: 'Quote a document' }).click();
	await page.getByRole('link', { name: 'statutes.pdf' }).click();
	const passage = page.locator('.passage', { hasText: 'Ils sont rééligibles une fois.' });
	await passage.getByRole('button', { name: /Quote paragraph/ }).click();
	const words = page.getByLabel('The words to quote');
	await expect(words).toHaveValue('Ils sont rééligibles une fois.');
	await words.fill('rééligibles deux fois');
	await page.getByRole('button', { name: 'Quote for this claim' }).click();
	await expect(page.getByRole('alert')).toContainText('does not say that');
	await words.fill('rééligibles une fois');
	await page.getByRole('button', { name: 'Quote for this claim' }).click();
	await expect(passage.locator('mark')).toHaveText('rééligibles une fois');
	await expect(passage).toContainText('Nobody stays on the board');

	// Cells, chosen in the table.
	await page.goto(`/debates/${debate.id}?tab=documents`);
	await page.getByRole('link', { name: 'meetings.xlsx' }).click();
	await page.getByRole('button', { name: 'Quote cells' }).click();
	await page.locator('[data-cell=B2]').click();
	await page.locator('[data-cell=A1]').click();
	await expect(page.getByLabel(/The cells to quote/)).toHaveValue('B2:A1');
	await page.getByLabel('For which claim?').selectOption(claim.id);
	await page.getByRole('button', { name: 'Quote for this claim' }).click();
	await expect(page.locator('td.quoted')).toHaveCount(4);

	// A search, and the file itself.
	await page.getByLabel('Find in the document').fill('zzzz');
	await page.getByRole('button', { name: 'Find' }).click();
	await expect(page.getByText('Nothing in the document has these words.')).toBeVisible();
	const file = page.waitForEvent('download');
	await page.getByRole('button', { name: 'Download the file' }).click();
	expect((await file).suggestedFilename()).toBe('meetings.xlsx');

	// Another member reads the quotes, and is led to their place. Somebody else sees none.
	const other = await pageAs(browser, ben);
	await other.goto(`/statements/${claim.id}`);
	await other.getByRole('link', { name: /statutes\.pdf, page 2, paragraph/ }).click();
	await expect(other.locator('.passage.here')).toContainText('rééligibles');
	await other.goto(`/debates/${debate.id}?tab=documents`);
	await expect(other.getByRole('link', { name: 'statutes.pdf' })).toBeVisible();
	await expect(other.getByRole('button', { name: /^Delete/ })).toHaveCount(0);
	const outside = await pageAs(browser, zoe);
	await outside.goto(`/debates/${debate.id}/documents/x`);
	await expect(outside.getByRole('alert')).toBeVisible();
	const open = await newDebate(request, zoe);
	await outside.goto(`/debates/${open.id}`);
	await expect(outside.getByRole('tab', { name: 'Overview' })).toBeVisible();
	await expect(outside.getByRole('tab', { name: 'Documents' })).toHaveCount(0);

	// Once deleted, nothing of it is left but that it was quoted.
	await page.goto(`/debates/${debate.id}?tab=documents`);
	await page.getByRole('button', { name: 'Delete statutes.pdf' }).click();
	await page.getByRole('button', { name: 'Delete it for good' }).click();
	await expect(page.getByRole('link', { name: 'statutes.pdf' })).toHaveCount(0);
	await other.goto(`/statements/${claim.id}`);
	await expect(other.getByText('The document that this claim quoted was deleted.')).toBeVisible();
	await expect(other.getByText('rééligibles')).toHaveCount(0);
	expect(errors).toEqual([]);
});

// Stands for Claude Code: it opens a document and has a figure calculated, then quotes them, once wrongly.
const CLAUDE = `#!/usr/bin/env python3
import json, subprocess, sys
asked, given = sys.stdin.read(), {}
if "--mcp-config" in sys.argv:
    tools = json.load(open(sys.argv[sys.argv.index("--mcp-config") + 1]))["mcpServers"]["debate"]
    server = subprocess.Popen([tools["command"], *tools["args"]], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
    def call(method, params):
        server.stdin.write(json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}) + "\\n")
        server.stdin.flush()
        return json.loads(server.stdout.readline())["result"]
    call("initialize", {})
    if "open" in [t["name"] for t in call("tools/list", {})["tools"]]:
        call("tools/call", {"name": "open", "arguments": {"document": "d1", "from": 6}})
        call("tools/call", {"name": "calculate", "arguments": {"document": "d2", "formulas": ["C2/B2*100"]}})
    server.stdin.close()
if "These messages quote" in asked: out = {"quotes": [None, None]}
elif "You are the MODERATOR" in asked: out = {"note": "Read the statutes.", "directions": ["The statutes"], "answer": None, "done": False, "conclusion": "It turns on the statutes.", "agreed": [], "disputed": []}
elif "elected by the members" in asked: out = {"messages": []}
else: out = {"messages": [{"action": "open", "text": "The board is elected by the members", "quotes": [{"document": "d1", "paragraph": 6, "words": "élus par l'assemblée générale"}]},
    {"action": "open", "text": "Few members came in 2019", "quotes": [{"result": "r1"}]},
    {"action": "open", "text": "The statutes forbid a draw", "quotes": [{"document": "d1", "paragraph": 6, "words": "tirage interdit"}]}]}
print(json.dumps({"result": json.dumps(out), "is_error": False, "usage": {"output_tokens": 10}}))
`;

test('agents of a private debate read the documents that a member allowed, and the page tells what was sent', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const group = await api(request, ana, 'POST', '/groups', { name: `Board ${Date.now().toString(36)}` });
	await api(request, ben, 'POST', '/groups/join', { code: group.invite_code });
	const debate = await newDebate(request, ana, { group_id: group.id, visibility: 'PRIVATE', participants: 'MODELS', answers: ['Half of the board should be drawn by lot'] });
	const add = async (file: string) => {
		const res = await request.fetch(`/api/v1/debates/${debate.id}/documents?name=${file}`, {
			method: 'POST', headers: { 'X-Elenchi-User': ana, 'Content-Type': 'application/octet-stream' }, data: readFileSync(FILES + file)
		});
		expect(res.ok()).toBeTruthy();
	};
	for (const file of ['statutes.pdf', 'meetings.xlsx', 'rules.docx']) await add(file);

	// Nothing is sent of a document before somebody allows it.
	const page = await pageAs(browser, ana);
	await page.goto(`/debates/${debate.id}`);
	const panel = page.getByRole('region', { name: 'Debate between agents' });
	await expect(panel.getByRole('heading', { name: 'No document will be sent to the model' })).toBeVisible();
	await expect(panel).not.toContainText('checked online');
	await panel.getByRole('link', { name: 'Change which documents they can read' }).click();
	for (const file of ['statutes.pdf', 'meetings.xlsx']) {
		await page.getByRole('switch', { name: file }).check();
		await expect(page.getByText(`Agents can read ${file}.`)).toBeVisible();
	}
	await page.getByRole('tab', { name: 'Overview' }).click();
	await expect(panel.getByRole('heading', { name: 'Passages of 2 documents will be sent to the model' })).toBeVisible();
	await expect(panel.getByRole('listitem').filter({ hasText: 'rules.docx' })).toContainText('Not sent');
	await panel.getByLabel('Length').selectOption('12');
	await panel.getByRole('button', { name: 'I understand, get the agents ready' }).click();
	const out = await runAgents(await panel.getByLabel('Command to run').inputValue(), CLAUDE);
	const log = out.match(/Journal : (.*)/);
	if (log) expect(readFileSync(log[1], 'utf8')).not.toContain('assemblée générale');

	// Another member reads what was sent, and what the agents drew from it.
	const other = await pageAs(browser, ben);
	await other.goto(`/debates/${debate.id}?tab=documents`);
	await expect(other.getByRole('switch')).toHaveCount(0);
	await other.getByText('What was sent of your documents').click();
	await expect(other.getByRole('link', { name: 'Page 2, paragraphs 3 to 4' })).toBeVisible();
	await expect(other.getByRole('link', { name: 'The result of =C2 / B2 * 100' })).toBeVisible();
	const graph = await api(request, ben, 'GET', `/debates/${debate.id}/graph`);
	const claim = (text: string) => graph.nodes.find((n: { label: string }) => n.label === text);
	expect(claim('The statutes forbid a draw')).toBeUndefined();
	await other.goto(`/statements/${claim('Few members came in 2019').id}`);
	await expect(other.getByText('Calculated by Elenchi from these cells:')).toBeVisible();
	await other.goto(`/statements/${claim('The board is elected by the members').id}`);
	await expect(other.getByText(/élus par l.assemblée générale/)).toBeVisible();
	await expect(other.getByRole('link', { name: 'Quote a document' })).toHaveCount(0);
});
