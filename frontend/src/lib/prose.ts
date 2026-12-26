/** A part of a text: a paragraph, or a list, with its title if it has one. */
export interface Part { title?: string; text?: string; items?: string[] }

const SENTENCE = /(?<=[.!?…]["»”)]?|[.!?…]\s»)\s+(?=[«“"(]?\s?\p{Lu})/u;
const LONG = 280; // characters of a paragraph, from where it is cut between two sentences

/** No line begins with a mark that French sets apart by a space. */
export const spaced = (text: string) => text.replace(/ (?=[?!:;»])/g, '\u00a0').replace(/« /g, '«\u00a0');

/** What an agent wrote in one go, taken apart to be read: its lists, and paragraphs of a few sentences. */
export function parts(text: string): Part[] {
	return spaced(text).trim().split(/\n\s*\n/).flatMap((block): Part[] => {
		const lines = block.split('\n').map((l) => l.trim()).filter(Boolean);
		const first = lines.findIndex((l) => /^[–•-]\s/.test(l));
		if (first < 0) return lines.flatMap(paragraphs).map((text) => ({ text }));
		const items: string[] = [];
		for (const l of lines.slice(first)) {
			if (/^[–•-]\s/.test(l)) items.push(l.replace(/^[–•-]\s+/, ''));
			else items[items.length - 1] += ' ' + l;
		}
		return [...lines.slice(0, Math.max(0, first - 1)).flatMap(paragraphs).map((text) => ({ text })), { title: lines[first - 1], items }];
	});
}

function paragraphs(line: string): string[] {
	if (line.length <= LONG) return [line];
	const out: string[] = [];
	for (const s of line.split(SENTENCE)) {
		if (out.length && out[out.length - 1].length + s.length < LONG) out[out.length - 1] += ' ' + s;
		else out.push(s);
	}
	return out;
}
