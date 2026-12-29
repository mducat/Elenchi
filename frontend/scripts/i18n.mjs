// What the catalogs lack: `npm run i18n` lists, for each language, the keys that still show in English.
// It fails on a message that would show wrong: another {name} than the English one, or a plural where there is no {n} to choose by.
import { readdirSync, readFileSync } from 'node:fs';
import ts from 'typescript';

const dir = new URL('../src/lib/i18n/', import.meta.url);
const codes = readdirSync(dir).map((f) => f.replace(/\.ts$/, ''));
const read = async (code) => {
	const { outputText } = ts.transpileModule(readFileSync(new URL(`${code}.ts`, dir), 'utf8'), { compilerOptions: { module: 'esnext', target: 'esnext' } });
	return (await import(`data:text/javascript,${encodeURIComponent(outputText)}`))[code];
};
const names = (s) => [...new Set(s.match(/\{\w+\}/g))].sort().join(' ');
const counted = (v) => typeof v === 'object' || v.includes('{n}');

const en = await read('en');
let wrong = 0;
for (const code of codes.filter((c) => c !== 'en')) {
	const texts = await read(code);
	const missing = Object.keys(en).filter((k) => !(k in texts));
	console.log(`${code}: ${missing.length ? `${missing.length} in English` : 'complete'}`);
	for (const k of missing) console.log(`  ${k}: ${JSON.stringify(en[k])}`);
	for (const [k, v] of Object.entries(texts)) {
		const of = en[k];
		// A singular can leave the number out ("one answer"), so only the plural is held to it.
		const bad = of === undefined ? 'no such key' : typeof v === 'object' && !counted(of) ? 'plural without {n}' : names(v.other ?? v) !== names(of.other ?? of) ? 'other {names}' : '';
		if (bad) console.error(`  ${code} ${k}: ${bad} (${++wrong})`);
	}
}
process.exit(wrong ? 1 : 0);
