import { test } from '@playwright/test';
import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { OUT } from './common';

test('the list of the pictures', () => {
	const lines = ['# Pictures of the pages', '', `Taken ${new Date().toISOString().slice(0, 16)} UTC. What a machine can see by itself is in the last column.`, '',
		'| Page | Seen by | Address | Height | Pictures | Problems |', '|---|---|---|---|---|---|'];
	for (const screen of ['desktop', 'phone'])
		for (const f of readdirSync(join(OUT, screen)).filter((f) => f.endsWith('.json'))) {
			const p = JSON.parse(readFileSync(join(OUT, screen, f), 'utf8'));
			lines.push(`| ${screen} ${p.name} | ${p.who} | \`${p.url}\` | ${p.height}${p.cut ? ' (cut)' : ''} | ${p.files.map((x: string) => `[${x}](${x})`).join(' ')} | ${p.problems.join('; ')} |`);
		}
	writeFileSync(join(OUT, 'index.md'), `${lines.join('\n')}\n`);
	console.log(`\nPictures: ${join(OUT, 'index.md')}`);
});
