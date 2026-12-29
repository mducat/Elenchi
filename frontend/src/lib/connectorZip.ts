// The connector as a folder to download, for somebody who has neither the repository nor the launcher: the scripts that
// run the agents, and a file to open for each system, which already knows the address of this site.

const SCRIPTS = import.meta.glob<string>('../../../scripts/{agents,calculate,compare,connector,dig,models,pdf_text,plain,predict,resolve}.py', { query: '?raw', import: 'default' });
const FOLDER = 'elenchi-connecteur/';
const RECENT = 'import sys; sys.exit(sys.version_info < (3, 9))';

interface Entry { name: string; text: string; runs?: boolean }

/** `noPython`: what to say when there is no Python, on one line. */
export async function connectorZip(site: string, noPython: string): Promise<Blob> {
	const scripts = await Promise.all(Object.entries(SCRIPTS).map(async ([path, read]) => ({ name: `scripts/${path.split('/').pop()}`, text: await read() })));
	const windows = [
		'@echo off', 'chcp 65001 >nul', 'cd /d "%~dp0"', 'set PY=python', 'where py >nul 2>nul && set PY=py -3',
		`%PY% -c "${RECENT}" >nul 2>nul`, 'if errorlevel 1 goto missing',
		`%PY% -u scripts\\connector.py --url "${site}" %*`, 'pause', 'exit /b', ':missing', `echo ${noPython}`, 'pause', ''
	];
	const others = [
		'#!/bin/sh', 'cd "$(dirname "$0")" || exit 1', 'for PY in python3 python; do',
		`  "$PY" -c '${RECENT}' 2>/dev/null && exec "$PY" -u scripts/connector.py --url '${site}' "$@"`, 'done', `echo '${noPython.replaceAll("'", '’')}'`, 'exit 1', ''
	];
	return zip([
		...scripts,
		{ name: 'Connecteur.cmd', text: windows.join('\r\n') },
		{ name: 'Modeles.cmd', text: '@call "%~dp0Connecteur.cmd" --models\r\n' },
		{ name: 'connecteur.sh', text: others.join('\n'), runs: true }
	]);
}

const CRC = Uint32Array.from({ length: 256 }, (_, n) => {
	for (let k = 0; k < 8; k++) n = n & 1 ? 0xedb88320 ^ (n >>> 1) : n >>> 1;
	return n;
});
const crc = (data: Uint8Array) => ~data.reduce((c, byte) => CRC[(c ^ byte) & 255] ^ (c >>> 8), -1) >>> 0;

/** A zip whose files are stored as they are: their names are ASCII, and there are few of them. */
function zip(entries: Entry[]): Blob {
	const now = new Date();
	const time = (now.getHours() << 11) | (now.getMinutes() << 5) | (now.getSeconds() >> 1);
	const day = ((now.getFullYear() - 1980) << 9) | ((now.getMonth() + 1) << 5) | now.getDate();
	const text = new TextEncoder();
	const files: BlobPart[] = [];
	const list: BlobPart[] = [];
	const total = { at: 0, list: 0 };
	/** Numbers of two or four bytes, the smallest first. */
	const fields = (...all: [size: 2 | 4, value: number][]) => {
		const view = new DataView(new ArrayBuffer(all.reduce((n, [size]) => n + size, 0)));
		let at = 0;
		for (const [size, value] of all) {
			if (size === 2) view.setUint16(at, value, true);
			else view.setUint32(at, value, true);
			at += size;
		}
		return view.buffer;
	};
	for (const e of entries) {
		const name = text.encode(FOLDER + e.name);
		const data = text.encode(e.text);
		const about: [2 | 4, number][] = [[2, 20], [2, 0], [2, 0], [2, time], [2, day], [4, crc(data)], [4, data.length], [4, data.length], [2, name.length], [2, 0]];
		files.push(fields([4, 0x04034b50], ...about), name, data);
		const mode = (0o100000 | (e.runs ? 0o755 : 0o644)) * 65536; // as Unix keeps it
		list.push(fields([4, 0x02014b50], [2, (3 << 8) | 20], ...about, [2, 0], [2, 0], [2, 0], [4, mode], [4, total.at]), name);
		total.at += 30 + name.length + data.length;
		total.list += 46 + name.length;
	}
	const end = fields([4, 0x06054b50], [2, 0], [2, 0], [2, entries.length], [2, entries.length], [4, total.list], [4, total.at], [2, 0]);
	return new Blob([...files, ...list, end], { type: 'application/zip' });
}
